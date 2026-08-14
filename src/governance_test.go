package argentdtl

import "testing"

func newGovernanceFixture(t *testing.T) *GovernanceController {
	t.Helper()
	controller, err := NewGovernanceController("admin", "guardian", 100, 200)
	if err != nil {
		t.Fatal(err)
	}
	return controller
}

func governanceCall(label string) GovernanceCall {
	return GovernanceCall{
		Target:      "risk-policy",
		Method:      "set-" + label,
		PayloadHash: digestPayload(map[string]string{"value": label}),
		Description: "Governance test operation",
	}
}

func TestGovernanceInitialRolesAndTiming(t *testing.T) {
	controller := newGovernanceFixture(t)
	if !controller.HasRole(RoleAdministrator, "admin") || !controller.HasRole(RoleGuardian, "guardian") {
		t.Fatal("initial roles were not assigned")
	}
	delay, grace := controller.Timing()
	if delay != 100 || grace != 200 {
		t.Fatalf("unexpected timing: %d %d", delay, grace)
	}
}

func TestGovernanceGrantAndRevoke(t *testing.T) {
	controller := newGovernanceFixture(t)
	if err := controller.Grant("admin", RoleKeeper, "keeper:one"); err != nil {
		t.Fatal(err)
	}
	if !controller.HasRole(RoleKeeper, "keeper:one") {
		t.Fatal("keeper role was not granted")
	}
	if err := controller.Revoke("admin", RoleKeeper, "keeper:one"); err != nil {
		t.Fatal(err)
	}
	if controller.HasRole(RoleKeeper, "keeper:one") {
		t.Fatal("keeper role was not revoked")
	}
}

func TestGovernanceRejectsUnauthorizedRoleChanges(t *testing.T) {
	controller := newGovernanceFixture(t)
	if err := controller.Grant("outsider", RoleKeeper, "keeper:one"); !IsCode(err, CodeAuthorization) {
		t.Fatalf("expected authorization error, got %v", err)
	}
	if err := controller.Revoke("admin", RoleAdministrator, "admin"); !IsCode(err, CodeConflict) {
		t.Fatalf("expected last-admin protection, got %v", err)
	}
}

func TestGovernanceEnforcesScheduleDelay(t *testing.T) {
	controller := newGovernanceFixture(t)
	if _, err := controller.Schedule("admin", governanceCall("ratio"), 1_000, 1_099); !IsCode(err, CodeLimit) {
		t.Fatalf("expected delay error, got %v", err)
	}
	operation, err := controller.Schedule("admin", governanceCall("ratio"), 1_000, 1_100)
	if err != nil || operation.Status != GovernanceScheduled {
		t.Fatalf("schedule failed: %+v %v", operation, err)
	}
}

func TestGovernanceExecutesReadyOperation(t *testing.T) {
	controller := newGovernanceFixture(t)
	operation, err := controller.Schedule("admin", governanceCall("cap"), 10, 110)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := controller.Execute("admin", operation.ID, 109); !IsCode(err, CodeLimit) {
		t.Fatalf("expected readiness error, got %v", err)
	}
	executed, err := controller.Execute("admin", operation.ID, 110)
	if err != nil || executed.Status != GovernanceExecuted || executed.Executor != "admin" {
		t.Fatalf("execution failed: %+v %v", executed, err)
	}
}

func TestGovernanceRequiresExecutedPredecessor(t *testing.T) {
	controller := newGovernanceFixture(t)
	first, err := controller.Schedule("admin", governanceCall("first"), 10, 110)
	if err != nil {
		t.Fatal(err)
	}
	secondCall := governanceCall("second")
	secondCall.Predecessor = first.ID
	second, err := controller.Schedule("admin", secondCall, 10, 110)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := controller.Execute("admin", second.ID, 110); !IsCode(err, CodeConflict) {
		t.Fatalf("expected predecessor error, got %v", err)
	}
	if _, err := controller.Execute("admin", first.ID, 110); err != nil {
		t.Fatal(err)
	}
	if _, err := controller.Execute("admin", second.ID, 110); err != nil {
		t.Fatal(err)
	}
}

func TestGovernanceGuardianCancelsOperation(t *testing.T) {
	controller := newGovernanceFixture(t)
	operation, err := controller.Schedule("admin", governanceCall("pause"), 10, 110)
	if err != nil {
		t.Fatal(err)
	}
	cancelled, err := controller.Cancel("guardian", operation.ID, 50)
	if err != nil || cancelled.Status != GovernanceCancelled {
		t.Fatalf("cancel failed: %+v %v", cancelled, err)
	}
	if _, err := controller.Execute("admin", operation.ID, 110); !IsCode(err, CodeState) {
		t.Fatalf("expected terminal-state error, got %v", err)
	}
}

func TestGovernanceExpiresStaleOperation(t *testing.T) {
	controller := newGovernanceFixture(t)
	operation, err := controller.Schedule("admin", governanceCall("fees"), 10, 110)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := controller.Execute("admin", operation.ID, 311); !IsCode(err, CodeState) {
		t.Fatalf("expected expiry error, got %v", err)
	}
	operations := controller.Operations()
	if len(operations) != 1 || operations[0].Status != GovernanceExpired {
		t.Fatalf("operation did not expire: %+v", operations)
	}
}
