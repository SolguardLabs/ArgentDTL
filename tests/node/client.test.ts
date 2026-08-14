import assert from "node:assert/strict";
import test from "node:test";
import { ArgentClient, ArgentClientError } from "../../client/argent.ts";
import { binary, ensureBuilt } from "../helpers/argent.ts";

test("typed client reads version and supported scenarios", () => {
  ensureBuilt();
  const client = new ArgentClient(binary);
  assert.equal(client.version(), "ArgentDTL 1.0.0");
  assert.ok(client.scenarios().includes("risk-monitor"));
});

test("typed client reads risk and checkpoint projections", () => {
  ensureBuilt();
  const client = new ArgentClient(binary);
  const risk = client.risk("risk-monitor");
  const checkpoint = client.checkpoint("risk-monitor");
  assert.equal(risk.tier, "core");
  assert.match(risk.digest, /^[0-9a-f]{64}$/);
  assert.equal(checkpoint.sequence, 2);
  assert.match(checkpoint.root, /^[0-9a-f]{64}$/);
});

test("typed client exposes structured command failures", () => {
  ensureBuilt();
  const client = new ArgentClient(binary);
  assert.throws(
    () => client.scenario("unknown"),
    (error: unknown) => error instanceof ArgentClientError && error.exitCode !== 0,
  );
});
