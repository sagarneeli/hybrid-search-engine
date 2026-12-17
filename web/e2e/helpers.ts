import { AxeBuilder } from "@axe-core/playwright";
import { expect, test as base, type Page } from "@playwright/test";

/** Each test is its own visitor, so limits do not mix, and crawls go to the test website. */
export const test = base.extend<{ seed: string }>({
  seed: ["http://site:8000/manual/0", { option: true }],
  page: async ({ page, seed }, use) => {
    // LIVE=1 tests a real site as an ordinary visitor. Leave out the tests that need the test website.
    if (process.env.LIVE) return use(page);
    // The server only accepts real addresses here.
    const visitor = `10.${[0, 0, 0].map(() => Math.floor(Math.random() * 256)).join(".")}`;
    await page.route("**/v1/**", (route) => route.continue({ headers: { ...route.request().headers(), "x-test-visitor": visitor } }));
    await page.route("**/v1/crawls", (route) => route.continue({
      headers: { ...route.request().headers(), "x-test-visitor": visitor },
      postData: JSON.stringify({ seeds: [seed] }),
    }));
    const errors: string[] = [];
    page.on("pageerror", (e) => errors.push(String(e)));
    await use(page);
    expect(errors).toEqual([]);
  },
});
export { expect };

export const results = (page: Page) => page.getByRole("list", { name: "Results" });

export const problem = (status: number, code: string, message: string, headers = {}) =>
  // The real API exposes this too. Without it, a website on another address cannot read Retry-After.
  ({ status, headers: { "Access-Control-Expose-Headers": "Retry-After", ...headers }, contentType: "application/json", body: JSON.stringify({ error: { code, message } }) });

/** The page has no accessibility faults that axe can see, and nothing sticks out sideways. */
export async function sound(page: Page) {
  const { violations } = await new AxeBuilder({ page }).withTags(["wcag2a", "wcag2aa", "wcag21aa", "wcag22aa"]).analyze();
  expect(violations.map((v) => `${v.id}: ${v.nodes[0]?.target}`)).toEqual([]);
  expect(await page.evaluate(() => document.documentElement.scrollWidth - innerWidth)).toBeLessThanOrEqual(0);
}
