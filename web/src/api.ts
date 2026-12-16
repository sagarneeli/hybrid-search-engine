import type { Address } from "./state/address";

export interface Section { passage: number; headings: string[] }
export interface Term { text: string; score: number }
export interface Result extends Section {
  url: string;
  title: string;
  site: string;
  license: string;
  text: string;
  score: number;
  keyword?: Section & { rank: number; score: number; rrf?: number; terms: Term[] };
  meaning?: Section & { rank: number; score: number; rrf?: number };
}
/** Start and end count UTF-16 units of the passage's text. */
export interface Highlight { passage: number; start: number; end: number }
export type AnswerEvent =
  | { type: "sources" }
  | { type: "sentence"; text: string }
  | { type: "reset"; reason: string }
  | { type: "done"; source: "model" | "passages"; reason?: string; model?: string; highlights?: Highlight[] };

export const base: string = import.meta.env.VITE_API_URL ?? "";

export class Problem extends Error {
  constructor(readonly code: string, message: string, readonly wait = 0) { super(message); }
}

export async function request(path: string, init?: RequestInit): Promise<Response> {
  let response: Response;
  try {
    response = await fetch(base + path, init);
  } catch (error) {
    if (init?.signal?.aborted) throw error;
    throw new Problem("offline", "Could not reach the server. Check your connection and try again.");
  }
  if (response.ok) return response;
  const body = await response.json().catch(() => null) as { error?: { code: string; message: string } } | null;
  throw new Problem(body?.error?.code ?? "server", body?.error?.message ?? "The server had a problem. Please try again.",
    Number(response.headers.get("Retry-After")) || 0);
}

/** "in 7 minutes" reads better than "in 420 seconds". */
export const after = (seconds: number) =>
  seconds <= 0 ? "" : ` Try again in ${seconds < 100 ? `${seconds} seconds` : `${Math.ceil(seconds / 60)} minutes`}.`;

type Query = Pick<Address, "q" | "mode" | "site" | "crawl">;

export async function search({ q, mode, site, crawl }: Query, signal: AbortSignal): Promise<Result[]> {
  const query = new URLSearchParams({ q, mode });
  if (site) query.set("site", site);
  if (crawl) query.set("crawl", crawl);
  const body = await (await request(`/v1/search?${query}`, { signal })).json() as { results: Result[] };
  return body.results;
}

export async function* answer({ q, ...rest }: Query, signal: AbortSignal): AsyncGenerator<AnswerEvent> {
  const response = await request("/v1/answer", { method: "POST", body: JSON.stringify({ question: q, ...rest }), signal });
  for await (const { event, data } of events(response)) yield { type: event, ...JSON.parse(data) } as AnswerEvent;
}

/** Reads server-sent events from a reply. EventSource cannot send a question in the body. */
async function* events(response: Response) {
  const reader = response.body!.getReader();
  const decoder = new TextDecoder();
  let text = "";
  for (;;) {
    const { done, value } = await reader.read();
    if (done) return;
    text += decoder.decode(value, { stream: true });
    for (let end = text.indexOf("\n\n"); end >= 0; end = text.indexOf("\n\n")) {
      const field = (name: string) => text.slice(0, end).split("\n").find((l) => l.startsWith(`${name}: `))?.slice(name.length + 2);
      const event = field("event"), data = field("data");
      text = text.slice(end + 2);
      if (event && data) yield { event, data };
    }
  }
}
