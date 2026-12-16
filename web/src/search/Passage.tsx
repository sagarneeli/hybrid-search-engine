import { Fragment, type ReactNode } from "react";
import type { Highlight, Term } from "../api";
import { blocks, excerpt, marks, type Block } from "./text";

interface Props { text: string; terms: Term[]; whole: boolean; highlight?: Highlight }

/** Shows a passage, or its best part, with matched words marked. */
export function Passage({ text, terms, whole, highlight }: Props) {
  const found = marks(text, terms);
  const shown = whole ? blocks(text)
    : highlight ? blocks(text).filter((b) => b.start < highlight.end && b.end > highlight.start)
    : excerpt(text, terms);

  const words = (start: number, end: number): ReactNode[] => {
    const out: ReactNode[] = [];
    let at = start;
    for (const [from, to] of found) {
      if (from < start || to > end) continue;
      out.push(<Fragment key={from}>{text.slice(at, from)}<mark>{text.slice(from, to)}</mark></Fragment>);
      at = to;
    }
    out.push(text.slice(at, end));
    return out;
  };
  const inner = (b: Block) => {
    if (!highlight || highlight.start >= b.end || highlight.end <= b.start) return words(b.start, b.end);
    const from = Math.max(b.start, highlight.start), to = Math.min(b.end, highlight.end);
    return <>{words(b.start, from)}<span className="key-sentence" data-testid="key-sentence">{words(from, to)}</span>{words(to, b.end)}</>;
  };
  return (
    <div className="passage">
      {shown.map((b) => b.kind === "code"
        ? <pre key={b.start} tabIndex={0} aria-label="Code"><code>{inner(b)}</code></pre>
        : <p key={b.start}>{b.start > 0 && text[b.start - 1] !== "\n" && "… "}{inner(b)}{b.end < text.length && text[b.end] !== "\n" && " …"}</p>)}
    </div>
  );
}
