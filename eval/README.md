# Search questions

`questions.json` holds 120 questions, 24 for each site. They were written and committed before any search ran on the saved pages, so no method was favoured.

| Kind | What it tests | Example |
|---|---|---|
| `exact` | Names and code | `pg_stat_activity` |
| `plain` | Everyday words that the page also uses | how to read a CSV file |
| `reworded` | The same need, without the page's own words | container was killed for using too much RAM |

Each kind has eight questions per site. Half of them (`tune`) may be used to choose settings. The other half (`final`) is used once, to report results.

`correct` lists the pages that answer the question. An AI assistant wrote the questions and chose these pages by reading them. It also worked on the search, so this is not an independent test, and no person has checked it. Another reader might accept other pages too, so the scores compare methods with each other. They don't measure how often real visitors are happy.
