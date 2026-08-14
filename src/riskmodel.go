package argentdtl

type RiskTier string

const (
	RiskCore       RiskTier = "core"
	RiskWatch      RiskTier = "watch"
	RiskRestricted RiskTier = "restricted"
	RiskCritical   RiskTier = "critical"
)

type StressAssumptions struct {
	CollateralHaircutBps    int64 `json:"collateral_haircut_bps"`
	ReserveHaircutBps       int64 `json:"reserve_haircut_bps"`
	RedemptionRunBps        int64 `json:"redemption_run_bps"`
	LiquidationSlippageBps  int64 `json:"liquidation_slippage_bps"`
	OperatingBufferUnits    int64 `json:"operating_buffer_units"`
	MinimumCoverageBps      int64 `json:"minimum_coverage_bps"`
	MaximumConcentrationBps int64 `json:"maximum_concentration_bps"`
}

func DefaultStressAssumptions() StressAssumptions {
	return StressAssumptions{
		CollateralHaircutBps:    1_200,
		ReserveHaircutBps:       500,
		RedemptionRunBps:        3_500,
		LiquidationSlippageBps:  800,
		OperatingBufferUnits:    100,
		MinimumCoverageBps:      12_000,
		MaximumConcentrationBps: 4_000,
	}
}

func (a StressAssumptions) Validate() error {
	values := map[string]int64{
		"collateral_haircut_bps":    a.CollateralHaircutBps,
		"reserve_haircut_bps":       a.ReserveHaircutBps,
		"redemption_run_bps":        a.RedemptionRunBps,
		"liquidation_slippage_bps":  a.LiquidationSlippageBps,
		"maximum_concentration_bps": a.MaximumConcentrationBps,
	}
	for label, value := range values {
		if value < 0 || value > BasisPoints {
			return fail(CodeInvalid, "risk.assumptions", "%s outside basis-point range", label)
		}
	}
	if a.OperatingBufferUnits < 0 {
		return fail(CodeInvalid, "risk.assumptions", "operating buffer cannot be negative")
	}
	if a.MinimumCoverageBps < BasisPoints {
		return fail(CodeInvalid, "risk.assumptions", "minimum coverage must be at least 100 percent")
	}
	return nil
}

type RiskAssessment struct {
	Epoch                     int64             `json:"epoch"`
	Assumptions               StressAssumptions `json:"assumptions"`
	LockedCollateral          int64             `json:"locked_collateral"`
	StressedCollateral        int64             `json:"stressed_collateral"`
	LiquidReserve             int64             `json:"liquid_reserve"`
	StressedReserve           int64             `json:"stressed_reserve"`
	AccountDebt               int64             `json:"account_debt"`
	OutstandingCredit         int64             `json:"outstanding_credit"`
	RedemptionDemand          int64             `json:"redemption_demand"`
	LiquidationLoss           int64             `json:"liquidation_loss"`
	EconomicAssets            int64             `json:"economic_assets"`
	EconomicLiabilities       int64             `json:"economic_liabilities"`
	CoverageBps               int64             `json:"coverage_bps"`
	Shortfall                 int64             `json:"shortfall"`
	LargestAccountDebt        int64             `json:"largest_account_debt"`
	DebtConcentrationBps      int64             `json:"debt_concentration_bps"`
	RiskScore                 int64             `json:"risk_score"`
	Tier                      RiskTier          `json:"tier"`
	GlobalDebtMatchesAccounts bool              `json:"global_debt_matches_accounts"`
	Digest                    string            `json:"digest"`
}

func (e *Engine) AssessRisk(assumptions StressAssumptions) (RiskAssessment, error) {
	if err := assumptions.Validate(); err != nil {
		return RiskAssessment{}, err
	}
	accountDebt := e.Accounts.SumDebt()
	locked := e.Accounts.SumLockedCollateral()
	stressedCollateral := MulDivDown(locked, BasisPoints-assumptions.CollateralHaircutBps, BasisPoints)
	stressedReserve := MulDivDown(e.Supply.ProtocolReserve, BasisPoints-assumptions.ReserveHaircutBps, BasisPoints)
	redemptionDemand := MulDivUp(e.Supply.TotalCredit, assumptions.RedemptionRunBps, BasisPoints)
	liquidationLoss := MulDivUp(accountDebt, assumptions.LiquidationSlippageBps, BasisPoints)
	assets := stressedCollateral + stressedReserve - liquidationLoss
	if assets < 0 {
		assets = 0
	}
	baseLiability := MaxInt64(accountDebt, e.Supply.TotalCredit)
	liabilities := baseLiability + assumptions.OperatingBufferUnits
	coverage := int64(1_000_000)
	if liabilities > 0 {
		coverage = RatioBps(assets, liabilities)
	}
	shortfall := MaxInt64(0, liabilities-assets)
	largestDebt := int64(0)
	for _, account := range e.Accounts.List() {
		largestDebt = MaxInt64(largestDebt, account.Debt)
	}
	concentration := int64(0)
	if accountDebt > 0 {
		concentration = RatioBps(largestDebt, accountDebt)
	}
	debtMatches := accountDebt == e.Supply.TotalDebt
	score := assumptions.CollateralHaircutBps/20 + assumptions.ReserveHaircutBps/40 +
		assumptions.RedemptionRunBps/50 + assumptions.LiquidationSlippageBps/40 + concentration/200
	if redemptionDemand > stressedReserve {
		score += 150
	}
	if concentration > assumptions.MaximumConcentrationBps {
		score += 100
	}
	if !debtMatches {
		score = 1_000
	}
	score = ClampInt64(score, 0, 1_000)
	tier := RiskCore
	switch {
	case !debtMatches || shortfall > 0:
		tier = RiskCritical
	case coverage < assumptions.MinimumCoverageBps:
		tier = RiskRestricted
	case score >= 500 || concentration > assumptions.MaximumConcentrationBps || redemptionDemand > stressedReserve:
		tier = RiskWatch
	}
	assessment := RiskAssessment{
		Epoch:                     e.Now(),
		Assumptions:               assumptions,
		LockedCollateral:          locked,
		StressedCollateral:        stressedCollateral,
		LiquidReserve:             e.Supply.ProtocolReserve,
		StressedReserve:           stressedReserve,
		AccountDebt:               accountDebt,
		OutstandingCredit:         e.Supply.TotalCredit,
		RedemptionDemand:          redemptionDemand,
		LiquidationLoss:           liquidationLoss,
		EconomicAssets:            assets,
		EconomicLiabilities:       liabilities,
		CoverageBps:               coverage,
		Shortfall:                 shortfall,
		LargestAccountDebt:        largestDebt,
		DebtConcentrationBps:      concentration,
		RiskScore:                 score,
		Tier:                      tier,
		GlobalDebtMatchesAccounts: debtMatches,
	}
	assessment.Digest = digestPayload(assessment)
	return assessment, nil
}
