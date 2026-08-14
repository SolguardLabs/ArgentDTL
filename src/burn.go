package argentdtl

type BurnRequest struct {
	AccountID        AccountID `json:"account_id"`
	CreditUnits      int64     `json:"credit_units"`
	ReleaseUnits     int64     `json:"release_units"`
	WithdrawReleased bool      `json:"withdraw_released"`
	Memo             string    `json:"memo"`
}

type BurnReceipt struct {
	SettlementID       TxID           `json:"settlement_id"`
	AccountID          AccountID      `json:"account_id"`
	CreditUnits        int64          `json:"credit_units"`
	RequestedRelease   int64          `json:"requested_release"`
	Released           int64          `json:"released"`
	Withdrawn          int64          `json:"withdrawn"`
	AccountDebtBefore  int64          `json:"account_debt_before"`
	AccountDebtAfter   int64          `json:"account_debt_after"`
	CreditBefore       int64          `json:"credit_before"`
	CreditAfter        int64          `json:"credit_after"`
	GlobalDebtBefore   int64          `json:"global_debt_before"`
	GlobalDebtAfter    int64          `json:"global_debt_after"`
	GlobalCreditBefore int64          `json:"global_credit_before"`
	GlobalCreditAfter  int64          `json:"global_credit_after"`
	HealthBefore       int64          `json:"health_before"`
	HealthAfter        int64          `json:"health_after"`
	Status             string         `json:"status"`
	Error              map[string]any `json:"error,omitempty"`
	Epoch              int64          `json:"epoch"`
}

func (e *Engine) BurnCreditForCollateral(request BurnRequest) (BurnReceipt, error) {
	epoch := e.Tick()
	account, err := e.Accounts.Get(request.AccountID)
	if err != nil {
		return BurnReceipt{}, err
	}
	receipt := BurnReceipt{
		AccountID:          account.ID,
		CreditUnits:        request.CreditUnits,
		RequestedRelease:   request.ReleaseUnits,
		AccountDebtBefore:  account.Debt,
		CreditBefore:       account.CreditBalance,
		GlobalDebtBefore:   e.Supply.TotalDebt,
		GlobalCreditBefore: e.Supply.TotalCredit,
		HealthBefore:       account.HealthBps(e.Policy),
		Epoch:              epoch,
		Status:             "pending",
	}
	if err := account.RequireActive("engine.burn"); err != nil {
		receipt.Status = "rejected"
		receipt.Error = ErrorPayload(err)
		return receipt, err
	}
	if err := e.Policy.CheckBurn(request.CreditUnits); err != nil {
		receipt.Status = "rejected"
		receipt.Error = ErrorPayload(err)
		return receipt, err
	}
	if request.ReleaseUnits <= 0 {
		request.ReleaseUnits = e.Policy.ReleaseForBurn(request.CreditUnits)
		receipt.RequestedRelease = request.ReleaseUnits
	}
	if account.CreditBalance < request.CreditUnits {
		err := fail(CodeBalance, "engine.burn", "insufficient DTL balance")
		receipt.Status = "rejected"
		receipt.Error = ErrorPayload(err)
		return receipt, err
	}
	if account.Debt < request.CreditUnits {
		err := fail(CodeDebt, "engine.burn", "burn exceeds account debt")
		receipt.Status = "rejected"
		receipt.Error = ErrorPayload(err)
		return receipt, err
	}
	settlement := e.Settlements.Begin(
		SettlementBurn,
		account.ID,
		request.CreditUnits,
		request.ReleaseUnits,
		epoch,
	)
	receipt.SettlementID = settlement.ID

	if err := e.Supply.PreBurnGlobalDebt(request.CreditUnits); err != nil {
		e.Settlements.Reject(settlement.ID, epoch, err, nil)
		receipt.Status = "rejected"
		receipt.Error = ErrorPayload(err)
		return receipt, err
	}
	receipt.GlobalDebtAfter = e.Supply.TotalDebt
	e.Settlements.Advance(settlement.ID, SettlementDebtReserved, epoch, request.CreditUnits, map[string]any{
		"global_debt": e.Supply.TotalDebt,
	})

	released, releaseErr := e.Reserves.ReleaseForBurn(
		account,
		e.Policy.BaseCollateralAsset,
		request.ReleaseUnits,
		e.Policy,
		epoch,
	)
	receipt.Released = released
	if releaseErr != nil {
		e.Settlements.Reject(settlement.ID, epoch, releaseErr, map[string]any{"released": released})
		receipt.Status = "rejected"
		receipt.AccountDebtAfter = account.Debt
		receipt.CreditAfter = account.CreditBalance
		receipt.GlobalCreditAfter = e.Supply.TotalCredit
		receipt.HealthAfter = account.HealthBps(e.Policy)
		receipt.Error = ErrorPayload(releaseErr)
		e.Events.Append(NewEvent(e.Events.NextID(EventBurnRejected), EventBurnRejected, epoch, account.ID.String()).
			With("credit_units", request.CreditUnits).
			With("requested_release", request.ReleaseUnits).
			With("released", released).
			With("global_debt_after", e.Supply.TotalDebt).
			With("error", releaseErr.Error()))
		return receipt, releaseErr
	}
	e.Settlements.Advance(settlement.ID, SettlementReserveMoved, epoch, released, map[string]any{
		"locked_collateral": account.CollateralLocked,
	})

	if err := account.DebitDTL(request.CreditUnits, epoch); err != nil {
		e.Settlements.Reject(settlement.ID, epoch, err, nil)
		receipt.Status = "rejected"
		receipt.Error = ErrorPayload(err)
		return receipt, err
	}
	if err := account.ReduceDebt(request.CreditUnits, epoch); err != nil {
		e.Settlements.Reject(settlement.ID, epoch, err, nil)
		receipt.Status = "rejected"
		receipt.Error = ErrorPayload(err)
		return receipt, err
	}
	e.Settlements.Advance(settlement.ID, SettlementAccountPosted, epoch, request.CreditUnits, map[string]any{
		"account_debt": account.Debt,
	})
	if err := e.Supply.BurnWallet(request.CreditUnits); err != nil {
		e.Settlements.Reject(settlement.ID, epoch, err, nil)
		receipt.Status = "rejected"
		receipt.Error = ErrorPayload(err)
		return receipt, err
	}
	e.Settlements.Advance(settlement.ID, SettlementSupplyPosted, epoch, request.CreditUnits, map[string]any{
		"global_credit": e.Supply.TotalCredit,
	})
	withdrawn := int64(0)
	if request.WithdrawReleased {
		withdrawn, err = e.Reserves.WithdrawFree(account, e.Policy.BaseCollateralAsset, released, epoch)
		if err != nil {
			e.Settlements.Reject(settlement.ID, epoch, err, map[string]any{"released": released})
			receipt.Status = "rejected"
			receipt.Error = ErrorPayload(err)
			return receipt, err
		}
	}
	e.Ledger.Post(LedgerDebt, account.ID.String(), -request.CreditUnits, epoch, "burn", request.Memo)
	e.Ledger.Post(LedgerCredit, account.ID.String(), -request.CreditUnits, epoch, "burn", request.Memo)
	e.Ledger.Transfer(LedgerLocked, LedgerCollateral, account.ID.String(), released, epoch, "burn-release", "release collateral")
	if withdrawn > 0 {
		e.Ledger.Post(LedgerCollateral, account.ID.String(), -withdrawn, epoch, "burn-withdraw", "withdraw released collateral")
	}
	e.Events.Append(NewEvent(e.Events.NextID(EventCreditBurned), EventCreditBurned, epoch, account.ID.String()).
		With("credit_units", request.CreditUnits).
		With("released", released).
		With("withdrawn", withdrawn).
		With("global_debt", e.Supply.TotalDebt))
	e.Settlements.Commit(settlement.ID, epoch, map[string]any{
		"released":  released,
		"withdrawn": withdrawn,
	})
	receipt.Status = "accepted"
	receipt.Withdrawn = withdrawn
	receipt.AccountDebtAfter = account.Debt
	receipt.CreditAfter = account.CreditBalance
	receipt.GlobalDebtAfter = e.Supply.TotalDebt
	receipt.GlobalCreditAfter = e.Supply.TotalCredit
	receipt.HealthAfter = account.HealthBps(e.Policy)
	return receipt, nil
}
