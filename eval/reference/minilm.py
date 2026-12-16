# Ranks the same passages with all-MiniLM-L6-v2, for comparison only. See eval/README.md.
import json, sys
from collections import Counter
import numpy as np
from fastembed import TextEmbedding

passages = [json.loads(line) for line in open(sys.argv[1], encoding="utf-8")]
questions = json.load(open("eval/questions.json", encoding="utf-8"))
model = TextEmbedding("sentence-transformers/all-MiniLM-L6-v2")


def embed(texts):
    out = np.array(list(model.embed(texts, batch_size=64)), dtype=np.float32)
    return out / np.linalg.norm(out, axis=1, keepdims=True)


vectors = embed([p["text"] for p in passages])
ranked = {}
for q, scores in zip(questions, embed([q["text"] for q in questions]) @ vectors.T):
    seen, urls = Counter(), []
    for i in np.argsort(-scores, kind="stable"):
        url = passages[i]["url"]
        # The same limit as the search itself: three passages from one page.
        if seen[url] < 3:
            seen[url] += 1
            urls.append(url)
        if len(urls) == 20:
            break
    ranked[q["id"]] = urls
json.dump(ranked, open(sys.argv[2], "w"), indent=0)
print(len(passages), "passages,", len(ranked), "questions")
