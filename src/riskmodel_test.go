package argentdtl

import "testing"

func riskFixture(t *testing.T, owners int, reserve int64) *Engine {
	t.Helper()
	engine := MustNewEngine()
	if reserve > 0 {
		if _, err := engine.FundProtocolReserve(reserve, "risk fixture"); err != nil {
			t.Fatal(err)
		}
	}
	for i := 0; i < owners; i++ {
		owner := ActorID(NewTxID("owner", int64(i+1))).String()
		deposit, err := engine.DepositCollateral(owner, 4_000, "risk fixture")
		if err != nil {
			t.Fatal(err)
		}
		if _, err := engine.Mint(MintRequest{AccountID: deposit.AccountID, Units: 1_000, Memo: "risk fixture"}); err != nil {
			t.Fatal(err)
		}
	}
	return engine
}

func TestDefaultStressAssumptionsValidate(t *testing.T) {
	if err := DefaultStressAssumptions().Validate(); err != nil {
		t.Fatal(err)
	}
}

func TestStressAssumptionsRejectInvalidRanges(t *testing.T) {
	assumptions := DefaultStressAssumptions()
	assumptions.CollateralHaircutBps = BasisPoints + 1
	if err := assumptions.Validate(); !IsCode(err, CodeInvalid) {
		t.Fatalf("expected invalid assumption error, got %v", err)
	}
	assumptions = DefaultStressAssumptions()
	assumptions.MinimumCoverageBps = BasisPoints - 1
	if err := assumptions.Validate(); !IsCode(err, CodeInvalid) {
		t.Fatalf("expected coverage floor error, got %v", err)
	}
}

func TestRiskAssessmentClassifiesDiversifiedBalanceSheetAsCore(t *testing.T) {
	engine := riskFixture(t, 3, 5_000)
	assessment, err := engine.AssessRisk(DefaultStressAssumptions())
	if err != nil {
		t.Fatal(err)
	}
	if assessment.Tier != RiskCore || assessment.Shortfall != 0 || assessment.CoverageBps < 20_000 {
		t.Fatalf("unexpected assessment: %+v", assessment)
	}
}

func TestRiskAssessmentFlagsConcentratedDebt(t *testing.T) {
	engine := riskFixture(t, 1, 5_000)
	assessment, err := engine.AssessRisk(DefaultStressAssumptions())
	if err != nil {
		t.Fatal(err)
	}
	if assessment.Tier != RiskWatch || assessment.DebtConcentrationBps != BasisPoints {
		t.Fatalf("unexpected concentration assessment: %+v", assessment)
	}
}

func TestRiskAssessmentRestrictsCoverageBelowPolicyFloor(t *testing.T) {
	engine := riskFixture(t, 3, 0)
	assumptions := DefaultStressAssumptions()
	assumptions.CollateralHaircutBps = 1_500
	assumptions.MinimumCoverageBps = 15_000
	assessment, err := engine.AssessRisk(assumptions)
	if err != nil {
		t.Fatal(err)
	}
	if assessment.Tier != RiskRestricted || assessment.Shortfall != 0 {
		t.Fatalf("unexpected restricted assessment: %+v", assessment)
	}
}

func TestRiskAssessmentDetectsEconomicShortfall(t *testing.T) {
	engine := riskFixture(t, 1, 0)
	assumptions := DefaultStressAssumptions()
	assumptions.CollateralHaircutBps = 9_500
	assessment, err := engine.AssessRisk(assumptions)
	if err != nil {
		t.Fatal(err)
	}
	if assessment.Tier != RiskCritical || assessment.Shortfall <= 0 {
		t.Fatalf("expected critical shortfall: %+v", assessment)
	}
}

func TestRiskAssessmentDigestIsDeterministic(t *testing.T) {
	engine := riskFixture(t, 2, 3_000)
	first, err := engine.AssessRisk(DefaultStressAssumptions())
	if err != nil {
		t.Fatal(err)
	}
	second, err := engine.AssessRisk(DefaultStressAssumptions())
	if err != nil {
		t.Fatal(err)
	}
	if first.Digest == "" || first.Digest != second.Digest {
		t.Fatalf("risk digest changed: %s %s", first.Digest, second.Digest)
	}
}
