package argentdtl

type LiquidationStatus string

const (
	LiquidationAccepted LiquidationStatus = "accepted"
	LiquidationRejected LiquidationStatus = "rejected"
	LiquidationSkipped  LiquidationStatus = "skipped"
)

type LiquidationRequest struct {
	AccountID  AccountID `json:"account_id"`
	Liquidator ActorID   `json:"liquidator"`
	MaxRepay   int64     `json:"max_repay"`
	Memo       string    `json:"memo"`
}

type LiquidationReceipt struct {
	AccountID         AccountID         `json:"account_id"`
	Liquidator        ActorID           `json:"liquidator"`
	Repaid            int64             `json:"repaid"`
	CollateralSeized  int64             `json:"collateral_seized"`
	Penalty           int64             `json:"penalty"`
	Surplus           int64             `json:"surplus"`
	AccountDebtBefore int64             `json:"account_debt_before"`
	AccountDebtAfter  int64             `json:"account_debt_after"`
	GlobalDebtBefore  int64             `json:"global_debt_before"`
	GlobalDebtAfter   int64             `json:"global_debt_after"`
	HealthBefore      int64             `json:"health_before"`
	HealthAfter       int64             `json:"health_after"`
	Status            LiquidationStatus `json:"status"`
	Error             map[string]any    `json:"error,omitempty"`
	Epoch             int64             `json:"epoch"`
}

func (e *Engine) Liquidate(request LiquidationRequest) (LiquidationReceipt, error) {
	epoch := e.Tick()
	account, err := e.Accounts.Get(request.AccountID)
	if err != nil {
		return LiquidationReceipt{}, err
	}
	receipt := LiquidationReceipt{
		AccountID:         account.ID,
		Liquidator:        request.Liquidator,
		AccountDebtBefore: account.Debt,
		GlobalDebtBefore:  e.Supply.TotalDebt,
		HealthBefore:      account.HealthBps(e.Policy),
		Status:            LiquidationRejected,
		Epoch:             epoch,
	}
	if e.Policy.LiquidationsPaused {
		err := fail(CodePaused, "engine.liquidate", "liquidations are paused")
		receipt.Error = ErrorPayload(err)
		return receipt, err
	}
	if account.Debt <= 0 {
		receipt.Status = LiquidationSkipped
		return receipt, nil
	}
	if !e.Policy.IsLiquidatable(account.CollateralLocked, account.Debt) {
		err := fail(CodeLiquidation, "engine.liquidate", "account is not liquidatable")
		receipt.Error = ErrorPayload(err)
		return receipt, err
	}
	repay := request.MaxRepay
	if repay <= 0 || repay > account.Debt {
		repay = account.Debt
	}
	penalty := e.Policy.LiquidationPenalty(repay)
	seize := MinInt64(account.CollateralLocked, repay+penalty)
	if seize <= 0 {
		err := fail(CodeCollateral, "engine.liquidate", "no collateral available")
		receipt.Error = ErrorPayload(err)
		return receipt, err
	}
	released, err := e.Reserves.ReleaseAll(account, e.Policy.BaseCollateralAsset, epoch)
	if err != nil {
		receipt.Error = ErrorPayload(err)
		return receipt, err
	}
	if released < seize {
		seize = released
	}
	withdrawn, err := e.Reserves.WithdrawFree(account, e.Policy.BaseCollateralAsset, seize, epoch)
	if err != nil {
		receipt.Error = ErrorPayload(err)
		return receipt, err
	}
	seize = withdrawn
	account.MarkLiquidating(epoch, "health-below-threshold")
	if err := account.ReduceDebt(repay, epoch); err != nil {
		receipt.Error = ErrorPayload(err)
		return receipt, err
	}
	if err := e.Supply.PreBurnGlobalDebt(repay); err != nil {
		receipt.Error = ErrorPayload(err)
		return receipt, err
	}
	surplus := MaxInt64(0, seize-repay)
	e.Supply.AddLiquidationSurplus(surplus)
	if account.Debt == 0 {
		account.RestoreActive(epoch)
	}
	e.Ledger.Post(LedgerDebt, account.ID.String(), -repay, epoch, "liquidation", request.Memo)
	e.Ledger.Post(LedgerLiquidation, request.Liquidator.String(), seize, epoch, "liquidation", request.Memo)
	if surplus > 0 {
		e.Ledger.Post(LedgerReserve, "protocol", surplus, epoch, "liquidation-surplus", request.Memo)
	}
	e.Events.Append(NewEvent(e.Events.NextID(EventLiquidationSettled), EventLiquidationSettled, epoch, account.ID.String()).
		With("repaid", repay).
		With("seized", seize).
		With("penalty", penalty).
		With("liquidator", request.Liquidator.String()))
	receipt.Status = LiquidationAccepted
	receipt.Repaid = repay
	receipt.CollateralSeized = seize
	receipt.Penalty = penalty
	receipt.Surplus = surplus
	receipt.AccountDebtAfter = account.Debt
	receipt.GlobalDebtAfter = e.Supply.TotalDebt
	receipt.HealthAfter = account.HealthBps(e.Policy)
	return receipt, nil
}

func (e *Engine) MarkUnhealthyForScenario(accountID AccountID, lockedCollateral int64) error {
	account, err := e.Accounts.Get(accountID)
	if err != nil {
		return err
	}
	if lockedCollateral < 0 || lockedCollateral > account.CollateralLocked {
		return fail(CodeInvalid, "engine.mark_unhealthy", "invalid locked collateral target")
	}
	loss := account.CollateralLocked - lockedCollateral
	if loss == 0 {
		return nil
	}
	reserve, err := e.Reserves.Get(account.ID, e.Policy.BaseCollateralAsset)
	if err != nil {
		return err
	}
	remaining := loss
	epoch := e.Tick()
	for i := range reserve.Tranches {
		if remaining == 0 {
			break
		}
		part := MinInt64(reserve.Tranches[i].Locked, remaining)
		reserve.Tranches[i].Locked -= part
		reserve.Tranches[i].Deposited -= part
		reserve.Tranches[i].Touch(epoch)
		remaining -= part
	}
	if remaining != 0 {
		return fail(CodeCollateral, "engine.mark_unhealthy", "reserve could not absorb scenario haircut")
	}
	reserve.Touch(epoch)
	account.CollateralLocked = lockedCollateral
	account.Touch(epoch)
	return nil
}
