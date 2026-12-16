import { expect, problem, results, sound, test } from "./helpers";

const search = "**/v1/search?*";

test("a sleeping server: saved results first, then live ones", async ({ page }) => {
  let wake = () => {};
  const awake = new Promise<void>((done) => { wake = done; });
  await page.route(search, async (route) => { await awake; await route.fallback(); });
  await page.goto("/");
  await page.getByRole("link", { name: /data races/ }).click();
  await expect(page.getByText(/results saved on/)).toBeVisible();
  await expect(results(page).getByRole("heading")).toHaveCount(5);
  await sound(page);
  wake();
  await expect(page.getByText(/server is starting/)).toHaveCount(0);
  await expect(results(page).getByRole("heading")).toHaveCount(20);
});

for (const [name, reply, message] of [
  ["limit reached", problem(429, "too_many_searches", "You have searched a lot in a short time.", { "Retry-After": "20" }), /Try again in 20 seconds/],
  ["expired crawl", problem(404, "crawl_unknown", "This crawl is over. Its pages are kept for 30 minutes."), /crawl is over/],
  ["server fault", { status: 502, body: "bad gateway" }, /server had a problem/],
] as const) {
  test(`${name} has a message and a way on`, async ({ page }) => {
    await page.route(search, (route) => route.fulfill(reply), { times: 1 });
    await page.goto("/?q=pods");
    await expect(page.getByText(message)).toBeVisible();
    await sound(page);
    await page.getByRole("button", { name: "Try again" }).click();
    await expect(results(page)).toBeVisible();
  });
}

test("offline has a message", async ({ page }) => {
  await page.route(search, (route) => route.abort());
  await page.goto("/?q=pods");
  await expect(page.getByText(/Could not reach the server/)).toBeVisible();
});

test("keyword search that finds nothing suggests meaning search", async ({ page }) => {
  await page.goto("/?q=zzqxv&mode=keyword");
  await page.getByRole("button", { name: "Try meaning search" }).click();
  await expect(page).toHaveURL(/mode=meaning/);
});

test("without the AI model, the best sentences are marked", async ({ page }) => {
  await page.goto("/?q=unavailable+memory+limit");
  await page.getByRole("button", { name: "Answer with AI" }).click();
  await expect(page.getByText(/AI model is not available/)).toBeVisible();
  await expect(page.getByTestId("key-sentence").first()).toBeVisible();
});

test("a refused or busy crawl says why", async ({ page }) => {
  await page.route("**/v1/crawls", (route) => route.fulfill(problem(503, "crawl_busy", "Three crawls are waiting already.", { "Retry-After": "60" })));
  await page.goto("/crawl");
  await page.getByRole("button", { name: "Start the crawl" }).click();
  await expect(page.getByText(/Three crawls are waiting already. Try again in 60 seconds/)).toBeVisible();
});

test("a crawl in the queue, a lost connection, and no page twice", async ({ page }) => {
  const line = (seq: number, type: string, more = {}) => `id: ${seq}\nevent: ${type}\ndata: ${JSON.stringify({ seq, type, ...more })}\n\n`;
  const read = (seq: number) => line(seq, "page", { worker: 1, url: `https://go.dev/doc/${seq}`, title: `Page ${seq}` });
  let asked = 0;
  await page.route("**/v1/crawls/*/events", (route) => {
    const body = ++asked === 1 ? "retry: 1500\n\n" + line(1, "queued", { place: 2 }) + read(2) : read(2) + read(3) + line(4, "finished", { reason: "every page was read" });
    return route.fulfill({ contentType: "text/event-stream", body });
  });
  await page.goto("/crawl?crawl=TEST");
  await expect(page.getByText(/Connection lost/)).toBeVisible();
  await expect(page.getByRole("heading", { name: /Finished/ })).toBeVisible();
  await expect(page.getByText(/Connection lost/)).toHaveCount(0);
  await expect(page.getByRole("region", { name: "Pages read" }).getByRole("link")).toHaveCount(2);
  expect(asked).toBe(2);
});

test("an old crawl link explains itself", async ({ page }) => {
  await page.goto("/crawl?crawl=OLD");
  await expect(page.getByText(/crawl is over/)).toBeVisible();
  await sound(page);
  await page.getByRole("button", { name: "Start another crawl" }).click();
  await expect(page.getByRole("button", { name: "Start the crawl" })).toBeVisible();
});

test("an unknown page says so", async ({ page }) => {
  await page.goto("/nothing-here");
  await expect(page.getByRole("heading", { name: "There is no such page" })).toBeVisible();
  await sound(page);
});
