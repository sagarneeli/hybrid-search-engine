// Command cmd measures search quality on the saved pages.
//
//	go run ./eval/cmd -tune            try settings on the tuning half
//	go run ./eval/cmd -half final      report on the final half
//	go run ./eval/cmd -check           fail if quality dropped
package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"log"
	"math"
	"os"
	"runtime"
	"slices"
	"time"

	"github.com/sagarneeli/hybrid-search-engine/eval"
	"github.com/sagarneeli/hybrid-search-engine/internal/keyword"
	"github.com/sagarneeli/hybrid-search-engine/internal/meaning"
	"github.com/sagarneeli/hybrid-search-engine/internal/search"
	"github.com/sagarneeli/hybrid-search-engine/internal/sites"
)

const seed = 2027

var modes = []search.Mode{search.Keyword, search.Meaning, search.Hybrid}

func main() {
	log.SetFlags(0)
	half := flag.String("half", "tune", "tune or final")
	tune := flag.Bool("tune", false, "compare settings on the tuning half")
	pages := flag.String("pages", "data/pages", "folder of saved pages")
	model := flag.String("model", "data/model", "folder of the meaning model")
	index := flag.String("index", "data/index.bin", "index file to measure")
	reference := flag.String("reference", "", "ranked pages from another model, as JSON")
	out := flag.String("out", "", "write results as JSON to this file")
	dump := flag.String("dump", "", "write every passage as JSON lines to this file, for another model to rank")
	speed := flag.Bool("speed", false, "time every question on one processor")
	gate := flag.Bool("check", false, "fail if quality dropped, or differs from eval/results.json")
	budget := flag.Float64("budget", 0, "with -speed, fail if p95 takes more milliseconds than this")
	flag.Parse()

	var err error
	if *gate {
		err = check(*index, "eval/results.json")
	} else if *dump != "" {
		err = dumpPassages(*index, *dump)
	} else if *speed {
		err = timeSearches(*index, *budget)
	} else if *tune {
		err = compare(*pages, *model)
	} else {
		err = report(*index, *half, *reference, *out)
	}
	if err != nil {
		log.Fatal(err)
	}
}

func questions(half string) ([]eval.Question, error) {
	all, err := eval.Questions()
	if err != nil {
		return nil, err
	}
	out := slices.DeleteFunc(all, func(q eval.Question) bool { return q.Half != half })
	if len(out) == 0 {
		return nil, fmt.Errorf("no questions in half %q", half)
	}
	return out, nil
}

func average(values []float64) float64 {
	sum := 0.0
	for _, v := range values {
		sum += v
	}
	return sum / float64(len(values))
}

type setting struct {
	name    string
	dims    int
	options search.Options
}

// first holds the values chosen before any measurement. search.Defaults holds the ones chosen with this list.
var first = search.Options{
	Keyword:      keyword.Options{K1: 1.2, B: 0.75, TitleBoost: 2, HeadingBoost: 2, Shards: 1},
	PassageWords: 200,
}

// settings changes one thing at a time from the first values, so each effect is visible.
func settings() []setting {
	out := []setting{{"first values", 256, first}}
	add := func(name string, change func(*setting)) {
		s := setting{name, 256, first}
		change(&s)
		out = append(out, s)
	}
	for _, b := range [][2]float64{{1, 1}, {3, 2}, {4, 3}} {
		add(fmt.Sprintf("title x%v, headings x%v", b[0], b[1]), func(s *setting) {
			s.options.Keyword.TitleBoost, s.options.Keyword.HeadingBoost = b[0], b[1]
		})
	}
	for _, k := range [][2]float64{{0.9, 0.4}, {1.5, 0.75}, {1.2, 0.5}} {
		add(fmt.Sprintf("k1 %v, b %v", k[0], k[1]), func(s *setting) { s.options.Keyword.K1, s.options.Keyword.B = k[0], k[1] })
	}
	for _, words := range []int{120, 300} {
		add(fmt.Sprintf("%d-word passages", words), func(s *setting) { s.options.PassageWords = words })
	}
	for _, dims := range []int{128, 512} {
		add(fmt.Sprintf("%d numbers per vector", dims), func(s *setting) { s.dims = dims })
	}
	// The best boosts again, with longer passages to stay under 40,000 of them.
	for _, words := range []int{240, 300} {
		add(fmt.Sprintf("title x4, headings x3, %d-word passages", words), func(s *setting) {
			s.options.Keyword.TitleBoost, s.options.Keyword.HeadingBoost, s.options.PassageWords = 4, 3, words
		})
	}
	add("title x6, headings x4, 300-word passages", func(s *setting) {
		s.options.Keyword.TitleBoost, s.options.Keyword.HeadingBoost, s.options.PassageWords = 6, 4, 300
	})
	return out
}

func compare(pagesDir, modelDir string) error {
	list, err := questions("tune")
	if err != nil {
		return err
	}
	pages, err := sites.LoadPages(pagesDir)
	if err != nil {
		return err
	}
	m, err := meaning.Load(modelDir)
	if err != nil {
		return err
	}
	fmt.Println("| Setting | Passages | Keyword | Meaning | Combined |\n|---|---:|---:|---:|---:|")
	for _, s := range settings() {
		x := search.Build(pages, m.Compact(s.dims), s.options)
		fmt.Printf("| %s | %d |", s.name, x.Passages())
		for _, mode := range modes {
			fmt.Printf(" %.3f |", average(x.Measure(list, mode).NDCG))
		}
		fmt.Println()
	}
	return nil
}

type score struct {
	Average float64 `json:"average"`
	Low     float64 `json:"low"`
	High    float64 `json:"high"`
}

func scored(values []float64) score {
	low, high := eval.Interval(values, seed)
	return score{average(values), low, high}
}

type method struct {
	Method string             `json:"method"`
	NDCG   score              `json:"ndcg10"`
	MRR    score              `json:"mrr10"`
	Recall score              `json:"recall20"`
	Kinds  map[string]float64 `json:"ndcg10ByKind"`
}

// loss is a question where combined search did worse than one of its parts.
type loss struct {
	ID       string  `json:"id"`
	Text     string  `json:"text"`
	Keyword  float64 `json:"keyword"`
	Meaning  float64 `json:"meaning"`
	Combined float64 `json:"combined"`
}

type results struct {
	Half      string   `json:"half"`
	Questions int      `json:"questions"`
	Passages  int      `json:"passages"`
	Methods   []method `json:"methods"`
	Losses    []loss   `json:"losses"`
}

func report(indexPath, half, referencePath, out string) error {
	list, err := questions(half)
	if err != nil {
		return err
	}
	x, err := open(indexPath)
	if err != nil {
		return err
	}
	r := results{Half: half, Questions: len(list), Passages: x.Passages(), Losses: []loss{}}
	add := func(name string, q search.Quality) {
		m := method{name, scored(q.NDCG), scored(q.MRR), scored(q.Recall), map[string]float64{}}
		for _, kind := range []string{"exact", "plain", "reworded"} {
			var values []float64
			for i, question := range list {
				if question.Kind == kind {
					values = append(values, q.NDCG[i])
				}
			}
			m.Kinds[kind] = average(values)
		}
		r.Methods = append(r.Methods, m)
	}
	found := map[search.Mode]search.Quality{}
	for _, mode := range modes {
		found[mode] = x.Measure(list, mode)
		add(string(mode), found[mode])
	}
	if referencePath != "" {
		q, err := reference(referencePath, list)
		if err != nil {
			return err
		}
		add("all-MiniLM-L6-v2", q)
	}
	for i, q := range list {
		l := loss{q.ID, q.Text, found[search.Keyword].NDCG[i], found[search.Meaning].NDCG[i], found[search.Hybrid].NDCG[i]}
		if l.Combined < max(l.Keyword, l.Meaning) {
			r.Losses = append(r.Losses, l)
		}
	}
	slices.SortStableFunc(r.Losses, func(a, b loss) int {
		x, y := max(a.Keyword, a.Meaning)-a.Combined, max(b.Keyword, b.Meaning)-b.Combined
		switch {
		case x > y:
			return -1
		case x < y:
			return 1
		}
		return 0
	})

	fmt.Printf("%d questions (%s), %d passages\n\n", r.Questions, half, r.Passages)
	fmt.Println("| Method | nDCG@10 | MRR@10 | Recall@20 | Exact | Plain | Reworded |\n|---|---|---|---|---:|---:|---:|")
	show := func(s score) string { return fmt.Sprintf("%.3f (%.3f to %.3f)", s.Average, s.Low, s.High) }
	for _, m := range r.Methods {
		fmt.Printf("| %s | %s | %s | %s | %.3f | %.3f | %.3f |\n", m.Method, show(m.NDCG), show(m.MRR), show(m.Recall), m.Kinds["exact"], m.Kinds["plain"], m.Kinds["reworded"])
	}
	fmt.Printf("\nCombined did worse than one of its parts on %d questions:\n\n| Question | Keyword | Meaning | Combined |\n|---|---:|---:|---:|\n", len(r.Losses))
	for _, l := range r.Losses {
		fmt.Printf("| `%s` | %.3f | %.3f | %.3f |\n", l.Text, l.Keyword, l.Meaning, l.Combined)
	}
	if out == "" {
		return nil
	}
	text, err := json.MarshalIndent(r, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(out, append(text, '\n'), 0o644)
}

func open(path string) (*search.Index, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return search.Open(f)
}

// timeSearches reports how long a search keeps one processor busy.
func timeSearches(path string, budget float64) error {
	x, err := open(path)
	if err != nil {
		return err
	}
	all, err := eval.Questions()
	if err != nil {
		return err
	}
	runtime.GOMAXPROCS(1)
	var took []float64
	for range 21 {
		for _, q := range all {
			start := time.Now()
			x.Search(q.Text, search.Hybrid, "", 20)
			took = append(took, float64(time.Since(start).Microseconds())/1000)
		}
	}
	// The first round warms the caches.
	took = took[len(all):]
	slices.Sort(took)
	at := func(share float64) float64 { return took[int(share*float64(len(took)-1))] }
	fmt.Printf("%d searches over %d passages: p50 %.2f ms, p95 %.2f ms, p99 %.2f ms\n", len(took), x.Passages(), at(0.5), at(0.95), at(0.99))
	if budget > 0 && at(0.95) > budget {
		return fmt.Errorf("p95 is over the budget of %.0f ms", budget)
	}
	return nil
}

// check guards two promises: combined search keeps up with keyword search on the tuning half,
// and the published results come from this index and this code.
func check(indexPath, published string) error {
	x, err := open(indexPath)
	if err != nil {
		return err
	}
	measure := func(half string, mode search.Mode) (float64, error) {
		list, err := questions(half)
		if err != nil {
			return 0, err
		}
		return average(x.Measure(list, mode).NDCG), nil
	}
	combined, err := measure("tune", search.Hybrid)
	if err != nil {
		return err
	}
	words, err := measure("tune", search.Keyword)
	if err != nil {
		return err
	}
	fmt.Printf("tuning half: combined %.3f, keyword %.3f\n", combined, words)
	if combined < words {
		return errors.New("combined search fell behind keyword search")
	}
	text, err := os.ReadFile(published)
	if err != nil {
		return err
	}
	var r results
	if err := json.Unmarshal(text, &r); err != nil {
		return err
	}
	for _, mode := range modes {
		i := slices.IndexFunc(r.Methods, func(m method) bool { return m.Method == string(mode) })
		if i < 0 {
			return fmt.Errorf("%s has no results for %s", published, mode)
		}
		got, err := measure(r.Half, mode)
		if err != nil {
			return err
		}
		want := r.Methods[i].NDCG.Average
		fmt.Printf("%s half: %s %.4f, published %.4f\n", r.Half, mode, got, want)
		// Processors round a little differently, which can swap two nearly equal pages.
		if math.Abs(got-want) > 0.005 {
			return errors.New("the published results do not match")
		}
	}
	return nil
}

func dumpPassages(indexPath, out string) error {
	x, err := open(indexPath)
	if err != nil {
		return err
	}
	w, err := os.Create(out)
	if err != nil {
		return err
	}
	defer w.Close()
	lines := json.NewEncoder(w)
	for url, text := range x.Texts() {
		if err := lines.Encode(map[string]string{"url": url, "text": text}); err != nil {
			return err
		}
	}
	return w.Close()
}

// reference scores ranked pages that another model found: {"question id": ["url", ...]}.
func reference(path string, list []eval.Question) (search.Quality, error) {
	var q search.Quality
	text, err := os.ReadFile(path)
	if err != nil {
		return q, err
	}
	var ranked map[string][]string
	if err := json.Unmarshal(text, &ranked); err != nil {
		return q, err
	}
	for _, question := range list {
		urls, ok := ranked[question.ID]
		if !ok {
			return q, fmt.Errorf("%s has no answer for %s", path, question.ID)
		}
		targets := make([]eval.Target, len(urls))
		for i, u := range urls {
			targets[i] = eval.Target{URL: u}
		}
		q.Add(targets, question.Correct)
	}
	return q, nil
}
