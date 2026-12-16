import { act, render, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { beforeEach, expect, test, vi } from "vitest";
import { App } from "../App";
import { json, result } from "../test/data";
import type { CrawlEvent } from "./state";

class Source extends EventTarget {
  static last: Source;
  static readonly CLOSED = 2;
  readyState = 1;
  constructor(readonly url: string) { super(); Source.last = this; }
  close() { this.readyState = 2; }
  send(e: CrawlEvent) { act(() => { this.dispatchEvent(new MessageEvent(e.type, { data: JSON.stringify(e) })); }); }
  fail(state: number) { this.readyState = state; act(() => { this.dispatchEvent(new Event("error")); }); }
}

const calls: [string, RequestInit | undefined][] = [];
let start: () => Response | Promise<Response>;
beforeEach(() => {
  calls.length = 0;
  start = () => json({ id: "ABC", place: 0 }, 202);
  vi.stubGlobal("EventSource", Source);
  vi.stubGlobal("fetch", async (url: string, init?: RequestInit) => {
    calls.push([url, init]);
    return url === "/v1/crawls" ? start() : url.startsWith("/v1/search") ? json({ mode: "hybrid", results: [result(1)] }) : new Response(null, { status: 204 });
  });
  history.replaceState(null, "", "/crawl");
});
const url = "https://go.dev/doc/gc-guide";

test("start, watch, then search only these pages", async () => {
  render(<App />);
  const user = userEvent.setup();
  await user.selectOptions(screen.getByRole("combobox", { name: "Go" }), "The garbage collector");
  await user.selectOptions(screen.getByRole("combobox", { name: "Rust" }), "Leave out");
  await user.click(screen.getByRole("button", { name: "Start the crawl" }));
  const { seeds } = JSON.parse(String(calls[0]![1]!.body)) as { seeds: string[] };
  expect(seeds).toHaveLength(4);
  expect(seeds).toContain(url);
  await waitFor(() => expect(location.search).toBe("?crawl=ABC"));
  expect(Source.last.url).toBe("/v1/crawls/ABC/events");

  Source.last.send({ seq: 1, type: "fetching", worker: 3, url });
  expect(screen.getByRole("list", { name: "Workers" }).textContent).toMatch(/3\s*reading.*gc-guide/i);
  Source.last.send({ seq: 2, type: "page", worker: 3, url, title: "A Guide to the Go Garbage Collector" });
  expect(within(screen.getByRole("region", { name: "Pages read" })).getByRole("link", { name: /garbage collector/i })).toHaveProperty("href", url);
  Source.last.send({ seq: 3, type: "finished", reason: "every page was read" });
  expect(screen.getByRole("heading", { level: 1, name: "Finished: every page was read" })).toBeTruthy();
  expect(Source.last.readyState).toBe(2);

  await user.click(screen.getByRole("button", { name: /search these pages/i }));
  expect(location.pathname + location.search).toBe("/?crawl=ABC");
  expect(screen.getByText(/only the pages of your crawl/i)).toBeTruthy();
  expect(screen.getByRole("heading", { level: 1 })).toBeTruthy();
  await user.type(screen.getByRole("searchbox"), "heap{Enter}");
  await screen.findByRole("list", { name: "Results" });
  expect(calls.at(-1)![0]).toBe("/v1/search?q=heap&mode=hybrid&crawl=ABC");
  await user.click(screen.getByRole("button", { name: /search all pages/i }));
  expect(location.search).toBe("?q=heap");
});

test("a lost connection says so, and an expired crawl explains itself", () => {
  history.replaceState(null, "", "/crawl?crawl=OLD");
  render(<App />);
  Source.last.send({ seq: 1, type: "fetching", worker: 1, url });
  Source.last.fail(0);
  expect(screen.getByText(/connection lost/i)).toBeTruthy();
  Source.last.send({ seq: 2, type: "page", worker: 1, url, title: "T" });
  expect(screen.queryByText(/connection lost/i)).toBeNull();
  Source.last.fail(2);
  expect(screen.getByText(/crawl is over.*30 minutes/i)).toBeTruthy();
});

test("waiting in line and stopping", async () => {
  history.replaceState(null, "", "/crawl?crawl=Q");
  render(<App />);
  Source.last.send({ seq: 1, type: "queued", place: 2 });
  expect(screen.getByRole("heading", { name: /2 crawls.*before yours/i })).toBeTruthy();
  await userEvent.click(screen.getByRole("button", { name: "Stop" }));
  expect(calls[0]).toMatchObject(["/v1/crawls/Q", { method: "DELETE" }]);
});

test("a second crawl too soon says when to come back", async () => {
  start = () => json({ error: { code: "crawl_too_soon", message: "You can start one crawl every 10 minutes." } }, 429, { "Retry-After": "420" });
  render(<App />);
  await userEvent.click(screen.getByRole("button", { name: "Start the crawl" }));
  expect(await screen.findByText(/one crawl every 10 minutes.*7 minutes/i)).toBeTruthy();
});

test("leaving while a crawl starts keeps the new page and stops the crawl", async () => {
  let answer = (_: Response) => {};
  start = () => new Promise<Response>((resolve) => { answer = resolve; });
  render(<App />);
  const user = userEvent.setup();
  await user.click(screen.getByRole("button", { name: "Start the crawl" }));
  await user.click(screen.getByRole("link", { name: "Search" }));
  await user.type(screen.getByRole("searchbox"), "goroutines{Enter}");
  await act(async () => answer(json({ id: "ABC", place: 0 }, 202)));
  await waitFor(() => expect(calls.at(-1)).toMatchObject(["/v1/crawls/ABC", { method: "DELETE" }]));
  expect(location.pathname + location.search).toBe("/?q=goroutines");
});
