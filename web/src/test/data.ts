import type { Result } from "../api";

export function result(n: number, more: Partial<Result> = {}): Result {
  return {
    passage: n, headings: ["Limits"], url: `https://go.dev/doc/${n}`, title: `Page ${n}`, site: "go", license: "CC BY 4.0",
    text: `Passage ${n} says that memory limits stop a container.`, score: 0.03252247488101534,
    keyword: { passage: n, headings: ["Limits"], rank: 2, score: 11.037, rrf: 1 / 62,
      terms: [{ text: "memory", score: 6.1234 }, { text: "limit", score: 4.9136 }] },
    meaning: { passage: n, headings: ["Limits"], rank: 1, score: 0.7123, rrf: 1 / 61 },
    ...more,
  };
}

export const json = (body: unknown, status = 200, headers: Record<string, string> = {}) =>
  new Response(JSON.stringify(body), { status, headers });

/** A stream of server-sent events, cut into small pieces as a network might. */
export function stream(...events: [string, unknown][]) {
  const text = events.map(([event, data]) => `event: ${event}\ndata: ${JSON.stringify(data)}\n\n`).join("");
  const bytes = new TextEncoder().encode(text);
  return new Response(new ReadableStream({
    start(c) {
      for (let i = 0; i < bytes.length; i += 7) c.enqueue(bytes.slice(i, i + 7));
      c.close();
    },
  }));
}
