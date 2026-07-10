import assert from "node:assert/strict";
import test from "node:test";
import { assertCommon, listScenarios, runCli, runScenario } from "../helpers/argent.ts";

test("lists supported scenarios", () => {
  const scenarios = listScenarios();
  assert.deepEqual(scenarios, [
    "audit-drift",
    "liquidation",
    "mint-burn",
    "redemption",
    "reserves-limits",
  ]);
});

test("unknown scenario returns an error", () => {
  const result = runCli(["scenario", "missing"], false);
  assert.notEqual(result.status, 0);
  assert.match(result.stderr, /unknown scenario/);
});

test("scenario JSON exposes the public contract", () => {
  const state = runScenario("mint-burn");
  assertCommon(state, "mint-burn");
  assert.ok(state.ledger.entries.length > 0);
  assert.ok(state.events.length > 0);
});

