package argentdtl

import "sort"

type LedgerAccount string

const (
	LedgerCash           LedgerAccount = "cash"
	LedgerCollateral     LedgerAccount = "collateral"
	LedgerLocked         LedgerAccount = "locked"
	LedgerDebt           LedgerAccount = "debt"
	LedgerCredit         LedgerAccount = "credit"
	LedgerFees           LedgerAccount = "fees"
	LedgerReserve        LedgerAccount = "reserve"
	LedgerLiquidation    LedgerAccount = "liquidation"
	LedgerRedemption     LedgerAccount = "redemption"
	LedgerSuspense       LedgerAccount = "suspense"
	LedgerProtocolEquity LedgerAccount = "protocol_equity"
)

type LedgerEntry struct {
	ID        TxID          `json:"id"`
	Epoch     int64         `json:"epoch"`
	Account   LedgerAccount `json:"account"`
	Subject   string        `json:"subject"`
	Delta     int64         `json:"delta"`
	Balance   int64         `json:"balance"`
	Reference string        `json:"reference"`
	Memo      string        `json:"memo"`
}

type Ledger struct {
	balances map[LedgerAccount]int64
	entries  []LedgerEntry
	next     int64
}

func NewLedger() *Ledger {
	return &Ledger{
		balances: map[LedgerAccount]int64{},
		entries:  []LedgerEntry{},
		next:     1,
	}
}

func (l *Ledger) Post(account LedgerAccount, subject string, delta int64, epoch int64, reference string, memo string) LedgerEntry {
	l.balances[account] += delta
	entry := LedgerEntry{
		ID:        NewTxID("ledger", l.next),
		Epoch:     epoch,
		Account:   account,
		Subject:   subject,
		Delta:     delta,
		Balance:   l.balances[account],
		Reference: reference,
		Memo:      memo,
	}
	l.next++
	l.entries = append(l.entries, entry)
	return entry
}

func (l *Ledger) Transfer(from LedgerAccount, to LedgerAccount, subject string, units int64, epoch int64, reference string, memo string) error {
	if units < 0 {
		return fail(CodeInvalid, "ledger.transfer", "units must be non-negative")
	}
	l.Post(from, subject, -units, epoch, reference, memo+":debit")
	l.Post(to, subject, units, epoch, reference, memo+":credit")
	return nil
}

func (l *Ledger) Balance(account LedgerAccount) int64 {
	return l.balances[account]
}

func (l *Ledger) Entries() []LedgerEntry {
	out := make([]LedgerEntry, len(l.entries))
	copy(out, l.entries)
	return out
}

func (l *Ledger) EntriesFor(subject string) []LedgerEntry {
	out := []LedgerEntry{}
	for _, entry := range l.entries {
		if entry.Subject == subject {
			out = append(out, entry)
		}
	}
	return out
}

func (l *Ledger) Accounts() []LedgerAccount {
	accounts := make([]LedgerAccount, 0, len(l.balances))
	for account := range l.balances {
		accounts = append(accounts, account)
	}
	sort.Slice(accounts, func(i int, j int) bool { return accounts[i] < accounts[j] })
	return accounts
}

func (l *Ledger) Snapshot() LedgerSnapshot {
	balances := map[string]int64{}
	for _, account := range l.Accounts() {
		balances[string(account)] = l.balances[account]
	}
	return LedgerSnapshot{
		Balances: balances,
		Entries:  l.Entries(),
	}
}

func (l *Ledger) TrialBalance() int64 {
	var total int64
	for _, value := range l.balances {
		total += value
	}
	return total
}

func (l *Ledger) Validate() error {
	for _, entry := range l.entries {
		if entry.ID == "" {
			return fail(CodeInvalid, "ledger.validate", "entry id is required")
		}
	}
	return nil
}

type LedgerSnapshot struct {
	Balances map[string]int64 `json:"balances"`
	Entries  []LedgerEntry    `json:"entries"`
}
