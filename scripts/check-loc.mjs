import { readdirSync, readFileSync, statSync } from "node:fs";
import { join, resolve } from "node:path";
import { fileURLToPath } from "node:url";

const root = resolve(fileURLToPath(new URL("..", import.meta.url)));
const src = join(root, "src");
const min = 4000;
const max = 6000;

function walk(dir) {
  const files = [];
  for (const entry of readdirSync(dir)) {
    const full = join(dir, entry);
    const stat = statSync(full);
    if (stat.isDirectory()) {
      files.push(...walk(full));
    } else if (full.endsWith(".go")) {
      files.push(full);
    }
  }
  return files;
}

const files = walk(src);
const loc = files
  .map(
    (file) =>
      readFileSync(file, "utf8")
        .split(/\r?\n/)
        .filter((line) => line.trim()).length,
  )
  .reduce((sum, value) => sum + value, 0);

console.log(`src LOC: ${loc}`);

if (loc < min || loc > max) {
  console.error(`Expected src/ to contain ${min}-${max} non-empty LOC.`);
  process.exit(1);
}
