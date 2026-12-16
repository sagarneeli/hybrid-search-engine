package search

import (
	"bytes"
	"fmt"
	"math"
	"os"
	"reflect"
	"strings"
	"sync"
	"testing"

	"github.com/sagarneeli/hybrid-search-engine/eval"
	"github.com/sagarneeli/hybrid-search-engine/internal/meaning"
	"github.com/sagarneeli/hybrid-search-engine/internal/page"
)

var loadModel = sync.OnceValues(func() (*meaning.Compact, error) {
	m, err := meaning.Load("../../data/model")
	if err != nil {
		return nil, err
	}
	return m.Compact(256), nil
})

var modes = []Mode{Hybrid, Keyword, Meaning}

// library holds one real page from each site.
var library = sync.OnceValues(func() (*Index, error) {
	var pages []page.Page
	for name, url := range map[string]string{
		"go": "https://go.dev/doc/effective_go", "k8s": "https://kubernetes.io/docs/concepts/configuration/manage-resources-containers/",
		"pg": "https://www.postgresql.org/docs/current/sql-createindex.html", "py": "https://docs.python.org/3/library/asyncio-task.html",
		"rust": "https://doc.rust-lang.org/book/ch04-01-what-is-ownership.html",
	} {
		body, err := os.ReadFile("../page/testdata/" + name + ".html")
		if err != nil {
			return nil, err
		}
		p, err := page.Extract(url, body)
		if err != nil {
			return nil, err
		}
		pages = append(pages, p)
	}
	m, err := loadModel()
	if err != nil {
		return nil, fmt.Errorf("run scripts/model.sh first: %w", err)
	}
	return Build(pages, m, Defaults), nil
})

func open(t testing.TB) *Index {
	t.Helper()
	x, err := library()
	if err != nil {
		t.Fatal(err)
	}
	return x
}

func build(t *testing.T, pages ...page.Page) *Index {
	t.Helper()
	m, err := loadModel()
	if err != nil {
		t.Fatal(err)
	}
	return Build(pages, m, Defaults)
}

func simple(url, title string, texts ...string) page.Page {
	p := page.Page{URL: url, Title: title}
	for i, text := range texts {
		p.Blocks = append(p.Blocks, page.Block{Headings: []string{title, fmt.Sprint("Part ", i+1)}, Text: text})
	}
	return p
}

func TestFusionByHand(t *testing.T) {
	got := fuse([]int{7, 5}, []int{5, 9})
	if len(got) != 3 || got[0].passage != 5 || math.Abs(got[0].score-(1.0/62+1.0/61)) > 1e-12 {
		t.Fatalf("got %+v", got)
	}
	// 7 is first by keyword, and 9 is second by meaning.
	if got[1].passage != 7 || got[2].passage != 9 || got[1].score != 1.0/61 || got[2].score != 1.0/62 {
		t.Errorf("got %+v", got)
	}
}

func TestExplanationAddsUp(t *testing.T) {
	questions, err := eval.Questions()
	if err != nil {
		t.Fatal(err)
	}
	x := open(t)
	for _, q := range questions {
		for _, mode := range modes {
			results, _ := x.Search(q.Text, mode, "", 20)
			last := math.Inf(1)
			for _, r := range results {
				sum := 0.0
				if r.Keyword != nil {
					terms := 0.0
					for _, term := range r.Keyword.Terms {
						terms += term.Score
					}
					if math.Abs(terms-r.Keyword.Score) > 1e-9 {
						t.Fatalf("%q: words add up to %v, not %v", q.Text, terms, r.Keyword.Score)
					}
					sum += map[Mode]float64{Hybrid: r.Keyword.RRF, Keyword: r.Keyword.Score}[mode]
				}
				if r.Meaning != nil {
					sum += map[Mode]float64{Hybrid: r.Meaning.RRF, Meaning: r.Meaning.Score}[mode]
				}
				if math.Abs(sum-r.Score) > 1e-9 || r.Score > last || r.Score <= 0 {
					t.Fatalf("%q %s: parts add up to %v, score %v, the one before %v", q.Text, mode, sum, r.Score, last)
				}
				last = r.Score
			}
		}
	}
}

func TestSaveAndOpen(t *testing.T) {
	x := open(t)
	var file bytes.Buffer
	if err := x.Save(&file); err != nil {
		t.Fatal(err)
	}
	saved := file.Bytes()
	again, err := Open(bytes.NewReader(saved))
	if err != nil {
		t.Fatal(err)
	}
	for _, q := range []string{"limit memory for a pod", "unusual properties", "build an index without blocking"} {
		for _, mode := range modes {
			a, _ := x.Search(q, mode, "", 20)
			b, _ := again.Search(q, mode, "", 20)
			if len(a) == 0 || !reflect.DeepEqual(a, b) {
				t.Errorf("%q %s: results changed", q, mode)
			}
		}
	}
	for _, at := range []int{0, 20, len(saved) / 2, len(saved) - 1} {
		damaged := bytes.Clone(saved)
		damaged[at] ^= 1
		if _, err := Open(bytes.NewReader(damaged)); err == nil {
			t.Errorf("a file with byte %d changed was accepted", at)
		}
	}
	for _, size := range []int{0, 5, len(saved) / 2, len(saved) - 1} {
		if _, err := Open(bytes.NewReader(saved[:size])); err == nil {
			t.Errorf("a file cut to %d bytes was accepted", size)
		}
	}
}

func TestAwkwardQueries(t *testing.T) {
	x := open(t)
	for _, q := range []string{"", "  ", "???", "!!! ... ---", strings.Repeat("🎉", 200)} {
		for _, mode := range modes {
			if got, _ := x.Search(q, mode, "", 20); len(got) != 0 {
				t.Errorf("%.20q %s found %d results", q, mode, len(got))
			}
		}
	}
	for _, q := range []string{"what is it", "C++", "a", strings.Repeat("pod ", 5000), "\x00\xff pod"} {
		if got, _ := x.Search(q, Hybrid, "", 20); len(got) == 0 {
			t.Errorf("%.20q found nothing", q)
		}
	}
	if got, _ := build(t).Search("pod", Hybrid, "", 20); len(got) != 0 {
		t.Error("an empty index found something")
	}
}

func TestSiteFilter(t *testing.T) {
	var pages []page.Page
	for i := range 300 {
		pages = append(pages, simple(fmt.Sprintf("https://go.dev/doc/%d", i), "Memory limits", "memory limits for a pod that runs as number "+fmt.Sprint(i)))
	}
	for i := range 30 {
		pages = append(pages, simple(fmt.Sprintf("https://docs.python.org/3/%d", i), "Other", "a long text that says memory once among many other words "+fmt.Sprint(i)))
	}
	x := build(t, pages...)
	for _, mode := range modes {
		got, _ := x.Search("memory limits", mode, "python", 20)
		if len(got) != 20 {
			t.Errorf("%s: %d results", mode, len(got))
		}
		for _, r := range got {
			if r.Site != "python" {
				t.Errorf("%s: %s is from %s", mode, r.URL, r.Site)
			}
		}
	}
	if got, _ := x.Search("memory limits", Hybrid, "nowhere", 20); len(got) != 0 {
		t.Errorf("an unknown site gave %d results", len(got))
	}
}

func TestOnePageDoesNotFillTheList(t *testing.T) {
	texts := make([]string, 150)
	for i := range texts {
		texts[i] = fmt.Sprintf("memory memory limits described in short form as part %d", i)
	}
	pages := []page.Page{simple("https://go.dev/doc/big", "Memory limits", texts...)}
	for i := range 20 {
		pages = append(pages, simple(fmt.Sprintf("https://go.dev/doc/%d", i), "Small", "a small page about memory and several other things too"))
	}
	x := build(t, pages...)
	for _, mode := range modes {
		got, _ := x.Search("memory limits", mode, "", 20)
		big := 0
		for _, r := range got {
			if r.URL == "https://go.dev/doc/big" {
				big++
			}
		}
		if big == 0 || big > 3 || len(got) != 20 {
			t.Errorf("%s: %d of %d results are from one page", mode, big, len(got))
		}
	}
}

func TestResultsCarryTheirSource(t *testing.T) {
	got, timing := open(t).Search("what happens when a value is moved", Hybrid, "rust", 5)
	if len(got) == 0 {
		t.Fatal("nothing found")
	}
	r := got[0]
	if r.Site != "rust" || r.License == "" || r.Title != "What Is Ownership?" || r.Text == "" || !strings.HasPrefix(r.URL, "https://doc.rust-lang.org/") {
		t.Errorf("got %+v", r)
	}
	if timing.Keyword <= 0 || timing.Meaning <= 0 || timing.Fuse <= 0 {
		t.Errorf("got %+v", timing)
	}
}
