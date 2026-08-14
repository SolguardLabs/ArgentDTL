package argentdtl

type Engine struct {
	Policy      RiskPolicy            `json:"policy"`
	Clock       EpochClock            `json:"clock"`
	Accounts    *AccountStore         `json:"-"`
	Reserves    *ReserveStore         `json:"-"`
	Supply      *SupplyLedger         `json:"-"`
	Ledger      *Ledger               `json:"-"`
	Events      *EventLog             `json:"-"`
	Oracle      *PriceOracle          `json:"-"`
	Redemptions *RedemptionBook       `json:"-"`
	Settlements *SettlementJournal    `json:"-"`
	Checkpoints *CheckpointRegistry   `json:"-"`
	Governance  *GovernanceController `json:"-"`
}

func NewEngine(policy RiskPolicy) (*Engine, error) {
	if policy.Name == "" {
		policy = DefaultPolicy()
	}
	if err := policy.Validate(); err != nil {
		return nil, err
	}
	governance, err := NewGovernanceController(ActorID("admin:root"), ActorID("guardian:root"), 86_400, 172_800)
	if err != nil {
		return nil, err
	}
	engine := &Engine{
		Policy:      policy,
		Clock:       NewEpochClock(1),
		Accounts:    NewAccountStore(),
		Reserves:    NewReserveStore(),
		Supply:      NewSupplyLedger(policy.CreditAsset),
		Ledger:      NewLedger(),
		Events:      NewEventLog(),
		Oracle:      NewPriceOracle(),
		Redemptions: NewRedemptionBook(),
		Settlements: NewSettlementJournal(),
		Checkpoints: NewCheckpointRegistry(),
		Governance:  governance,
	}
	return engine, nil
}

func MustNewEngine() *Engine {
	engine, err := NewEngine(DefaultPolicy())
	if err != nil {
		panic(err)
	}
	return engine
}

func (e *Engine) Now() int64 {
	return e.Clock.Now()
}

func (e *Engine) Tick() int64 {
	return e.Clock.Tick()
}

func (e *Engine) Advance(delta int64) int64 {
	return e.Clock.Advance(delta)
}

func (e *Engine) OpenAccount(owner string) (*Account, error) {
	epoch := e.Tick()
	account, created, err := e.Accounts.Ensure(ActorID(owner), epoch)
	if err != nil {
		return nil, err
	}
	if created {
		e.Events.Append(NewEvent(e.Events.NextID(EventAccountOpened), EventAccountOpened, epoch, account.ID.String()).
			With("owner", owner).
			With("status", string(account.Status)))
	}
	return account, nil
}

func (e *Engine) RequireAccount(id AccountID) (*Account, error) {
	return e.Accounts.Get(id)
}

func (e *Engine) DepositCollateral(owner string, units int64, label string) (DepositReceipt, error) {
	epoch := e.Tick()
	if err := e.Policy.RequireOpen("engine.deposit"); err != nil {
		return DepositReceipt{}, err
	}
	account, _, err := e.Accounts.Ensure(ActorID(owner), epoch)
	if err != nil {
		return DepositReceipt{}, err
	}
	trancheID, err := e.Reserves.Deposit(account, e.Policy.BaseCollateralAsset, units, epoch, label)
	if err != nil {
		return DepositReceipt{}, err
	}
	e.Ledger.Post(LedgerCollateral, account.ID.String(), units, epoch, trancheID.String(), "collateral deposit")
	e.Events.Append(NewEvent(e.Events.NextID(EventCollateralDeposited), EventCollateralDeposited, epoch, account.ID.String()).
		With("asset", e.Policy.BaseCollateralAsset.String()).
		With("units", units).
		With("tranche", trancheID.String()))
	return DepositReceipt{
		AccountID:      account.ID,
		Owner:          account.Owner,
		Asset:          e.Policy.BaseCollateralAsset,
		Units:          units,
		TrancheID:      trancheID,
		CollateralFree: account.CollateralFree,
		Epoch:          epoch,
	}, nil
}

func (e *Engine) WithdrawCollateral(accountID AccountID, units int64) (WithdrawalReceipt, error) {
	epoch := e.Tick()
	account, err := e.Accounts.Get(accountID)
	if err != nil {
		return WithdrawalReceipt{}, err
	}
	if err := account.RequireActive("engine.withdraw"); err != nil {
		return WithdrawalReceipt{}, err
	}
	withdrawn, err := e.Reserves.WithdrawFree(account, e.Policy.BaseCollateralAsset, units, epoch)
	if err != nil {
		return WithdrawalReceipt{}, err
	}
	e.Ledger.Post(LedgerCollateral, account.ID.String(), -withdrawn, epoch, "withdraw", "collateral withdrawal")
	e.Events.Append(NewEvent(e.Events.NextID(EventCollateralWithdrawn), EventCollateralWithdrawn, epoch, account.ID.String()).
		With("units", withdrawn))
	return WithdrawalReceipt{
		AccountID:      account.ID,
		Units:          withdrawn,
		CollateralFree: account.CollateralFree,
		Locked:         account.CollateralLocked,
		Epoch:          epoch,
	}, nil
}

func (e *Engine) LockAdditionalCollateral(accountID AccountID, units int64, memo string) (CollateralLockReceipt, error) {
	epoch := e.Tick()
	account, err := e.Accounts.Get(accountID)
	if err != nil {
		return CollateralLockReceipt{}, err
	}
	if err := account.RequireActive("engine.lock_extra"); err != nil {
		return CollateralLockReceipt{}, err
	}
	locked, err := e.Reserves.LockForMint(account, e.Policy.BaseCollateralAsset, units, epoch)
	if err != nil {
		return CollateralLockReceipt{}, err
	}
	e.Ledger.Transfer(LedgerCollateral, LedgerLocked, account.ID.String(), locked, epoch, "extra-lock", memo)
	e.Events.Append(NewEvent(e.Events.NextID(EventCollateralLocked), EventCollateralLocked, epoch, account.ID.String()).
		With("units", locked).
		With("reason", "extra"))
	return CollateralLockReceipt{
		AccountID:        account.ID,
		Units:            locked,
		CollateralFree:   account.CollateralFree,
		CollateralLocked: account.CollateralLocked,
		HealthBps:        account.HealthBps(e.Policy),
		Epoch:            epoch,
	}, nil
}

func (e *Engine) FundProtocolReserve(units int64, memo string) (ReserveFundingReceipt, error) {
	epoch := e.Tick()
	if err := e.Supply.AddProtocolReserve(units); err != nil {
		return ReserveFundingReceipt{}, err
	}
	e.Ledger.Post(LedgerReserve, "protocol", units, epoch, "protocol-reserve", memo)
	e.Events.Append(NewEvent(e.Events.NextID(EventReserveFunded), EventReserveFunded, epoch, "protocol").
		With("units", units).
		With("memo", memo))
	return ReserveFundingReceipt{
		Units:           units,
		ProtocolReserve: e.Supply.ProtocolReserve,
		Epoch:           epoch,
	}, nil
}

func (e *Engine) UpdatePrice(asset Asset, price int64, source string) error {
	epoch := e.Tick()
	if err := e.Oracle.Set(asset, price, epoch, source); err != nil {
		return err
	}
	e.Events.Append(NewEvent(e.Events.NextID(EventOracleUpdated), EventOracleUpdated, epoch, asset.String()).
		With("price", price).
		With("source", source))
	return nil
}

func (e *Engine) AccountHealth(accountID AccountID) (HealthReport, error) {
	account, err := e.Accounts.Get(accountID)
	if err != nil {
		return HealthReport{}, err
	}
	return e.healthFor(account), nil
}

func (e *Engine) healthFor(account *Account) HealthReport {
	required := e.Policy.RequiredCollateral(account.Debt)
	liquidation := e.Policy.LiquidationCollateral(account.Debt)
	availableRelease := e.Policy.AllowedRelease(account.CollateralLocked, account.Debt)
	return HealthReport{
		AccountID:          account.ID,
		Status:             account.Status,
		Debt:               account.Debt,
		CreditBalance:      account.CreditBalance,
		CollateralLocked:   account.CollateralLocked,
		CollateralFree:     account.CollateralFree,
		HealthBps:          account.HealthBps(e.Policy),
		RequiredCollateral: required,
		LiquidationPoint:   liquidation,
		AvailableRelease:   availableRelease,
		Healthy:            e.Policy.IsHealthy(account.CollateralLocked, account.Debt),
		Liquidatable:       e.Policy.IsLiquidatable(account.CollateralLocked, account.Debt),
		Equity:             account.Equity(),
	}
}

func (e *Engine) Validate() error {
	if err := e.Policy.Validate(); err != nil {
		return err
	}
	if err := e.Accounts.Validate(e.Policy); err != nil {
		return err
	}
	if err := e.Reserves.Validate(e.Accounts); err != nil {
		return err
	}
	if err := e.Supply.Validate(e.Policy, e.Accounts.SumDebt(), e.Accounts.SumCredit()); err != nil {
		return err
	}
	if err := e.Ledger.Validate(); err != nil {
		return err
	}
	if err := e.Settlements.Validate(); err != nil {
		return err
	}
	if err := e.Checkpoints.Validate(); err != nil {
		return err
	}
	if err := e.Governance.Validate(); err != nil {
		return err
	}
	return nil
}

type DepositReceipt struct {
	AccountID      AccountID `json:"account_id"`
	Owner          ActorID   `json:"owner"`
	Asset          Asset     `json:"asset"`
	Units          int64     `json:"units"`
	TrancheID      TrancheID `json:"tranche_id"`
	CollateralFree int64     `json:"collateral_free"`
	Epoch          int64     `json:"epoch"`
}

type WithdrawalReceipt struct {
	AccountID      AccountID `json:"account_id"`
	Units          int64     `json:"units"`
	CollateralFree int64     `json:"collateral_free"`
	Locked         int64     `json:"locked"`
	Epoch          int64     `json:"epoch"`
}

type CollateralLockReceipt struct {
	AccountID        AccountID `json:"account_id"`
	Units            int64     `json:"units"`
	CollateralFree   int64     `json:"collateral_free"`
	CollateralLocked int64     `json:"collateral_locked"`
	HealthBps        int64     `json:"health_bps"`
	Epoch            int64     `json:"epoch"`
}

type ReserveFundingReceipt struct {
	Units           int64 `json:"units"`
	ProtocolReserve int64 `json:"protocol_reserve"`
	Epoch           int64 `json:"epoch"`
}

type HealthReport struct {
	AccountID          AccountID     `json:"account_id"`
	Status             AccountStatus `json:"status"`
	Debt               int64         `json:"debt"`
	CreditBalance      int64         `json:"credit_balance"`
	CollateralLocked   int64         `json:"collateral_locked"`
	CollateralFree     int64         `json:"collateral_free"`
	HealthBps          int64         `json:"health_bps"`
	RequiredCollateral int64         `json:"required_collateral"`
	LiquidationPoint   int64         `json:"liquidation_point"`
	AvailableRelease   int64         `json:"available_release"`
	Healthy            bool          `json:"healthy"`
	Liquidatable       bool          `json:"liquidatable"`
	Equity             int64         `json:"equity"`
}
