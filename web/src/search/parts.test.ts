import { expect, test } from "vitest";
import { addUp, moves } from "./parts";
import { blocks, excerpt, marks } from "./text";

test("shown parts add up to the shown total", () => {
  const { parts, total } = addUp([1 / 62, 1 / 61, 0.00004], 4);
  expect(parts).toEqual(["0.0161", "0.0164", "0.0000"]);
  expect(total).toBe("0.0325");
});

test("moves compare a page's place in two lists", () => {
  expect(moves(["a", "b", "c"], ["c", "b", "d"])).toEqual([2, 0, "new"]);
});

test("words are marked whatever their ending, and only whole words", () => {
  const text = "Limits on memory are limited. Unlimited memoryQoS.";
  const marked = marks(text, [{ text: "limit", score: 5 }, { text: "memory", score: 6 }, { text: "on", score: 0.2 }]);
  expect(marked.map(([a, b]) => text.slice(a, b))).toEqual(["Limits", "memory", "limited"]);
});

test("code fences become code, and an excerpt starts at the best part", () => {
  const text = "Intro words.\n```\nkubectl top pod\n```\nThe memory limit is here.";
  const all = blocks(text);
  expect(all.map((b) => [b.kind, text.slice(b.start, b.end)])).toEqual([
    ["text", "Intro words."], ["code", "kubectl top pod"], ["text", "The memory limit is here."],
  ]);
  expect(excerpt(text, [{ text: "memory", score: 1 }])).toEqual([all[2]]);
  expect(excerpt(text, [])).toEqual([all[0]]);
});

test("a long passage is cut between words, around the match", () => {
  const text = `${"word ".repeat(200)}memory ${"more ".repeat(200)}`.trim();
  const [cut] = excerpt(text, [{ text: "memory", score: 1 }]);
  const shown = text.slice(cut!.start, cut!.end);
  expect(shown).toContain("memory");
  expect(shown.length).toBeLessThan(340);
  expect(shown).toMatch(/^word .* more$/);
});
