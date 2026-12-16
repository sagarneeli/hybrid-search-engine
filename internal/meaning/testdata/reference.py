# Writes reference.json with the official library. Run once, when the model changes:
# docker run --rm -v "$PWD:/work" -w /work python:3.13-slim sh -c "pip -q install model2vec==0.13.0 && python internal/meaning/testdata/reference.py"
import base64, json
from model2vec import StaticModel

texts = [
    "", " ", "???", "a", "Hello, world!", "how do I limit memory for a pod",
    "kubectl apply -f deployment.yaml --namespace=prod", "sync.WaitGroup", "pg_dump --format=custom mydb > out.dump",
    "async def main():\n    await asyncio.gather(*tasks)", "let mut v: Vec<i32> = Vec::new();",
    "func (s *Server) ListenAndServe() error { return nil }", "SELECT * FROM users WHERE id = $1 FOR UPDATE SKIP LOCKED;",
    "Café naïve résumé Ångström coöperate", "STRASSE Straße", "日本語 テキスト 中文字符", "Привет мир", "مرحبا بالعالم",
    "emoji 🎉 and ☃ signs", "tabs\tand\nnew\r\nlines\xa0here", "zero\N{ZERO WIDTH SPACE}width and \N{REPLACEMENT CHARACTER} replacement \x07 bell",
    "x" * 100, "x" * 101, "pneumonoultramicroscopicsilicovolcanoconiosis", "don't can't it's the users' files",
    "“curly quotes” – dashes and… dots", "1.34.2 v1.34 0x7fff 1e-9 512Mi 100m 3.14", "C++ C# F# .NET",
    "https://kubernetes.io/docs/concepts/?x=1&y=2#top", "user@example.com ~/.ssh/id_rsa C:\\Windows\\System32",
    "a_b_c __init__ snake_case camelCase PascalCase SCREAMING_CASE", "{\"a\": [1, 2, {\"b\": null}]}",
    "<div class=\"x\">html &amp; entities</div>", "$HOME ${VAR} `cmd` %d %s \\n", "+-*/=^|&~<>", "½ ² ™ © № ℃", "ﬁ ligature ﬀ",
    "e\N{COMBINING ACUTE ACCENT} combining", "한국어 텍스트", "ไทย", "हिन्दी", "the the the the", "The quick brown fox jumps over the lazy dog.",
    "ownership and borrowing in Rust", "What happens when a channel is closed twice?", "requests and limits " * 80,
    "vacuum freeze transaction id wraparound", "structured concurrency with task groups", "horizontal pod autoscaler custom metrics",
    "a channel of channels",
]
assert len(texts) == 50, len(texts)
model = StaticModel.from_pretrained("data/model")
model.max_length = None
out = []
for text in texts:
    ids = model.tokenize([text])[0]
    vector = model.encode([text], max_length=None)[0].astype("<f4")
    out.append({"text": text, "ids": [int(i) for i in ids], "vector": base64.b64encode(vector.tobytes()).decode()})
with open("internal/meaning/testdata/reference.json", "w") as f:
    json.dump(out, f, indent=0, ensure_ascii=True)
print("wrote", len(out))
