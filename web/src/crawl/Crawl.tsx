import { useEffect, useReducer, useRef, useState, type FormEvent } from "react";
import { after, base, Problem, request } from "../api";
import { siteName, sites } from "../sites";
import type { Address } from "../state/address";
import { PageMap } from "./PageMap";
import { apply, begin, type Crawl as State, type CrawlEvent, type Worker } from "./state";

type Go = (next: Partial<Address>) => void;

export const Crawl = ({ id, go }: { id: string; go: Go }) => (id ? <Watch key={id} id={id} go={go} /> : <Begin go={go} />);

function Begin({ go }: { go: Go }) {
  const [seeds, setSeeds] = useState(() => Object.fromEntries(sites.map((s) => [s.id, s.starts[0]!.url])));
  const [busy, setBusy] = useState(false);
  const [problem, setProblem] = useState("");
  const chosen = Object.values(seeds).filter(Boolean);
  const here = useRef(true);
  useEffect(() => { here.current = true; return () => { here.current = false; }; }, []);

  async function start(e: FormEvent) {
    e.preventDefault();
    if (!chosen.length) return setProblem("Choose a start page for at least one site.");
    setBusy(true);
    setProblem("");
    try {
      const { id } = await (await request("/v1/crawls", { method: "POST", body: JSON.stringify({ seeds: chosen }) })).json() as { id: string };
      if (here.current) go({ crawl: id });
      // The visitor went elsewhere while a sleeping server woke, so nobody will watch this crawl.
      else await request(`/v1/crawls/${encodeURIComponent(id)}`, { method: "DELETE" });
    } catch (error) {
      setProblem(error instanceof Problem ? error.message + after(error.wait) : "Something went wrong on this page. Please try again.");
      setBusy(false);
    }
  }
  return (
    <main className="page">
      <h1>Watch a polite crawler read real pages</h1>
      <p className="lead">
        Pick where to start. Eight workers follow links for up to 30 pages or 90 seconds. They wait at least a second
        between requests to the same site, and leave out pages that robots.txt asks them to.
      </p>
      <form onSubmit={start}>
        <div className="seeds">
          {sites.map((s) => (
            <label key={s.id}>
              {s.name}<span className="leader" aria-hidden />
              <select aria-label={s.name} value={seeds[s.id]} onChange={(e) => setSeeds({ ...seeds, [s.id]: e.target.value })}>
                {s.starts.map((p) => <option key={p.url} value={p.url}>{p.name}</option>)}
                <option value="">Leave out</option>
              </select>
            </label>
          ))}
        </div>
        {problem && <p className="notice" role="alert">{problem}</p>}
        <button className="primary" disabled={busy}>{busy ? "Starting…" : "Start the crawl"}</button>
      </form>
    </main>
  );
}

const kinds: CrawlEvent["type"][] = ["queued", "waiting", "fetching", "page", "skipped", "repeat", "finished"];

function Watch({ id, go }: { id: string; go: Go }) {
  const [crawl, add] = useReducer(apply, begin);
  const [link, setLink] = useState<"ok" | "lost" | "over">("ok");
  const [problem, setProblem] = useState("");
  const path = `/v1/crawls/${encodeURIComponent(id)}`;

  useEffect(() => {
    // The browser reconnects by itself and tells the server the last event it saw.
    const source = new EventSource(`${base}${path}/events`);
    const heard = (e: Event) => {
      const event = JSON.parse((e as MessageEvent<string>).data) as CrawlEvent;
      if (event.type === "finished") source.close();
      setLink("ok");
      add(event);
    };
    for (const kind of kinds) source.addEventListener(kind, heard);
    source.addEventListener("error", () => setLink(source.readyState === EventSource.CLOSED ? "over" : "lost"));
    return () => source.close();
  }, [path]);

  const stop = () => request(path, { method: "DELETE" }).catch((e: Problem) => setProblem(e.message));
  const again = <button type="button" className="plain" key="again" onClick={() => go({ crawl: "" })}>Start another crawl</button>;
  if (link === "over") {
    return <main className="page"><div className="notice"><p>This crawl is over. Its pages are kept for 30 minutes.</p></div>{again}</main>;
  }
  const done = crawl.phase === "finished";
  return (
    <main className="page">
      <div className="crawl-top">
        <h1>{title(crawl)}</h1>
        {/* Apart from the heading, because a status inside it would leave the heading without a name. */}
        <p className="sr" role="status">{title(crawl)}</p>
        {done && crawl.pages.length > 0 && (
          <button type="button" className="primary" onClick={() => go({ view: "search", q: "", mode: "hybrid", site: "", crawl: id })}>Search these pages</button>
        )}
        {done ? again : <button type="button" className="plain" key="stop" onClick={stop}>Stop</button>}
      </div>
      {link === "lost" && <p className="notice" role="alert">Connection lost. Trying again. The crawl goes on without you.</p>}
      {problem && <p className="notice" role="alert">{problem}</p>}
      {(crawl.phase === "running" || done) && (
        <>
          <p className="counts">
            <b>{crawl.pages.length}</b> {crawl.pages.length === 1 ? "page" : "pages"} read, <b>{crawl.repeats}</b> {crawl.repeats === 1 ? "repeat" : "repeats"}, <b>{crawl.skipped}</b> skipped.
            {" "}Workers waited <b>{(crawl.waitedMs / 1000).toFixed(0)} s</b> in all, to be polite.
          </p>
          <div className="crawl">
            {!done && <section className="workers">
              <h2>Workers</h2>
              <ol aria-label="Workers">
                {Array.from({ length: 8 }, (_, i) => <Row key={i} n={i + 1} worker={crawl.workers[i + 1]} />)}
              </ol>
            </section>}
            <section className="read" aria-label="Pages read">
              <h2>Pages read</h2>
              <ol>
                {crawl.pages.map((p) => (
                  <li key={p.url}><a href={p.url} target="_blank" rel="noreferrer">{p.title}<span className="sr"> (opens in a new tab)</span></a><span className="leader" aria-hidden /><span>{siteName(p.site)}</span></li>
                ))}
              </ol>
              {crawl.passed.length > 0 && (
                <details className="passed">
                  <summary>Left out: {crawl.passed.length}</summary>
                  <ul>{crawl.passed.map((p, i) => <li key={i}><code>{short(p.url)}</code>{p.reason}</li>)}</ul>
                </details>
              )}
            </section>
            <PageMap pages={crawl.pages} />
          </div>
        </>
      )}
    </main>
  );
}

function title({ phase, place, reason }: State) {
  if (phase === "starting") return "Connecting to the crawl…";
  if (phase === "queued") return place > 0 ? `${place} ${place === 1 ? "crawl goes" : "crawls go"} before yours` : "Your crawl is next";
  if (phase === "running") return "Reading pages";
  return `Finished: ${reason}`;
}

const short = (url: string) => url.replace(/^https?:\/\/(www\.)?/, "");

function Row({ n, worker: w }: { n: number; worker?: Worker }) {
  return (
    <li>
      <b>{n}</b>
      {w ? (
        <div>
          {w.doing === "fetching" ? "Reading" : <>Waiting {(w.waitMs / 1000).toFixed(1)} s<span className="pause" aria-hidden><i key={w.seq} style={{ animationDuration: `${w.waitMs}ms` }} /></span></>}
          <span className="url">{short(w.url)}</span>
        </div>
      ) : <span className="idle">Looking for a page</span>}
    </li>
  );
}
