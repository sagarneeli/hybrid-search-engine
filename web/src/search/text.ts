import type { Term } from "../api";

export interface Block { kind: "text" | "code"; start: number; end: number }
export type Range = [start: number, end: number];

/** Splits a passage into lines of text and fenced code. Positions refer to the original text. */
export function blocks(text: string): Block[] {
  const out: Block[] = [];
  let at = 0, code = -1;
  for (const line of text.split("\n")) {
    const end = at + line.length;
    if (line.startsWith("```")) {
      if (code >= 0 && at - 1 > code) out.push({ kind: "code", start: code, end: at - 1 });
      code = code >= 0 ? -1 : end + 1;
    } else if (code < 0 && line.trim()) out.push({ kind: "text", start: at, end });
    at = end + 1;
  }
  if (code >= 0 && code < text.length) out.push({ kind: "code", start: code, end: text.length });
  return out;
}

// ponytail: a light version of the server's word endings. It only decides what to mark, never the ranking.
const stem = (word: string) => word.toLowerCase().replace(/(ing|ed|es|s|e)$/, "");

/** Finds the words that earned a keyword score. Words that earned almost nothing are left out. */
export function marks(text: string, terms: Term[]): Range[] {
  const most = Math.max(...terms.map((t) => t.score));
  const wanted = new Set(terms.filter((t) => t.score > most * 0.15).map((t) => stem(t.text)));
  if (!wanted.size) return [];
  return [...text.matchAll(/[\p{L}\p{N}_]+(?:[.'-][\p{L}\p{N}_]+)*/gu)].flatMap((m): Range[] => {
    if (wanted.has(stem(m[0]))) return [[m.index, m.index + m[0].length]];
    // Parts of joined words, such as resources.limits.
    return [...m[0].matchAll(/[\p{L}\p{N}]+/gu)].filter((p) => p[0] !== m[0] && wanted.has(stem(p[0])))
      .map((p) => [m.index + p.index, m.index + p.index + p[0].length]);
  });
}

const longest = 320;

/** Picks the block with most marked words, and cuts it if it is long. */
export function excerpt(text: string, terms: Term[]): Block[] {
  const all = blocks(text);
  const found = marks(text, terms);
  const inside = (b: Block) => found.filter(([start]) => start >= b.start && start < b.end);
  const distinct = (b: Block) => new Set(inside(b).map(([s, e]) => stem(text.slice(s, e)))).size;
  // Prose reads better than code, so code needs a clear lead.
  const value = (b: Block) => distinct(b) - (b.kind === "code" ? 0.5 : 0);
  const best = all.reduce<Block | undefined>((a, b) => (a && value(a) >= value(b) ? a : b), undefined);
  if (!best) return [];
  if (best.end - best.start <= longest || best.kind === "code") return [best];
  const first = inside(best)[0]?.[0] ?? best.start;
  let start = first - best.start < longest / 2 ? best.start : text.indexOf(" ", first - longest / 3) + 1;
  if (best.end - start < longest) start = Math.max(best.start, text.indexOf(" ", best.end - longest) + 1);
  const end = best.end - start <= longest ? best.end : text.lastIndexOf(" ", start + longest);
  return [{ kind: "text", start, end }];
}
