# Two-minute demo

Open https://hybrid-search-engine-nu.vercel.app. There is nothing to sign in to.

1. **Pick an entry from the index**, such as *memory limits for pods*. Each one is a working question.
2. **Read "Why this ranks first".** Solid blue is keyword, striped plum is meaning. The parts add up to the score. On a phone or tablet, press **Why?** under a result.
3. **Switch to Keyword, then Meaning.** Each result says how far it moved.
4. **Press Answer with AI.** Press a number in the answer to see its source. If the free model is busy, the best sentences are highlighted instead.
5. **Open Crawl and press Start the crawl.** Eight workers read up to 30 pages. The bars show them waiting a second between requests to the same site. Then press **Search these pages**.
6. **Open How well it works.** Combined search ties with keyword search, and the page lists every question where it loses. Press one to see why.

The address always holds your search, so you can share it.

## Good to know

- The server sleeps when nobody uses it. The first search after a quiet spell can take up to a minute. Examples from the index show saved results meanwhile.
- You can ask for five AI answers an hour, and start a crawl every ten minutes.
- Other things to try: `GOGC` (a name), *container was killed for using too much RAM* (no shared words), and the same question with one site chosen.
