# Hybrid Search Engine

Search five sets of technical documentation, and see exactly why each page ranks where it does.

**[Open the live app](https://hybrid-search-engine-nu.vercel.app)** · No sign-up · Light and dark, desktop, tablet and phone

![Searching, comparing methods and watching a live crawl](docs/images/demo.gif)

[![CI](https://github.com/sagarneeli/hybrid-search-engine/actions/workflows/ci.yml/badge.svg)](https://github.com/sagarneeli/hybrid-search-engine/actions/workflows/ci.yml)

## What it does

- **Three ways to search.** By keyword, by meaning, or both combined, over 3,297 pages from the Go, Kubernetes, PostgreSQL, Python and Rust documentation.
- **Every score explained.** Each result shows the points each word earned, how close its meaning is, and how the two ranks add up.
- **AI answers that are checked.** Each sentence must name its source, and every number and recognized code word in it must appear there. If one fails, the AI text is removed and the best matching sentences are highlighted instead.
- **A live, polite crawler.** Start a crawl of up to 30 pages, watch eight workers take turns, then search what they read.
- **Published test results**, including every question where combined search loses.

The crawler, the keyword index, the vector search and the rank fusion are written from scratch in Go. One small program holds them all, with no database and no search library.

| Every score taken apart | An answer with checked sources |
|---|---|
| ![Results with the explanation of the first rank, light theme](docs/images/search.png) | ![An AI answer with numbered sources, light theme](docs/images/answer.png) |

| A live crawl | On a phone |
|---|---|
| ![Map of pages read from five sites, dark theme](docs/images/crawl.png) | <img src="docs/images/phone.png" width="240" alt="Results on a phone-sized screen"> |

## Run it

You need Docker.

```bash
git clone https://github.com/sagarneeli/hybrid-search-engine.git
cd hybrid-search-engine
docker compose up --build --wait
```

Open http://localhost:3000. The first build downloads the search index (94 MB). Without an AI key, an answer highlights the best matching sentences instead.

The [demo guide](docs/demo-guide.md) has a two-minute tour.

## How it fits together

```mermaid
flowchart LR
  S[Five documentation sites] --> C[Crawler]
  C --> X[Passages]
  X --> K[Keyword index]
  X --> M[Meaning vectors]
  K --> F[(One index file)]
  M --> F
  F --> A
  subgraph Render
    A[Go API<br/>search, live crawls, checks]
  end
  V[Vercel<br/>static website] --> B[Browser]
  B <--> A
  A -->|question and six passages,<br/>only when asked| O[OpenRouter<br/>free model]
```

[Architecture](docs/architecture.md) explains the main decisions.

## Does combining the methods help?

Not overall. On 60 new questions, combined search **ties** with keyword search:

| Method | All questions | Names and errors | Plain questions | Other words |
|---|---|---:|---:|---:|
| Keyword | 0.572 (0.470 to 0.673) | **0.828** | 0.723 | 0.165 |
| Meaning | 0.434 (0.340 to 0.531) | 0.572 | 0.614 | 0.115 |
| Combined | 0.563 (0.462 to 0.667) | 0.728 | **0.770** | 0.192 |
| all-MiniLM-L6-v2, for comparison | 0.567 (0.476 to 0.659) | 0.611 | 0.760 | **0.330** |

The score is nDCG@10, where 1 is perfect, with 95% ranges in brackets. Settings were chosen on 60 other questions, where combined search led by 0.599 to 0.572. That lead did not carry over.

Combined search did best on plain questions, with 20 questions of each kind. Questions that avoid the page's own words are hard for every method here. A larger model does better on them, but it is too slow for the free server. See [all results and losses](eval/results.md) and [how the questions were written](eval/README.md).

## Speed

Measured on 2026-12-16 in Docker on an Apple M1, with one processor and 512 MB for the API.

| Measure | p50 | p95 | p99 | Target |
|---|---|---|---|---|
| Search, one at a time | 5.4 ms | 9.0 ms | 13.9 ms | p95 under 100 ms |
| Search while a crawl runs | 5.2 ms | 6.6 ms | 9.3 ms | p95 under 100 ms |
| First event of a crawl | 3.5 ms | 9.2 ms | | p95 under 200 ms |
| Page map with 30 pages, per frame | 16.7 ms | 16.7 ms | 16.8 ms | p95 at most 16.7 ms |

- On GitHub's test machine, a faster Intel or AMD server, the same search takes 1.7 ms (p50), 2.2 ms (p95) and 2.5 ms (p99).
- On the live site, a search takes 40 ms (p50) and 50 ms (p95) from a home connection, network included (39 searches).
- The free server sleeps when nobody uses it. Waking took 12 seconds when measured.
- Memory stays at or under 300 MiB, even while crawling very large pages. The target is 350.
- Without its polite waiting, the crawler reads about 2,800 pages a second from a local test site. It never does that to a real one.
- Lighthouse on mobile, live site: performance 100 and accessibility 100 (median of 5).
- The first sentence of an AI answer took 1.1 to 2.2 s in a small trial. The 400 ms goal is **missed**, so results are on the page first.

## Tests

| What | How |
|---|---|
| Crawler, index, ranking, answers | Go unit tests with the race detector |
| Search quality | CI recomputes the published scores and fails if they change, or if combined search falls behind on the tuning questions |
| The real image | Testcontainers, with a local website full of traps: private redirects, endless pages, slow pages, loops, copies, and a misbehaving AI provider |
| Whole app | Playwright at three sizes in both themes: 126 tests, with failures, keyboard use and accessibility checks |
| Speed | k6, with and without a crawl, and Lighthouse |
| Supply chain | Trivy, govulncheck, a software bill of materials, and pinned images, actions and lockfiles |

```bash
go test ./...
cd web && npm ci && npm test

# The whole app, with a test website in place of the real ones
docker compose -f docker-compose.yml -f test/compose.yml up --build --wait
(cd test/containers && go test ./...)
(cd web && npx playwright test)

# The live site, leaving out real crawls and AI answers
cd web
LIVE=1 BASE_URL=https://hybrid-search-engine-nu.vercel.app npx playwright test --workers=1 \
  --grep-invert 'cites its sources|invented number|watch a crawl|stops when asked|without the AI model'
```

## Build your own index

```bash
scripts/model.sh             # the meaning model, 129 MB
go run ./cmd/hse crawl       # about 20 minutes, one request a second to each site
go run ./cmd/hse index       # about 15 seconds
go run ./cmd/hse serve
```

## Settings

All are optional environment variables for the API.

| Name | Default | Purpose |
|---|---|---|
| `OPENROUTER_API_KEY` | none | Turns on AI answers. Compose reads it from a `.env` file, which Git ignores. |
| `OPENROUTER_MODEL` | three free models | Comma-separated, tried in order. See [how they were chosen](docs/decisions/model.md). |
| `ANSWER_DAILY_LIMIT` | 20 | AI answers a day for everyone together |
| `ALLOWED_ORIGINS` | localhost | Websites that may call the API |
| `VISITOR_HEADER` | none | Header holding the visitor's address. It must be one your proxy sets and visitors cannot forge. |
| `CRAWLER_HOME` | none | Page that tells site owners about the crawler |
| `PORT` | 8080 | Port to listen on |

## Limitations

- The index is a copy from 2026-12-16. Pages may have changed since.
- An AI assistant wrote the questions and chose the pages that answer them. No person has checked them.
- 60 questions are few. Small differences may be chance.
- The check on AI answers catches invented sources, numbers and most code words. It misses plain names, words in capitals and flags with one dash. It cannot tell whether a sentence reads its source correctly.
- Free AI models are often busy.
- Live crawls only visit the five sites, one crawl at a time. Their pages are kept for 30 minutes.
- Limits and crawls are kept in memory, so the API must run as a single instance, and a restart clears them.

## Privacy

No accounts, cookies or visitor analytics. The app does not log questions or addresses, but its hosting companies may keep their own request logs. A question goes to an AI provider only when you press the button, and only to providers that say they do not collect prompts.

## Credits

Built by Sagar Neeli: [GitHub](https://github.com/sagarneeli) · [LinkedIn](https://www.linkedin.com/in/sagarneeli/)

Code is under the [MIT License](LICENSE). The documentation passages belong to their owners, under the licenses in [NOTICE](NOTICE). The meaning model is [potion-retrieval-32M](https://huggingface.co/minishlab/potion-retrieval-32M) by Minish, under the MIT License.
