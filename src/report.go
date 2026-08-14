package argentdtl

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"sort"
)

type AccountSnapshot struct {
	ID                 AccountID     `json:"id"`
	Owner              ActorID       `json:"owner"`
	Status             AccountStatus `json:"status"`
	CreditBalance      int64         `json:"credit_balance"`
	Debt               int64         `json:"debt"`
	CollateralFree     int64         `json:"collateral_free"`
	CollateralLocked   int64         `json:"collateral_locked"`
	TotalCollateral    int64         `json:"total_collateral"`
	HealthBps          int64         `json:"health_bps"`
	AvailableToMint    int64         `json:"available_to_mint"`
	AvailableToRelease int64         `json:"available_to_release"`
	Equity             int64         `json:"equity"`
	Flags              []string      `json:"flags,omitempty"`
	Metadata           Metadata      `json:"metadata,omitempty"`
}

type InvariantReport struct {
	PolicyValid                 bool     `json:"policy_valid"`
	AccountFieldsNonNegative    bool     `json:"account_fields_non_negative"`
	ReserveFieldsNonNegative    bool     `json:"reserve_fields_non_negative"`
	ActiveAccountsHealthy       bool     `json:"active_accounts_healthy"`
	SupplyUnderCap              bool     `json:"supply_under_cap"`
	ReserveMatchesAccounts      bool     `json:"reserve_matches_accounts"`
	LedgerEntriesValid          bool     `json:"ledger_entries_valid"`
	GlobalDebtMatchesAccounts   bool     `json:"global_debt_matches_accounts"`
	GlobalCreditMatchesAccounts bool     `json:"global_credit_matches_accounts"`
	ProtocolReserveSolvent      bool     `json:"protocol_reserve_solvent"`
	Warnings                    []string `json:"warnings,omitempty"`
}

type ScenarioCheck struct {
	Name   string `json:"name"`
	OK     bool   `json:"ok"`
	Detail string `json:"detail"`
}

type OperationRecord struct {
	Name    string         `json:"name"`
	OK      bool           `json:"ok"`
	Receipt any            `json:"receipt,omitempty"`
	Error   map[string]any `json:"error,omitempty"`
}

type ScenarioState struct {
	Protocol    string              `json:"protocol"`
	Version     string              `json:"version"`
	Schema      string              `json:"schema"`
	Scenario    string              `json:"scenario"`
	Clock       int64               `json:"clock"`
	StateDigest string              `json:"state_digest"`
	Policy      RiskPolicy          `json:"policy"`
	Quotes      []PriceQuote        `json:"quotes"`
	Accounts    []AccountSnapshot   `json:"accounts"`
	Reserves    []ReserveSnapshot   `json:"reserves"`
	Supply      SupplySnapshot      `json:"supply"`
	Ledger      LedgerSnapshot      `json:"ledger"`
	Events      []Event             `json:"events"`
	Redemptions []RedemptionReceipt `json:"redemptions"`
	Settlements []SettlementRecord  `json:"settlements"`
	Checkpoints []StateCheckpoint   `json:"checkpoints"`
	Governance  GovernanceSnapshot  `json:"governance"`
	Risk        RiskAssessment      `json:"risk"`
	Invariants  InvariantReport     `json:"invariants"`
	Checks      []ScenarioCheck     `json:"checks"`
	Operations  []OperationRecord   `json:"operations"`
	Notes       []string            `json:"notes"`
}

func (e *Engine) AccountSnapshots() []AccountSnapshot {
	accounts := e.Accounts.List()
	out := make([]AccountSnapshot, 0, len(accounts))
	for _, account := range accounts {
		flags := append([]string{}, account.Flags...)
		sort.Strings(flags)
		metadata := Metadata{}
		for key, value := range account.Metadata {
			metadata[key] = value
		}
		out = append(out, AccountSnapshot{
			ID:                 account.ID,
			Owner:              account.Owner,
			Status:             account.Status,
			CreditBalance:      account.CreditBalance,
			Debt:               account.Debt,
			CollateralFree:     account.CollateralFree,
			CollateralLocked:   account.CollateralLocked,
			TotalCollateral:    account.TotalCollateral(),
			HealthBps:          account.HealthBps(e.Policy),
			AvailableToMint:    account.AvailableToMint(e.Policy, e.Supply.TotalDebt),
			AvailableToRelease: account.AvailableToRelease(e.Policy),
			Equity:             account.Equity(),
			Flags:              flags,
			Metadata:           metadata,
		})
	}
	return out
}

func (e *Engine) Invariants() InvariantReport {
	report := InvariantReport{
		PolicyValid:                 true,
		AccountFieldsNonNegative:    true,
		ReserveFieldsNonNegative:    true,
		ActiveAccountsHealthy:       true,
		SupplyUnderCap:              true,
		ReserveMatchesAccounts:      true,
		LedgerEntriesValid:          true,
		GlobalDebtMatchesAccounts:   true,
		GlobalCreditMatchesAccounts: true,
		ProtocolReserveSolvent:      true,
		Warnings:                    []string{},
	}
	if err := e.Policy.Validate(); err != nil {
		report.PolicyValid = false
		report.Warnings = append(report.Warnings, err.Error())
	}
	for _, account := range e.Accounts.List() {
		if account.CreditBalance < 0 || account.Debt < 0 || account.CollateralFree < 0 || account.CollateralLocked < 0 {
			report.AccountFieldsNonNegative = false
			report.Warnings = append(report.Warnings, "negative account field:"+account.ID.String())
		}
		if account.Status == AccountActive && account.Debt > 0 && !e.Policy.IsHealthy(account.CollateralLocked, account.Debt) {
			report.ActiveAccountsHealthy = false
			report.Warnings = append(report.Warnings, "active account below health:"+account.ID.String())
		}
	}
	for _, reserve := range e.Reserves.List() {
		if reserve.FreeUnits() < 0 || reserve.LockedUnits() < 0 || reserve.DepositedUnits() < 0 {
			report.ReserveFieldsNonNegative = false
			report.Warnings = append(report.Warnings, "negative reserve field:"+reserve.ID.String())
		}
	}
	if e.Supply.TotalDebt > e.Policy.MaxSupply {
		report.SupplyUnderCap = false
		report.Warnings = append(report.Warnings, "supply exceeds cap")
	}
	if e.Reserves.TotalLocked() > e.Accounts.SumLockedCollateral() || e.Reserves.TotalFree() > e.Accounts.SumFreeCollateral() {
		report.ReserveMatchesAccounts = false
		report.Warnings = append(report.Warnings, "reserve totals exceed account totals")
	}
	if err := e.Ledger.Validate(); err != nil {
		report.LedgerEntriesValid = false
		report.Warnings = append(report.Warnings, err.Error())
	}
	if e.Supply.TotalDebt != e.Accounts.SumDebt() {
		report.GlobalDebtMatchesAccounts = false
		report.Warnings = append(report.Warnings, "global debt differs from account debt")
	}
	if e.Supply.TotalCredit != e.Accounts.SumCredit() {
		report.GlobalCreditMatchesAccounts = false
		report.Warnings = append(report.Warnings, "global credit differs from account credit")
	}
	if e.Supply.ProtocolReserve < e.Policy.ReserveFloor && e.Supply.Redemptions > 0 {
		report.ProtocolReserveSolvent = false
		report.Warnings = append(report.Warnings, "protocol reserve below floor")
	}
	return report
}

func (e *Engine) Snapshot(scenario string, checks []ScenarioCheck, operations []OperationRecord, notes []string) ScenarioState {
	risk, err := e.AssessRisk(DefaultStressAssumptions())
	if err != nil {
		panic(err)
	}
	e.Checkpoints.Capture(e)
	state := ScenarioState{
		Protocol:    ProtocolName,
		Version:     Version,
		Schema:      SchemaVersion,
		Scenario:    scenario,
		Clock:       e.Now(),
		Policy:      e.Policy,
		Quotes:      e.Oracle.Quotes(),
		Accounts:    e.AccountSnapshots(),
		Reserves:    e.Reserves.Snapshots(),
		Supply:      e.Supply.Snapshot(e.Accounts.SumDebt(), e.Accounts.SumCredit()),
		Ledger:      e.Ledger.Snapshot(),
		Events:      e.Events.All(),
		Redemptions: e.Redemptions.List(),
		Settlements: e.Settlements.List(),
		Checkpoints: e.Checkpoints.List(),
		Governance:  e.Governance.Snapshot(),
		Risk:        risk,
		Invariants:  e.Invariants(),
		Checks:      checks,
		Operations:  operations,
		Notes:       append([]string{}, notes...),
	}
	state.StateDigest = DigestState(state)
	return state
}

func DigestState(state ScenarioState) string {
	copyState := state
	copyState.StateDigest = ""
	payload, err := json.Marshal(copyState)
	if err != nil {
		panic(err)
	}
	sum := sha256.Sum256(payload)
	return hex.EncodeToString(sum[:16])
}

func Check(name string, ok bool, detail string) ScenarioCheck {
	return ScenarioCheck{Name: name, OK: ok, Detail: detail}
}

func RecordOK(name string, receipt any) OperationRecord {
	return OperationRecord{Name: name, OK: true, Receipt: receipt}
}

func RecordErr(name string, err error, receipt any) OperationRecord {
	return OperationRecord{Name: name, OK: false, Receipt: receipt, Error: ErrorPayload(err)}
}
