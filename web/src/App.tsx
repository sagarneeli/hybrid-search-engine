import { Moon, Sun } from "lucide-react";
import { useState, type MouseEvent } from "react";
import { Crawl } from "./crawl/Crawl";
import { Quality } from "./quality/Quality";
import { Search } from "./search/Search";
import { SearchBox } from "./search/SearchBox";
import { useAddress, type Address } from "./state/address";

const none = { q: "", mode: "hybrid", site: "", crawl: "" } as const;
const links: [Address["view"], string, string][] = [["search", "/", "Search"], ["crawl", "/crawl", "Crawl"], ["quality", "/quality", "How well it works"]];

export function App() {
  const [address, go] = useAddress();
  const visit = (e: MouseEvent, view: Address["view"]) => {
    if (e.metaKey || e.ctrlKey || e.shiftKey) return;
    e.preventDefault();
    go({ view, ...none, crawl: view === "crawl" ? address.crawl : "" });
    scrollTo?.(0, 0);
  };
  const start = address.view === "search" && !address.q && !address.crawl;
  return (
    <>
      <header className={start ? "cover start" : "cover"}>
        <div className="top">
          <a className="brand" href="/" onClick={(e) => visit(e, "search")}>Hybrid Search Engine</a>
          <nav aria-label="Pages">
            {links.map(([view, href, name]) => (
              <a key={view} href={href} aria-current={address.view === view ? "page" : undefined} onClick={(e) => visit(e, view)}>{name}</a>
            ))}
          </nav>
          <Theme />
        </div>
        {start && (
          <div className="intro">
            <h1>Search the docs, and see why each page ranks where it does</h1>
            <p>3,297 pages from Go, Kubernetes, PostgreSQL, Python and Rust. Type a question, or pick one from the index.</p>
          </div>
        )}
        {address.view === "search" && <SearchBox address={address} go={go} />}
      </header>
      {address.view === "search" ? <Search address={address} go={go} />
        : address.view === "missing" ? <main><div className="notice"><h1>There is no such page</h1><p><a href="/" onClick={(e) => visit(e, "search")}>Go to search</a></p></div></main>
        : address.view === "crawl" ? <Crawl id={address.crawl} go={go} /> : <Quality go={go} />}
      <footer>
        <p>Each result names its site and license. This app does not log searches.</p>
        <p>Made by Sagar Neeli: <a href="https://github.com/sagarneeli/hybrid-search-engine">code on GitHub</a>, <a href="https://www.linkedin.com/in/sagarneeli/">LinkedIn</a></p>
      </footer>
    </>
  );
}

function Theme() {
  const system = matchMedia("(prefers-color-scheme: dark)").matches ? "dark" : "light";
  const [theme, setTheme] = useState(document.documentElement.dataset.theme ?? system);
  const other = theme === "dark" ? "light" : "dark";
  return (
    <button type="button" className="theme" aria-label={`Use the ${other} theme`} onClick={() => {
      document.documentElement.dataset.theme = other;
      try { localStorage.setItem("theme", other); } catch { /* The choice lasts until the page closes. */ }
      setTheme(other);
    }}>{theme === "dark" ? <Sun aria-hidden size={18} /> : <Moon aria-hidden size={18} />}</button>
  );
}
