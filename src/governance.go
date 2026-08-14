package argentdtl

import "sort"

type GovernanceRole string

const (
	RoleAdministrator GovernanceRole = "administrator"
	RoleGovernor      GovernanceRole = "governor"
	RoleRiskCouncil   GovernanceRole = "risk_council"
	RoleGuardian      GovernanceRole = "guardian"
	RoleOperator      GovernanceRole = "operator"
	RoleKeeper        GovernanceRole = "keeper"
	RoleExecutor      GovernanceRole = "executor"
)

type GovernanceStatus string

const (
	GovernanceScheduled GovernanceStatus = "scheduled"
	GovernanceExecuted  GovernanceStatus = "executed"
	GovernanceCancelled GovernanceStatus = "cancelled"
	GovernanceExpired   GovernanceStatus = "expired"
)

type GovernanceCall struct {
	Target      string `json:"target"`
	Method      string `json:"method"`
	PayloadHash string `json:"payload_hash"`
	Description string `json:"description"`
	Predecessor TxID   `json:"predecessor,omitempty"`
}

type GovernanceOperation struct {
	ID          TxID             `json:"id"`
	Call        GovernanceCall   `json:"call"`
	Proposer    ActorID          `json:"proposer"`
	ETA         int64            `json:"eta"`
	ExpiresAt   int64            `json:"expires_at"`
	Status      GovernanceStatus `json:"status"`
	CreatedAt   int64            `json:"created_at"`
	ExecutedAt  int64            `json:"executed_at,omitempty"`
	CancelledAt int64            `json:"cancelled_at,omitempty"`
	Executor    ActorID          `json:"executor,omitempty"`
}

type GovernanceController struct {
	roles      map[GovernanceRole]map[ActorID]bool
	operations map[TxID]*GovernanceOperation
	order      []TxID
	next       int64
	minDelay   int64
	grace      int64
}

type GovernanceSnapshot struct {
	MinimumDelay   int64                 `json:"minimum_delay"`
	GracePeriod    int64                 `json:"grace_period"`
	Administrators []ActorID             `json:"administrators"`
	Governors      []ActorID             `json:"governors"`
	RiskCouncil    []ActorID             `json:"risk_council"`
	Guardians      []ActorID             `json:"guardians"`
	Operators      []ActorID             `json:"operators"`
	Keepers        []ActorID             `json:"keepers"`
	Executors      []ActorID             `json:"executors"`
	Operations     []GovernanceOperation `json:"operations"`
}

func NewGovernanceController(admin ActorID, guardian ActorID, minDelay int64, grace int64) (*GovernanceController, error) {
	if admin == "" || guardian == "" {
		return nil, fail(CodeInvalid, "governance.new", "admin and guardian are required")
	}
	if minDelay <= 0 || grace <= 0 {
		return nil, fail(CodeInvalid, "governance.new", "delay and grace must be positive")
	}
	controller := &GovernanceController{
		roles:      map[GovernanceRole]map[ActorID]bool{},
		operations: map[TxID]*GovernanceOperation{},
		order:      []TxID{},
		next:       1,
		minDelay:   minDelay,
		grace:      grace,
	}
	controller.assign(RoleAdministrator, admin)
	controller.assign(RoleGovernor, admin)
	controller.assign(RoleExecutor, admin)
	controller.assign(RoleGuardian, guardian)
	return controller, nil
}

func (g *GovernanceController) HasRole(role GovernanceRole, actor ActorID) bool {
	return g.roles[role][actor]
}

func (g *GovernanceController) Grant(caller ActorID, role GovernanceRole, actor ActorID) error {
	if !g.HasRole(RoleAdministrator, caller) {
		return fail(CodeAuthorization, "governance.grant", "administrator role required")
	}
	if actor == "" || !validGovernanceRole(role) {
		return fail(CodeInvalid, "governance.grant", "valid role and actor are required")
	}
	g.assign(role, actor)
	return nil
}

func (g *GovernanceController) Revoke(caller ActorID, role GovernanceRole, actor ActorID) error {
	if !g.HasRole(RoleAdministrator, caller) {
		return fail(CodeAuthorization, "governance.revoke", "administrator role required")
	}
	if role == RoleAdministrator && g.roleCount(role) <= 1 && g.HasRole(role, actor) {
		return fail(CodeConflict, "governance.revoke", "at least one administrator is required")
	}
	delete(g.roles[role], actor)
	return nil
}

func (g *GovernanceController) Schedule(caller ActorID, call GovernanceCall, now int64, eta int64) (GovernanceOperation, error) {
	if !g.HasRole(RoleGovernor, caller) && !g.HasRole(RoleRiskCouncil, caller) {
		return GovernanceOperation{}, fail(CodeAuthorization, "governance.schedule", "governance role required")
	}
	if call.Target == "" || call.Method == "" || call.PayloadHash == "" {
		return GovernanceOperation{}, fail(CodeInvalid, "governance.schedule", "target, method and payload hash are required")
	}
	if eta < now+g.minDelay {
		return GovernanceOperation{}, fail(CodeLimit, "governance.schedule", "operation does not satisfy minimum delay")
	}
	id := NewTxID("governance", g.next)
	g.next++
	operation := &GovernanceOperation{
		ID:        id,
		Call:      call,
		Proposer:  caller,
		ETA:       eta,
		ExpiresAt: eta + g.grace,
		Status:    GovernanceScheduled,
		CreatedAt: now,
	}
	g.operations[id] = operation
	g.order = append(g.order, id)
	return *operation, nil
}

func (g *GovernanceController) Execute(caller ActorID, id TxID, now int64) (GovernanceOperation, error) {
	if !g.HasRole(RoleExecutor, caller) {
		return GovernanceOperation{}, fail(CodeAuthorization, "governance.execute", "executor role required")
	}
	operation, err := g.operation(id)
	if err != nil {
		return GovernanceOperation{}, err
	}
	if operation.Status != GovernanceScheduled {
		return GovernanceOperation{}, fail(CodeState, "governance.execute", "operation is not scheduled")
	}
	if now < operation.ETA {
		return GovernanceOperation{}, fail(CodeLimit, "governance.execute", "operation is not ready")
	}
	if now > operation.ExpiresAt {
		operation.Status = GovernanceExpired
		return GovernanceOperation{}, fail(CodeState, "governance.execute", "operation expired")
	}
	if operation.Call.Predecessor != "" {
		predecessor, predecessorErr := g.operation(operation.Call.Predecessor)
		if predecessorErr != nil || predecessor.Status != GovernanceExecuted {
			return GovernanceOperation{}, fail(CodeConflict, "governance.execute", "predecessor is not executed")
		}
	}
	operation.Status = GovernanceExecuted
	operation.ExecutedAt = now
	operation.Executor = caller
	return *operation, nil
}

func (g *GovernanceController) Cancel(caller ActorID, id TxID, now int64) (GovernanceOperation, error) {
	if !g.HasRole(RoleGuardian, caller) && !g.HasRole(RoleGovernor, caller) {
		return GovernanceOperation{}, fail(CodeAuthorization, "governance.cancel", "guardian or governor role required")
	}
	operation, err := g.operation(id)
	if err != nil {
		return GovernanceOperation{}, err
	}
	if operation.Status != GovernanceScheduled {
		return GovernanceOperation{}, fail(CodeState, "governance.cancel", "operation is not scheduled")
	}
	operation.Status = GovernanceCancelled
	operation.CancelledAt = now
	return *operation, nil
}

func (g *GovernanceController) Timing() (int64, int64) {
	return g.minDelay, g.grace
}

func (g *GovernanceController) Operations() []GovernanceOperation {
	out := make([]GovernanceOperation, 0, len(g.order))
	for _, id := range g.order {
		if operation, ok := g.operations[id]; ok {
			out = append(out, *operation)
		}
	}
	return out
}

func (g *GovernanceController) Snapshot() GovernanceSnapshot {
	return GovernanceSnapshot{
		MinimumDelay:   g.minDelay,
		GracePeriod:    g.grace,
		Administrators: g.Members(RoleAdministrator),
		Governors:      g.Members(RoleGovernor),
		RiskCouncil:    g.Members(RoleRiskCouncil),
		Guardians:      g.Members(RoleGuardian),
		Operators:      g.Members(RoleOperator),
		Keepers:        g.Members(RoleKeeper),
		Executors:      g.Members(RoleExecutor),
		Operations:     g.Operations(),
	}
}

func (g *GovernanceController) Members(role GovernanceRole) []ActorID {
	members := []ActorID{}
	for actor, enabled := range g.roles[role] {
		if enabled {
			members = append(members, actor)
		}
	}
	sort.Slice(members, func(i int, j int) bool { return members[i] < members[j] })
	return members
}

func (g *GovernanceController) Validate() error {
	if g.minDelay <= 0 || g.grace <= 0 || g.roleCount(RoleAdministrator) == 0 {
		return fail(CodeInvalid, "governance.validate", "invalid timing or administrator set")
	}
	for _, id := range g.order {
		operation, ok := g.operations[id]
		if !ok || operation.ID != id || operation.ETA <= operation.CreatedAt || operation.ExpiresAt <= operation.ETA {
			return fail(CodeInvalid, "governance.validate", "invalid operation %s", id)
		}
	}
	return nil
}

func (g *GovernanceController) assign(role GovernanceRole, actor ActorID) {
	if g.roles[role] == nil {
		g.roles[role] = map[ActorID]bool{}
	}
	g.roles[role][actor] = true
}

func (g *GovernanceController) roleCount(role GovernanceRole) int {
	count := 0
	for _, enabled := range g.roles[role] {
		if enabled {
			count++
		}
	}
	return count
}

func (g *GovernanceController) operation(id TxID) (*GovernanceOperation, error) {
	operation, ok := g.operations[id]
	if !ok {
		return nil, fail(CodeNotFound, "governance.operation", "operation %s not found", id)
	}
	return operation, nil
}

func validGovernanceRole(role GovernanceRole) bool {
	switch role {
	case RoleAdministrator, RoleGovernor, RoleRiskCouncil, RoleGuardian, RoleOperator, RoleKeeper, RoleExecutor:
		return true
	default:
		return false
	}
}
