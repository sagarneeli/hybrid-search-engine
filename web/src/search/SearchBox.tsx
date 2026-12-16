import { Search as Glass } from "lucide-react";
import { useEffect, useState } from "react";
import { sites } from "../sites";
import { modeNames, modes, type Address } from "../state/address";

export function SearchBox({ address, go }: { address: Address; go(next: Partial<Address>): void }) {
  const [text, setText] = useState(address.q);
  useEffect(() => setText(address.q), [address.q]);
  return (
    <form role="search" className="search" onSubmit={(e) => { e.preventDefault(); if (text.trim()) go({ q: text.trim() }); }}>
      <div className="field">
        <input type="search" aria-label="Search the documentation" placeholder="A question, a name or an error" maxLength={200}
          value={text} onChange={(e) => setText(e.target.value)} enterKeyHint="search" autoCapitalize="none" />
        <button type="submit"><Glass aria-hidden size={18} /> <span>Search</span></button>
      </div>
      <div className="options">
        <fieldset className="modes">
          <legend className="sr">Search by</legend>
          {modes.map((m) => (
            <label key={m}><input type="radio" name="mode" checked={address.mode === m} onChange={() => go({ mode: m })} /><span>{modeNames[m]}</span></label>
          ))}
        </fieldset>
        {address.crawl ? (
          <p className="only">Only the pages of your crawl <button type="button" onClick={() => go({ crawl: "" })}>Search all pages</button></p>
        ) : (
          <select aria-label="Site" value={address.site} onChange={(e) => go({ site: e.target.value })}>
            <option value="">All five sites</option>
            {sites.map((s) => <option key={s.id} value={s.id}>{s.name}</option>)}
          </select>
        )}
      </div>
    </form>
  );
}
