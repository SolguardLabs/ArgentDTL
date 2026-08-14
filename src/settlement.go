package argentdtl

import "sort"

type SettlementKind string

const (
	SettlementMint        SettlementKind = "mint"
	SettlementBurn        SettlementKind = "burn"
	SettlementRedemption  SettlementKind = "redemption"
	SettlementLiquidation SettlementKind = "liquidation"
)

type SettlementPhase string

const (
	SettlementPlanned       SettlementPhase = "planned"
	SettlementDebtReserved  SettlementPhase = "debt_reserved"
	SettlementReserveMoved  SettlementPhase = "reserve_moved"
	SettlementAccountPosted SettlementPhase = "account_posted"
	SettlementSupplyPosted  SettlementPhase = "supply_posted"
	SettlementCommitted     SettlementPhase = "committed"
	SettlementRejected      SettlementPhase = "rejected"
)

type SettlementTransition struct {
	Phase    SettlementPhase `json:"phase"`
	Epoch    int64           `json:"epoch"`
	Units    int64           `json:"units"`
	Metadata map[string]any  `json:"metadata,omitempty"`
}

type SettlementRecord struct {
	ID               TxID                   `json:"id"`
	Kind             SettlementKind         `json:"kind"`
	AccountID        AccountID              `json:"account_id"`
	CreditUnits      int64                  `json:"credit_units"`
	CollateralUnits  int64                  `json:"collateral_units"`
	Phase            SettlementPhase        `json:"phase"`
	CreatedAt        int64                  `json:"created_at"`
	UpdatedAt        int64                  `json:"updated_at"`
	RejectionCode    ErrorCode              `json:"rejection_code,omitempty"`
	RejectionMessage string                 `json:"rejection_message,omitempty"`
	Transitions      []SettlementTransition `json:"transitions"`
}

type SettlementJournal struct {
	records map[TxID]*SettlementRecord
	order   []TxID
	next    int64
}

func NewSettlementJournal() *SettlementJournal {
	return &SettlementJournal{records: map[TxID]*SettlementRecord{}, order: []TxID{}, next: 1}
}

func (j *SettlementJournal) Begin(
	kind SettlementKind,
	accountID AccountID,
	creditUnits int64,
	collateralUnits int64,
	epoch int64,
) SettlementRecord {
	id := NewTxID("settlement", j.next)
	j.next++
	record := &SettlementRecord{
		ID:              id,
		Kind:            kind,
		AccountID:       accountID,
		CreditUnits:     creditUnits,
		CollateralUnits: collateralUnits,
		Phase:           SettlementPlanned,
		CreatedAt:       epoch,
		UpdatedAt:       epoch,
		Transitions: []SettlementTransition{{
			Phase: SettlementPlanned,
			Epoch: epoch,
		}},
	}
	j.records[id] = record
	j.order = append(j.order, id)
	return cloneSettlement(record)
}

func (j *SettlementJournal) Advance(id TxID, phase SettlementPhase, epoch int64, units int64, metadata map[string]any) {
	record, ok := j.records[id]
	if !ok || terminalSettlement(record.Phase) || settlementRank(phase) < settlementRank(record.Phase) {
		return
	}
	record.Phase = phase
	record.UpdatedAt = epoch
	record.Transitions = append(record.Transitions, SettlementTransition{
		Phase:    phase,
		Epoch:    epoch,
		Units:    units,
		Metadata: cloneMetadata(metadata),
	})
}

func (j *SettlementJournal) Reject(id TxID, epoch int64, err error, metadata map[string]any) {
	record, ok := j.records[id]
	if !ok || terminalSettlement(record.Phase) {
		return
	}
	record.Phase = SettlementRejected
	record.UpdatedAt = epoch
	if protocolErr, ok := err.(*ProtocolError); ok {
		record.RejectionCode = protocolErr.Code
	}
	if err != nil {
		record.RejectionMessage = err.Error()
	}
	record.Transitions = append(record.Transitions, SettlementTransition{
		Phase:    SettlementRejected,
		Epoch:    epoch,
		Metadata: cloneMetadata(metadata),
	})
}

func (j *SettlementJournal) Commit(id TxID, epoch int64, metadata map[string]any) {
	j.Advance(id, SettlementCommitted, epoch, 0, metadata)
}

func (j *SettlementJournal) Get(id TxID) (SettlementRecord, error) {
	record, ok := j.records[id]
	if !ok {
		return SettlementRecord{}, fail(CodeNotFound, "settlements.get", "settlement %s not found", id)
	}
	return cloneSettlement(record), nil
}

func (j *SettlementJournal) List() []SettlementRecord {
	ids := append([]TxID{}, j.order...)
	sort.SliceStable(ids, func(i int, k int) bool { return ids[i] < ids[k] })
	out := make([]SettlementRecord, 0, len(ids))
	for _, id := range ids {
		if record, ok := j.records[id]; ok {
			out = append(out, cloneSettlement(record))
		}
	}
	return out
}

func (j *SettlementJournal) Pending() []SettlementRecord {
	out := []SettlementRecord{}
	for _, record := range j.List() {
		if !terminalSettlement(record.Phase) {
			out = append(out, record)
		}
	}
	return out
}

func (j *SettlementJournal) Validate() error {
	seen := map[TxID]bool{}
	for _, id := range j.order {
		if seen[id] {
			return fail(CodeConflict, "settlements.validate", "duplicate settlement %s", id)
		}
		seen[id] = true
		record, ok := j.records[id]
		if !ok || record.ID != id || record.AccountID == "" || record.CreditUnits <= 0 {
			return fail(CodeInvalid, "settlements.validate", "invalid settlement %s", id)
		}
		if len(record.Transitions) == 0 || record.Transitions[0].Phase != SettlementPlanned {
			return fail(CodeState, "settlements.validate", "settlement %s has no planning transition", id)
		}
	}
	return nil
}

func terminalSettlement(phase SettlementPhase) bool {
	return phase == SettlementCommitted || phase == SettlementRejected
}

func settlementRank(phase SettlementPhase) int {
	switch phase {
	case SettlementPlanned:
		return 0
	case SettlementDebtReserved:
		return 1
	case SettlementReserveMoved:
		return 2
	case SettlementAccountPosted:
		return 3
	case SettlementSupplyPosted:
		return 4
	case SettlementCommitted, SettlementRejected:
		return 5
	default:
		return -1
	}
}

func cloneMetadata(source map[string]any) map[string]any {
	if len(source) == 0 {
		return nil
	}
	out := make(map[string]any, len(source))
	for key, value := range source {
		out[key] = value
	}
	return out
}

func cloneSettlement(record *SettlementRecord) SettlementRecord {
	copyRecord := *record
	copyRecord.Transitions = make([]SettlementTransition, len(record.Transitions))
	for i, transition := range record.Transitions {
		copyRecord.Transitions[i] = transition
		copyRecord.Transitions[i].Metadata = cloneMetadata(transition.Metadata)
	}
	return copyRecord
}
