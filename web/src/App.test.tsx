import { act, render, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { beforeEach, expect, test, vi } from "vitest";
import { App } from "./App";
import { json, result, stream } from "./test/data";

const calls: URL[] = [];
let search: (url: URL) => Response | Promise<Response>;
let answer: () => Response | Promise<Response>;

beforeEach(() => {
  calls.length = 0;
  search = () => json({ mode: "hybrid", results: [1, 2, 3].map((n) => result(n)) });
  answer = () => { throw new Error("not expected"); };
  vi.stubGlobal("fetch", async (input: string) => {
    const url = new URL(input, "http://localhost");
    calls.push(url);
    return url.pathname === "/v1/answer" ? answer() : search(url);
  });
});

const open = (address: string) => {
  history.replaceState(null, "", address);
  render(<App />);
  return userEvent.setup();
};
const list = () => screen.findByRole("list", { name: "Results" });
const titles = async () => within(await list()).getAllByRole("heading").map((h) => h.textContent);

test("an address restores the view, and Back works", async () => {
  const user = open("/?q=pod+memory&mode=keyword&site=kubernetes");
  await list();
  expect(screen.getByRole("searchbox")).toHaveProperty("value", "pod memory");
  expect(screen.getByRole("radio", { name: "Keyword" })).toHaveProperty("checked", true);
  expect(screen.getByRole("combobox", { name: "Site" })).toHaveProperty("value", "kubernetes");
  expect(Object.fromEntries(calls[0]!.searchParams)).toEqual({ q: "pod memory", mode: "keyword", site: "kubernetes" });

  await user.click(screen.getByRole("radio", { name: "Meaning" }));
  expect(location.search).toBe("?q=pod+memory&mode=meaning&site=kubernetes");
  act(() => history.back());
  await waitFor(() => expect(screen.getByRole("radio", { name: "Keyword" })).toHaveProperty("checked", true));
});

test("the parts of a score add up to the score shown", async () => {
  const user = open("/?q=memory+limit");
  await user.click(within(await list()).getAllByRole("button", { name: /why this rank/i })[0]!);
  const why = screen.getByRole("region", { name: /why page 1 ranks first/i });
  const value = (name: string) => Number(within(why).getByTestId(name).textContent);
  expect(value("keyword-share") + value("meaning-share")).toBeCloseTo(value("total"), 10);
  const words = within(why).getAllByTestId("word").reduce((sum, e) => sum + Number(e.textContent), 0);
  expect(words).toBeCloseTo(value("keyword-score"), 10);
});

test("changing mode shows how far each result moved", async () => {
  const user = open("/?q=memory");
  await list();
  search = () => json({ mode: "keyword", results: [3, 1, 4].map((n) => result(n)) });
  await user.click(screen.getByRole("radio", { name: "Keyword" }));
  await waitFor(async () => expect(await titles()).toEqual(["Page 3", "Page 1", "Page 4"]));
  const items = within(await list()).getAllByRole("listitem").filter((i) => within(i).queryByRole("heading"));
  expect(items[0]!.textContent).toContain("Up 2");
  expect(items[1]!.textContent).toContain("Down 1");
  expect(items[2]!.textContent).toContain("New here");
  expect(screen.getByText(/compared with combined/i)).toBeTruthy();
});

test("a citation moves focus to its passage", async () => {
  answer = () => stream(["sources", { results: [] }], ["sentence", { text: "Memory is limited with `512Mi` [2]." }], ["done", { source: "model" }]);
  const user = open("/?q=memory");
  await list();
  expect(calls.some((c) => c.pathname === "/v1/answer")).toBe(false);
  await user.click(screen.getByRole("button", { name: "Answer with AI" }));
  await user.click(await screen.findByRole("button", { name: /source 2: page 2/i }));
  expect(document.activeElement?.textContent).toContain("Page 2");
  expect(screen.getByText("512Mi").tagName).toBe("CODE");
  expect(screen.getByText(/check the sources/i)).toBeTruthy();
});

test("a reset removes AI text, says why and marks the best sentence", async () => {
  answer = () => stream(["sentence", { text: "A claim [1]." }], ["reset", { reason: "unsupported" }],
    ["done", { source: "passages", reason: "unsupported", highlights: [{ passage: 0, start: 0, end: 20 }] }]);
  const user = open("/?q=memory");
  await list();
  await user.click(screen.getByRole("button", { name: "Answer with AI" }));
  expect(await screen.findByText(/could not be matched to its source/i)).toBeTruthy();
  expect(screen.queryByText(/A claim/)).toBeNull();
  expect(screen.getByTestId("key-sentence").textContent).toBe("Passage 1 says that ");
});

test("saved examples fill the wait while the server wakes", async () => {
  let reply = (_: Response) => {};
  search = () => new Promise((done) => { reply = done; });
  const user = open("/");
  await user.click(screen.getByRole("link", { name: /data races/i }));
  expect(await screen.findByText(/server is starting/i, {}, { timeout: 4000 })).toBeTruthy();
  expect(await screen.findByText(/saved on/i)).toBeTruthy();
  expect((await titles()).length).toBe(5);
  expect(screen.queryByRole("button", { name: "Answer with AI" })).toBeNull();
  await act(async () => reply(json({ mode: "hybrid", results: [result(9)] })));
  await waitFor(async () => expect(await titles()).toEqual(["Page 9"]));
  expect(screen.queryByText(/server is starting/i)).toBeNull();
}, 10_000);

test("a typed question offers the index while the server wakes", async () => {
  search = () => new Promise(() => {});
  const user = open("/?q=something+nobody+saved&mode=keyword&site=go");
  expect(await screen.findByText(/pick an example/i, {}, { timeout: 4000 })).toBeTruthy();
  await user.click(screen.getByRole("link", { name: /data races/i }));
  expect(location.search).toBe("?q=how+do+I+detect+data+races");
  expect(await screen.findByText(/saved on/i, {}, { timeout: 4000 })).toBeTruthy();
}, 10_000);

test.each([
  ["no results", () => json({ mode: "hybrid", results: [] }), /nothing found/i],
  ["limit", () => json({ error: { code: "too_many_searches", message: "You have searched a lot." } }, 429, { "Retry-After": "20" }), /searched a lot.*20 seconds/i],
  ["offline", () => { throw new TypeError("Failed to fetch"); }, /could not reach the server/i],
  ["expired crawl", () => json({ error: { code: "crawl_unknown", message: "This crawl is over." } }, 404), /this crawl is over/i],
])("%s has its own message", async (_, reply, message) => {
  search = reply;
  open("/?q=zzz");
  expect(await screen.findByText(message)).toBeTruthy();
});

test("keyword mode without a match suggests another mode", async () => {
  search = () => json({ mode: "keyword", results: [] });
  const user = open("/?q=zzz&mode=keyword");
  await screen.findByText(/no page contains these words/i);
  await user.click(screen.getByRole("button", { name: /try meaning/i }));
  expect(location.search).toContain("mode=meaning");
});

test("an unknown address says so", () => {
  open("/nothing");
  expect(screen.getByRole("heading", { name: /no such page/i })).toBeTruthy();
});
