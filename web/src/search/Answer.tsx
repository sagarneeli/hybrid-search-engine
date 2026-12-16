import { Sparkles } from "lucide-react";
import { useEffect, useRef, useState, type ReactNode } from "react";
import { answer, Problem, type Highlight, type Result } from "../api";
import type { Address } from "../state/address";

const reasons: Record<string, string> = {
  no_key: "AI answers are switched off on this server.",
  daily_limit: "Today's free AI answers are used up. They start again at midnight UTC.",
  rate_limited: "The free AI model is busy right now.",
  slow: "The AI model took too long to answer.",
  unsupported: "A sentence could not be matched to its source, so the AI text was removed.",
  not_found: "The AI model found no answer in these passages.",
};
const unavailable = "The AI model is not available right now.";

interface Props {
  query: Pick<Address, "q" | "mode" | "site" | "crawl">;
  results: Result[];
  setHighlights(list: Highlight[]): void;
  goTo(index: number): void;
}

/** Asks only when the visitor presses the button. The server checks each sentence before it arrives here. */
export function Answer({ query, results, setHighlights, goTo }: Props) {
  const [state, setState] = useState<"idle" | "asking" | "done">("idle");
  const [sentences, setSentences] = useState<string[]>([]);
  const [notice, setNotice] = useState("");
  const call = useRef<AbortController>(null);
  useEffect(() => () => call.current?.abort(), []);

  async function ask() {
    const { signal } = (call.current = new AbortController());
    setState("asking");
    setNotice("");
    setHighlights([]);
    try {
      for await (const e of answer(query, signal)) {
        if (signal.aborted) return;
        if (e.type === "sentence") setSentences((all) => [...all, e.text]);
        if (e.type === "reset") setSentences([]);
        if (e.type === "done") {
          if (e.source === "passages") setNotice(`${reasons[e.reason ?? ""] ?? unavailable} The sentences that fit best are marked below.`);
          setHighlights(e.highlights ?? []);
          setState("done");
          return;
        }
      }
      throw new Problem("offline", "The connection was lost before the answer was complete.");
    } catch (error) {
      if (signal.aborted) return;
      setSentences([]);
      setNotice(error instanceof Problem ? error.message : unavailable);
      setState("done");
    }
  }

  if (state === "idle") {
    return (
      <div className="answer ask">
        <button type="button" className="primary" onClick={ask}><Sparkles aria-hidden size={16} /> Answer with AI</button>
        <p>Sends your question and the first {Math.min(6, results.length)} passages to a free AI model. Leave out personal details.</p>
      </div>
    );
  }
  return (
    <section className="answer" aria-label="AI answer" aria-busy={state === "asking"}>
      <div aria-live="polite">
        {sentences.length > 0 && <p className="said">{sentences.map((s, i) => <span key={i}><Sentence text={s} results={results} goTo={goTo} /> </span>)}</p>}
        {state === "asking" && <p className="wait">{sentences.length ? "Checking the next sentence…" : "Reading the passages…"}</p>}
        {notice && <p>{notice}</p>}
      </div>
      {state === "done" && sentences.length > 0 && (
        <p className="note">Written by AI. Its numbers and most code words were checked against the sources it names, but it can still misread them. Check the sources.</p>
      )}
      {state === "done" && sentences.length === 0 && <button type="button" className="link" onClick={ask}>Ask again</button>}
    </section>
  );
}

function Sentence({ text, results, goTo }: { text: string; results: Result[]; goTo(index: number): void }) {
  return <>{text.split(/(\[[\d,\s]+\]|`[^`]+`)/).map((part, i): ReactNode => {
    if (part.startsWith("`")) return <code key={i}>{part.slice(1, -1)}</code>;
    if (!/^\[[\d,\s]+\]$/.test(part)) return part;
    return part.slice(1, -1).split(",").map(Number).map((n) => (
      <button key={`${i}-${n}`} type="button" className="cite" aria-label={`Source ${n}: ${results[n - 1]?.title ?? ""}`} onClick={() => goTo(n - 1)}>{n}</button>
    ));
  })}</>;
}
