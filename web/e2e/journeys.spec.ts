import { expect, results, sound, test } from "./helpers";

test("from the index to an explanation whose parts add up", async ({ page }) => {
  await page.goto("/");
  await sound(page);
  await page.getByRole("link", { name: /memory limits for pods/ }).click();
  await expect(results(page).getByRole("listitem").first()).toBeVisible();
  if (!(await page.getByRole("region", { name: /ranks first/ }).isVisible())) await page.getByRole("button", { name: /why this rank/i }).first().click();
  const why = page.getByRole("region", { name: /ranks first/ });
  const number = async (id: string) => Number(await why.getByTestId(id).textContent());
  expect(await number("keyword-share") + await number("meaning-share")).toBeCloseTo(await number("total"), 4);
  await sound(page);
});

test("changing the mode says what moved, and Back returns", async ({ page }) => {
  await page.goto("/?q=how+to+back+up+a+database");
  await expect(results(page)).toBeVisible();
  const before = await results(page).getByRole("heading").allTextContents();
  await page.getByRole("radio", { name: "Keyword" }).check();
  await expect(page.getByText(/compared with combined search/)).toBeVisible();
  await expect(page).toHaveURL(/mode=keyword/);
  await page.goBack();
  await expect.poll(() => results(page).getByRole("heading").allTextContents()).toEqual(before);
});

test("choosing a site keeps only its pages", async ({ page }) => {
  await page.goto("/?q=index");
  await page.getByRole("combobox", { name: "Site" }).selectOption("postgresql");
  await expect(page).toHaveURL(/site=postgresql/);
  await expect.poll(async () => new Set(await results(page).locator(".where b").allTextContents())).toEqual(new Set(["PostgreSQL"]));
});

test("an answer cites its sources, and a citation leads to one", async ({ page }) => {
  await page.goto("/?q=how+do+I+detect+data+races");
  await page.getByRole("button", { name: "Answer with AI" }).click();
  const answer = page.getByRole("region", { name: "AI answer" });
  await expect(answer).toContainText("The second passage adds to it");
  await expect(answer).toContainText("Check the sources");
  await sound(page);
  await answer.getByRole("button", { name: /^Source 2/ }).click();
  await expect(results(page).getByRole("heading").nth(1)).toBeFocused();
});

test("an invented number never stays on the page", async ({ page }) => {
  await page.goto("/?q=invented+memory+limit");
  await page.getByRole("button", { name: "Answer with AI" }).click();
  await expect(page.getByText(/could not be matched to its source/)).toBeVisible();
  await expect(page.getByText("987654")).toHaveCount(0);
  await expect(page.getByTestId("key-sentence").first()).toBeVisible();
});

test("watch a crawl, then search its pages", async ({ page }) => {
  await page.goto("/crawl");
  await sound(page);
  await page.getByRole("button", { name: "Start the crawl" }).click();
  await expect(page.getByRole("heading", { name: /Finished/ })).toBeVisible({ timeout: 50_000 });
  await expect(page.getByRole("region", { name: "Pages read" }).getByRole("link")).toHaveCount(30);
  await expect(page.getByRole("img", { name: /Map of 30 pages/ })).toBeVisible();
  await sound(page);
  await page.getByRole("button", { name: "Search these pages" }).click();
  await page.getByRole("searchbox").fill("compass");
  await page.keyboard.press("Enter");
  await expect(results(page).getByRole("link").first()).toHaveAttribute("href", /^http:\/\/site:8000/);
});

test.describe("a slow crawl", () => {
  // Fetched pages are kept for an hour, so each run starts somewhere else.
  test.use({ seed: `http://site:8000/steady/${Math.floor(Math.random() * 40)}` });

  test("stops when asked", async ({ page }) => {
  await page.goto("/crawl");
  await page.getByRole("button", { name: "Start the crawl" }).click();
  await page.getByRole("button", { name: "Stop" }).click();
  await expect(page.getByRole("heading", { name: "Finished: the crawl was stopped" })).toBeVisible();
  });
});

test("the quality page leads to a question that combined search loses", async ({ page }) => {
  await page.goto("/quality");
  await sound(page);
  await page.getByRole("table").getByRole("link").first().click();
  await expect(results(page)).toBeVisible();
});

test("the theme choice lasts", async ({ page, colorScheme }) => {
  const other = colorScheme === "dark" ? "light" : "dark";
  await page.goto("/");
  await page.getByRole("button", { name: `Use the ${other} theme` }).click();
  await page.reload();
  await expect(page.locator("html")).toHaveAttribute("data-theme", other);
  await sound(page);
});

test("search and explain with the keyboard only", async ({ page }) => {
  await page.goto("/");
  const reach = async (name: RegExp) => {
    for (let i = 0; i < 60; i++) {
      await page.keyboard.press("Tab");
      if (name.test(await page.evaluate(() => document.activeElement?.getAttribute("aria-label") ?? document.activeElement?.textContent ?? ""))) return;
    }
    throw new Error(`Tab never reached ${name}`);
  };
  await reach(/search the documentation/i);
  await page.keyboard.type("readiness probe");
  await page.keyboard.press("Enter");
  await expect(results(page)).toBeVisible();
  await reach(/why this rank/i);
  await reach(/why this rank/i);
  await page.keyboard.press("Enter");
  await expect(page.getByRole("region", { name: /ranks second/ })).toBeVisible();
});
