package argentdtl

import "sort"

type RedemptionStatus string

const (
	RedemptionQueued   RedemptionStatus = "queued"
	RedemptionSettled  RedemptionStatus = "settled"
	RedemptionRejected RedemptionStatus = "rejected"
)

type RedemptionRequest struct {
	AccountID AccountID `json:"account_id"`
	Units     int64     `json:"units"`
	Memo      string    `json:"memo"`
}

type RedemptionReceipt struct {
	ID              TxID             `json:"id"`
	AccountID       AccountID        `json:"account_id"`
	Units           int64            `json:"units"`
	Fee             int64            `json:"fee"`
	Payout          int64            `json:"payout"`
	ProtocolReserve int64            `json:"protocol_reserve"`
	CreditBalance   int64            `json:"credit_balance"`
	GlobalCredit    int64            `json:"global_credit"`
	Status          RedemptionStatus `json:"status"`
	Error           map[string]any   `json:"error,omitempty"`
	Epoch           int64            `json:"epoch"`
	Memo            string           `json:"memo,omitempty"`
}

type RedemptionBook struct {
	receipts []RedemptionReceipt
	next     int64
}

func NewRedemptionBook() *RedemptionBook {
	return &RedemptionBook{receipts: []RedemptionReceipt{}, next: 1}
}

func (b *RedemptionBook) NextID() TxID {
	id := NewTxID("redeem", b.next)
	b.next++
	return id
}

func (b *RedemptionBook) Add(receipt RedemptionReceipt) RedemptionReceipt {
	if receipt.ID == "" {
		receipt.ID = b.NextID()
	}
	b.receipts = append(b.receipts, receipt)
	return receipt
}

func (b *RedemptionBook) List() []RedemptionReceipt {
	out := make([]RedemptionReceipt, len(b.receipts))
	copy(out, b.receipts)
	sort.Slice(out, func(i int, j int) bool { return out[i].ID < out[j].ID })
	return out
}

func (b *RedemptionBook) CountStatus(status RedemptionStatus) int {
	count := 0
	for _, receipt := range b.receipts {
		if receipt.Status == status {
			count++
		}
	}
	return count
}

func (e *Engine) Redeem(request RedemptionRequest) (RedemptionReceipt, error) {
	epoch := e.Tick()
	id := e.Redemptions.NextID()
	receipt := RedemptionReceipt{
		ID:        id,
		AccountID: request.AccountID,
		Units:     request.Units,
		Status:    RedemptionQueued,
		Epoch:     epoch,
		Memo:      request.Memo,
	}
	if e.Policy.RedemptionsPaused {
		err := fail(CodePaused, "engine.redeem", "redemptions are paused")
		receipt.Status = RedemptionRejected
		receipt.Error = ErrorPayload(err)
		e.Redemptions.Add(receipt)
		return receipt, err
	}
	account, err := e.Accounts.Get(request.AccountID)
	if err != nil {
		receipt.Status = RedemptionRejected
		receipt.Error = ErrorPayload(err)
		e.Redemptions.Add(receipt)
		return receipt, err
	}
	if err := account.RequireActive("engine.redeem"); err != nil {
		receipt.Status = RedemptionRejected
		receipt.Error = ErrorPayload(err)
		e.Redemptions.Add(receipt)
		return receipt, err
	}
	if request.Units <= 0 {
		err := fail(CodeInvalid, "engine.redeem", "redeem units must be positive")
		receipt.Status = RedemptionRejected
		receipt.Error = ErrorPayload(err)
		e.Redemptions.Add(receipt)
		return receipt, err
	}
	if account.CreditBalance < request.Units {
		err := fail(CodeBalance, "engine.redeem", "insufficient DTL balance")
		receipt.Status = RedemptionRejected
		receipt.Error = ErrorPayload(err)
		e.Redemptions.Add(receipt)
		return receipt, err
	}
	fee := e.Policy.RedemptionFee(request.Units)
	payout := request.Units - fee
	if payout <= 0 {
		err := fail(CodeRedemption, "engine.redeem", "redemption payout is zero")
		receipt.Status = RedemptionRejected
		receipt.Error = ErrorPayload(err)
		e.Redemptions.Add(receipt)
		return receipt, err
	}
	if e.Supply.ProtocolReserve-e.Policy.ReserveFloor < payout {
		err := fail(CodeRedemption, "engine.redeem", "protocol reserve floor would be breached")
		receipt.Status = RedemptionRejected
		receipt.Error = ErrorPayload(err)
		e.Redemptions.Add(receipt)
		return receipt, err
	}
	if err := account.DebitDTL(request.Units, epoch); err != nil {
		receipt.Status = RedemptionRejected
		receipt.Error = ErrorPayload(err)
		e.Redemptions.Add(receipt)
		return receipt, err
	}
	if err := e.Supply.BurnWallet(request.Units); err != nil {
		receipt.Status = RedemptionRejected
		receipt.Error = ErrorPayload(err)
		e.Redemptions.Add(receipt)
		return receipt, err
	}
	if err := e.Supply.UseProtocolReserve(payout); err != nil {
		receipt.Status = RedemptionRejected
		receipt.Error = ErrorPayload(err)
		e.Redemptions.Add(receipt)
		return receipt, err
	}
	e.Supply.AddFees(fee)
	e.Supply.RecordRedemption(request.Units)
	e.Ledger.Post(LedgerCredit, account.ID.String(), -request.Units, epoch, id.String(), "redeem credit")
	e.Ledger.Post(LedgerRedemption, account.ID.String(), payout, epoch, id.String(), "redemption payout")
	if fee > 0 {
		e.Ledger.Post(LedgerFees, account.ID.String(), fee, epoch, id.String(), "redemption fee")
	}
	e.Events.Append(NewEvent(e.Events.NextID(EventRedeemed), EventRedeemed, epoch, account.ID.String()).
		With("units", request.Units).
		With("fee", fee).
		With("payout", payout))
	receipt.Status = RedemptionSettled
	receipt.Fee = fee
	receipt.Payout = payout
	receipt.ProtocolReserve = e.Supply.ProtocolReserve
	receipt.CreditBalance = account.CreditBalance
	receipt.GlobalCredit = e.Supply.TotalCredit
	e.Redemptions.Add(receipt)
	return receipt, nil
}
