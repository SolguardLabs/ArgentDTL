import assert from "node:assert/strict";
import test from "node:test";
import {
  account,
  assertCommon,
  assertPublicChecks,
  operation,
  runScenario,
} from "../helpers/argent.ts";

test("liquidation closes unhealthy account debt and captures penalty", () => {
  const state = runScenario("liquidation");
  assertCommon(state, "liquidation");
  assertPublicChecks(state);

  const bob = account(state, "acct:bob");
  const liquidation = operation(state, "liquidation").receipt;

  assert.equal(liquidation.status, "accepted");
  assert.equal(liquidation.repaid, 1000);
  assert.equal(liquidation.collateral_seized, 1080);
  assert.equal(liquidation.surplus, 80);
  assert.equal(bob.debt, 0);
  assert.equal(state.supply.total_debt, 0);
  assert.equal(state.supply.liquidation_surplus, 80);
  assert.equal(state.invariants.global_debt_matches_accounts, true);
});

test("redemption burns wallet credit against protocol reserve", () => {
  const state = runScenario("redemption");
  assertCommon(state, "redemption");
  assertPublicChecks(state);

  const carol = account(state, "acct:carol");
  const redemption = operation(state, "redeem").receipt;

  assert.equal(redemption.status, "settled");
  assert.equal(redemption.units, 250);
  assert.equal(redemption.fee, 1);
  assert.equal(redemption.payout, 249);
  assert.equal(carol.credit_balance, 749);
  assert.equal(state.supply.total_credit, 749);
  assert.equal(state.supply.protocol_reserve, 99753);
  assert.equal(state.supply.redemptions, 250);
  assert.equal(state.invariants.global_credit_matches_accounts, true);
});
