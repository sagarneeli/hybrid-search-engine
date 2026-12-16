package keyword

import (
	"cmp"
	"errors"
	"maps"
	"math"
	"slices"
	"sync"

	"github.com/sagarneeli/hybrid-search-engine/internal/raw"
)

// Doc is one passage. Title and heading words can count more than body words.
type Doc struct{ Title, Headings, Body string }

type Options struct {
	K1           float64 `json:"k1"`
	B            float64 `json:"b"`
	TitleBoost   float64 `json:"titleBoost"`
	HeadingBoost float64 `json:"headingBoost"`
	Shards       int     `json:"shards"`
}

type Match struct {
	Doc   int
	Score float64
	Terms []Term
}

// Term is one word's share of a score.
type Term struct {
	Text  string  `json:"text"`
	Score float64 `json:"score"`
}

// Index is safe for searches from many goroutines.
type Index struct {
	options Options
	// words is sorted. The postings of word i run from starts[i] to starts[i+1], in passage order.
	words  []string
	starts []uint32
	docs   []uint32
	counts []float32
	// norms is the length part of BM25 for each passage.
	norms  []float32
	shards []*shard
}

// shard covers the passages from first up to end.
type shard struct {
	first, end int
	scratch    sync.Pool
}

type posting struct {
	doc   uint32
	count float32
}

func Build(docs []Doc, o Options) *Index {
	x := &Index{options: o, norms: make([]float32, len(docs))}
	postings := map[string][]posting{}
	total := 0.0
	for doc, d := range docs {
		counts := map[string]float64{}
		length := 0.0
		add := func(text string, boost float64) {
			for _, t := range Tokens(text) {
				counts[t] += boost
				length += boost
			}
		}
		add(d.Title, o.TitleBoost)
		add(d.Headings, o.HeadingBoost)
		add(d.Body, 1)
		for key, n := range counts {
			postings[key] = append(postings[key], posting{uint32(doc), float32(n)})
		}
		x.norms[doc] = float32(length)
		total += length
	}
	average := max(total/float64(max(1, len(docs))), 1e-9)
	for doc, length := range x.norms {
		x.norms[doc] = float32(o.K1 * (1 - o.B + o.B*float64(length)/average))
	}
	x.words = slices.Sorted(maps.Keys(postings))
	for _, word := range x.words {
		x.starts = append(x.starts, uint32(len(x.docs)))
		for _, p := range postings[word] {
			x.docs = append(x.docs, p.doc)
			x.counts = append(x.counts, p.count)
		}
	}
	x.starts = append(x.starts, uint32(len(x.docs)))
	x.split()
	return x
}

// split divides the passages between shards that can be searched side by side.
func (x *Index) split() {
	n := max(1, x.options.Shards)
	for i := range n {
		s := &shard{first: len(x.norms) * i / n, end: len(x.norms) * (i + 1) / n}
		s.scratch.New = func() any { scores := make([]float64, s.end-s.first); return &scores }
		x.shards = append(x.shards, s)
	}
}

// Data is how an Index is saved.
type Data struct {
	Options                     Options
	Words                       []string
	Starts, Docs, Counts, Norms []byte
}

func (x *Index) Data() Data {
	return Data{x.options, x.words, raw.Bytes(x.starts), raw.Bytes(x.docs), raw.Bytes(x.counts), raw.Bytes(x.norms)}
}

func FromData(d Data) (*Index, error) {
	x := &Index{options: d.Options, words: d.Words, starts: raw.Numbers[uint32](d.Starts),
		docs: raw.Numbers[uint32](d.Docs), counts: raw.Numbers[float32](d.Counts), norms: raw.Numbers[float32](d.Norms)}
	if len(x.starts) != len(x.words)+1 || int(x.starts[len(x.words)]) != len(x.docs) || len(x.docs) != len(x.counts) {
		return nil, errors.New("the keyword data is damaged")
	}
	x.split()
	return x, nil
}

// find returns the passages that hold a word, and how often.
func (x *Index) find(key string) ([]uint32, []float32) {
	i, ok := slices.BinarySearch(x.words, key)
	if !ok {
		return nil, nil
	}
	from, to := x.starts[i], x.starts[i+1]
	return x.docs[from:to], x.counts[from:to]
}

// weight is higher for words that few passages hold.
func (x *Index) weight(holders int) float64 {
	n, total := float64(holders), float64(len(x.norms))
	return math.Log(1 + (total-n+0.5)/(n+0.5))
}

func (x *Index) score(doc uint32, count float32, weight float64) float64 {
	return weight * float64(count) * (x.options.K1 + 1) / float64(count+x.norms[doc])
}

func better(a, b Match) int {
	return cmp.Or(cmp.Compare(b.Score, a.Score), cmp.Compare(a.Doc, b.Doc))
}

// Search returns the n best passages. If allowed is given, only those passages count.
func (x *Index) Search(query string, n int, allowed func(doc int) bool) []Match {
	terms := queryTokens(query)
	found := make([][]Match, len(x.shards))
	if len(x.shards) == 1 {
		found[0] = x.searchShard(x.shards[0], terms, n, allowed)
	} else {
		var wait sync.WaitGroup
		for i, s := range x.shards {
			wait.Go(func() { found[i] = x.searchShard(s, terms, n, allowed) })
		}
		wait.Wait()
	}
	all := slices.Concat(found...)
	slices.SortFunc(all, better)
	all = all[:min(n, len(all))]
	for i := range all {
		all[i].Terms = x.explain(all[i].Doc, terms)
	}
	return all
}

func (x *Index) searchShard(s *shard, terms []token, n int, allowed func(int) bool) []Match {
	buffer := s.scratch.Get().(*[]float64)
	scores := *buffer
	defer s.scratch.Put(buffer)
	for _, t := range terms {
		docs, counts := x.find(t.key)
		weight := x.weight(len(docs))
		from, _ := slices.BinarySearch(docs, uint32(s.first))
		for i := from; i < len(docs) && int(docs[i]) < s.end; i++ {
			scores[int(docs[i])-s.first] += x.score(docs[i], counts[i], weight)
		}
	}
	// best is kept in order. Most passages fail the first comparison.
	best := make([]Match, 0, n+1)
	for i, score := range scores {
		if score == 0 {
			continue
		}
		scores[i] = 0
		m := Match{Doc: s.first + i, Score: score}
		if len(best) == n && better(m, best[n-1]) > 0 || allowed != nil && !allowed(m.Doc) {
			continue
		}
		at, _ := slices.BinarySearchFunc(best, m, better)
		best = slices.Insert(best, at, m)
		best = best[:min(n, len(best))]
	}
	return best
}

func (x *Index) explain(doc int, terms []token) []Term {
	var out []Term
	for _, t := range terms {
		docs, counts := x.find(t.key)
		if at, ok := slices.BinarySearch(docs, uint32(doc)); ok {
			out = append(out, Term{t.word, x.score(docs[at], counts[at], x.weight(len(docs)))})
		}
	}
	return out
}
