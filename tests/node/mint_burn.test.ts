import assert from "node:assert/strict";
import test from "node:test";
import {
  account,
  assertCommon,
  assertPublicChecks,
  operation,
  runScenario,
} from "../helpers/argent.ts";

test("mint and burn keep account and global debt aligned", () => {
  const state = runScenario("mint-burn");
  assertCommon(state, "mint-burn");
  assertPublicChecks(state);

  const alice = account(state, "acct:alice");
  const mint = operation(state, "mint").receipt;
  const burn = operation(state, "burn").receipt;

  assert.equal(mint.units, 1000);
  assert.equal(mint.fee, 1);
  assert.equal(mint.account_credit, 999);
  assert.equal(burn.status, "accepted");
  assert.equal(burn.credit_units, 200);
  assert.equal(burn.released, 250);
  assert.equal(burn.withdrawn, 250);
  assert.equal(alice.debt, 800);
  assert.equal(alice.credit_balance, 799);
  assert.equal(state.supply.total_debt, 800);
  assert.equal(state.supply.total_credit, 799);
  assert.equal(state.supply.debt_gap, 0);
  assert.equal(state.supply.credit_gap, 0);
  assert.equal(state.invariants.global_debt_matches_accounts, true);
  assert.equal(state.invariants.global_credit_matches_accounts, true);
});
