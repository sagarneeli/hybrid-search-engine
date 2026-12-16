import { expect, test } from "vitest";
import { format, parse } from "./address";

test("an address restores the same search", () => {
  const address = "/?q=pod+memory&mode=keyword&site=kubernetes";
  expect(parse(address)).toEqual({ view: "search", q: "pod memory", mode: "keyword", site: "kubernetes", crawl: "" });
  expect(format(parse(address))).toBe(address);
});

test("defaults stay out of the address, and nonsense becomes a default", () => {
  expect(format({ view: "search", q: "a&b", mode: "hybrid", site: "", crawl: "" })).toBe("/?q=a%26b");
  expect(parse("/?mode=magic&site=example")).toEqual({ view: "search", q: "", mode: "hybrid", site: "", crawl: "" });
  expect(parse("/crawl").view).toBe("crawl");
  expect(parse("/quality/").view).toBe("quality");
  expect(parse("/nothing/here").view).toBe("missing");
});
