// Median of several mobile Lighthouse runs, because one run varies with machine load.
// node bench/lighthouse.mjs http://localhost:3000
import { execFileSync } from "node:child_process";

const url = process.argv[2] ?? "http://localhost:3000";
const runs = Number(process.env.RUNS ?? 5);
const floors = { performance: Number(process.env.MIN_PERFORMANCE ?? 90), accessibility: 95 };

const scores = { performance: [], accessibility: [] };
for (let i = 0; i < runs; i++) {
  const report = execFileSync(
    "npx",
    ["--yes", "lighthouse@13.8.0", url, "--output=json", "--quiet", "--only-categories=performance,accessibility", "--chrome-flags=--headless=new"],
    { encoding: "utf8", maxBuffer: 64 * 1024 * 1024 },
  );
  const { categories } = JSON.parse(report);
  for (const name in scores) scores[name].push(Math.round(categories[name].score * 100));
}
let failed = false;
for (const name in scores) {
  const sorted = scores[name].sort((a, b) => a - b);
  const median = sorted[Math.floor(runs / 2)];
  console.log(`${name}: median ${median} of ${sorted.join(", ")}, needs ${floors[name]}`);
  failed ||= median < floors[name];
}
process.exitCode = failed ? 1 : 0;
