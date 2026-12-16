// Saves the first results of every index entry, for visitors who arrive while the server sleeps.
// Run it against a server that uses the released index: node scripts/examples.mjs http://localhost:8080
import { readFile, writeFile } from "node:fs/promises";

const api = process.argv[2] ?? "http://localhost:8080";
const at = (name) => new URL(`../src/search/${name}`, import.meta.url);
const results = {};
for (const { q } of JSON.parse(await readFile(at("entries.json"), "utf8"))) {
  const reply = await fetch(`${api}/v1/search?${new URLSearchParams({ q })}`);
  if (!reply.ok) throw new Error(`${q}: ${reply.status}`);
  results[q] = (await reply.json()).results.slice(0, 5);
}
await writeFile(at("saved.json"), JSON.stringify({ saved: new Date().toISOString().slice(0, 10), results }) + "\n");
