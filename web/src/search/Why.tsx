import type { Result, Section } from "../api";
import type { Mode } from "../state/address";
import { addUp } from "./parts";

const ordinals = ["first", "second", "third", "fourth", "fifth"];
const place = (n: number) => ordinals[n] ?? `number ${n + 1}`;
const part = (s: Section) => s.headings.at(-1) ?? "the start of the page";

/** Takes a score apart. Every number comes from the server, and the shown parts add up to the shown total. */
export function Why({ result: r, index, mode }: { result: Result; index: number; mode: Mode }) {
  const words = addUp(r.keyword?.terms.map((t) => t.score) ?? [], 2);
  const shares = addUp([r.keyword?.rrf ?? 0, r.meaning?.rrf ?? 0], 4);
  const most = Math.max(...(r.keyword?.terms.map((t) => t.score) ?? []), 0.01);
  const differ = r.keyword && r.meaning && r.keyword.passage !== r.meaning.passage;
  return (
    <section className="why" aria-label={`Why ${r.title} ranks ${place(index)}`}>
      <h3>Why this ranks {place(index)}</h3>
      {mode !== "meaning" && (r.keyword ? (
        <div className="method keyword">
          <h4><i className="swatch" /> Keyword <span>rank {r.keyword.rank}</span></h4>
          <p>Points for each word it shares with your question. Rare words earn more.</p>
          <dl>
            {r.keyword.terms.map((t, i) => (
              <div key={t.text} className="bar-row">
                <dt>{t.text}</dt>
                <dd>
                  <i className="bar" style={{ inlineSize: `${(t.score / most) * 100}%` }} />
                  <span data-testid="word">{words.parts[i]}</span>
                </dd>
              </div>
            ))}
            <div className="sum"><dt>Keyword score</dt><dd data-testid="keyword-score">{words.total}</dd></div>
          </dl>
        </div>
      ) : <div className="method keyword none"><h4><i className="swatch" /> Keyword</h4><p>Not among the first 100 pages that share words with your question.</p></div>)}
      {mode !== "keyword" && (r.meaning ? (
        <div className="method meaning">
          <h4><i className="swatch" /> Meaning <span>rank {r.meaning.rank}</span></h4>
          <p>How close its meaning is to your question, even when the words differ. 1 is the closest.</p>
          <dl>
            <div className="bar-row">
              <dt>Similarity</dt>
              <dd><i className="bar" style={{ inlineSize: `${Math.min(1, r.meaning.score) * 100}%` }} /><span>{r.meaning.score.toFixed(2)}</span></dd>
            </div>
          </dl>
        </div>
      ) : <div className="method meaning none"><h4><i className="swatch" /> Meaning</h4><p>Not among the first 100 pages with a similar meaning.</p></div>)}
      {mode === "hybrid" && (
        <div className="method">
          <h4>Combined</h4>
          <p>Each method gives 1 / (60 + rank), so a page that both place high wins.</p>
          <dl>
            <div><dt>Keyword {r.keyword && <code>1 / {60 + r.keyword.rank}</code>}</dt><dd data-testid="keyword-share">{shares.parts[0]}</dd></div>
            <div><dt>Meaning {r.meaning && <code>1 / {60 + r.meaning.rank}</code>}</dt><dd data-testid="meaning-share">{shares.parts[1]}</dd></div>
            <div className="sum"><dt>Combined score</dt><dd data-testid="total">{shares.total}</dd></div>
          </dl>
        </div>
      )}
      {differ && <p className="note">Keyword matched “{part(r.keyword!)}” and meaning matched “{part(r.meaning!)}” on the same page.</p>}
    </section>
  );
}
