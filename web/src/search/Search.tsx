import { useEffect, useRef, useState, useSyncExternalStore } from "react";
import { after, Problem, search, type Highlight, type Result } from "../api";
import { modeNames, type Address, type Mode } from "../state/address";
import { Answer } from "./Answer";
import { moves } from "./parts";
import { Results } from "./Results";
import { Start } from "./Start";
import { Why } from "./Why";

/** A server that is awake answers long before this. */
const slowAfter = 2000;

interface Found { key: string; mode: Mode; results: Result[]; before?: { mode: Mode; urls: string[] } }
interface Saved { saved: string; results: Record<string, Result[]> }

const media = matchMedia("(min-width: 1100px)");
const useWide = () => useSyncExternalStore(
  (changed) => { media.addEventListener("change", changed); return () => media.removeEventListener("change", changed); },
  () => media.matches,
);

export function Search({ address, go }: { address: Address; go(next: Partial<Address>): void }) {
  const { q, mode, site, crawl } = address;
  const [found, setFound] = useState<Found>();
  const [loading, setLoading] = useState(false);
  const [saved, setSaved] = useState<Saved>();
  const [waking, setWaking] = useState(false);
  const [problem, setProblem] = useState<Problem>();
  const [tries, setTries] = useState(0);
  const last = useRef<Found>(undefined);

  useEffect(() => {
    if (!q) { setFound(undefined); setProblem(undefined); last.current = undefined; return; }
    const call = new AbortController();
    const key = JSON.stringify([q, site, crawl]);
    setLoading(true);
    setProblem(undefined);
    const slow = setTimeout(() => {
      setWaking(true);
      import("./saved.json").then((m) => { if (!call.signal.aborted) setSaved(m.default as unknown as Saved); }, () => {});
    }, slowAfter);
    search({ q, mode, site, crawl }, call.signal).then((results) => {
      const old = last.current;
      const before = old?.key === key ? (old.mode === mode ? old.before : { mode: old.mode, urls: old.results.map((r) => r.url) }) : undefined;
      last.current = { key, mode, results, before };
      setFound(last.current);
    }, (error) => {
      if (call.signal.aborted) return;
      setFound(undefined);
      setProblem(error instanceof Problem ? error : new Problem("page", "Something went wrong on this page. Please try again."));
    }).finally(() => {
      clearTimeout(slow);
      if (!call.signal.aborted) { setLoading(false); setWaking(false); }
    });
    return () => { clearTimeout(slow); call.abort(); setWaking(false); };
  }, [q, mode, site, crawl, tries]);

  if (!q) return <main>{crawl ? <><h1 className="sr">Search your crawl</h1><p className="wait">Type what you want to find. Pages are kept for 30 minutes after a crawl.</p></> : <Start go={go} />}</main>;
  const key = JSON.stringify([q, site, crawl]);
  // Saved results cover combined search over all sites only.
  const example = waking && mode === "hybrid" && !site && !crawl ? saved?.results[q] : undefined;
  const current = found?.key === key ? found : undefined;
  const offer = waking && saved && !example && !current && !crawl;
  return (
    <main aria-busy={loading}>
      <h1 className="sr">Results for {q}</h1>
      <div role="status">
        {waking && (
          <p className="notice">
            The server is starting. It sleeps when nobody visits, and takes up to a minute to wake.
            {example ? <> Until then, here are results saved on {saved!.saved}.</> : offer && <> Until then, pick an example from the index.</>}
          </p>
        )}
        {loading && !waking && !current && <p className="wait">Searching…</p>}
      </div>
      {problem && (
        <div className="notice" role="alert">
          <p>{problem.message}{after(problem.wait)}</p>
          <button type="button" className="link" onClick={() => setTries(tries + 1)}>Try again</button>
        </div>
      )}
      {example ? <List key="saved" address={address} results={example} shown="hybrid" />
        : current && (current.results.length
          ? <List key={`${key} ${current.mode}`} address={address} results={current.results} shown={current.mode} before={current.before} live />
          : <Nothing address={address} go={go} />)}
      {offer && <Start go={(next) => go({ mode: "hybrid", site: "", ...next })} />}
    </main>
  );
}

function Nothing({ address, go }: { address: Address; go(next: Partial<Address>): void }) {
  return (
    <div className="notice">
      {address.mode === "keyword" ? (
        <><p>No page contains these words.</p><button type="button" className="link" onClick={() => go({ mode: "meaning" })}>Try meaning search</button></>
      ) : (
        <><p>Nothing found. Try other words{address.site && ", or search all five sites"}.</p>
          <button type="button" className="link" onClick={() => go({ q: "", site: "" })}>See the index of examples</button></>
      )}
    </div>
  );
}

interface ListProps { address: Address; results: Result[]; shown: Mode; before?: Found["before"]; live?: boolean }

function List({ address, results, shown, before, live }: ListProps) {
  const wide = useWide();
  const [open, setOpen] = useState(wide ? 0 : -1);
  const [highlights, setHighlights] = useState<Highlight[]>([]);
  const moved = before && moves(before.urls, results.map((r) => r.url));
  const goTo = (index: number) => {
    const heading = document.getElementById(`result-${index + 1}`);
    heading?.scrollIntoView({ block: "center" });
    heading?.focus({ preventScroll: true });
  };
  const chosen = results[open];
  return (
    <div className="columns">
      <div>
        {live && <Answer query={{ ...address, mode: shown }} results={results} setHighlights={setHighlights} goTo={goTo} />}
        {moved && <p className="compared">{moved.filter((m) => m !== 0).length} of {results.length} results moved, compared with {modeNames[before!.mode].toLowerCase()} search.</p>}
        <Results results={results} mode={shown} moved={moved} highlights={highlights} open={open} setOpen={setOpen} wide={wide} />
      </div>
      {wide && chosen && <aside><Why result={chosen} index={open} mode={shown} /></aside>}
    </div>
  );
}
