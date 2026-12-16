# Hybrid Search Engine: design

Status: approved by the owner on 2026-12-16. **[call]** marks a choice made here rather than by the owner.

## Why

Most search demos hide how ranking works. This one lets a visitor search real technical documentation, get an answer with sources, see exactly why each result ranked where it did, and watch a polite crawler work. A visitor should understand keyword, meaning-based and combined search within two minutes, without signing up.

For the owner it shows original search and crawling work in Go: concurrency, ranking, evaluation, safety and operation within tight limits.

## Goals

- Our own crawler, BM25 index, vector search and rank fusion in one Go program.
- Measured search quality, published even where the combined method loses.
- Live app at $0 a month. The full app also starts with `docker compose up`.

## Not included

- Crawling any address a visitor types on the public site.
- Accounts, search history, or pages in languages other than English.
- Distributed workers or a hosted database.

**It fails if** it can be used to send traffic to other people's sites, if it shows an AI claim without a source, or if the ranking explanation does not match the real score.

## Approaches considered

| Approach | Trade-off |
|---|---|
| **A. One Go program with a ready-made index (chosen by the owner)** | Free and quick to start. Live crawls are lost when the server sleeps. |
| B. Crawler workers, queue, Postgres with pgvector | Shows distributed design, but Render has no free workers and its free database expires after 30 days. |
| C. Search in the browser | Very quick, but a large download and little backend work. |

## Content

| Site | Scope | License |
|---|---|---|
| go.dev | `/doc/`, `/ref/`, `/blog/` | CC BY 4.0 |
| kubernetes.io | `/docs/` in English, about 1,050 pages | CC BY 4.0 |
| postgresql.org | `/docs/current/` | PostgreSQL License |
| docs.python.org | `/3/`, about 480 pages | PSF License 2 |
| doc.rust-lang.org | The Book, the Reference and the Cargo Book | MIT or Apache 2.0 |

- Expected total: about 3,000 pages, capped at 4,000 pages and 40,000 passages. **[call]**
- Each result shows its site and license and links to the original page. The app shows short passages, not whole pages. A NOTICE file carries the license texts and attributions.
- If a license or robots rule no longer allows a site at build time, that site is dropped and the app says so.

## How it works

```mermaid
flowchart LR
  S[Five documentation sites] --> C[Crawler]
  C --> I[Index builder]
  I --> F[Index file<br/>pinned by hash]
  F --> A[Go API on Render]
  A <--> W[React website on Vercel]
  W -. live crawl .-> A
  A -. up to 30 pages .-> S
  A --> M[OpenRouter]
```

One Go module builds one program with three commands:

- `crawl`: crawls the five sites politely and saves pages.
- `index`: turns saved pages into one index file.
- `serve`: loads the index file and runs the API.

The index file and the embedding model are attached to a GitHub release and fetched by the image build using pinned SHA-256 hashes. **[call]** Refreshing content is a manual step, so a website redesign cannot silently damage search.

### Crawler

- A shared pool of 8 workers takes pages from one queue per host. Each host gets one request at a time with at least 1 second between them, or longer if robots.txt asks. Hosts run side by side, which is where concurrency helps.
- Obeys robots.txt per RFC 9309, including longest-match rules. If robots.txt cannot be read because of a server error, the host is skipped.
- Identifies itself with a user agent that links to the public repository and contains no personal details.
- Keeps only HTML, at most 2 MB a page, 5 redirects and a 10-second timeout. Retries twice on 429 or 5xx and honors `Retry-After`.
- Removes tracking parameters and fragments, follows canonical links within the same site, and drops repeated pages using SimHash.

### Passages and indexes

- Pages are split at headings into passages of about 200 words, with the page title and heading path kept. Code blocks stay whole up to 400 words.
- **Keyword index:** BM25 with k1 1.2 and b 0.75 to start. Titles and headings count more than body text. The tokenizer keeps code words such as `kubectl`, `sync.WaitGroup` and `pg_dump` searchable whole and in parts.
- **Meaning index:** one vector per passage from a static embedding model, which looks up and averages word vectors instead of running a neural network. Vectors are stored as 8-bit numbers and compared with every passage. At this size no approximate index is needed. **[call]**
- **Model:** start with `potion-retrieval-32M` (MIT, 129 MB, 512 dimensions), stored at 256 dimensions and 8 bits if quality holds. Its published retrieval score is about 82% of all-MiniLM-L6-v2's, so this trades quality for running on a tenth of a processor. The evaluation below checks whether it is good enough.
- **Fusion:** reciprocal rank fusion with k = 60 over the top 100 of each list.
- Indexes are split into shards searched in parallel. This helps on several processors, not on the free server, and the README will say so.

### Live crawl

- Visitors choose one to five approved start pages on the five sites. The default demo uses all five, so workers visibly run side by side.
- At most 30 pages, 2 links deep and 90 seconds. One crawl runs at a time for everyone, with up to 3 waiting. One crawl per visitor per 10 minutes.
- Host delays are shared by every crawl. Fetched pages are reused for an hour.
- Results go into a temporary index that the visitor can search with a toggle. It lives in memory for 30 minutes and needs the random ID given to that visitor.
- Anyone running the program themselves can set their own allowed hosts. Even then, the crawler refuses private, loopback and link-local addresses. It checks the resolved address when connecting and after each redirect, so DNS tricks do not get around it. A test-only setting permits the local test site.

### Answers

1. The visitor presses **Answer with AI**. Searches never call the model on their own, because free answers are limited. **[call]**
2. The server sends the question and the top 6 passages, numbered, to a free OpenRouter model whose provider does not collect prompts.
3. Each sentence must cite at least one of those passages. Every number and code word in it must appear in a passage it cites. Sentences are released one at a time after this check.
4. If a sentence fails or the model is unavailable, the AI text is removed and the app shows "Best matching passages" with the key sentences highlighted.

**Privacy of questions:** every request tells OpenRouter to use only providers that do not collect prompts. This is a hard rule. If no free model qualifies, the app shows only "Best matching passages". The app still advises against entering personal details, because it cannot verify what a provider does.

The check catches invented citations, numbers and names. It cannot prove that a sentence reads its source correctly, and the app says "Check the sources".

Page text is untrusted. It is passed to the model as data, the model has no tools, and its output is shown as plain text.

**Limits:** 5 answers per visitor per hour, 20 a day for everyone, and 60 searches per visitor per minute. OpenRouter allows 50 free requests a day for the whole account, and the Swarm Route Engine may use 40, so its cap drops to 25. That small change ships with this project. **[call]** The daily counts are best effort, because they reset when a free server sleeps. OpenRouter's own limit is the backstop, and running out only means visitors see matching passages instead of AI text. **[call]**

## API

| Endpoint | Behavior |
|---|---|
| `GET /healthz` | Status, version, index hash and content date |
| `GET /metrics` | Prometheus counts and latency; never queries |
| `GET /v1/search?q=&site=&mode=&crawl=` | Up to 20 results with passages and full score details. Mode is `hybrid`, `keyword` or `meaning`. |
| `POST /v1/answer` | Streams `sources`, `sentence`, `reset`, `done` and `error` events |
| `POST /v1/crawls` | Starts or queues a crawl and returns its ID |
| `GET /v1/crawls/{id}/events` | Streams worker, page, link and finish events; resumes with `Last-Event-ID` |
| `DELETE /v1/crawls/{id}` | Stops a crawl |

Queries are limited to 200 characters. Errors share one JSON shape with a readable message. Search responses carry `Server-Timing` for each stage. CORS allows only the production website and localhost.

## Interface

**Direction [call]:** the index at the back of a good reference book, made interactive. Serif headings, a clear sans for reading and mono for code. Cool white paper or deep blue-black. One highlighter color marks matched words. Keyword and meaning scores each have their own color and pattern, used everywhere they appear. No chat bubbles, gradients or robot imagery.

```text
Desktop: Search
+-----------------------------------------------------------------+
| Hybrid Search Engine          [Search] [Crawl] [How well]    ☾  |
| [ how do I limit memory for a pod                  ] [Search]   |
| Combined | Keyword | Meaning        All sites v                 |
+------------------------------------------+----------------------+
| Answer with AI  (uses the passages below) | WHY THIS RANK       |
| 1 Resource Management for Pods      k8s   | Keyword  #2  14.8   |
|   ...set a [memory] limit for...          |   memory 6.1 pod 4.9|
|   keyword #2 ====  meaning #1 ::::        | Meaning  #1  0.71   |
| 2 Assign Memory Resources           k8s   | Combined 1/62+1/61  |
|   ...                                     |        = 0.0325     |
+------------------------------------------+----------------------+

Desktop: Crawl
+-----------------------------------------------------------------+
| [go.dev x] [kubernetes.io x] [postgresql.org x] ... [Start]     |
+------------------------------------------+----------------------+
|      page map: dots joined by links,      | 8 workers           |
|      grouped by site                      | 1 fetching k8s /... |
|                                           | 2 waiting 0.6 s     |
+------------------------------------------+ 18 pages, 2 repeats  |
| Log: robots.txt allowed /docs/...         | [Search these pages]|
+------------------------------------------+----------------------+
```

On tablets and phones, "Why this rank" opens under its result, and the crawl log comes before the page map.

- **Search:** works from a shareable address, shows example questions first, and runs on submit rather than on every key.
- **Compare:** switching modes shows which results moved, so the difference is visible.
- **How well:** plain results of the quality test, including questions where combined search loses.
- **Crawl:** shows real waiting time, so politeness is visible. Every map has an equivalent list.
- **States:** server waking, no results, nothing matched by keyword, limit reached, AI unavailable, crawl queued, host refused, connection lost and page not found each have a message.
- WCAG AA in both themes, full keyboard use, and reduced motion draws the page map without movement.

The website is a static React and TypeScript app built with Vite, like the first project. Next.js would add a server it does not need. **[call]**

While the server wakes, the page shows example questions with saved results, labeled as saved, so it is useful at once. **[call]**

## Search quality

- 120 questions, 24 per site, written before tuning. Half are used for tuning and half only for the final result.
- Each has one or more correct passages chosen by reading the site, not by looking at our results. Question types: exact term, plain-language question and different wording from the page.
- An AI assistant writes the questions and correct passages, and the README says so. The owner may review a sample.
- Reported for keyword, meaning and combined: nDCG@10, MRR@10 and recall@20, with bootstrap 95% intervals. all-MiniLM-L6-v2 is measured offline as a reference.

**First task and gate:** build a small version on this test before any interface. Combined search must score at least as high as keyword search on nDCG@10 for the tuning half. If it does not after tuning, return to the owner with the numbers. Final results are published whichever method wins.

## Budgets

| Measure | Target | Where checked |
|---|---|---|
| Search, server time | p95 < 100 ms | k6 in CI and live |
| Search processor time per query | p95 < 8 ms on one core | Go benchmark |
| First crawl event after starting, server awake | p95 < 200 ms | Integration test |
| First answer sentence | 400 ms goal, reported, not a gate | Live measurement |
| Memory | under 350 MB with a crawl running | Container test at 512 MB |
| Start after a sleep | reported | Live measurement |
| Page map with 30 pages | p95 frame <= 16.7 ms | Recorded on the M1 |
| Lighthouse mobile | Performance >= 90, accessibility >= 95 | Live; CI uses a lower alarm |
| Crawler throughput without delays | reported | Local test site |

Render gives a tenth of a processor in short bursts, so a query should finish within one burst. That is why the 8 ms budget exists.

- The 8 ms is measured on GitHub's test machine with the full index.
- The live 100 ms target is for one search at a time, first with no crawl and then with one running. Results under several simultaneous searches are reported, not promised.
- A running crawl waits whenever a search is being answered.
- If the budget is missed, cut in this order and rerun the quality test each time: 256 to 128 dimensions, then 40,000 to 25,000 passages. After that, publish the miss. **[call]**

## Containers and hosting

- `api`: static Go binary in a distroless, non-root image with the index and model inside. `web`: static files on an unprivileged server.
- `docker compose up` runs both, with health checks, read-only file systems and no key needed. Without a key, an answer request shows "Best matching passages".
- Website on Vercel's free plan, API on Render's free plan, deployed through their GitHub connections. Both projects share 750 free hours a month with the owner's portfolio. Nothing may ping this API to keep it awake.
- Limits, queue and live crawls are in memory, so the API must run as one instance. A restart clears them.

## Tests and CI

- **Go:** unit tests; BM25 and fusion against hand-worked examples; robots.txt cases; fuzz tests for HTML, URLs and robots.txt; race detector on; score details must add up to the score.
- **Containers:** Testcontainers runs the real API image with a local test website and a stand-in AI provider. It covers politeness timing, redirects to private addresses, huge pages, slow hosts, loops, repeats and bad AI output.
- **Browser:** Playwright at desktop, tablet and phone sizes in both themes: search, modes, explanations, answers, crawl, reconnect, server asleep, limits, keyboard and axe checks.
- **CI:** format, vet, lint, tests, quality gate on the saved test set, k6, Lighthouse, Trivy and SBOM. CI never contacts the five sites.

## Privacy and security

No accounts, cookies or visitor analytics. Queries and addresses are not logged; addresses stay in memory for limits. The visitor address comes from `cf-connecting-ip`, which was tested on Render in the first project. Page HTML is never shown, only extracted text. The OpenRouter key exists only in Render and the owner's ignored `.env`.

## Tools by stage

- **Plan:** `superpowers:writing-plans`. **Build:** `test-driven-development`, with `impeccable` for the interface and `dataviz` for charts.
- **Verify:** Playwright, `code-review`, `security-review`, and one fresh final reviewer.

## Done when

- The live site and `docker compose up` both complete a search, an explanation, an answer request and a crawl. The live site must also show one real AI answer.
- Every gated budget passes or its miss is published.
- CI is green and live checks pass.
- The README has a live link, GIF, screenshots, diagrams, quality results, benchmarks, limitations and the owner's GitHub and LinkedIn links. LinkedIn text is delivered to the owner.

## Left to the builder

Package layout, index file format, exact tokenizer rules, boost values, shard count, map layout and interface copy, within the limits above.
