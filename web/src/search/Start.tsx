import type { MouseEvent } from "react";
import { siteName } from "../sites";
import { format, type Address } from "../state/address";
import entries from "./entries.json";

const letters = [...new Set(entries.map((e) => e.entry[0]!.toUpperCase()))].sort();

/** The first screen is an index: every entry is a question that works. */
export function Start({ go }: { go(next: Partial<Address>): void }) {
  const link = (e: MouseEvent, q: string) => {
    if (e.metaKey || e.ctrlKey || e.shiftKey) return;
    e.preventDefault();
    go({ q });
  };
  return (
    <div className="index">
      {letters.map((letter) => (
        <section key={letter} aria-labelledby={`letter-${letter}`}>
          <h2 id={`letter-${letter}`}>{letter}</h2>
          <ul>
            {entries.filter((e) => e.entry[0]!.toUpperCase() === letter).map((e) => (
              <li key={e.q}>
                <a href={format({ view: "search", q: e.q, mode: "hybrid", site: "", crawl: "" })} onClick={(event) => link(event, e.q)}>
                  <span>{e.entry}</span><span className="leader" aria-hidden /><i>{siteName(e.site)}</i>
                </a>
              </li>
            ))}
          </ul>
        </section>
      ))}
    </div>
  );
}
