package argentdtl

import "sort"

type AccountStatus string

const (
	AccountActive       AccountStatus = "active"
	AccountFrozen       AccountStatus = "frozen"
	AccountLiquidating  AccountStatus = "liquidating"
	AccountClosed       AccountStatus = "closed"
	AccountUnderReview  AccountStatus = "under_review"
	AccountReserveOnly  AccountStatus = "reserve_only"
	AccountRedeemPaused AccountStatus = "redeem_paused"
)

type Account struct {
	ID               AccountID     `json:"id"`
	Owner            ActorID       `json:"owner"`
	Status           AccountStatus `json:"status"`
	CreditBalance    int64         `json:"credit_balance"`
	Debt             int64         `json:"debt"`
	CollateralFree   int64         `json:"collateral_free"`
	CollateralLocked int64         `json:"collateral_locked"`
	Nonce            int64         `json:"nonce"`
	OpenedAt         int64         `json:"opened_at"`
	UpdatedAt        int64         `json:"updated_at"`
	ClosedAt         int64         `json:"closed_at,omitempty"`
	Flags            []string      `json:"flags,omitempty"`
	Metadata         Metadata      `json:"metadata,omitempty"`
}

type Metadata map[string]string

func NewAccount(owner ActorID, epoch int64) *Account {
	id := NewAccountID(owner.String())
	return &Account{
		ID:        id,
		Owner:     owner,
		Status:    AccountActive,
		OpenedAt:  epoch,
		UpdatedAt: epoch,
		Metadata:  Metadata{},
	}
}

func (a *Account) Touch(epoch int64) {
	a.UpdatedAt = epoch
	a.Nonce++
}

func (a *Account) RequireActive(op string) error {
	switch a.Status {
	case AccountActive:
		return nil
	case AccountReserveOnly:
		return fail(CodeState, op, "account %s is reserve only", a.ID)
	case AccountFrozen:
		return fail(CodeState, op, "account %s is frozen", a.ID)
	case AccountLiquidating:
		return fail(CodeState, op, "account %s is liquidating", a.ID)
	case AccountClosed:
		return fail(CodeState, op, "account %s is closed", a.ID)
	case AccountUnderReview:
		return fail(CodeState, op, "account %s is under review", a.ID)
	case AccountRedeemPaused:
		return fail(CodeState, op, "account %s has redemptions paused", a.ID)
	default:
		return fail(CodeState, op, "account %s has unknown status %s", a.ID, a.Status)
	}
}

func (a *Account) DepositCollateral(units int64, epoch int64) error {
	if err := a.RequireActive("account.deposit"); err != nil {
		return err
	}
	if err := requirePositive("account.deposit", "collateral units", units); err != nil {
		return err
	}
	a.CollateralFree += units
	a.Touch(epoch)
	return nil
}

func (a *Account) LockCollateral(units int64, epoch int64) error {
	if err := a.RequireActive("account.lock"); err != nil {
		return err
	}
	if err := requirePositive("account.lock", "collateral units", units); err != nil {
		return err
	}
	if a.CollateralFree < units {
		return fail(CodeCollateral, "account.lock", "insufficient free collateral")
	}
	a.CollateralFree -= units
	a.CollateralLocked += units
	a.Touch(epoch)
	return nil
}

func (a *Account) ReleaseCollateral(units int64, epoch int64) error {
	if err := requirePositive("account.release", "collateral units", units); err != nil {
		return err
	}
	if a.CollateralLocked < units {
		return fail(CodeCollateral, "account.release", "insufficient locked collateral")
	}
	a.CollateralLocked -= units
	a.CollateralFree += units
	a.Touch(epoch)
	return nil
}

func (a *Account) WithdrawCollateral(units int64, epoch int64) error {
	if err := a.RequireActive("account.withdraw"); err != nil {
		return err
	}
	if err := requirePositive("account.withdraw", "collateral units", units); err != nil {
		return err
	}
	if a.CollateralFree < units {
		return fail(CodeCollateral, "account.withdraw", "insufficient free collateral")
	}
	a.CollateralFree -= units
	a.Touch(epoch)
	return nil
}

func (a *Account) CreditDTL(units int64, epoch int64) error {
	if err := a.RequireActive("account.credit"); err != nil {
		return err
	}
	if err := requirePositive("account.credit", "credit units", units); err != nil {
		return err
	}
	a.CreditBalance += units
	a.Touch(epoch)
	return nil
}

func (a *Account) DebitDTL(units int64, epoch int64) error {
	if err := requirePositive("account.debit", "credit units", units); err != nil {
		return err
	}
	if a.CreditBalance < units {
		return fail(CodeBalance, "account.debit", "insufficient DTL balance")
	}
	a.CreditBalance -= units
	a.Touch(epoch)
	return nil
}

func (a *Account) AddDebt(units int64, epoch int64) error {
	if err := requirePositive("account.debt.add", "debt units", units); err != nil {
		return err
	}
	a.Debt += units
	a.Touch(epoch)
	return nil
}

func (a *Account) ReduceDebt(units int64, epoch int64) error {
	if err := requirePositive("account.debt.reduce", "debt units", units); err != nil {
		return err
	}
	if a.Debt < units {
		return fail(CodeDebt, "account.debt.reduce", "burn exceeds account debt")
	}
	a.Debt -= units
	a.Touch(epoch)
	return nil
}

func (a *Account) HealthBps(policy RiskPolicy) int64 {
	return policy.HealthBps(a.CollateralLocked, a.Debt)
}

func (a *Account) Equity() int64 {
	return a.CollateralFree + a.CollateralLocked - a.Debt
}

func (a *Account) TotalCollateral() int64 {
	return a.CollateralFree + a.CollateralLocked
}

func (a *Account) AvailableToMint(policy RiskPolicy, globalDebt int64) int64 {
	byCollateral := policy.MaxMintForCollateral(a.CollateralLocked) - a.Debt
	byAccount := policy.MaxMintPerAccount - a.Debt
	bySupply := policy.MaxSupply - globalDebt
	return MaxInt64(0, MinInt64(byCollateral, MinInt64(byAccount, bySupply)))
}

func (a *Account) AvailableToRelease(policy RiskPolicy) int64 {
	return policy.AllowedRelease(a.CollateralLocked, a.Debt)
}

func (a *Account) Freeze(epoch int64, reason string) {
	a.Status = AccountFrozen
	a.Flags = append(a.Flags, "frozen:"+reason)
	a.Touch(epoch)
}

func (a *Account) MarkLiquidating(epoch int64, reason string) {
	a.Status = AccountLiquidating
	a.Flags = append(a.Flags, "liquidating:"+reason)
	a.Touch(epoch)
}

func (a *Account) RestoreActive(epoch int64) {
	a.Status = AccountActive
	a.Touch(epoch)
}

func (a *Account) Close(epoch int64) error {
	if a.Debt != 0 {
		return fail(CodeDebt, "account.close", "cannot close account with debt")
	}
	if a.CollateralLocked != 0 {
		return fail(CodeCollateral, "account.close", "cannot close account with locked collateral")
	}
	a.Status = AccountClosed
	a.ClosedAt = epoch
	a.Touch(epoch)
	return nil
}

func (a *Account) SetMetadata(key string, value string, epoch int64) {
	if a.Metadata == nil {
		a.Metadata = Metadata{}
	}
	a.Metadata[key] = value
	a.Touch(epoch)
}

func (a *Account) Validate(policy RiskPolicy) error {
	if a.ID == "" {
		return fail(CodeInvalid, "account.validate", "id is required")
	}
	if a.Owner == "" {
		return fail(CodeInvalid, "account.validate", "owner is required")
	}
	if a.CreditBalance < 0 || a.Debt < 0 || a.CollateralFree < 0 || a.CollateralLocked < 0 {
		return fail(CodeInvalid, "account.validate", "negative account field")
	}
	if a.Debt > 0 && a.Status == AccountClosed {
		return fail(CodeState, "account.validate", "closed account has debt")
	}
	if a.Debt > 0 && !policy.IsHealthy(a.CollateralLocked, a.Debt) && a.Status == AccountActive {
		return fail(CodeCollateral, "account.validate", "active account below health ratio")
	}
	return nil
}

type AccountStore struct {
	accounts map[AccountID]*Account
	order    []AccountID
}

func NewAccountStore() *AccountStore {
	return &AccountStore{accounts: map[AccountID]*Account{}, order: []AccountID{}}
}

func (s *AccountStore) Add(account *Account) error {
	if account == nil {
		return fail(CodeInvalid, "accounts.add", "account is nil")
	}
	if _, ok := s.accounts[account.ID]; ok {
		return fail(CodeConflict, "accounts.add", "account %s already exists", account.ID)
	}
	s.accounts[account.ID] = account
	s.order = append(s.order, account.ID)
	sort.Slice(s.order, func(i int, j int) bool { return s.order[i] < s.order[j] })
	return nil
}

func (s *AccountStore) Get(id AccountID) (*Account, error) {
	account, ok := s.accounts[id]
	if !ok {
		return nil, fail(CodeNotFound, "accounts.get", "account %s not found", id)
	}
	return account, nil
}

func (s *AccountStore) Ensure(owner ActorID, epoch int64) (*Account, bool, error) {
	id := NewAccountID(owner.String())
	if account, ok := s.accounts[id]; ok {
		return account, false, nil
	}
	account := NewAccount(owner, epoch)
	if err := s.Add(account); err != nil {
		return nil, false, err
	}
	return account, true, nil
}

func (s *AccountStore) List() []*Account {
	out := make([]*Account, 0, len(s.order))
	for _, id := range s.order {
		out = append(out, s.accounts[id])
	}
	return out
}

func (s *AccountStore) SumDebt() int64 {
	var total int64
	for _, account := range s.accounts {
		total += account.Debt
	}
	return total
}

func (s *AccountStore) SumCredit() int64 {
	var total int64
	for _, account := range s.accounts {
		total += account.CreditBalance
	}
	return total
}

func (s *AccountStore) SumLockedCollateral() int64 {
	var total int64
	for _, account := range s.accounts {
		total += account.CollateralLocked
	}
	return total
}

func (s *AccountStore) SumFreeCollateral() int64 {
	var total int64
	for _, account := range s.accounts {
		total += account.CollateralFree
	}
	return total
}

func (s *AccountStore) Validate(policy RiskPolicy) error {
	for _, account := range s.List() {
		if err := account.Validate(policy); err != nil {
			return err
		}
	}
	return nil
}
