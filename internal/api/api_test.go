package api

import (
	"bytes"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/sagarneeli/hybrid-search-engine/internal/meaning"
	"github.com/sagarneeli/hybrid-search-engine/internal/page"
	"github.com/sagarneeli/hybrid-search-engine/internal/search"
)

var testIndex = sync.OnceValues(func() (*search.Index, error) {
	m, err := meaning.Load("../../data/model")
	if err != nil {
		return nil, fmt.Errorf("run scripts/model.sh first: %w", err)
	}
	var pages []page.Page
	for url, text := range map[string]string{
		"https://kubernetes.io/docs/memory/":         "A container that uses more memory than its limit is stopped by the kernel.",
		"https://go.dev/doc/race":                    "The race detector finds data races while your program is running normally.",
		"https://docs.python.org/3/library/csv.html": "The csv module reads and writes tabular data in the CSV file format.",
	} {
		pages = append(pages, page.Page{URL: url, Title: "Title", Blocks: []page.Block{{Headings: []string{"Title"}, Text: text}}})
	}
	return search.Build(pages, m.Compact(256), search.Defaults), nil
})

type clock struct {
	mu  sync.Mutex
	now time.Time
}

func (c *clock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.now
}

func (c *clock) advance(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.now = c.now.Add(d)
}

func config(t testing.TB) Config {
	t.Helper()
	x, err := testIndex()
	if err != nil {
		t.Fatal(err)
	}
	return Config{Index: x, Version: "test", Origins: []string{"https://search.example"}, VisitorHeader: "cf-connecting-ip",
		Log: slog.New(slog.DiscardHandler)}
}

func get(h http.Handler, target string, headers ...string) *httptest.ResponseRecorder {
	r := httptest.NewRequest("GET", target, nil)
	for i := 0; i < len(headers); i += 2 {
		r.Header.Set(headers[i], headers[i+1])
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	return w
}

func code(t *testing.T, w *httptest.ResponseRecorder) string {
	t.Helper()
	var body struct {
		Error struct{ Code, Message string }
	}
	if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil || body.Error.Message == "" {
		t.Fatalf("not an error body: %s", w.Body)
	}
	return body.Error.Code
}

func TestSearchResponse(t *testing.T) {
	w := get(New(config(t)), "/v1/search?q="+url.QueryEscape("container memory limit"))
	if w.Code != 200 || w.Header().Get("Content-Type") != "application/json" {
		t.Fatalf("%d %s", w.Code, w.Body)
	}
	timing := w.Header().Get("Server-Timing")
	if !regexp.MustCompile(`^keyword;dur=[\d.]+, meaning;dur=[\d.]+, fuse;dur=[\d.]+$`).MatchString(timing) {
		t.Errorf("Server-Timing is %q", timing)
	}
	var body struct {
		Mode    string
		Results []map[string]any
	}
	if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if body.Mode != "hybrid" || len(body.Results) == 0 {
		t.Fatalf("got %s", w.Body)
	}
	first := body.Results[0]
	for _, name := range []string{"passage", "url", "title", "headings", "site", "license", "text", "score", "keyword", "meaning"} {
		if first[name] == nil {
			t.Errorf("%q is missing", name)
		}
	}
	if first["site"] != "kubernetes" {
		t.Errorf("first result is %v", first["url"])
	}
	if w := get(New(config(t)), "/v1/search?q=zzzz&mode=keyword"); !strings.Contains(w.Body.String(), `"results":[]`) {
		t.Errorf("no results should be an empty list: %s", w.Body)
	}
}

func TestBadRequests(t *testing.T) {
	h := New(config(t))
	for target, want := range map[string]string{
		"/v1/search":          "400 query_missing",
		"/v1/search?q=%20%20": "400 query_missing",
		"/v1/search?q=" + strings.Repeat("a", 201):            "400 query_too_long",
		"/v1/search?q=a&mode=magic":                           "400 mode_unknown",
		"/v1/search?q=a&site=example.com":                     "400 site_unknown",
		"/nothing":                                            "404 not_found",
		"/v1/search?q=" + strings.Repeat("%F0%9F%8E%89", 200): "200",
	} {
		w := get(h, target)
		got := fmt.Sprint(w.Code)
		if w.Code != 200 {
			got += " " + code(t, w)
		}
		if got != want {
			t.Errorf("%.40s: got %s, want %s", target, got, want)
		}
	}
}

func TestLimitsPerVisitor(t *testing.T) {
	c, now := config(t), &clock{now: time.Unix(1e9, 0)}
	c.Now = now.Now
	h := New(c)
	from := func(address string) *httptest.ResponseRecorder {
		return get(h, "/v1/search?q=memory", "cf-connecting-ip", address)
	}
	for i := range 60 {
		if w := from("203.0.113.9"); w.Code != 200 {
			t.Fatalf("search %d got %d", i+1, w.Code)
		}
	}
	w := from("203.0.113.9")
	if w.Code != 429 || w.Header().Get("Retry-After") != "60" || code(t, w) != "too_many_searches" {
		t.Errorf("search 61 got %d, Retry-After %q", w.Code, w.Header().Get("Retry-After"))
	}
	if w := from("203.0.113.10"); w.Code != 200 {
		t.Error("another visitor was limited too")
	}
	now.advance(time.Minute)
	if w := from("203.0.113.9"); w.Code != 200 {
		t.Error("the limit did not end")
	}

	// One home usually has a whole IPv6 /64.
	for i := range 60 {
		from(fmt.Sprintf("2001:db8:1:2::%x", i))
	}
	if w := from("2001:db8:1:2:ffff::1"); w.Code != 429 {
		t.Error("addresses in one /64 were counted apart")
	}
	if w := from("2001:db8:1:3::1"); w.Code != 200 {
		t.Error("another /64 was limited too")
	}
}

func TestOldVisitorsAreForgotten(t *testing.T) {
	now := &clock{now: time.Unix(1e9, 0)}
	l := newLimiter(1, time.Minute, now.Now)
	for i := range 1000 {
		l.allow(fmt.Sprint(i))
	}
	now.advance(2 * time.Minute)
	l.allow("new")
	if len(l.visitors) != 1 {
		t.Errorf("%d visitors are still in memory", len(l.visitors))
	}
}

func TestOrigins(t *testing.T) {
	h := New(config(t))
	if got := get(h, "/v1/search?q=a", "Origin", "https://search.example").Header().Get("Access-Control-Allow-Origin"); got != "https://search.example" {
		t.Errorf("the website got %q", got)
	}
	for _, origin := range []string{"https://evil.example", "https://search.example.evil.example", "null", "http://search.example"} {
		w := get(h, "/v1/search?q=a", "Origin", origin)
		if got := w.Header().Get("Access-Control-Allow-Origin"); got != "" {
			t.Errorf("%s got %q", origin, got)
		}
		if w.Header().Get("Vary") != "Origin" {
			t.Error("caches could mix up websites")
		}
	}
	r := httptest.NewRequest("OPTIONS", "/v1/answer", nil)
	r.Header.Set("Origin", "https://search.example")
	r.Header.Set("Access-Control-Request-Method", "POST")
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	if w.Code != 204 || !strings.Contains(w.Header().Get("Access-Control-Allow-Methods"), "POST") {
		t.Errorf("preflight got %d %v", w.Code, w.Header())
	}
}

func TestNothingPrivateInLogs(t *testing.T) {
	var logs bytes.Buffer
	c := config(t)
	c.Log = slog.New(slog.NewJSONHandler(&logs, nil))
	h := New(c)
	for _, target := range []string{"/v1/search?q=my-secret-question", "/my-secret-question", "/v1/search?q=a&mode=my-secret-question"} {
		get(h, target, "cf-connecting-ip", "198.51.100.77", "User-Agent", "my-secret-question")
	}
	metrics := get(h, "/metrics").Body.String()
	for _, secret := range []string{"my-secret-question", "198.51.100.77", "192.0.2.1"} {
		if strings.Contains(logs.String(), secret) || strings.Contains(metrics, secret) {
			t.Errorf("%s was recorded\n%s", secret, logs.String())
		}
	}
	if !strings.Contains(logs.String(), "/v1/search") {
		t.Errorf("requests are not logged: %s", logs.String())
	}
}

func TestMetrics(t *testing.T) {
	h := New(config(t))
	get(h, "/v1/search?q=memory")
	get(h, "/v1/search")
	body := get(h, "/metrics").Body.String()
	for _, want := range []string{
		`hse_requests_total{route="/v1/search",status="200"} 1`,
		`hse_requests_total{route="/v1/search",status="400"} 1`,
		`hse_request_seconds_count{route="/v1/search"} 2`,
		`hse_request_seconds_bucket{route="/v1/search",le="+Inf"} 2`,
		`hse_search_stage_seconds_count{stage="meaning"} 1`,
	} {
		if !strings.Contains(body, want+"\n") {
			t.Errorf("missing %s in\n%s", want, body)
		}
	}
}

// stuck is a visitor who asks for a page and never reads it.
type stuck struct {
	http.ResponseWriter
	writing chan struct{}
	release chan struct{}
	once    sync.Once
}

func (s *stuck) Write(b []byte) (int, error) {
	s.once.Do(func() { close(s.writing) })
	<-s.release
	return len(b), nil
}

func TestSlowMetricsReaderDoesNotHoldUpOthers(t *testing.T) {
	h := New(config(t))
	slow := &stuck{ResponseWriter: httptest.NewRecorder(), writing: make(chan struct{}), release: make(chan struct{})}
	defer close(slow.release)
	go h.ServeHTTP(slow, httptest.NewRequest("GET", "/metrics", nil))
	<-slow.writing
	done := make(chan struct{})
	go func() { get(h, "/v1/search?q=memory"); close(done) }()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Error("a search waited for the slow reader")
	}
}

func TestHealth(t *testing.T) {
	var body map[string]any
	w := get(New(config(t)), "/healthz")
	if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil || w.Code != 200 {
		t.Fatalf("%d %s", w.Code, w.Body)
	}
	if body["status"] != "ok" || body["version"] != "test" || body["pages"] != 3.0 || body["passages"] != 3.0 {
		t.Errorf("got %v", body)
	}
}

func TestOnePanicDoesNotStopTheServer(t *testing.T) {
	s := &server{Config: config(t), metrics: newMetrics()}
	w := get(s.watch("/broken", http.HandlerFunc(func(http.ResponseWriter, *http.Request) { panic("broken") })), "/broken")
	if w.Code != 500 || code(t, w) != "internal" {
		t.Errorf("got %d %s", w.Code, w.Body)
	}
}
