package crawl

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"runtime"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/sagarneeli/hybrid-search-engine/internal/fetch"
)

func TestNormalize(t *testing.T) {
	const base = "https://Example.com/docs/a/page.html?x=1#top"
	for href, want := range map[string]string{
		"#part":                      "https://example.com/docs/a/page.html?x=1",
		"../b/":                      "https://example.com/docs/b/",
		"https://example.com:443":    "https://example.com/",
		"/c?utm_source=x&b=2&utm_a=": "https://example.com/c?b=2",
		"/c?gclid=1":                 "https://example.com/c",
		"//other.org/x":              "https://other.org/x",
		"mailto:a@example.com":       "",
		"javascript:alert(1)":        "",
		"/guide.pdf":                 "",
		"/image.PNG":                 "",
		"http://[bad":                "",
	} {
		got, ok := Normalize(base, href)
		if got != want || ok != (want != "") {
			t.Errorf("Normalize(%q) = %q, %v; want %q", href, got, ok, want)
		}
	}
}

// web serves pages made of text and links, and counts the visits to each.
type web struct {
	*httptest.Server
	mu     sync.Mutex
	visits map[string]int
}

func newWeb(t *testing.T, pages map[string]string) *web {
	w := &web{visits: map[string]int{}}
	w.Server = httptest.NewServer(http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		w.mu.Lock()
		w.visits[r.URL.Path]++
		w.mu.Unlock()
		body, ok := pages[r.URL.Path]
		if !ok {
			http.NotFound(rw, r)
			return
		}
		rw.Header().Set("Content-Type", "text/html")
		fmt.Fprint(rw, body)
	}))
	t.Cleanup(w.Close)
	return w
}

func body(title, text string, links ...string) string {
	var b strings.Builder
	fmt.Fprintf(&b, "<main><h1>%s</h1><p>%s</p></main><nav>", title, text)
	for _, l := range links {
		fmt.Fprintf(&b, "<a href=%q>x</a>", l)
	}
	return b.String() + "</nav>"
}

// essay gives each seed its own long text.
func essay(seed, words int) string {
	var b strings.Builder
	for i := range words {
		fmt.Fprintf(&b, "w%d ", (seed*7919+i*i*31)%9973)
	}
	return b.String()
}

type recorder struct {
	mu     sync.Mutex
	events []Event
}

func (r *recorder) add(e Event) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.events = append(r.events, e)
}

func (r *recorder) count(kind string) int {
	n := 0
	for _, e := range r.events {
		if e.Type == kind {
			n++
		}
	}
	return n
}

func (r *recorder) reason() string { return r.events[len(r.events)-1].Reason }

func clientFor(delay time.Duration, sites ...*web) (*fetch.Client, func(string) bool) {
	o := fetch.Options{AllowPrivate: true, MinDelay: delay}
	for _, s := range sites {
		o.Hosts = append(o.Hosts, strings.TrimPrefix(s.URL, "http://"))
	}
	return fetch.New(o), func(u string) bool {
		return slices.ContainsFunc(sites, func(s *web) bool { return strings.HasPrefix(u, s.URL) })
	}
}

var roomy = Limits{Pages: 100, Depth: 10, Workers: 8, Time: 20 * time.Second}

func TestEachPageOnce(t *testing.T) {
	w := newWeb(t, map[string]string{
		"/":  body("Home", essay(1, 200), "/a", "/b", "/", "/a#x", "https://outside.example/"),
		"/a": body("A", essay(2, 200), "/b", "/"),
		"/b": body("B", essay(3, 200), "/a", "/missing"),
	})
	c, scope := clientFor(0, w)
	var r recorder
	pages, err := Run(t.Context(), c, []string{w.URL + "/"}, scope, roomy, r.add)
	if err != nil || len(pages) != 3 || r.count("page") != 3 {
		t.Fatalf("%d pages, %d page events, %v", len(pages), r.count("page"), err)
	}
	for path, n := range w.visits {
		if n != 1 {
			t.Errorf("%s was fetched %d times", path, n)
		}
	}
	for i, e := range r.events {
		if e.Seq != i+1 {
			t.Fatalf("event %d has number %d", i+1, e.Seq)
		}
		if e.Type == "page" && e.Title == "B" && e.From != w.URL+"/" {
			t.Errorf("B was found from %q", e.From)
		}
	}
	if r.count("skipped") != 1 || r.reason() != "every page was read" {
		t.Errorf("%d skipped, finished because %q", r.count("skipped"), r.reason())
	}
}

func TestRepeatsAreSkipped(t *testing.T) {
	text := essay(5, 400)
	w := newWeb(t, map[string]string{
		"/":      body("Home", essay(1, 200), "/a", "/copy", "/c", "/print", "/s1", "/s2"),
		"/a":     body("A", text),
		"/copy":  body("A", strings.Replace(text, "w", "v", 1)),
		"/c":     body("C", essay(9, 400)),
		"/print": "<link rel=canonical href='/a'>" + body("Print", essay(11, 400)),
		// Short pages that differ by one word are different pages.
		"/s1": body("S", "The limit is five seconds for this command."),
		"/s2": body("S", "The limit is nine seconds for this command."),
	})
	c, scope := clientFor(0, w)
	var r recorder
	pages, err := Run(t.Context(), c, []string{w.URL + "/"}, scope, roomy, r.add)
	if err != nil || len(pages) != 5 || r.count("repeat") != 2 {
		t.Errorf("%d pages and %d repeats, %v", len(pages), r.count("repeat"), err)
	}
}

func TestPagesFromOneTemplateAreKept(t *testing.T) {
	text := essay(5, 400)
	w := newWeb(t, map[string]string{
		"/":       body("Home", essay(1, 200), "/config", "/secret"),
		"/config": body("ConfigMap", "ConfigMap "+text),
		"/secret": body("Secret", "Secret "+text),
	})
	c, scope := clientFor(0, w)
	var r recorder
	pages, err := Run(t.Context(), c, []string{w.URL + "/"}, scope, roomy, r.add)
	if err != nil || len(pages) != 3 {
		t.Errorf("%d pages, %d repeats, %v", len(pages), r.count("repeat"), err)
	}
}

func TestPagesWithoutTextAreNotRepeats(t *testing.T) {
	w := newWeb(t, map[string]string{
		"/":  body("Home", essay(1, 200), "/a", "/b"),
		"/a": "<nav><a href='/c'>c</a></nav>",
		"/b": "<nav><a href='/c'>c</a></nav>",
		"/c": body("C", essay(3, 200)),
	})
	c, scope := clientFor(0, w)
	var r recorder
	pages, err := Run(t.Context(), c, []string{w.URL + "/"}, scope, roomy, r.add)
	if err != nil || len(pages) != 2 || r.count("repeat") != 0 || r.count("skipped") != 2 {
		t.Errorf("%d pages, %d repeats, %d skipped, %v", len(pages), r.count("repeat"), r.count("skipped"), err)
	}
}

func chain(n int) map[string]string {
	pages := map[string]string{}
	for i := range n {
		pages[fmt.Sprintf("/%d", i)] = body(fmt.Sprint("Page ", i), essay(i, 200), fmt.Sprintf("/%d", i+1))
	}
	return pages
}

func TestLimitsStopTheCrawl(t *testing.T) {
	for name, c := range map[string]struct {
		limits Limits
		delay  time.Duration
		pages  int
		reason string
	}{
		"pages": {Limits{Pages: 4, Depth: 50, Workers: 8, Time: time.Minute}, 0, 4, "the page limit was reached"},
		"depth": {Limits{Pages: 50, Depth: 2, Workers: 8, Time: time.Minute}, 0, 3, "every page was read"},
		"time":  {Limits{Pages: 50, Depth: 50, Workers: 8, Time: 250 * time.Millisecond}, 100 * time.Millisecond, -1, "the time limit was reached"},
	} {
		t.Run(name, func(t *testing.T) {
			w := newWeb(t, chain(20))
			client, scope := clientFor(c.delay, w)
			var r recorder
			pages, err := Run(t.Context(), client, []string{w.URL + "/0"}, scope, c.limits, r.add)
			if err != nil || r.reason() != c.reason || c.pages >= 0 && len(pages) != c.pages {
				t.Errorf("%d pages, %q, %v", len(pages), r.reason(), err)
			}
			if len(w.visits) > len(pages)+2 {
				t.Errorf("%d visits for %d pages", len(w.visits), len(pages))
			}
		})
	}
}

func TestSitesRunSideBySide(t *testing.T) {
	const delay = 40 * time.Millisecond
	var sites []*web
	var seeds []string
	for range 4 {
		w := newWeb(t, chain(5))
		sites, seeds = append(sites, w), append(seeds, w.URL+"/0")
	}
	c, scope := clientFor(delay, sites...)
	var r recorder
	start := time.Now()
	pages, err := Run(t.Context(), c, seeds, scope, roomy, r.add)
	if err != nil || len(pages) != 20 {
		t.Fatalf("%d pages, %v", len(pages), err)
	}
	// One after another would take at least 20 waits.
	if took := time.Since(start); took > 14*delay {
		t.Errorf("took %v", took)
	}
	if r.count("waiting") == 0 {
		t.Error("no worker reported its wait")
	}
}

func TestAForbiddenSiteIsSkippedOnce(t *testing.T) {
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(503) }))
	defer s.Close()
	c := fetch.New(fetch.Options{AllowPrivate: true, Hosts: []string{strings.TrimPrefix(s.URL, "http://")}})
	var r recorder
	pages, err := Run(t.Context(), c, []string{s.URL + "/a", s.URL + "/b", s.URL + "/c"}, func(string) bool { return true }, roomy, r.add)
	if err != nil || len(pages) != 0 || r.count("skipped") != 1 {
		t.Errorf("%d pages, %d skipped, %v", len(pages), r.count("skipped"), err)
	}
}

func TestCancelStopsWorkers(t *testing.T) {
	w := newWeb(t, chain(50))
	c, scope := clientFor(50*time.Millisecond, w)
	before := runtime.NumGoroutine()
	ctx, cancel := context.WithCancel(t.Context())
	time.AfterFunc(120*time.Millisecond, cancel)
	var r recorder
	if _, err := Run(ctx, c, []string{w.URL + "/0"}, scope, roomy, r.add); !errors.Is(err, context.Canceled) {
		t.Errorf("got %v", err)
	}
	if r.reason() != "the crawl was stopped" {
		t.Errorf("finished because %q", r.reason())
	}
	w.CloseClientConnections()
	for deadline := time.Now().Add(2 * time.Second); runtime.NumGoroutine() > before+2; time.Sleep(10 * time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatalf("%d goroutines, %d before", runtime.NumGoroutine(), before)
		}
	}
}
