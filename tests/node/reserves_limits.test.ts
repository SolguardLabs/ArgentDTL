import assert from "node:assert/strict";
import test from "node:test";
import {
  account,
  assertCommon,
  assertPublicChecks,
  operation,
  runScenario,
} from "../helpers/argent.ts";

test("reserve locks and limit rejections preserve supply", () => {
  const state = runScenario("reserves-limits");
  assertCommon(state, "reserves-limits");
  assertPublicChecks(state);

  const limits = account(state, "acct:limits");
  const rejected = operation(state, "over-limit-mint");
  const withdraw = operation(state, "withdraw-free").receipt;

  assert.equal(rejected.ok, false);
  assert.equal(rejected.error?.code, "limit");
  assert.equal(limits.collateral_locked, 2000);
  assert.equal(limits.collateral_free, 2750);
  assert.equal(withdraw.units, 250);
  assert.equal(state.supply.total_debt, 1000);
  assert.equal(state.supply.total_credit, 999);
  assert.equal(state.supply.debt_gap, 0);
  assert.equal(state.supply.credit_gap, 0);
});
