package argentdtl

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
)

type StateCheckpoint struct {
	Sequence         int64  `json:"sequence"`
	Epoch            int64  `json:"epoch"`
	ParentRoot       string `json:"parent_root"`
	StateDigest      string `json:"state_digest"`
	PolicyDigest     string `json:"policy_digest"`
	SupplyDigest     string `json:"supply_digest"`
	ReserveDigest    string `json:"reserve_digest"`
	SettlementDigest string `json:"settlement_digest"`
	Root             string `json:"root"`
}

type CheckpointRegistry struct {
	checkpoints []StateCheckpoint
}

func NewCheckpointRegistry() *CheckpointRegistry {
	return &CheckpointRegistry{checkpoints: []StateCheckpoint{}}
}

func (r *CheckpointRegistry) Capture(engine *Engine) StateCheckpoint {
	parent := ""
	if len(r.checkpoints) > 0 {
		parent = r.checkpoints[len(r.checkpoints)-1].Root
	}
	checkpoint := StateCheckpoint{
		Sequence:         int64(len(r.checkpoints) + 1),
		Epoch:            engine.Now(),
		ParentRoot:       parent,
		StateDigest:      engine.operationalStateDigest(),
		PolicyDigest:     digestPayload(engine.Policy),
		SupplyDigest:     digestPayload(engine.Supply.Snapshot(engine.Accounts.SumDebt(), engine.Accounts.SumCredit())),
		ReserveDigest:    digestPayload(engine.Reserves.Snapshots()),
		SettlementDigest: digestPayload(engine.Settlements.List()),
	}
	checkpoint.Root = checkpointRoot(checkpoint)
	r.checkpoints = append(r.checkpoints, checkpoint)
	return checkpoint
}

func (r *CheckpointRegistry) Latest() (StateCheckpoint, bool) {
	if len(r.checkpoints) == 0 {
		return StateCheckpoint{}, false
	}
	return r.checkpoints[len(r.checkpoints)-1], true
}

func (r *CheckpointRegistry) List() []StateCheckpoint {
	return append([]StateCheckpoint{}, r.checkpoints...)
}

func (r *CheckpointRegistry) VerifyCurrent(engine *Engine) error {
	latest, ok := r.Latest()
	if !ok {
		return fail(CodeNotFound, "checkpoints.verify", "no checkpoint available")
	}
	current := engine.operationalStateDigest()
	if latest.StateDigest != current {
		return fail(CodeConflict, "checkpoints.verify", "state differs from checkpoint %d", latest.Sequence)
	}
	return nil
}

func (r *CheckpointRegistry) Validate() error {
	parent := ""
	for i, checkpoint := range r.checkpoints {
		if checkpoint.Sequence != int64(i+1) || checkpoint.ParentRoot != parent {
			return fail(CodeConflict, "checkpoints.validate", "checkpoint chain mismatch at %d", i+1)
		}
		if checkpoint.Root != checkpointRoot(checkpoint) {
			return fail(CodeConflict, "checkpoints.validate", "checkpoint root mismatch at %d", i+1)
		}
		parent = checkpoint.Root
	}
	return nil
}

func (e *Engine) operationalStateDigest() string {
	payload := struct {
		Version     string              `json:"version"`
		Epoch       int64               `json:"epoch"`
		Policy      RiskPolicy          `json:"policy"`
		Accounts    []AccountSnapshot   `json:"accounts"`
		Reserves    []ReserveSnapshot   `json:"reserves"`
		Supply      SupplySnapshot      `json:"supply"`
		Ledger      LedgerSnapshot      `json:"ledger"`
		Quotes      []PriceQuote        `json:"quotes"`
		Redemptions []RedemptionReceipt `json:"redemptions"`
		Settlements []SettlementRecord  `json:"settlements"`
	}{
		Version:     Version,
		Epoch:       e.Now(),
		Policy:      e.Policy,
		Accounts:    e.AccountSnapshots(),
		Reserves:    e.Reserves.Snapshots(),
		Supply:      e.Supply.Snapshot(e.Accounts.SumDebt(), e.Accounts.SumCredit()),
		Ledger:      e.Ledger.Snapshot(),
		Quotes:      e.Oracle.Quotes(),
		Redemptions: e.Redemptions.List(),
		Settlements: e.Settlements.List(),
	}
	return digestPayload(payload)
}

func checkpointRoot(checkpoint StateCheckpoint) string {
	copyCheckpoint := checkpoint
	copyCheckpoint.Root = ""
	return digestPayload(copyCheckpoint)
}

func digestPayload(value any) string {
	payload, err := json.Marshal(value)
	if err != nil {
		panic(err)
	}
	sum := sha256.Sum256(payload)
	return hex.EncodeToString(sum[:])
}
