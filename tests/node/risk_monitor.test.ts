import assert from "node:assert/strict";
import test from "node:test";
import { assertCommon, assertPublicChecks, runScenario } from "../helpers/argent.ts";

test("risk monitor reports diversified stressed coverage", () => {
  const state = runScenario("risk-monitor");
  assertCommon(state, "risk-monitor");
  assertPublicChecks(state);

  assert.equal(state.risk.tier, "core");
  assert.equal(state.risk.shortfall, 0);
  assert.ok(state.risk.coverage_bps >= 20_000);
  assert.ok(state.risk.debt_concentration_bps <= 4_000);
  assert.equal(state.risk.global_debt_matches_accounts, true);
});

test("risk monitor exposes governance and reconciliation evidence", () => {
  const state = runScenario("risk-monitor");
  assert.equal(state.governance.operations.length, 1);
  assert.equal(state.governance.operations[0].status, "executed");
  assert.equal(state.checkpoints.length, 2);
  assert.equal(state.checkpoints[1].parent_root, state.checkpoints[0].root);
  assert.match(state.checkpoints[1].root, /^[0-9a-f]{64}$/);
});
