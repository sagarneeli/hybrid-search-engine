package keyword

import (
	"fmt"
	"math"
	"math/rand/v2"
	"slices"
	"strings"
	"testing"
)

func TestCodeWords(t *testing.T) {
	for text, want := range map[string]string{
		"Use sync.WaitGroup.":    "use sync.waitgroup sync waitgroup wait group",
		"pg_dump":                "pg_dump pg dump",
		"C++ and C#":             "c++ and c#",
		"kube-apiserver --v=2":   "kube-apiserver kube apiserv v 2",
		"HTTPServer":             "httpserver http server",
		"The pods' limits":       "the pod limit",
		"512Mi, 1.5 and v1.34":   "512mi 1.5 and v1.34",
		"Café naïve":             "cafe naiv",
		"std::vec::Vec<T>":       "std::vec::vec std vec vec t",
		"???  -- ...":            "",
		"running containers ran": "run contain ran",
	} {
		if got := strings.Join(Tokens(text), " "); got != want {
			t.Errorf("Tokens(%q)\n got %q\nwant %q", text, got, want)
		}
	}
}

var plain = Options{K1: 1.2, B: 0.75, TitleBoost: 1, HeadingBoost: 1, Shards: 1}

func TestScoreByHand(t *testing.T) {
	x := Build([]Doc{{Body: "red fox"}, {Body: "red red hen sits"}, {Body: "blue hen"}}, plain)
	got := x.Search("red", 10, nil)
	// 2 of 3 documents hold "red"; the average length is 8/3.
	idf := math.Log(1 + (3-2+0.5)/(2+0.5))
	average := 8.0 / 3
	first := idf * 2 * 2.2 / (2 + 1.2*(0.25+0.75*4/average))
	second := idf * 1 * 2.2 / (1 + 1.2*(0.25+0.75*2/average))
	if len(got) != 2 || got[0].Doc != 1 || math.Abs(got[0].Score-first) > 1e-9 || math.Abs(got[1].Score-second) > 1e-9 {
		t.Errorf("got %+v, want %v and %v", got, first, second)
	}
}

func TestTitlesCountMore(t *testing.T) {
	o := plain
	o.TitleBoost, o.HeadingBoost = 3, 2
	x := Build([]Doc{{Body: "quota x x"}, {Headings: "quota", Body: "x x"}, {Title: "quota", Body: "x x"}}, o)
	var order []int
	for _, m := range x.Search("quota", 10, nil) {
		order = append(order, m.Doc)
	}
	if fmt.Sprint(order) != "[2 1 0]" {
		t.Errorf("got %v", order)
	}
}

func library(n int) []Doc {
	random := rand.New(rand.NewPCG(1, 2))
	docs := make([]Doc, n)
	for i := range docs {
		text := func(words int) string {
			var b strings.Builder
			for range words {
				// Common words repeat, as in real text.
				fmt.Fprintf(&b, "w%d ", int(math.Pow(random.Float64(), 3)*400))
			}
			return b.String()
		}
		docs[i] = Doc{Title: text(3), Headings: text(5), Body: text(20 + random.IntN(200))}
	}
	return docs
}

func queries(n int) []string {
	random := rand.New(rand.NewPCG(3, 4))
	out := make([]string, n)
	for i := range out {
		for range 1 + random.IntN(6) {
			out[i] += fmt.Sprintf("w%d ", random.IntN(420))
		}
	}
	return out
}

func TestTermsAddUp(t *testing.T) {
	x := Build(library(500), Options{K1: 1.2, B: 0.75, TitleBoost: 3, HeadingBoost: 2, Shards: 4})
	for _, q := range queries(200) {
		for _, m := range x.Search(q, 100, nil) {
			sum := 0.0
			for _, term := range m.Terms {
				sum += term.Score
			}
			if math.Abs(sum-m.Score) > 1e-9 {
				t.Fatalf("%q: terms add up to %v, not %v", q, sum, m.Score)
			}
		}
	}
}

func TestShardsDoNotChangeResults(t *testing.T) {
	docs := library(500)
	one, eight := plain, plain
	eight.Shards = 8
	a, b := Build(docs, one), Build(docs, eight)
	for _, q := range queries(200) {
		x, y := a.Search(q, 50, nil), b.Search(q, 50, nil)
		if fmt.Sprint(x) != fmt.Sprint(y) {
			t.Fatalf("%q: shards changed the results", q)
		}
		if !slices.IsSortedFunc(x, better) {
			t.Fatalf("%q: results are out of order", q)
		}
	}
}

func TestAllowedDocuments(t *testing.T) {
	x := Build(library(500), plain)
	got := x.Search("w1 w2", 100, func(doc int) bool { return doc%5 == 0 })
	if len(got) == 0 {
		t.Fatal("nothing found")
	}
	for _, m := range got {
		if m.Doc%5 != 0 {
			t.Errorf("document %d was not allowed", m.Doc)
		}
	}
}

func TestCommonWords(t *testing.T) {
	x := Build([]Doc{{Body: "what is a pod"}, {Body: "what is it"}, {Body: "pod pod"}}, plain)
	if got := x.Search("what is a pod", 10, nil); got[0].Doc != 2 && got[0].Doc != 0 {
		t.Errorf("got %+v", got)
	}
	for _, m := range x.Search("the pod", 10, nil) {
		if len(m.Terms) != 1 || m.Terms[0].Text != "pod" {
			t.Errorf("common words should not be scored: %+v", m.Terms)
		}
	}
	if got := x.Search("what is it", 10, nil); len(got) == 0 || got[0].Doc != 1 {
		t.Errorf("a question of only common words should still search: %+v", got)
	}
}

func TestTermsShowTheWordsTyped(t *testing.T) {
	x := Build([]Doc{{Body: "A container runs."}}, plain)
	got := x.Search("running Containers", 10, nil)
	if len(got) != 1 || got[0].Terms[0].Text != "running" || got[0].Terms[1].Text != "containers" {
		t.Errorf("got %+v", got)
	}
}

func TestDifferentFormsMatch(t *testing.T) {
	x := Build([]Doc{{Body: "ReplicaSets keep pods running with sync.WaitGroup and pg_dump"}}, plain)
	for _, q := range []string{"replicaset", "replica set", "WaitGroups", "waitgroup", "wait group", "PG_DUMP", "pg dump", "pod"} {
		if len(x.Search(q, 1, nil)) != 1 {
			t.Errorf("%q finds nothing", q)
		}
	}
}

func TestNothingToFind(t *testing.T) {
	for _, x := range []*Index{Build(nil, plain), Build([]Doc{{}}, plain), Build(library(5), plain)} {
		for _, q := range []string{"", "???", "absent"} {
			if got := x.Search(q, 10, nil); len(got) != 0 {
				t.Errorf("%q: got %v", q, got)
			}
		}
	}
}

func BenchmarkSearch(b *testing.B) {
	for _, shards := range []int{1, 8} {
		b.Run(fmt.Sprintf("shards=%d", shards), func(b *testing.B) {
			o := plain
			o.Shards = shards
			x, all := Build(library(30_000), o), queries(64)
			for i := 0; b.Loop(); i++ {
				x.Search(all[i%len(all)], 100, nil)
			}
		})
	}
}
