package argentdtl

type MintRequest struct {
	AccountID AccountID `json:"account_id"`
	Units     int64     `json:"units"`
	Memo      string    `json:"memo"`
}

type MintReceipt struct {
	AccountID        AccountID `json:"account_id"`
	Units            int64     `json:"units"`
	Fee              int64     `json:"fee"`
	LockedCollateral int64     `json:"locked_collateral"`
	AccountDebt      int64     `json:"account_debt"`
	AccountCredit    int64     `json:"account_credit"`
	GlobalDebt       int64     `json:"global_debt"`
	GlobalCredit     int64     `json:"global_credit"`
	HealthBps        int64     `json:"health_bps"`
	AvailableToMint  int64     `json:"available_to_mint"`
	Epoch            int64     `json:"epoch"`
}

func (e *Engine) Mint(request MintRequest) (MintReceipt, error) {
	epoch := e.Tick()
	account, err := e.Accounts.Get(request.AccountID)
	if err != nil {
		return MintReceipt{}, err
	}
	if err := account.RequireActive("engine.mint"); err != nil {
		return MintReceipt{}, err
	}
	if err := e.Policy.CheckMint(account.Debt, request.Units, e.Supply.TotalDebt); err != nil {
		e.Events.Append(NewEvent(e.Events.NextID(EventLimitRejected), EventLimitRejected, epoch, account.ID.String()).
			With("op", "mint").
			With("units", request.Units).
			With("error", err.Error()))
		return MintReceipt{}, err
	}
	requiredAfter := e.Policy.RequiredCollateral(account.Debt + request.Units)
	lockNeeded := requiredAfter - account.CollateralLocked
	if lockNeeded <= 0 {
		lockNeeded = 0
	}
	if lockNeeded > 0 {
		if _, err := e.Reserves.LockForMint(account, e.Policy.BaseCollateralAsset, lockNeeded, epoch); err != nil {
			return MintReceipt{}, err
		}
		e.Ledger.Transfer(LedgerCollateral, LedgerLocked, account.ID.String(), lockNeeded, epoch, "mint-lock", "lock collateral")
		e.Events.Append(NewEvent(e.Events.NextID(EventCollateralLocked), EventCollateralLocked, epoch, account.ID.String()).
			With("units", lockNeeded).
			With("required_after", requiredAfter))
	}
	fee := e.Policy.MintFee(request.Units)
	if err := e.Supply.MintDebt(request.Units); err != nil {
		return MintReceipt{}, err
	}
	if err := account.AddDebt(request.Units, epoch); err != nil {
		return MintReceipt{}, err
	}
	if err := account.CreditDTL(request.Units-fee, epoch); err != nil {
		return MintReceipt{}, err
	}
	if err := e.Supply.CreditOnly(request.Units - fee); err != nil {
		return MintReceipt{}, err
	}
	if fee > 0 {
		e.Supply.AddFees(fee)
		e.Ledger.Post(LedgerFees, account.ID.String(), fee, epoch, "mint-fee", "mint fee")
	}
	e.Ledger.Post(LedgerDebt, account.ID.String(), request.Units, epoch, "mint", request.Memo)
	e.Ledger.Post(LedgerCredit, account.ID.String(), request.Units-fee, epoch, "mint", request.Memo)
	e.Events.Append(NewEvent(e.Events.NextID(EventCreditMinted), EventCreditMinted, epoch, account.ID.String()).
		With("units", request.Units).
		With("fee", fee).
		With("global_debt", e.Supply.TotalDebt))
	return MintReceipt{
		AccountID:        account.ID,
		Units:            request.Units,
		Fee:              fee,
		LockedCollateral: account.CollateralLocked,
		AccountDebt:      account.Debt,
		AccountCredit:    account.CreditBalance,
		GlobalDebt:       e.Supply.TotalDebt,
		GlobalCredit:     e.Supply.TotalCredit,
		HealthBps:        account.HealthBps(e.Policy),
		AvailableToMint:  account.AvailableToMint(e.Policy, e.Supply.TotalDebt),
		Epoch:            epoch,
	}, nil
}
