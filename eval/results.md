# Search quality

Measured 2026-12-16 on 3,297 pages (38,766 passages) with 120 questions. [README.md](README.md) explains how the questions were written.

**On new questions, combined search ties with keyword search.** It was ahead on the half used for choosing settings (0.599 against 0.572), but not on the half kept for the end (0.563 against 0.572). The ranges overlap widely, so 60 questions cannot separate the two.

Each method is strongest somewhere else:

- **Exact names** such as `PYTHONPATH`: keyword search leads clearly.
- **Plain questions:** combined search leads.
- **Reworded questions**, which avoid the words used in the documentation: every method does badly. Combined search does better than keyword search, and the larger reference model does best.

## Final half

These 60 questions were scored once, after the settings were frozen. Brackets hold 95% bootstrap intervals. The last three columns are nDCG@10 by kind of question, with 20 of each.

| Method | nDCG@10 | MRR@10 | Recall@20 | Exact | Plain | Reworded |
|---|---|---|---|---:|---:|---:|
| keyword | 0.572 (0.470 to 0.673) | 0.545 (0.435 to 0.656) | 0.767 (0.667 to 0.858) | 0.828 | 0.723 | 0.165 |
| meaning | 0.434 (0.340 to 0.531) | 0.395 (0.296 to 0.500) | 0.678 (0.564 to 0.786) | 0.572 | 0.614 | 0.115 |
| **combined** | 0.563 (0.462 to 0.667) | 0.547 (0.439 to 0.657) | 0.744 (0.642 to 0.842) | 0.728 | 0.770 | 0.192 |
| all-MiniLM-L6-v2 (reference) | 0.567 (0.476 to 0.659) | 0.537 (0.434 to 0.643) | 0.803 (0.703 to 0.894) | 0.611 | 0.760 | 0.330 |

all-MiniLM-L6-v2 is a neural network that is too slow for the free server this project runs on. It ranked the same passages on its own, without keyword search, and shows what a larger model gains on reworded questions.

### Where combined search loses

Combined search did worse than keyword or meaning search on 19 of the 60 questions. These are the ten largest losses.

| Question | Keyword | Meaning | Combined |
|---|---:|---:|---:|
| `subprocess.run capture_output` | 1.000 | 0.315 | 0.500 |
| `Cargo.lock` | 0.500 | 0.000 | 0.000 |
| `stop a query when the caller gives up waiting` | 0.000 | 0.431 | 0.000 |
| `errors.Is errors.As %w` | 1.000 | 0.431 | 0.631 |
| `prevent SQL injection in Go` | 1.000 | 0.387 | 0.631 |
| `PYTHONPATH` | 1.000 | 0.387 | 0.631 |
| `sort a list of objects by a key` | 1.000 | 0.315 | 0.631 |
| `how to publish a Go module` | 1.000 | 0.484 | 0.651 |
| `see what a server was doing just before something went wrong` | 0.289 | 0.000 | 0.000 |
| `borrow of moved value` | 0.289 | 0.000 | 0.000 |

Most have one cause: one method puts the right page first, the other ranks it low, and the average pulls it down.

## Choosing the settings

Only the other 60 questions were used here. Values are nDCG@10.

Combined search first lost to both of its parts, with 0.467 against 0.508 for keyword and 0.491 for meaning. The two methods often picked different sections of the right page, so their votes were split. Results now rank pages instead of passages. After that change, every setting was measured again:

| Setting | Passages | Keyword | Meaning | Combined |
|---|---:|---:|---:|---:|
| first values: title x2, headings x2, k1 1.2, b 0.75, 200 words, 256 numbers | 41474 | 0.533 | 0.520 | 0.586 |
| title x1, headings x1 | 41474 | 0.514 | 0.520 | 0.580 |
| title x3, headings x2 | 41474 | 0.551 | 0.520 | 0.586 |
| title x4, headings x3 | 41474 | 0.564 | 0.520 | 0.596 |
| k1 0.9, b 0.4 | 41474 | 0.526 | 0.520 | 0.587 |
| k1 1.5, b 0.75 | 41474 | 0.538 | 0.520 | 0.594 |
| k1 1.2, b 0.5 | 41474 | 0.528 | 0.520 | 0.578 |
| 120-word passages | 53856 | 0.534 | 0.512 | 0.585 |
| 300-word passages | 36308 | 0.531 | 0.520 | 0.585 |
| 128 numbers per vector | 41474 | 0.533 | 0.467 | 0.556 |
| 512 numbers per vector | 41474 | 0.533 | 0.540 | 0.596 |
| **title x4, headings x3, 240-word passages (chosen)** | 38766 | 0.572 | 0.517 | 0.599 |
| title x4, headings x3, 300-word passages | 36308 | 0.555 | 0.520 | 0.589 |
| title x6, headings x4, 300-word passages | 36308 | 0.560 | 0.520 | 0.602 |

The chosen setting is within 0.003 of the best one, keeps the larger keyword score and stays under the limit of 40,000 passages.

## Speed

Combined search over all 120 questions, 20 rounds each, on one processor of an M-series Mac: p50 4.0 ms, p95 4.6 ms, p99 6.0 ms.

## Repeat it

```sh
go run ./eval/cmd -tune          # compare settings on the tuning half
go run ./eval/cmd -half final    # score the final half
go run ./eval/cmd -speed
```
