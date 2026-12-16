import { useEffect, useState } from "react";
import { sites } from "../sites";

export const modes = ["hybrid", "keyword", "meaning"] as const;
export type Mode = (typeof modes)[number];
export const modeNames: Record<Mode, string> = { hybrid: "Combined", keyword: "Keyword", meaning: "Meaning" };

export interface Address {
  view: "search" | "crawl" | "quality" | "missing";
  q: string;
  mode: Mode;
  site: string;
  crawl: string;
}

const paths: Record<string, Address["view"]> = { "/": "search", "/crawl": "crawl", "/quality": "quality" };

export function parse(address: string): Address {
  const url = new URL(address, "http://localhost");
  const get = (name: string) => url.searchParams.get(name) ?? "";
  const mode = modes.find((m) => m === get("mode")) ?? "hybrid";
  return {
    view: paths[url.pathname.replace(/(.)\/$/, "$1")] ?? "missing",
    q: get("q").trim(),
    mode,
    site: sites.some((s) => s.id === get("site")) ? get("site") : "",
    crawl: get("crawl"),
  };
}

export function format(a: Address): string {
  const search = new URLSearchParams();
  if (a.q) search.set("q", a.q);
  if (a.mode !== "hybrid") search.set("mode", a.mode);
  if (a.site) search.set("site", a.site);
  if (a.crawl) search.set("crawl", a.crawl);
  const path = Object.keys(paths).find((p) => paths[p] === a.view) ?? "/";
  return path + (search.size ? `?${search}` : "");
}

const here = () => parse(location.pathname + location.search);

/** The address bar is the only place that remembers a search, so Back and shared links work. */
export function useAddress(): [Address, (next: Partial<Address>) => void] {
  const [address, set] = useState(here);
  useEffect(() => {
    const changed = () => set(here());
    addEventListener("popstate", changed);
    return () => removeEventListener("popstate", changed);
  }, []);
  return [address, (next) => {
    const to = { ...here(), ...next };
    if (format(to) !== location.pathname + location.search) history.pushState(null, "", format(to));
    set(to);
  }];
}
