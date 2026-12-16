import { ArrowDown, ArrowUp, ChevronDown, ExternalLink, Plus } from "lucide-react";
import { useState } from "react";
import type { Highlight, Result } from "../api";
import { siteName } from "../sites";
import type { Mode } from "../state/address";
import { Passage } from "./Passage";
import { Why } from "./Why";

interface Props {
  results: Result[];
  mode: Mode;
  moved?: (number | "new")[];
  highlights: Highlight[];
  /** The result whose score is taken apart, or -1. */
  open: number;
  setOpen(index: number): void;
  /** On a wide screen the explanation has its own column. */
  wide: boolean;
}

function Moved({ by }: { by: number | "new" }) {
  if (by === 0) return null;
  if (by === "new") return <span className="moved"><Plus aria-hidden size={14} /> New here</span>;
  return <span className="moved">{by > 0 ? <ArrowUp aria-hidden size={14} /> : <ArrowDown aria-hidden size={14} />} {by > 0 ? "Up" : "Down"} {Math.abs(by)}</span>;
}

export function Results({ results, mode, moved, highlights, open, setOpen, wide }: Props) {
  return (
    <ol className="results" aria-label="Results">
      {results.map((r, i) => (
        <Entry key={r.url} result={r} index={i} mode={mode} moved={moved?.[i]} highlight={highlights.find((h) => h.passage === i)}
          open={open === i} toggle={() => setOpen(open === i && !wide ? -1 : i)} wide={wide} />
      ))}
    </ol>
  );
}

interface EntryProps { result: Result; index: number; mode: Mode; moved?: number | "new"; highlight?: Highlight; open: boolean; toggle(): void; wide: boolean }

function Entry({ result: r, index, mode, moved, highlight, open, toggle, wide }: EntryProps) {
  const [whole, setWhole] = useState(false);
  // The icon stays with the last word, so it never sits alone on a line.
  const last = r.title.lastIndexOf(" ") + 1, start = r.title.slice(0, last), end = r.title.slice(last);
  return (
    <li className={open && wide ? "entry chosen" : "entry"}>
      <div className="entry-line">
        <h2 id={`result-${index + 1}`} tabIndex={-1}>
          <a href={r.url} target="_blank" rel="noreferrer">{start}<span className="end">{end}<ExternalLink aria-label="(opens in a new tab)" size={14} /></span></a>
        </h2>
        <span className="leader" aria-hidden />
        <button type="button" className="locators" aria-expanded={wide ? undefined : open} aria-pressed={wide ? open : undefined} onClick={toggle}>
          <span className="sr">Why this rank? </span>
          {mode !== "meaning" && <span className="keyword"><i className="swatch" /><span className="word">keyword </span>{r.keyword?.rank ?? "–"}</span>}
          {mode !== "keyword" && <span className="meaning"><i className="swatch" /><span className="word">meaning </span>{r.meaning?.rank ?? "–"}</span>}
          {!wide && <span className="ask-why" aria-hidden>Why?</span>}
          <ChevronDown aria-hidden size={16} />
        </button>
      </div>
      <p className="where">
        {moved !== undefined && <Moved by={moved} />}
        <b>{siteName(r.site)}</b>{r.headings.map((h) => <span key={h}>{h}</span>)}
      </p>
      <Passage text={r.text} terms={r.keyword?.passage === r.passage ? r.keyword.terms : []} whole={whole} highlight={highlight} />
      <p className="foot">
        <button type="button" className="link" aria-expanded={whole} onClick={() => setWhole(!whole)}>{whole ? "Show less" : "Show the whole passage"}</button>
        <span>{r.license}</span>
      </p>
      {open && !wide && <Why result={r} index={index} mode={mode} />}
    </li>
  );
}
