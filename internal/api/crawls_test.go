package api

import (
	"bufio"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/sagarneeli/hybrid-search-engine/internal/crawl"
	"github.com/sagarneeli/hybrid-search-engine/internal/fetch"
	"github.com/sagarneeli/hybrid-search-engine/internal/live"
)

// crawlServer runs the real API beside a small website. Every page except the first waits for release.
func crawlServer(t *testing.T) (api *httptest.Server, start string, release func()) {
	t.Helper()
	hold := make(chan struct{})
	site := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var n int
		if _, err := fmt.Sscanf(r.URL.Path, "/%d", &n); err != nil {
			http.NotFound(w, r)
			return
		}
		if n > 0 {
			select {
			case <-hold:
			case <-r.Context().Done():
				return
			}
		}
		w.Header().Set("Content-Type", "text/html")
		fmt.Fprintf(w, "<main><h1>Page %d</h1><p>Page number %d explains how zebras sleep standing up.</p><a href='/%d'>x</a></main>", n, n, n+1)
	}))
	c := config(t)
	inSite := func(u string) bool { return strings.HasPrefix(u, site.URL) }
	c.Live = live.New(t.Context(), live.Config{
		Client: fetch.New(fetch.Options{AllowPrivate: true, Hosts: []string{strings.TrimPrefix(site.URL, "http://")}}),
		Start:  inSite, Scope: inSite, Model: c.Index.Model(),
		Limits: crawl.Limits{Pages: 3, Depth: 9, Workers: 2, Time: 20 * time.Second},
	})
	api = httptest.NewUnstartedServer(New(c))
	// A stream must outlive the time allowed for reading a request.
	api.Config.ReadTimeout = 300 * time.Millisecond
	api.Start()
	open := true
	release = func() {
		if open {
			close(hold)
			open = false
		}
	}
	t.Cleanup(func() { release(); api.CloseClientConnections(); api.Close(); site.Close() })
	return api, site.URL + "/0", release
}

func call(t *testing.T, method, url, body string, headers ...string) *http.Response {
	t.Helper()
	r, err := http.NewRequestWithContext(t.Context(), method, url, strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < len(headers); i += 2 {
		r.Header.Set(headers[i], headers[i+1])
	}
	res, err := http.DefaultClient.Do(r)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { res.Body.Close() })
	return res
}

func errorOf(t *testing.T, res *http.Response) string {
	t.Helper()
	var body struct {
		Error struct{ Code, Message string }
	}
	if err := json.NewDecoder(res.Body).Decode(&body); err != nil || body.Error.Message == "" {
		t.Fatalf("not an error body: %v", err)
	}
	return fmt.Sprint(res.StatusCode, " ", body.Error.Code)
}

func startCrawl(t *testing.T, api, start, visitor string) (id string, place int) {
	t.Helper()
	res := call(t, "POST", api+"/v1/crawls", `{"seeds":["`+start+`"]}`, "cf-connecting-ip", visitor)
	if res.StatusCode != http.StatusAccepted {
		t.Fatal(errorOf(t, res))
	}
	var body struct {
		ID    string
		Place int
	}
	if err := json.NewDecoder(res.Body).Decode(&body); err != nil {
		t.Fatal(err)
	}
	return body.ID, body.Place
}

type sent struct{ id, event, data string }

// next reads one event, skipping comments.
func next(t *testing.T, lines *bufio.Scanner) (sent, bool) {
	t.Helper()
	var s sent
	for lines.Scan() {
		name, value, _ := strings.Cut(lines.Text(), ": ")
		switch name {
		case "id":
			s.id = value
		case "event":
			s.event = value
		case "data":
			s.data = value
		case "":
			if s.event != "" {
				return s, true
			}
		}
	}
	return s, false
}

func TestWatchACrawl(t *testing.T) {
	api, start, release := crawlServer(t)
	id, place := startCrawl(t, api.URL, start, "203.0.113.1")
	if place != 0 {
		t.Errorf("place %d", place)
	}
	res := call(t, "GET", api.URL+"/v1/crawls/"+id+"/events", "")
	if res.Header.Get("Content-Type") != "text/event-stream" {
		t.Fatalf("got %s", res.Header.Get("Content-Type"))
	}
	lines := bufio.NewScanner(res.Body)
	first, _ := next(t, lines)
	if first.id != "1" || first.event != "fetching" || !strings.Contains(first.data, start) {
		t.Errorf("first event is %+v", first)
	}
	if got := errorOf(t, call(t, "GET", api.URL+"/v1/search?q=zebras&crawl="+id, "")); got != "409 crawl_running" {
		t.Errorf("searching too early got %s", got)
	}
	time.Sleep(600 * time.Millisecond)
	release()
	count, last := 1, first
	for {
		s, ok := next(t, lines)
		if !ok {
			break
		}
		count++
		last = s
	}
	if last.event != "finished" || last.id != fmt.Sprint(count) {
		t.Fatalf("the stream broke after %d events at %+v", count, last)
	}

	again := bufio.NewScanner(call(t, "GET", api.URL+"/v1/crawls/"+id+"/events", "", "Last-Event-ID", "3").Body)
	if s, _ := next(t, again); s.id != "4" {
		t.Errorf("after event 3 came %+v", s)
	}

	body := get(New(config(t)), "/v1/search?q=zebras&mode=keyword").Body.String()
	if strings.Contains(body, "zebras") {
		t.Error("an ordinary search shows pages from a crawl")
	}
	var found struct{ Results []struct{ URL string } }
	json.NewDecoder(call(t, "GET", api.URL+"/v1/search?q=zebras&crawl="+id, "").Body).Decode(&found)
	if len(found.Results) != 3 {
		t.Errorf("searching the crawl found %+v", found)
	}
}

func TestCrawlErrors(t *testing.T) {
	api, start, _ := crawlServer(t)
	crawls := api.URL + "/v1/crawls"
	for body, want := range map[string]string{
		"{":                                  "400 body_invalid",
		"{}":                                 "400 seeds_refused",
		`{"seeds":["https://example.com/"]}`: "400 seeds_refused",
		`{"seeds":["` + strings.Repeat("a", 5000) + `"]}`: "400 body_invalid",
	} {
		if got := errorOf(t, call(t, "POST", crawls, body)); got != want {
			t.Errorf("%.30s got %s, want %s", body, got, want)
		}
	}
	for _, target := range []string{crawls + "/AAAA/events", api.URL + "/v1/search?q=a&crawl=AAAA"} {
		if got := errorOf(t, call(t, "GET", target, "")); got != "404 crawl_unknown" {
			t.Errorf("%s got %s", target, got)
		}
	}

	first, _ := startCrawl(t, api.URL, start, "203.0.113.1")
	body := `{"seeds":["` + start + `"]}`
	res := call(t, "POST", crawls, body, "cf-connecting-ip", "203.0.113.1")
	if after := res.Header.Get("Retry-After"); errorOf(t, res) != "429 crawl_too_soon" || after < "590" || after > "600" {
		t.Errorf("a second crawl got %d, Retry-After %s", res.StatusCode, after)
	}
	for i := range 3 {
		startCrawl(t, api.URL, start, fmt.Sprint("203.0.113.", 10+i))
	}
	res = call(t, "POST", crawls, body, "cf-connecting-ip", "203.0.113.99")
	if after := res.Header.Get("Retry-After"); errorOf(t, res) != "503 crawl_busy" || after == "" {
		t.Errorf("the fifth crawl got %d", res.StatusCode)
	}

	if res := call(t, "DELETE", crawls+"/"+first, ""); res.StatusCode != http.StatusNoContent {
		t.Errorf("stopping got %d", res.StatusCode)
	}
	lines := bufio.NewScanner(call(t, "GET", crawls+"/"+first+"/events", "").Body)
	var last sent
	for s, ok := next(t, lines); ok; s, ok = next(t, lines) {
		last = s
	}
	if !strings.Contains(last.data, "the crawl was stopped") {
		t.Errorf("ended with %+v", last)
	}
}
