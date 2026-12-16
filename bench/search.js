// Search speed, first alone and then while a crawl runs. Start the containers with test/compose.yml first.
// docker run --rm -v "$PWD:/repo:ro" -w /repo -e API_URL=http://host.docker.internal:8080 grafana/k6 run bench/search.js
import http from "k6/http";
import { check } from "k6";
import { Trend } from "k6/metrics";

const API = __ENV.API_URL || "http://localhost:8080";
const CRAWL = __ENV.CRAWL_SEED === undefined ? "http://site:8000/steady/0" : __ENV.CRAWL_SEED;
const questions = JSON.parse(open("../eval/questions.json")).map((q) => q.text);

const alone = new Trend("search_alone_ms", true);
const crawling = new Trend("search_while_crawling_ms", true);
const cpu = new Trend("search_compute_ms", true);

const one = (exec, startTime) => ({ executor: "constant-vus", vus: 1, duration: "25s", startTime, exec });
export const options = {
  scenarios: { alone: one("searchAlone", "0s"), crawling: one("searchWhileCrawling", "26s") },
  summaryTrendStats: ["count", "p(50)", "p(95)", "p(99)", "max"],
  thresholds: { search_alone_ms: ["p(95)<100"], search_while_crawling_ms: ["p(95)<100"], checks: ["rate==1"] },
};

// Each request is a new visitor, so the limit of searches per visitor does not stop the test.
const visitor = () => ({ "x-test-visitor": `10.${__VU}.${Math.floor(__ITER / 256) % 256}.${__ITER % 256}` });

function search(trend) {
  const q = questions[(__ITER * 37) % questions.length];
  const reply = http.get(`${API}/v1/search?q=${encodeURIComponent(q)}`, { headers: visitor(), tags: { name: "search" } });
  if (!check(reply, { "status is 200": (r) => r.status === 200 })) return;
  trend.add(reply.timings.waiting);
  const parts = [...reply.headers["Server-Timing"].matchAll(/dur=([\d.]+)/g)];
  cpu.add(parts.reduce((sum, p) => sum + Number(p[1]), 0));
}

export const searchAlone = () => search(alone);
export function searchWhileCrawling() {
  if (__ITER === 0) {
    const reply = http.post(`${API}/v1/crawls`, JSON.stringify({ seeds: [CRAWL] }), { headers: visitor() });
    check(reply, { "the crawl started": (r) => r.status === 202 });
  }
  search(crawling);
}
