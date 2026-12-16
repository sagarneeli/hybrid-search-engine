/** Rounds each part, then adds the rounded parts, so the sum on the page is right. */
export function addUp(values: number[], digits: number) {
  const parts = values.map((v) => v.toFixed(digits));
  return { parts, total: parts.reduce((sum, p) => sum + Number(p), 0).toFixed(digits) };
}

/** How many places each page rose since the earlier list. */
export const moves = (before: string[], now: string[]): (number | "new")[] =>
  now.map((url, i) => (before.includes(url) ? before.indexOf(url) - i : "new"));
