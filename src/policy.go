package argentdtl

type RiskPolicy struct {
	Name                    string `json:"name"`
	CreditAsset             Asset  `json:"credit_asset"`
	BaseCollateralAsset     Asset  `json:"base_collateral_asset"`
	MinCollateralRatioBps   int64  `json:"min_collateral_ratio_bps"`
	LiquidationRatioBps     int64  `json:"liquidation_ratio_bps"`
	LiquidationPenaltyBps   int64  `json:"liquidation_penalty_bps"`
	RedemptionFeeBps        int64  `json:"redemption_fee_bps"`
	MintFeeBps              int64  `json:"mint_fee_bps"`
	MaxSupply               int64  `json:"max_supply"`
	MaxMintPerAccount       int64  `json:"max_mint_per_account"`
	MaxReserveUtilization   int64  `json:"max_reserve_utilization_bps"`
	MinBurnUnits            int64  `json:"min_burn_units"`
	MaxReleasePerBurn       int64  `json:"max_release_per_burn"`
	ReserveFloor            int64  `json:"reserve_floor"`
	Paused                  bool   `json:"paused"`
	LiquidationsPaused      bool   `json:"liquidations_paused"`
	RedemptionsPaused       bool   `json:"redemptions_paused"`
	AllowProtocolReserveUse bool   `json:"allow_protocol_reserve_use"`
}

func DefaultPolicy() RiskPolicy {
	return RiskPolicy{
		Name:                    "argent-mainnet-sim",
		CreditAsset:             Asset("DTL"),
		BaseCollateralAsset:     Asset("USDC"),
		MinCollateralRatioBps:   15_000,
		LiquidationRatioBps:     12_500,
		LiquidationPenaltyBps:   800,
		RedemptionFeeBps:        30,
		MintFeeBps:              10,
		MaxSupply:               5_000_000,
		MaxMintPerAccount:       1_000_000,
		MaxReserveUtilization:   8_500,
		MinBurnUnits:            10,
		MaxReleasePerBurn:       250_000,
		ReserveFloor:            20_000,
		AllowProtocolReserveUse: true,
	}
}

func (p RiskPolicy) Validate() error {
	if p.Name == "" {
		return fail(CodeInvalid, "policy.validate", "policy name is required")
	}
	if !ValidAsset(p.CreditAsset) || p.CreditAsset != Asset("DTL") {
		return fail(CodeInvalid, "policy.validate", "credit asset must be DTL")
	}
	if !ValidAsset(p.BaseCollateralAsset) {
		return fail(CodeInvalid, "policy.validate", "base collateral asset is invalid")
	}
	if p.MinCollateralRatioBps < BasisPoints {
		return fail(CodeInvalid, "policy.validate", "minimum collateral ratio below 100%%")
	}
	if p.LiquidationRatioBps <= BasisPoints {
		return fail(CodeInvalid, "policy.validate", "liquidation ratio below 100%%")
	}
	if p.LiquidationRatioBps >= p.MinCollateralRatioBps {
		return fail(CodeInvalid, "policy.validate", "liquidation ratio must be below healthy ratio")
	}
	if p.LiquidationPenaltyBps < 0 || p.LiquidationPenaltyBps > 5_000 {
		return fail(CodeInvalid, "policy.validate", "liquidation penalty out of range")
	}
	if p.RedemptionFeeBps < 0 || p.RedemptionFeeBps > 1_000 {
		return fail(CodeInvalid, "policy.validate", "redemption fee out of range")
	}
	if p.MintFeeBps < 0 || p.MintFeeBps > 1_000 {
		return fail(CodeInvalid, "policy.validate", "mint fee out of range")
	}
	if p.MaxSupply <= 0 {
		return fail(CodeInvalid, "policy.validate", "max supply must be positive")
	}
	if p.MaxMintPerAccount <= 0 {
		return fail(CodeInvalid, "policy.validate", "max mint per account must be positive")
	}
	if p.MaxReserveUtilization <= 0 || p.MaxReserveUtilization > BasisPoints {
		return fail(CodeInvalid, "policy.validate", "reserve utilization out of range")
	}
	if p.MinBurnUnits <= 0 {
		return fail(CodeInvalid, "policy.validate", "min burn units must be positive")
	}
	if p.MaxReleasePerBurn <= 0 {
		return fail(CodeInvalid, "policy.validate", "max release per burn must be positive")
	}
	if p.ReserveFloor < 0 {
		return fail(CodeInvalid, "policy.validate", "reserve floor must be non-negative")
	}
	return nil
}

func (p RiskPolicy) RequireOpen(op string) error {
	if p.Paused {
		return fail(CodePaused, op, "protocol is paused")
	}
	return nil
}

func (p RiskPolicy) RequiredCollateral(debtUnits int64) int64 {
	if debtUnits <= 0 {
		return 0
	}
	return MulDivUp(debtUnits, p.MinCollateralRatioBps, BasisPoints)
}

func (p RiskPolicy) LiquidationCollateral(debtUnits int64) int64 {
	if debtUnits <= 0 {
		return 0
	}
	return MulDivUp(debtUnits, p.LiquidationRatioBps, BasisPoints)
}

func (p RiskPolicy) MaxMintForCollateral(collateralUnits int64) int64 {
	if collateralUnits <= 0 {
		return 0
	}
	return MulDivDown(collateralUnits, BasisPoints, p.MinCollateralRatioBps)
}

func (p RiskPolicy) MintFee(amount int64) int64 {
	return FeeFor(amount, p.MintFeeBps)
}

func (p RiskPolicy) RedemptionFee(amount int64) int64 {
	return FeeFor(amount, p.RedemptionFeeBps)
}

func (p RiskPolicy) LiquidationPenalty(amount int64) int64 {
	return FeeFor(amount, p.LiquidationPenaltyBps)
}

func (p RiskPolicy) HealthBps(collateralUnits int64, debtUnits int64) int64 {
	return RatioBps(collateralUnits, debtUnits)
}

func (p RiskPolicy) IsHealthy(collateralUnits int64, debtUnits int64) bool {
	if debtUnits <= 0 {
		return true
	}
	return p.HealthBps(collateralUnits, debtUnits) >= p.MinCollateralRatioBps
}

func (p RiskPolicy) IsLiquidatable(collateralUnits int64, debtUnits int64) bool {
	if debtUnits <= 0 {
		return false
	}
	return p.HealthBps(collateralUnits, debtUnits) < p.LiquidationRatioBps
}

func (p RiskPolicy) AllowedRelease(collateralUnits int64, debtUnits int64) int64 {
	if debtUnits <= 0 {
		return collateralUnits
	}
	required := p.RequiredCollateral(debtUnits)
	if collateralUnits <= required {
		return 0
	}
	return collateralUnits - required
}

func (p RiskPolicy) ReleaseForBurn(debtBurned int64) int64 {
	if debtBurned <= 0 {
		return 0
	}
	return p.RequiredCollateral(debtBurned)
}

func (p RiskPolicy) CheckMint(accountDebt int64, requested int64, globalDebt int64) error {
	if err := p.RequireOpen("policy.mint"); err != nil {
		return err
	}
	if requested <= 0 {
		return fail(CodeInvalid, "policy.mint", "mint amount must be positive")
	}
	if accountDebt+requested > p.MaxMintPerAccount {
		return fail(CodeLimit, "policy.mint", "account mint limit exceeded")
	}
	if globalDebt+requested > p.MaxSupply {
		return fail(CodeLimit, "policy.mint", "global supply limit exceeded")
	}
	return nil
}

func (p RiskPolicy) CheckBurn(amount int64) error {
	if err := p.RequireOpen("policy.burn"); err != nil {
		return err
	}
	if amount < p.MinBurnUnits {
		return fail(CodeInvalid, "policy.burn", "burn amount below minimum")
	}
	return nil
}

func (p RiskPolicy) CheckReleaseRequest(amount int64) error {
	if amount <= 0 {
		return fail(CodeInvalid, "policy.release", "release amount must be positive")
	}
	if amount > p.MaxReleasePerBurn {
		return fail(CodeLimit, "policy.release", "release exceeds per-burn cap")
	}
	return nil
}

func (p RiskPolicy) ReserveCapacity(totalReserve int64, usedReserve int64) int64 {
	if totalReserve <= p.ReserveFloor {
		return 0
	}
	maxUsed := MulDivDown(totalReserve-p.ReserveFloor, p.MaxReserveUtilization, BasisPoints)
	if usedReserve >= maxUsed {
		return 0
	}
	return maxUsed - usedReserve
}
