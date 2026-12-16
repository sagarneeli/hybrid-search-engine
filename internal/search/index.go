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
	// depth is how many pages of each method are combined.
	depth = 100
	// passagesRead is enough passages to name that many pages, as long pages have many.
	passagesRead = 400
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
	Keyword:      keyword.Options{K1: 1.2, B: 0.75, TitleBoost: 4, HeadingBoost: 3, Shards: 1},
	PassageWords: 240,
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

// Result is one page, shown by the section that matched best.
type Result struct {
	Section
	URL     string       `json:"url"`
	Title   string       `json:"title"`
	Site    string       `json:"site"`
	License string       `json:"license"`
	Text    string       `json:"text"`
	Score   float64      `json:"score"`
	Keyword *KeywordPart `json:"keyword,omitempty"`
	Meaning *MeaningPart `json:"meaning,omitempty"`
}

// Section names a passage within its page.
type Section struct {
	Passage  int      `json:"passage"`
	Headings []string `json:"headings"`
}

// KeywordPart explains a page's place in the keyword list. RRF is its share of a combined score.
// The two methods may match different sections of one page.
type KeywordPart struct {
	Section
	Rank  int            `json:"rank"`
	Score float64        `json:"score"`
	RRF   float64        `json:"rrf,omitempty"`
	Terms []keyword.Term `json:"terms"`
}

type MeaningPart struct {
	Section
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

// Search returns up to n pages. Site limits them to one site, and is empty for all.
//
// Pages are ranked, not passages: the methods often like different sections of the right page,
// and ranking passages would split their votes.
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
		byWord = x.words.Search(query, passagesRead, allowed)
		byWord = bestOfEachPage(x, byWord, func(m keyword.Match) int { return m.Doc })
	}
	timing.Keyword = time.Since(start)

	start = time.Now()
	var byMeaning []meaning.Near
	if mode != Keyword {
		byMeaning = x.vectors.Nearest(x.model.Embed(query), passagesRead, allowed)
		// A score of zero or less means the passage is about something else.
		byMeaning = slices.DeleteFunc(byMeaning, func(m meaning.Near) bool { return m.Score <= 0 })
		byMeaning = bestOfEachPage(x, byMeaning, func(m meaning.Near) int { return m.Doc })
	}
	timing.Meaning = time.Since(start)

	start = time.Now()
	wordPages, meaningPages := make([]int, len(byWord)), make([]int, len(byMeaning))
	for i, m := range byWord {
		wordPages[i] = x.passages[m.Doc].Source
	}
	for i, m := range byMeaning {
		meaningPages[i] = x.passages[m.Doc].Source
	}
	best := fuse(wordPages, meaningPages)
	results := make([]Result, min(n, len(best)))
	for i := range results {
		f := best[i]
		s := x.sources[f.page]
		r := Result{URL: s.URL, Title: s.Title, Site: s.Site, License: s.License, Score: f.score}
		if f.byWord > 0 {
			m := byWord[f.byWord-1]
			r.Keyword = &KeywordPart{Section: x.section(m.Doc), Rank: f.byWord, Score: m.Score, Terms: m.Terms}
			r.Section = r.Keyword.Section
		}
		if f.byMeaning > 0 {
			m := byMeaning[f.byMeaning-1]
			r.Meaning = &MeaningPart{Section: x.section(m.Doc), Rank: f.byMeaning, Score: float64(m.Score)}
			if f.byWord == 0 || f.byMeaning < f.byWord {
				r.Section = r.Meaning.Section
			}
		}
		r.Text = x.passages[r.Passage].Text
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

func (x *Index) section(doc int) Section {
	// Never nil, so the website always receives a list.
	return Section{doc, append([]string{}, x.passages[doc].Headings...)}
}

// bestOfEachPage keeps the first result of each page, up to depth pages.
func bestOfEachPage[T any](x *Index, all []T, doc func(T) int) []T {
	seen := map[int]bool{}
	var out []T
	for _, r := range all {
		source := x.passages[doc(r)].Source
		if len(out) == depth || seen[source] {
			continue
		}
		seen[source] = true
		out = append(out, r)
	}
	return out
}
