# Answer model

Decided 2026-12-16 from models then free on OpenRouter.

**Choice:** `z-ai/glm-5.3:free`, then `google/gemma-4-31b-it:free` and `google/gemma-4-26b-a4b-it:free` if it is unavailable.
Every request sets `data_collection: deny`, so OpenRouter uses only providers that do not collect prompts.

| Model | Questions | Result |
|---|---:|---|
| GLM 5.3 | 10 | 4 full answers, 2 removed by the check, 1 "not found", 3 rate limited. First sentence after 1.1 to 2.2 s |
| Gemma 4 31B | 1 | Rate limited |
| Gemma 4 26B | 1 | Rate limited |
| Flint 1.1 | 1 | Nothing within 12 s |
| LFM 3 1.7B | 1 | No provider meets the privacy setting |
| Muse Ember 1.1 | 3 | Not found: the free version is gone |
| Nemotron models | 0 | Not tried: they were found to collect prompts in an earlier project |

The sample is small: ten questions from the tuning half, and 17 requests in total.

Both removed answers broke the rule. One added two numbers together. The other wrote `contextlib.ExitStack` where its source says only `ExitStack`. That name is correct, so the check does cost some good answers. It stays strict, because it cannot tell a correct combination from an invented one.

The 400 ms goal for the first sentence is missed. Search results are already on the page while visitors wait.

Free models are often busy and can disappear. The app then highlights the best sentences in the matching passages.
