import assert from "node:assert/strict";
import { spawnSync } from "node:child_process";
import { existsSync } from "node:fs";
import { join, resolve } from "node:path";
import { fileURLToPath } from "node:url";

export const root = resolve(fileURLToPath(new URL("../..", import.meta.url)));
export const binary = join(
  root,
  "bin",
  process.platform === "win32" ? "argentdtl.exe" : "argentdtl",
);

export type ScenarioState = {
  protocol: string;
  version: string;
  schema: string;
  scenario: string;
  clock: number;
  state_digest: string;
  policy: Record<string, any>;
  quotes: Array<Record<string, any>>;
  accounts: AccountSnapshot[];
  reserves: Array<Record<string, any>>;
  supply: SupplySnapshot;
  ledger: Record<string, any>;
  events: Array<Record<string, any>>;
  redemptions: Array<Record<string, any>>;
  settlements: Array<Record<string, any>>;
  checkpoints: Array<Record<string, any>>;
  governance: Record<string, any>;
  risk: Record<string, any>;
  invariants: Record<string, any>;
  checks: ScenarioCheck[];
  operations: OperationRecord[];
  notes: string[];
};

export type AccountSnapshot = {
  id: string;
  owner: string;
  status: string;
  credit_balance: number;
  debt: number;
  collateral_free: number;
  collateral_locked: number;
  total_collateral: number;
  health_bps: number;
  available_to_mint: number;
  available_to_release: number;
  equity: number;
};

export type SupplySnapshot = {
  credit_asset: string;
  total_debt: number;
  total_credit: number;
  total_minted: number;
  total_burned: number;
  global_burns: number;
  wallet_burns: number;
  protocol_reserve: number;
  reserve_used: number;
  fees_accrued: number;
  redemptions: number;
  account_debt: number;
  account_credit: number;
  debt_gap: number;
  credit_gap: number;
  liquidation_surplus: number;
};

export type ScenarioCheck = {
  name: string;
  ok: boolean;
  detail: string;
};

export type OperationRecord = {
  name: string;
  ok: boolean;
  receipt?: any;
  error?: Record<string, any>;
};

export function ensureBuilt(): void {
  if (existsSync(binary)) {
    return;
  }
  const result = spawnSync(process.execPath, ["scripts/build.mjs"], {
    cwd: root,
    encoding: "utf8",
    stdio: "pipe",
  });
  if (result.status !== 0) {
    throw new Error(
      ["build failed", result.stdout.trim(), result.stderr.trim()].filter(Boolean).join("\n"),
    );
  }
}

export function runCli(args: string[], expectSuccess = true) {
  ensureBuilt();
  const result = spawnSync(binary, args, {
    cwd: root,
    encoding: "utf8",
    stdio: "pipe",
  });
  if (expectSuccess && result.status !== 0) {
    throw new Error(
      [`argentdtl ${args.join(" ")} failed`, result.stdout.trim(), result.stderr.trim()]
        .filter(Boolean)
        .join("\n"),
    );
  }
  return result;
}

export function listScenarios(): string[] {
  return runCli(["--list"]).stdout.trim().split(/\r?\n/).filter(Boolean);
}

export function runScenario(name: string): ScenarioState {
  return JSON.parse(runCli(["scenario", name, "--compact"]).stdout) as ScenarioState;
}

export function account(state: ScenarioState, id: string): AccountSnapshot {
  const found = state.accounts.find((item) => item.id === id);
  assert.ok(found, `missing account ${id}`);
  return found;
}

export function operation(state: ScenarioState, name: string): OperationRecord {
  const found = state.operations.find((item) => item.name === name);
  assert.ok(found, `missing operation ${name}`);
  return found;
}

export function check(state: ScenarioState, name: string): ScenarioCheck {
  const found = state.checks.find((item) => item.name === name);
  assert.ok(found, `missing check ${name}`);
  return found;
}

export function assertDigest(value: string): void {
  assert.match(value, /^[0-9a-f]{32}$/);
}

export function assertCommon(state: ScenarioState, scenario: string): void {
  assert.equal(state.protocol, "ArgentDTL");
  assert.equal(state.version, "1.0.0");
  assert.equal(state.schema, "argent.snapshot.v1");
  assert.equal(state.scenario, scenario);
  assertDigest(state.state_digest);
  assert.ok(state.clock > 0);
  assert.equal(state.policy.credit_asset, "DTL");
  assert.equal(state.policy.base_collateral_asset, "USDC");
  assert.ok(state.quotes.length >= 5);
  assert.ok(state.accounts.length >= 1);
  assert.ok(state.reserves.length >= 1);
  assert.ok(Array.isArray(state.events));
  assert.ok(Array.isArray(state.operations));
  assert.ok(state.checkpoints.length >= 1);
  assert.ok(Array.isArray(state.settlements));
  assert.equal(typeof state.risk.digest, "string");
  assert.equal(state.invariants.policy_valid, true);
  assert.equal(state.invariants.account_fields_non_negative, true);
  assert.equal(state.invariants.reserve_fields_non_negative, true);
  assert.equal(state.invariants.supply_under_cap, true);
  assert.equal(state.invariants.ledger_entries_valid, true);
}

export function assertPublicChecks(state: ScenarioState): void {
  for (const item of state.checks) {
    assert.equal(item.ok, true, `${item.name}: ${item.detail}`);
  }
}
