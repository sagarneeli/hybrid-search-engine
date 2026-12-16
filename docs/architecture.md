# Architecture

## One program, one file

`cmd/hse` is a single Go program with four commands: `crawl`, `index`, `serve` and `healthcheck`. The crawler saves pages, the indexer turns them into one 94 MB file, and the server loads that file into memory.

**Why:** the whole service fits in a free server with 512 MB of memory and a tenth of a processor. There is no database to run, and the same file gives the same results everywhere. The cost is that new content needs a new file.

## From a page to a result

```mermaid
flowchart TD
  Q[Question] --> T[Split into words]
  T --> B[BM25 over all passages]
  T --> V[Average the word vectors]
  V --> D[Compare with every passage]
  B --> KP[Best passage of each page, first 100 pages]
  D --> MP[Best passage of each page, first 100 pages]
  KP --> R[Add 1 / 60 + rank from each list]
  MP --> R
  R --> O[20 pages, each with its parts]
```

- **Passages.** Pages are cut at headings, then into pieces that keep code blocks whole. There are 38,766.
- **Keyword.** BM25, with extra weight for words in titles and headings. The index also keeps names such as `errors.Is` whole.
- **Meaning.** A static model looks up a vector for each word and averages them, so no neural network runs. Vectors have 256 numbers of 8 bits each. Comparing a question with all of them takes a few milliseconds, so there is no approximate index. On Intel and AMD processors with AVX2, a short assembly routine compares 16 numbers at a time.
- **Combining.** Reciprocal rank fusion works on pages, not passages. The two methods often pick different sections of the same right page, and fusing passages threw that agreement away.

Every number on the page comes from this calculation. The page rounds each part first and then adds them, so the sum a visitor sees is right.

## Crawling politely

- It reads robots.txt first and obeys it. If it cannot read that file, it leaves the site alone.
- One request at a time to each site, at least a second apart, shared by every crawl.
- It contacts five hosts only. Each connection is checked after the name is resolved, and again after every redirect, so a site cannot send it to a private address.
- It stops reading a page at 2 MB or 10 seconds, and recognizes near-copies by a fingerprint of their words.

A live crawl uses the same code with tighter limits: 30 pages, two links deep, 90 seconds. One runs at a time and three can wait. It pauses while anyone is searching.

## Answers

```mermaid
sequenceDiagram
  participant P as Page
  participant A as API
  participant M as AI model
  P->>A: Question
  A->>A: Search
  A-->>P: Sources
  A->>M: Question and six numbered passages
  loop Every sentence
    M-->>A: Sentence with its sources
    A->>A: Check it
    A-->>P: Checked sentence
  end
  Note over A,P: If a check fails, the text is removed and<br/>the best sentences are highlighted
```

A sentence passes if it names one of the six passages, and every number and recognized code word in it appears in a passage it names. Code words are those in code marks, or with digits, underscores, inner capitals and similar signs. Text on a page that tries to instruct the model meets the same check.

## Limits and safety

- A question has at most 200 characters. Each visitor gets 60 searches a minute, five answers an hour and one crawl every ten minutes.
- The app keeps addresses in memory and never logs them. It does not log questions either. Hosting companies may keep their own request logs.
- The image has no shell and runs as a non-root user. Under Compose its file system is read-only.
- Pages are stored as plain text, never as HTML, so nothing from a crawled site can run in a visitor's browser.

## Hosting

Vercel builds and serves the website. Render builds and runs the API from `render.yaml` after CI passes. Both use free plans.

| Choice | Benefit | Cost |
|---|---|---|
| A ready-made index | The server starts fast and searches at once | Content is as old as the file |
| A static word model | Runs on a tenth of a processor | Weaker on reworded questions than a neural network |
| One free instance | No hosting bill | Sleeps when idle. The page shows saved results meanwhile |
| Limits in memory | No database to run | A restart clears them |
