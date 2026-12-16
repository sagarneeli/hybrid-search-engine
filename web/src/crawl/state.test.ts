import { expect, test } from "vitest";
import { layout } from "./layout";
import { apply, begin, type CrawlEvent } from "./state";

const a = "https://go.dev/doc/a", b = "https://go.dev/doc/b", k = "https://kubernetes.io/docs/k";
const events: CrawlEvent[] = [
  { seq: 1, type: "fetching", worker: 1, url: a },
  { seq: 2, type: "fetching", worker: 2, url: k },
  { seq: 3, type: "page", worker: 1, url: a, title: "A" },
  { seq: 4, type: "waiting", worker: 1, url: b, waitMs: 950 },
  { seq: 5, type: "skipped", worker: 2, url: k, reason: "robots.txt does not allow this page" },
  { seq: 6, type: "repeat", worker: 1, url: b, from: a },
  { seq: 7, type: "finished", reason: "every page was read" },
];
const play = (list: CrawlEvent[]) => list.reduce(apply, begin);

test("events update workers and counts", () => {
  const half = play(events.slice(0, 4));
  expect(half.phase).toBe("running");
  expect(half.workers[1]).toMatchObject({ doing: "waiting", url: b, waitMs: 950 });
  expect(half.workers[2]).toMatchObject({ doing: "fetching", url: k });
  expect(half.pages).toEqual([{ url: a, title: "A", from: undefined, site: "go" }]);

  const end = play(events);
  expect(end.workers).toEqual({});
  expect(end.repeats).toBe(1);
  expect(end.skipped).toBe(1);
  expect(end).toMatchObject({ phase: "finished", reason: "every page was read" });
});

test("a reconnect that sends events again changes nothing", () => {
  expect(play([...events.slice(0, 5), ...events.slice(1)])).toEqual(play(events));
});

test("a queued crawl knows its place", () => {
  expect(play([{ seq: 1, type: "queued", place: 2 }, { seq: 2, type: "queued", place: 1 }])).toMatchObject({ phase: "queued", place: 1 });
});

test("the map settles, inside its frame and without overlaps", () => {
  const pages = Array.from({ length: 30 }, (_, i) => ({
    url: `u${i}`, title: "", site: ["go", "rust", "python", "kubernetes", "postgresql"][i % 5]!, from: i >= 5 ? `u${i - 5}` : undefined,
  }));
  const map = layout(720, 420);
  map.set(pages);
  let steps = 0;
  while (map.step() && steps < 1000) steps++;
  expect(steps).toBeLessThan(1000);
  for (const [i, p] of map.nodes.entries()) {
    expect(p.x > 0 && p.x < 720 && p.y > 0 && p.y < 420).toBe(true);
    for (const q of map.nodes.slice(i + 1)) expect(Math.hypot(p.x - q.x, p.y - q.y)).toBeGreaterThan(12);
  }
});
