import { sites } from "../sites";

/** What the server sends while a crawl runs. */
export interface CrawlEvent {
  seq: number;
  type: "queued" | "waiting" | "fetching" | "page" | "skipped" | "repeat" | "finished";
  worker?: number;
  url?: string;
  from?: string;
  title?: string;
  reason?: string;
  waitMs?: number;
  place?: number;
}
export interface Page { url: string; title: string; from?: string; site: string }
export interface Worker { doing: "waiting" | "fetching"; url: string; waitMs: number; seq: number }
export interface Crawl {
  seq: number;
  phase: "starting" | "queued" | "running" | "finished";
  place: number;
  workers: Record<number, Worker>;
  pages: Page[];
  passed: { url: string; reason: string }[];
  repeats: number;
  skipped: number;
  waitedMs: number;
  reason: string;
}

export const begin: Crawl = {
  seq: 0, phase: "starting", place: 0, workers: {}, pages: [], passed: [], repeats: 0, skipped: 0, waitedMs: 0, reason: "",
};

const hosts = new Map(sites.map((s) => [new URL(s.starts[0]!.url).host, s.id]));
export const siteOf = (url: string) => hosts.get(new URL(url).host) ?? new URL(url).host;

/** Adds one event. Events that were already seen, as after a reconnect, change nothing. */
export function apply(c: Crawl, e: CrawlEvent): Crawl {
  if (e.seq <= c.seq) return c;
  const next: Crawl = { ...c, seq: e.seq };
  if (e.type === "queued") return { ...next, phase: "queued", place: e.place ?? 0 };
  if (e.type === "finished") return { ...next, phase: "finished", workers: {}, reason: e.reason ?? "" };

  next.phase = "running";
  const worker = e.worker ?? 0, url = e.url ?? "", waitMs = e.waitMs ?? 0;
  if (e.type === "waiting" || e.type === "fetching") {
    next.workers = { ...c.workers, [worker]: { doing: e.type, url, waitMs, seq: e.seq } };
    next.waitedMs += waitMs;
    return next;
  }
  const { [worker]: _, ...others } = c.workers;
  next.workers = others;
  if (e.type === "page") next.pages = [...c.pages, { url, title: e.title || url, from: e.from, site: siteOf(url) }];
  else {
    next[e.type === "repeat" ? "repeats" : "skipped"]++;
    next.passed = [...c.passed, { url, reason: e.reason ?? "" }];
  }
  return next;
}
