import { spawnSync } from "node:child_process";
import { resolve } from "node:path";

export type RiskTier = "core" | "watch" | "restricted" | "critical";

export type ArgentRiskAssessment = {
  epoch: number;
  coverage_bps: number;
  shortfall: number;
  debt_concentration_bps: number;
  risk_score: number;
  tier: RiskTier;
  digest: string;
};

export type ArgentCheckpoint = {
  sequence: number;
  epoch: number;
  parent_root: string;
  state_digest: string;
  root: string;
};

export type ArgentScenario = {
  protocol: "ArgentDTL";
  version: string;
  schema: string;
  scenario: string;
  state_digest: string;
  risk: ArgentRiskAssessment;
  checkpoints: ArgentCheckpoint[];
  accounts: Array<Record<string, unknown>>;
  reserves: Array<Record<string, unknown>>;
  supply: Record<string, unknown>;
  governance: Record<string, unknown>;
  settlements: Array<Record<string, unknown>>;
  checks: Array<{ name: string; ok: boolean; detail: string }>;
};

export class ArgentClientError extends Error {
  readonly exitCode: number;
  readonly stderr: string;

  constructor(message: string, exitCode: number, stderr: string) {
    super(message);
    this.name = "ArgentClientError";
    this.exitCode = exitCode;
    this.stderr = stderr;
  }
}

export class ArgentClient {
  readonly executable: string;

  constructor(executable: string) {
    this.executable = resolve(executable);
  }

  version(): string {
    return this.invoke(["--version"]);
  }

  scenarios(): string[] {
    return this.invoke(["--list"])
      .split(/\r?\n/)
      .map((value) => value.trim())
      .filter(Boolean);
  }

  scenario(name: string): ArgentScenario {
    return this.invokeJSON<ArgentScenario>(["scenario", name, "--compact"]);
  }

  risk(name: string): ArgentRiskAssessment {
    return this.invokeJSON<ArgentRiskAssessment>(["risk", name, "--compact"]);
  }

  checkpoint(name: string): ArgentCheckpoint {
    return this.invokeJSON<ArgentCheckpoint>(["checkpoint", name, "--compact"]);
  }

  private invokeJSON<T>(args: string[]): T {
    return JSON.parse(this.invoke(args)) as T;
  }

  private invoke(args: string[]): string {
    const result = spawnSync(this.executable, args, {
      encoding: "utf8",
      stdio: "pipe",
      shell: false,
    });
    if (result.status !== 0) {
      const stderr = result.stderr.trim();
      throw new ArgentClientError(stderr || "Argent command failed", result.status ?? 1, stderr);
    }
    return result.stdout.trim();
  }
}
