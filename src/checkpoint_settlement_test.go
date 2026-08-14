package argentdtl

import "testing"

func TestCheckpointRegistryChainsDeterministicRoots(t *testing.T) {
	engine := MustNewEngine()
	first := engine.Checkpoints.Capture(engine)
	second := engine.Checkpoints.Capture(engine)
	if first.Root == "" || second.Root == "" || second.ParentRoot != first.Root {
		t.Fatalf("invalid checkpoint chain: %+v %+v", first, second)
	}
	if first.StateDigest != second.StateDigest || first.Root == second.Root {
		t.Fatalf("checkpoint roots do not commit their sequence: %+v %+v", first, second)
	}
	if err := engine.Checkpoints.Validate(); err != nil {
		t.Fatal(err)
	}
}

func TestCheckpointRegistryDetectsStateChange(t *testing.T) {
	engine := MustNewEngine()
	engine.Checkpoints.Capture(engine)
	if _, err := engine.DepositCollateral("reconcile", 2_000, "checkpoint fixture"); err != nil {
		t.Fatal(err)
	}
	if err := engine.Checkpoints.VerifyCurrent(engine); !IsCode(err, CodeConflict) {
		t.Fatalf("expected state conflict, got %v", err)
	}
	engine.Checkpoints.Capture(engine)
	if err := engine.Checkpoints.VerifyCurrent(engine); err != nil {
		t.Fatal(err)
	}
}

func TestCheckpointRegistryRequiresInitialCapture(t *testing.T) {
	engine := MustNewEngine()
	if err := engine.Checkpoints.VerifyCurrent(engine); !IsCode(err, CodeNotFound) {
		t.Fatalf("expected missing-checkpoint error, got %v", err)
	}
}

func TestSettlementJournalTracksSuccessfulBurn(t *testing.T) {
	engine := MustNewEngine()
	deposit, err := engine.DepositCollateral("settler", 2_500, "settlement fixture")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := engine.Mint(MintRequest{AccountID: deposit.AccountID, Units: 1_000, Memo: "settlement fixture"}); err != nil {
		t.Fatal(err)
	}
	if _, err := engine.LockAdditionalCollateral(deposit.AccountID, 300, "settlement buffer"); err != nil {
		t.Fatal(err)
	}
	receipt, err := engine.BurnCreditForCollateral(BurnRequest{
		AccountID:        deposit.AccountID,
		CreditUnits:      200,
		ReleaseUnits:     250,
		WithdrawReleased: true,
		Memo:             "settlement fixture",
	})
	if err != nil {
		t.Fatal(err)
	}
	record, err := engine.Settlements.Get(receipt.SettlementID)
	if err != nil {
		t.Fatal(err)
	}
	if record.Phase != SettlementCommitted || len(record.Transitions) != 6 {
		t.Fatalf("unexpected settlement record: %+v", record)
	}
	if len(engine.Settlements.Pending()) != 0 {
		t.Fatal("committed settlement remained pending")
	}
}

func TestSettlementJournalReturnsIndependentCopies(t *testing.T) {
	journal := NewSettlementJournal()
	record := journal.Begin(SettlementBurn, "acct:copy", 100, 150, 1)
	journal.Advance(record.ID, SettlementDebtReserved, 2, 100, map[string]any{"debt": int64(900)})
	copyRecord, err := journal.Get(record.ID)
	if err != nil {
		t.Fatal(err)
	}
	copyRecord.Transitions[1].Metadata["debt"] = int64(0)
	stored, err := journal.Get(record.ID)
	if err != nil {
		t.Fatal(err)
	}
	if stored.Transitions[1].Metadata["debt"] != int64(900) {
		t.Fatal("journal metadata was mutated through a returned copy")
	}
}

func TestEngineValidationIncludesOperationalRegistries(t *testing.T) {
	engine := riskFixture(t, 2, 3_000)
	engine.Checkpoints.Capture(engine)
	if err := engine.Validate(); err != nil {
		t.Fatal(err)
	}
}
