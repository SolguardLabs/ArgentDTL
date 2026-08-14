import { existsSync, mkdirSync } from "node:fs";
import { join, resolve } from "node:path";
import { fileURLToPath } from "node:url";
import { spawnSync } from "node:child_process";

const root = resolve(fileURLToPath(new URL("..", import.meta.url)));
const outDir = join(root, "bin");
const exeName = process.platform === "win32" ? "argentdtl.exe" : "argentdtl";
const output = join(outDir, exeName);

function run(command, args, options = {}) {
  return spawnSync(command, args, {
    cwd: root,
    encoding: "utf8",
    stdio: options.stdio ?? "pipe",
    shell: false,
  });
}

function commandExists(command) {
  if (process.platform === "win32") {
    return run("where.exe", [command]).status === 0;
  }
  return (
    spawnSync("sh", ["-c", `command -v "${command.replaceAll('"', '\\"')}"`], {
      cwd: root,
      encoding: "utf8",
      stdio: "pipe",
    }).status === 0
  );
}

if (!commandExists("go")) {
  console.error("Go was not found in PATH. Install Go 1.22+ to build ArgentDTL.");
  process.exit(1);
}

mkdirSync(outDir, { recursive: true });

const result = run("go", ["build", "-o", output, "./cmd/argentdtl"], { stdio: "inherit" });
if (result.status !== 0) {
  process.exit(result.status ?? 1);
}

if (!existsSync(output)) {
  console.error(`build finished but binary was not produced: ${output}`);
  process.exit(1);
}

console.log(output);
