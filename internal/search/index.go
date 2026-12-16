// Package search combines keyword and meaning search, and explains every score.
package search

import (
	"iter"
	"slices"
	"strings"
	"time"
	"unicode"

	"github.com/sagarneeli/hybrid-search-engine/internal/keyword"
	"github.com/sagarneeli/hybrid-search-engine/internal/meaning"
	"github.com/sagarneeli/hybrid-search-engine/internal/page"
	"github.com/sagarneeli/hybrid-search-engine/internal/sites"
)

type Mode string

const (
	Hybrid  Mode = "hybrid"
	Keyword Mode = "keyword"
	Meaning Mode = "meaning"
)

const (
	// depth is how many results of each method are combined.
	depth = 100
	// perPage keeps one long page from filling the list.
	perPage = 3
)

// Options are chosen with the tuning half of the questions in eval.
type Options struct {
	Keyword keyword.Options
	// PassageWords is about how long each passage is.
	PassageWords int
	// Crawled is when the pages were read.
	Crawled time.Time
}

var Defaults = Options{
	Keyword:      keyword.Options{K1: 1.2, B: 0.75, TitleBoost: 2, HeadingBoost: 2, Shards: 1},
	PassageWords: 200,
}

// Index is safe for searches from many goroutines.
type Index struct {
	sources  []source
	passages []passage
	words    *keyword.Index
	model    *meaning.Compact
	vectors  *meaning.Vectors
	crawled  time.Time
	id       string
}

type source struct {
	URL, Title, Site, License string
}

type passage struct {
	Source   int
	Headings []string
	Text     string
}

type Result struct {
	Passage  int          `json:"passage"`
	URL      string       `json:"url"`
	Title    string       `json:"title"`
	Headings []string     `json:"headings"`
	Site     string       `json:"site"`
	License  string       `json:"license"`
	Text     string       `json:"text"`
	Score    float64      `json:"score"`
	Keyword  *KeywordPart `json:"keyword,omitempty"`
	Meaning  *MeaningPart `json:"meaning,omitempty"`
}

// KeywordPart explains a keyword rank. RRF is its share of a combined score.
type KeywordPart struct {
	Rank  int            `json:"rank"`
	Score float64        `json:"score"`
	RRF   float64        `json:"rrf,omitempty"`
	Terms []keyword.Term `json:"terms"`
}

type MeaningPart struct {
	Rank  int     `json:"rank"`
	Score float64 `json:"score"`
	RRF   float64 `json:"rrf,omitempty"`
}

type Timing struct{ Keyword, Meaning, Fuse time.Duration }

func Build(pages []page.Page, m *meaning.Compact, o Options) *Index {
	x := &Index{model: m, vectors: meaning.NewVectors(m.Dims()), crawled: o.Crawled}
	var docs []keyword.Doc
	for _, p := range pages {
		s, _ := sites.Find(sites.All, p.URL)
		x.sources = append(x.sources, source{p.URL, p.Title, s.ID, s.License})
		for _, part := range page.Passages(p, o.PassageWords) {
			headings := part.Headings
			if len(headings) > 0 && headings[0] == p.Title {
				headings = headings[1:]
			}
			path := strings.Join(headings, "\n")
			x.passages = append(x.passages, passage{len(x.sources) - 1, headings, part.Text})
			docs = append(docs, keyword.Doc{Title: p.Title, Headings: path, Body: part.Text})
			x.vectors.Add(m.Embed(meaningText(p.Title, path, part.Text)))
		}
	}
	x.words = keyword.Build(docs, o.Keyword)
	return x
}

// Texts lists the page and the embedded text of every passage.
func (x *Index) Texts() iter.Seq2[string, string] {
	return func(yield func(string, string) bool) {
		for _, p := range x.passages {
			s := x.sources[p.Source]
			if !yield(s.URL, meaningText(s.Title, strings.Join(p.Headings, "\n"), p.Text)) {
				return
			}
		}
	}
}

func meaningText(title, headings, text string) string { return title + "\n" + headings + "\n" + text }

func (x *Index) Passages() int           { return len(x.passages) }
func (x *Index) Crawled() time.Time      { return x.crawled }
func (x *Index) Model() *meaning.Compact { return x.model }

// ID changes whenever the index file does. It is empty for an index that was not saved.
func (x *Index) ID() string { return x.id }
func (x *Index) Pages() int { return len(x.sources) }

// Search returns up to n passages. Site limits them to one site, and is empty for all.
func (x *Index) Search(query string, mode Mode, site string, n int) ([]Result, Timing) {
	var timing Timing
	if !strings.ContainsFunc(query, func(r rune) bool { return unicode.IsLetter(r) || unicode.IsDigit(r) }) {
		return nil, timing
	}
	var allowed func(int) bool
	if site != "" {
		allowed = func(doc int) bool { return x.sources[x.passages[doc].Source].Site == site }
	}

	start := time.Now()
	var byWord []keyword.Match
	if mode != Meaning {
		byWord = x.words.Search(query, 2*depth, allowed)
		byWord = limitPages(x, byWord, func(m keyword.Match) int { return m.Doc }, depth)
	}
	timing.Keyword = time.Since(start)

	start = time.Now()
	var byMeaning []meaning.Near
	if mode != Keyword {
		byMeaning = x.vectors.Nearest(x.model.Embed(query), 2*depth, allowed)
		// A score of zero or less means the passage is about something else.
		byMeaning = slices.DeleteFunc(byMeaning, func(m meaning.Near) bool { return m.Score <= 0 })
		byMeaning = limitPages(x, byMeaning, func(m meaning.Near) int { return m.Doc }, depth)
	}
	timing.Meaning = time.Since(start)

	start = time.Now()
	docs, near := make([]int, len(byWord)), make([]int, len(byMeaning))
	for i, m := range byWord {
		docs[i] = m.Doc
	}
	for i, m := range byMeaning {
		near[i] = m.Doc
	}
	best := limitPages(x, fuse(docs, near), func(f fused) int { return f.passage }, n)
	results := make([]Result, len(best))
	for i, f := range best {
		r := x.result(f.passage)
		r.Score = f.score
		if f.byWord > 0 {
			m := byWord[f.byWord-1]
			r.Keyword = &KeywordPart{Rank: f.byWord, Score: m.Score, Terms: m.Terms}
		}
		if f.byMeaning > 0 {
			r.Meaning = &MeaningPart{Rank: f.byMeaning, Score: float64(byMeaning[f.byMeaning-1].Score)}
		}
		switch mode {
		case Keyword:
			r.Score = r.Keyword.Score
		case Meaning:
			r.Score = r.Meaning.Score
		default:
			if r.Keyword != nil {
				r.Keyword.RRF = share(f.byWord)
			}
			if r.Meaning != nil {
				r.Meaning.RRF = share(f.byMeaning)
			}
		}
		results[i] = r
	}
	timing.Fuse = time.Since(start)
	return results, timing
}

func (x *Index) result(doc int) Result {
	p := x.passages[doc]
	s := x.sources[p.Source]
	// Never nil, so the website always receives a list.
	headings := append([]string{}, p.Headings...)
	return Result{Passage: doc, URL: s.URL, Title: s.Title, Headings: headings, Site: s.Site, License: s.License, Text: p.Text}
}

// limitPages keeps the first n results, with at most perPage from each page.
func limitPages[T any](x *Index, all []T, doc func(T) int, n int) []T {
	seen := map[int]int{}
	var out []T
	for _, r := range all {
		source := x.passages[doc(r)].Source
		if len(out) == n || seen[source] == perPage {
			continue
		}
		seen[source]++
		out = append(out, r)
	}
	return out
}
