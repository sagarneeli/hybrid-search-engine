package keyword

import (
	"cmp"
	"math"
	"slices"
	"sort"
	"sync"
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
	// docs counts the passages that hold each word.
	docs map[string]int
	// norms is the length part of BM25 for each passage.
	norms  []float64
	shards []*shard
}

// shard covers the passages from first up to first+size.
type shard struct {
	first, size int
	postings    map[string][]posting
	scratch     sync.Pool
}

type posting struct {
	doc   uint32
	count float32
}

func Build(docs []Doc, o Options) *Index {
	x := &Index{options: o, docs: map[string]int{}, norms: make([]float64, len(docs))}
	x.split(len(docs))
	total := 0.0
	for _, s := range x.shards {
		for doc := s.first; doc < s.first+s.size; doc++ {
			counts := map[string]float64{}
			length := 0.0
			add := func(text string, boost float64) {
				for _, t := range Tokens(text) {
					counts[t] += boost
					length += boost
				}
			}
			add(docs[doc].Title, o.TitleBoost)
			add(docs[doc].Headings, o.HeadingBoost)
			add(docs[doc].Body, 1)
			for key, n := range counts {
				s.postings[key] = append(s.postings[key], posting{uint32(doc), float32(n)})
				x.docs[key]++
			}
			x.norms[doc] = length
			total += length
		}
	}
	average := max(total/float64(max(1, len(docs))), 1e-9)
	for doc, length := range x.norms {
		x.norms[doc] = o.K1 * (1 - o.B + o.B*length/average)
	}
	return x
}

func (x *Index) split(docs int) {
	n := max(1, x.options.Shards)
	for i := range n {
		first, end := docs*i/n, docs*(i+1)/n
		x.shards = append(x.shards, newShard(first, end-first))
	}
}

func newShard(first, size int) *shard {
	s := &shard{first: first, size: size, postings: map[string][]posting{}}
	s.scratch.New = func() any { scores := make([]float64, size); return &scores }
	return s
}

func (x *Index) weight(key string) float64 {
	n, total := float64(x.docs[key]), float64(len(x.norms))
	return math.Log(1 + (total-n+0.5)/(n+0.5))
}

func (x *Index) score(p posting, weight float64) float64 {
	count := float64(p.count)
	return weight * count * (x.options.K1 + 1) / (count + x.norms[p.doc])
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
		weight := x.weight(t.key)
		for _, p := range s.postings[t.key] {
			scores[int(p.doc)-s.first] += x.score(p, weight)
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
	i := sort.Search(len(x.shards), func(i int) bool { return x.shards[i].first+x.shards[i].size > doc })
	var out []Term
	for _, t := range terms {
		list := x.shards[i].postings[t.key]
		at, ok := slices.BinarySearchFunc(list, uint32(doc), func(p posting, d uint32) int { return cmp.Compare(p.doc, d) })
		if ok {
			out = append(out, Term{t.word, x.score(list[at], x.weight(t.key))})
		}
	}
	return out
}
