package argentdtl

type SupplyLedger struct {
	CreditAsset        Asset `json:"credit_asset"`
	TotalDebt          int64 `json:"total_debt"`
	TotalCredit        int64 `json:"total_credit"`
	TotalMinted        int64 `json:"total_minted"`
	TotalBurned        int64 `json:"total_burned"`
	GlobalBurns        int64 `json:"global_burns"`
	WalletBurns        int64 `json:"wallet_burns"`
	ProtocolReserve    int64 `json:"protocol_reserve"`
	ReserveUsed        int64 `json:"reserve_used"`
	FeesAccrued        int64 `json:"fees_accrued"`
	Redemptions        int64 `json:"redemptions"`
	LiquidationSurplus int64 `json:"liquidation_surplus"`
}

func NewSupplyLedger(asset Asset) *SupplyLedger {
	return &SupplyLedger{CreditAsset: asset}
}

func (s *SupplyLedger) MintDebt(units int64) error {
	if err := requirePositive("supply.mint", "units", units); err != nil {
		return err
	}
	s.TotalDebt += units
	s.TotalMinted += units
	return nil
}

func (s *SupplyLedger) CreditOnly(units int64) error {
	if err := requirePositive("supply.credit", "units", units); err != nil {
		return err
	}
	s.TotalCredit += units
	return nil
}

func (s *SupplyLedger) PreBurnGlobalDebt(units int64) error {
	if err := requirePositive("supply.preburn", "units", units); err != nil {
		return err
	}
	if s.TotalDebt < units {
		return fail(CodeDebt, "supply.preburn", "burn exceeds global debt")
	}
	s.TotalDebt -= units
	s.TotalBurned += units
	s.GlobalBurns += units
	return nil
}

func (s *SupplyLedger) BurnWallet(units int64) error {
	if err := requirePositive("supply.walletburn", "units", units); err != nil {
		return err
	}
	if s.TotalCredit < units {
		return fail(CodeBalance, "supply.walletburn", "burn exceeds outstanding credit")
	}
	s.TotalCredit -= units
	s.WalletBurns += units
	return nil
}

func (s *SupplyLedger) BurnDebtAtomically(units int64) error {
	if err := requirePositive("supply.burn", "units", units); err != nil {
		return err
	}
	if s.TotalDebt < units {
		return fail(CodeDebt, "supply.burn", "burn exceeds global debt")
	}
	if s.TotalCredit < units {
		return fail(CodeBalance, "supply.burn", "burn exceeds outstanding credit")
	}
	s.TotalDebt -= units
	s.TotalCredit -= units
	s.TotalBurned += units
	s.GlobalBurns += units
	s.WalletBurns += units
	return nil
}

func (s *SupplyLedger) AddProtocolReserve(units int64) error {
	if err := requirePositive("supply.reserve.add", "units", units); err != nil {
		return err
	}
	s.ProtocolReserve += units
	return nil
}

func (s *SupplyLedger) UseProtocolReserve(units int64) error {
	if err := requirePositive("supply.reserve.use", "units", units); err != nil {
		return err
	}
	if s.ProtocolReserve < units {
		return fail(CodeRedemption, "supply.reserve.use", "insufficient protocol reserve")
	}
	s.ProtocolReserve -= units
	s.ReserveUsed += units
	return nil
}

func (s *SupplyLedger) AddFees(units int64) {
	if units > 0 {
		s.FeesAccrued += units
		s.ProtocolReserve += units
	}
}

func (s *SupplyLedger) AddLiquidationSurplus(units int64) {
	if units > 0 {
		s.LiquidationSurplus += units
		s.ProtocolReserve += units
	}
}

func (s *SupplyLedger) RecordRedemption(units int64) {
	if units > 0 {
		s.Redemptions += units
	}
}

func (s *SupplyLedger) DebtGap(accountDebt int64) int64 {
	return accountDebt - s.TotalDebt
}

func (s *SupplyLedger) CreditGap(accountCredit int64) int64 {
	return accountCredit - s.TotalCredit
}

func (s *SupplyLedger) Validate(policy RiskPolicy, accountDebt int64, accountCredit int64) error {
	if s.CreditAsset != policy.CreditAsset {
		return fail(CodeInvalid, "supply.validate", "credit asset mismatch")
	}
	if s.TotalDebt < 0 || s.TotalCredit < 0 || s.TotalMinted < 0 || s.TotalBurned < 0 {
		return fail(CodeInvalid, "supply.validate", "negative supply field")
	}
	if s.TotalDebt > policy.MaxSupply {
		return fail(CodeLimit, "supply.validate", "global debt exceeds max supply")
	}
	if s.TotalCredit > s.TotalMinted+s.FeesAccrued {
		return fail(CodeBalance, "supply.validate", "outstanding credit exceeds minted credit")
	}
	if accountDebt < 0 || accountCredit < 0 {
		return fail(CodeInvalid, "supply.validate", "negative account aggregate")
	}
	return nil
}

func (s *SupplyLedger) Snapshot(accountDebt int64, accountCredit int64) SupplySnapshot {
	return SupplySnapshot{
		CreditAsset:        s.CreditAsset,
		TotalDebt:          s.TotalDebt,
		TotalCredit:        s.TotalCredit,
		TotalMinted:        s.TotalMinted,
		TotalBurned:        s.TotalBurned,
		GlobalBurns:        s.GlobalBurns,
		WalletBurns:        s.WalletBurns,
		ProtocolReserve:    s.ProtocolReserve,
		ReserveUsed:        s.ReserveUsed,
		FeesAccrued:        s.FeesAccrued,
		Redemptions:        s.Redemptions,
		AccountDebt:        accountDebt,
		AccountCredit:      accountCredit,
		DebtGap:            accountDebt - s.TotalDebt,
		CreditGap:          accountCredit - s.TotalCredit,
		LiquidationSurplus: s.LiquidationSurplus,
	}
}

type SupplySnapshot struct {
	CreditAsset        Asset `json:"credit_asset"`
	TotalDebt          int64 `json:"total_debt"`
	TotalCredit        int64 `json:"total_credit"`
	TotalMinted        int64 `json:"total_minted"`
	TotalBurned        int64 `json:"total_burned"`
	GlobalBurns        int64 `json:"global_burns"`
	WalletBurns        int64 `json:"wallet_burns"`
	ProtocolReserve    int64 `json:"protocol_reserve"`
	ReserveUsed        int64 `json:"reserve_used"`
	FeesAccrued        int64 `json:"fees_accrued"`
	Redemptions        int64 `json:"redemptions"`
	AccountDebt        int64 `json:"account_debt"`
	AccountCredit      int64 `json:"account_credit"`
	DebtGap            int64 `json:"debt_gap"`
	CreditGap          int64 `json:"credit_gap"`
	LiquidationSurplus int64 `json:"liquidation_surplus"`
}
