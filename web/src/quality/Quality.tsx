import type { MouseEvent } from "react";
import results from "../../../eval/results.json";
import { format, type Address } from "../state/address";

const methods = [
  { id: "hybrid", name: "Combined", look: "hybrid" },
  { id: "keyword", name: "Keyword", look: "keyword" },
  { id: "meaning", name: "Meaning", look: "meaning" },
  { id: "all-MiniLM-L6-v2", name: "MiniLM", look: "other" },
].map((m) => ({ ...m, ndcg: results.methods.find((r) => r.method === m.id)! }));

const kinds = [
  ["exact", "Names and errors", "Such as “subprocess.run capture_output”."],
  ["plain", "Plain questions", "Asked in words the pages also use."],
  ["reworded", "Other words", "Asked without the words the pages use."],
] as const;

type Scored = { name: string; look: string; value: number; low?: number; high?: number };

function Scores({ name, note, rows }: { name: string; note: string; rows: Scored[] }) {
  return (
    <section>
      <h2>{name}</h2>
      <p>{note}</p>
      <ul aria-label={name}>
        {rows.map((r) => (
          <li key={r.name} className={r.look}>
            <span>{r.name}</span>
            <span className="track"><i className="bar" style={{ inlineSize: `${r.value * 100}%` }} /></span>
            <span className="value">{r.value.toFixed(2)}</span>
            {r.low !== undefined && <span className="range">likely between {r.low.toFixed(2)} and {r.high!.toFixed(2)}</span>}
          </li>
        ))}
      </ul>
    </section>
  );
}

export function Quality({ go }: { go(next: Partial<Address>): void }) {
  const open = (e: MouseEvent, q: string) => {
    if (e.metaKey || e.ctrlKey || e.shiftKey) return;
    e.preventDefault();
    go({ view: "search", q, mode: "hybrid", site: "", crawl: "" });
  };
  return (
    <main className="page">
      <h1>Combined search ties with keyword search here</h1>
      <p className="lead">
        Each method answered {results.questions} test questions and was scored once. A score of 1
        means the best pages came first every time. A score of 0 means they never reached the first ten.
      </p>
      <div className="scores">
        <Scores name="All questions" note="The ranges overlap, so the first places are a tie."
          rows={methods.map((m) => ({ ...m, value: m.ndcg.ndcg10.average, low: m.ndcg.ndcg10.low, high: m.ndcg.ndcg10.high }))} />
        {kinds.map(([kind, name, note]) => (
          <Scores key={kind} name={name} note={note} rows={methods.map((m) => ({ ...m, value: m.ndcg.ndcg10ByKind[kind] }))} />
        ))}
      </div>
      <div className="losses" tabIndex={0} role="region" aria-label="Losses">
        <table>
          <caption>Questions where combined search loses</caption>
          <thead><tr><th scope="col">Question</th><th scope="col">Keyword</th><th scope="col">Meaning</th><th scope="col">Combined</th></tr></thead>
          <tbody>
            {results.losses.map((l) => (
              <tr key={l.id}>
                <td><a href={format({ view: "search", q: l.text, mode: "hybrid", site: "", crawl: "" })} onClick={(e) => open(e, l.text)}>{l.text}</a></td>
                <td>{l.keyword.toFixed(2)}</td><td>{l.meaning.toFixed(2)}</td><td>{l.combined.toFixed(2)}</td>
              </tr>
            ))}
          </tbody>
        </table>
      </div>
      <section className="method-notes">
        <h2>How we measured</h2>
        <ul>
          <li>Settings were chosen on a separate set of questions. These {results.questions} were scored once, after that.</li>
          <li>The score is nDCG over the first ten pages, searching {results.passages.toLocaleString("en")} passages.</li>
          <li>MiniLM is a widely used, slower meaning model. It is here for comparison and is not part of this search engine.</li>
          <li>An AI assistant wrote the questions and chose the pages that answer them. No person has checked them.</li>
          <li>{results.questions} questions are few. Small differences between methods may be chance.</li>
        </ul>
      </section>
    </main>
  );
}
