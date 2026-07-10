package argentdtl

import "sort"

func ScenarioNames() []string {
	names := []string{
		"mint-burn",
		"reserves-limits",
		"liquidation",
		"redemption",
		"audit-drift",
	}
	sort.Strings(names)
	return names
}

func RunScenario(name string) (ScenarioState, error) {
	switch name {
	case "mint-burn":
		return scenarioMintBurn()
	case "reserves-limits":
		return scenarioReservesLimits()
	case "liquidation":
		return scenarioLiquidation()
	case "redemption":
		return scenarioRedemption()
	case "audit-drift":
		return scenarioAuditDrift()
	default:
		return ScenarioState{}, fail(CodeNotFound, "scenario.run", "unknown scenario %s", name)
	}
}

func scenarioMintBurn() (ScenarioState, error) {
	engine := MustNewEngine()
	ops := []OperationRecord{}
	notes := []string{"happy path mint, extra reserve lock, burn and collateral withdrawal"}
	deposit, err := engine.DepositCollateral("alice", 2_500, "alice-genesis")
	if err != nil {
		return ScenarioState{}, err
	}
	ops = append(ops, RecordOK("deposit", deposit))
	mint, err := engine.Mint(MintRequest{AccountID: deposit.AccountID, Units: 1_000, Memo: "initial credit"})
	if err != nil {
		return ScenarioState{}, err
	}
	ops = append(ops, RecordOK("mint", mint))
	lock, err := engine.LockAdditionalCollateral(deposit.AccountID, 300, "operator safety buffer")
	if err != nil {
		return ScenarioState{}, err
	}
	ops = append(ops, RecordOK("extra-lock", lock))
	burn, err := engine.BurnCreditForCollateral(BurnRequest{
		AccountID:        deposit.AccountID,
		CreditUnits:      200,
		ReleaseUnits:     250,
		WithdrawReleased: true,
		Memo:             "partial unwind",
	})
	if err != nil {
		return ScenarioState{}, err
	}
	ops = append(ops, RecordOK("burn", burn))
	account, err := engine.Accounts.Get(deposit.AccountID)
	if err != nil {
		return ScenarioState{}, err
	}
	checks := []ScenarioCheck{
		Check("minted_credit", mint.AccountCredit == 999, "mint fee leaves 999 DTL on account"),
		Check("burn_accepted", burn.Status == "accepted", "burn should settle"),
		Check("debt_reduced", account.Debt == 800 && engine.Supply.TotalDebt == 800, "account and global debt reduce together"),
		Check("credit_reduced", account.CreditBalance == 799 && engine.Supply.TotalCredit == 799, "wallet and global credit reduce together"),
		Check("collateral_withdrawn", burn.Withdrawn == 250, "released collateral was withdrawn"),
		Check("account_healthy", account.HealthBps(engine.Policy) >= engine.Policy.MinCollateralRatioBps, "account remains healthy"),
	}
	return engine.Snapshot("mint-burn", checks, ops, notes), nil
}

func scenarioReservesLimits() (ScenarioState, error) {
	engine := MustNewEngine()
	ops := []OperationRecord{}
	notes := []string{"reserve accounting and limit rejection without state mutation"}
	deposit, err := engine.DepositCollateral("limits", 5_000, "limit-fixture")
	if err != nil {
		return ScenarioState{}, err
	}
	ops = append(ops, RecordOK("deposit", deposit))
	mint, err := engine.Mint(MintRequest{AccountID: deposit.AccountID, Units: 1_000, Memo: "baseline"})
	if err != nil {
		return ScenarioState{}, err
	}
	ops = append(ops, RecordOK("mint", mint))
	lock, err := engine.LockAdditionalCollateral(deposit.AccountID, 500, "reserve buffer")
	if err != nil {
		return ScenarioState{}, err
	}
	ops = append(ops, RecordOK("extra-lock", lock))
	beforeDebt := engine.Supply.TotalDebt
	beforeCredit := engine.Supply.TotalCredit
	rejected, err := engine.Mint(MintRequest{AccountID: deposit.AccountID, Units: 1_200_000, Memo: "over limit"})
	if err == nil {
		return ScenarioState{}, fail(CodeConflict, "scenario.reserves", "expected mint over limit to fail")
	}
	ops = append(ops, RecordErr("over-limit-mint", err, rejected))
	withdraw, err := engine.WithdrawCollateral(deposit.AccountID, 250)
	if err != nil {
		return ScenarioState{}, err
	}
	ops = append(ops, RecordOK("withdraw-free", withdraw))
	account, err := engine.Accounts.Get(deposit.AccountID)
	if err != nil {
		return ScenarioState{}, err
	}
	checks := []ScenarioCheck{
		Check("limit_rejected", len(ops) >= 4 && !ops[3].OK, "oversized mint is rejected"),
		Check("debt_unchanged_after_reject", engine.Supply.TotalDebt == beforeDebt, "global debt unchanged after rejected mint"),
		Check("credit_unchanged_after_reject", engine.Supply.TotalCredit == beforeCredit, "global credit unchanged after rejected mint"),
		Check("reserve_locked", account.CollateralLocked == 2_000, "mint plus extra lock reserve collateral"),
		Check("free_withdrawal", withdraw.Units == 250, "free collateral can be withdrawn"),
		Check("still_healthy", account.HealthBps(engine.Policy) >= engine.Policy.MinCollateralRatioBps, "account remains healthy"),
	}
	return engine.Snapshot("reserves-limits", checks, ops, notes), nil
}

func scenarioLiquidation() (ScenarioState, error) {
	engine := MustNewEngine()
	ops := []OperationRecord{}
	notes := []string{"liquidation after a deterministic collateral haircut"}
	deposit, err := engine.DepositCollateral("bob", 2_000, "bob-vault")
	if err != nil {
		return ScenarioState{}, err
	}
	ops = append(ops, RecordOK("deposit", deposit))
	mint, err := engine.Mint(MintRequest{AccountID: deposit.AccountID, Units: 1_000, Memo: "levered mint"})
	if err != nil {
		return ScenarioState{}, err
	}
	ops = append(ops, RecordOK("mint", mint))
	if err := engine.MarkUnhealthyForScenario(deposit.AccountID, 1_100); err != nil {
		return ScenarioState{}, err
	}
	ops = append(ops, RecordOK("haircut", map[string]any{"locked_collateral": 1_100}))
	healthBefore, err := engine.AccountHealth(deposit.AccountID)
	if err != nil {
		return ScenarioState{}, err
	}
	liquidation, err := engine.Liquidate(LiquidationRequest{
		AccountID:  deposit.AccountID,
		Liquidator: ActorID("keeper:delta"),
		MaxRepay:   1_000,
		Memo:       "threshold liquidation",
	})
	if err != nil {
		return ScenarioState{}, err
	}
	ops = append(ops, RecordOK("liquidation", liquidation))
	account, err := engine.Accounts.Get(deposit.AccountID)
	if err != nil {
		return ScenarioState{}, err
	}
	checks := []ScenarioCheck{
		Check("became_liquidatable", healthBefore.Liquidatable, "haircut puts account below liquidation ratio"),
		Check("liquidation_accepted", liquidation.Status == LiquidationAccepted, "liquidation should settle"),
		Check("debt_closed", account.Debt == 0 && engine.Supply.TotalDebt == 0, "liquidation closes account debt"),
		Check("penalty_captured", liquidation.Surplus == 80, "liquidation penalty becomes protocol surplus"),
		Check("account_restored", account.Status == AccountActive, "debt-free account returns active"),
	}
	return engine.Snapshot("liquidation", checks, ops, notes), nil
}

func scenarioRedemption() (ScenarioState, error) {
	engine := MustNewEngine()
	ops := []OperationRecord{}
	notes := []string{"credit holder redeems against protocol reserve buffer"}
	funding, err := engine.FundProtocolReserve(100_000, "bootstrap reserve")
	if err != nil {
		return ScenarioState{}, err
	}
	ops = append(ops, RecordOK("fund-reserve", funding))
	deposit, err := engine.DepositCollateral("carol", 3_000, "carol-vault")
	if err != nil {
		return ScenarioState{}, err
	}
	ops = append(ops, RecordOK("deposit", deposit))
	mint, err := engine.Mint(MintRequest{AccountID: deposit.AccountID, Units: 1_000, Memo: "redeemable credit"})
	if err != nil {
		return ScenarioState{}, err
	}
	ops = append(ops, RecordOK("mint", mint))
	redemption, err := engine.Redeem(RedemptionRequest{AccountID: deposit.AccountID, Units: 250, Memo: "user redemption"})
	if err != nil {
		return ScenarioState{}, err
	}
	ops = append(ops, RecordOK("redeem", redemption))
	account, err := engine.Accounts.Get(deposit.AccountID)
	if err != nil {
		return ScenarioState{}, err
	}
	checks := []ScenarioCheck{
		Check("redemption_settled", redemption.Status == RedemptionSettled, "redemption should settle"),
		Check("fee_charged", redemption.Fee == 1, "redemption fee rounds up to one unit"),
		Check("payout_sent", redemption.Payout == 249, "payout equals units minus fee"),
		Check("credit_burned", account.CreditBalance == 749 && engine.Supply.TotalCredit == 749, "credit supply follows account balance"),
		Check("reserve_above_floor", engine.Supply.ProtocolReserve > engine.Policy.ReserveFloor, "reserve remains above floor"),
	}
	return engine.Snapshot("redemption", checks, ops, notes), nil
}

func scenarioAuditDrift() (ScenarioState, error) {
	engine := MustNewEngine()
	ops := []OperationRecord{}
	notes := []string{"demonstrates a rejected burn that still mutates global debt and releases collateral"}
	deposit, err := engine.DepositCollateral("attacker", 3_000, "attacker-vault")
	if err != nil {
		return ScenarioState{}, err
	}
	ops = append(ops, RecordOK("deposit", deposit))
	mint, err := engine.Mint(MintRequest{AccountID: deposit.AccountID, Units: 1_000, Memo: "setup debt"})
	if err != nil {
		return ScenarioState{}, err
	}
	ops = append(ops, RecordOK("mint", mint))
	lock, err := engine.LockAdditionalCollateral(deposit.AccountID, 100, "small excess")
	if err != nil {
		return ScenarioState{}, err
	}
	ops = append(ops, RecordOK("extra-lock", lock))
	failed, err := engine.BurnCreditForCollateral(BurnRequest{
		AccountID:        deposit.AccountID,
		CreditUnits:      100,
		ReleaseUnits:     130,
		WithdrawReleased: false,
		Memo:             "malicious over-release",
	})
	if err == nil {
		return ScenarioState{}, fail(CodeConflict, "scenario.audit_drift", "expected over-release burn to fail")
	}
	ops = append(ops, RecordErr("failed-burn", err, failed))
	withdraw, err := engine.WithdrawCollateral(deposit.AccountID, failed.Released)
	if err != nil {
		return ScenarioState{}, err
	}
	ops = append(ops, RecordOK("withdraw-released", withdraw))
	account, err := engine.Accounts.Get(deposit.AccountID)
	if err != nil {
		return ScenarioState{}, err
	}
	checks := []ScenarioCheck{
		Check("burn_rejected", failed.Status == "rejected", "burn returned an error"),
		Check("wallet_not_burned", account.CreditBalance == 999, "attacker credit balance remains intact"),
		Check("account_debt_not_reduced", account.Debt == 1_000, "account debt remains intact"),
		Check("global_debt_reduced", engine.Supply.TotalDebt == 900, "global debt was reduced before failure"),
		Check("collateral_withdrawn", withdraw.Units == 130, "released collateral can be withdrawn"),
		Check("debt_drift_visible", engine.DebtDrift() == 100, "account debt exceeds global debt"),
	}
	return engine.Snapshot("audit-drift", checks, ops, notes), nil
}
