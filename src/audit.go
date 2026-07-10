package argentdtl

type AuditFinding struct {
	Code     string `json:"code"`
	Subject  string `json:"subject"`
	Severity string `json:"severity"`
	Detail   string `json:"detail"`
}

type AuditReport struct {
	Findings []AuditFinding  `json:"findings"`
	Checks   []ScenarioCheck `json:"checks"`
	OK       bool            `json:"ok"`
}

func (e *Engine) Audit() AuditReport {
	findings := []AuditFinding{}
	invariants := e.Invariants()
	if !invariants.PolicyValid {
		findings = append(findings, AuditFinding{Code: "policy", Severity: "high", Subject: "policy", Detail: "policy validation failed"})
	}
	if !invariants.AccountFieldsNonNegative {
		findings = append(findings, AuditFinding{Code: "negative-account", Severity: "critical", Subject: "accounts", Detail: "negative account field"})
	}
	if !invariants.ReserveFieldsNonNegative {
		findings = append(findings, AuditFinding{Code: "negative-reserve", Severity: "critical", Subject: "reserves", Detail: "negative reserve field"})
	}
	if !invariants.ActiveAccountsHealthy {
		findings = append(findings, AuditFinding{Code: "health", Severity: "high", Subject: "accounts", Detail: "active account below health"})
	}
	if !invariants.GlobalDebtMatchesAccounts {
		findings = append(findings, AuditFinding{Code: "debt-gap", Severity: "critical", Subject: "supply", Detail: "global debt differs from account debt"})
	}
	if !invariants.GlobalCreditMatchesAccounts {
		findings = append(findings, AuditFinding{Code: "credit-gap", Severity: "medium", Subject: "supply", Detail: "global credit differs from account balances"})
	}
	if !invariants.ProtocolReserveSolvent {
		findings = append(findings, AuditFinding{Code: "reserve-floor", Severity: "high", Subject: "reserve", Detail: "protocol reserve below floor"})
	}
	checks := []ScenarioCheck{
		Check("policy_valid", invariants.PolicyValid, "risk policy validates"),
		Check("non_negative_accounts", invariants.AccountFieldsNonNegative, "account fields are non-negative"),
		Check("non_negative_reserves", invariants.ReserveFieldsNonNegative, "reserve fields are non-negative"),
		Check("active_accounts_healthy", invariants.ActiveAccountsHealthy, "active accounts meet health ratio"),
		Check("global_debt_matches_accounts", invariants.GlobalDebtMatchesAccounts, "global debt equals account debt"),
		Check("global_credit_matches_accounts", invariants.GlobalCreditMatchesAccounts, "global credit equals account balances"),
	}
	return AuditReport{Findings: findings, Checks: checks, OK: len(findings) == 0}
}

func (e *Engine) DebtDrift() int64 {
	return e.Accounts.SumDebt() - e.Supply.TotalDebt
}

func (e *Engine) CreditDrift() int64 {
	return e.Accounts.SumCredit() - e.Supply.TotalCredit
}
