package live

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/sagarneeli/hybrid-search-engine/internal/crawl"
	"github.com/sagarneeli/hybrid-search-engine/internal/fetch"
	"github.com/sagarneeli/hybrid-search-engine/internal/meaning"
	"github.com/sagarneeli/hybrid-search-engine/internal/search"
)

var model = sync.OnceValues(func() (*meaning.Compact, error) {
	m, err := meaning.Load("../../data/model")
	if err != nil {
		return nil, fmt.Errorf("run scripts/model.sh first: %w", err)
	}
	return m.Compact(64), nil
})

// slowSite is a chain of pages. Pages after the first wait until release is closed.
func slowSite(t *testing.T) (string, func()) {
	release := make(chan struct{})
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var n int
		if _, err := fmt.Sscanf(r.URL.Path, "/%d", &n); err != nil {
			http.NotFound(w, r)
			return
		}
		if n > 0 {
			select {
			case <-release:
			case <-r.Context().Done():
				return
			}
		}
		w.Header().Set("Content-Type", "text/html")
		fmt.Fprintf(w, "<main><h1>Page %d</h1><p>This page number %d describes how zebras live in the wild.</p><a href='/%d'>next</a></main>", n, n, n+1)
	}))
	once := sync.OnceFunc(func() { close(release) })
	t.Cleanup(func() { once(); s.Close() })
	return s.URL, once
}

type clock struct{ offset atomic.Int64 }

func (c *clock) Now() time.Time          { return time.Now().Add(time.Duration(c.offset.Load())) }
func (c *clock) advance(d time.Duration) { c.offset.Add(int64(d)) }

func manager(t *testing.T, site string) (*Manager, *clock) {
	t.Helper()
	m, err := model()
	if err != nil {
		t.Fatal(err)
	}
	now := &clock{}
	inSite := func(u string) bool { return strings.HasPrefix(u, site) }
	lm := New(t.Context(), Config{
		Client: fetch.New(fetch.Options{AllowPrivate: true, Hosts: []string{strings.TrimPrefix(site, "http://")}}),
		Start:  inSite, Scope: inSite, Model: m, Now: now.Now,
		Limits: crawl.Limits{Pages: 4, Depth: 10, Workers: 2, Time: 20 * time.Second},
	})
	return lm, now
}

func start(t *testing.T, m *Manager, visitor, site string) string {
	t.Helper()
	id, _, err := m.Start(visitor, []string{site + "/0"})
	if err != nil {
		t.Fatal(err)
	}
	return id
}

// all reads events until the crawl ends.
func all(t *testing.T, m *Manager, id string, after int) []crawl.Event {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	events, err := m.Events(ctx, id, after)
	if err != nil {
		t.Fatal(err)
	}
	var out []crawl.Event
	for e := range events {
		out = append(out, e)
	}
	if ctx.Err() != nil {
		t.Fatalf("the crawl did not end: %+v", out)
	}
	return out
}

func eventually(t *testing.T, what string, ok func() bool) {
	t.Helper()
	for deadline := time.Now().Add(5 * time.Second); !ok(); time.Sleep(2 * time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatal("never happened: " + what)
		}
	}
}

func TestCrawlThenSearch(t *testing.T) {
	site, release := slowSite(t)
	m, _ := manager(t, site)
	release()
	id := start(t, m, "a", site)
	events := all(t, m, id, 0)
	last := events[len(events)-1]
	if last.Type != "finished" || last.Reason != "the page limit was reached" {
		t.Errorf("ended with %+v", last)
	}
	x, err := m.Index(id)
	if err != nil || x.Pages() != 4 {
		t.Fatalf("no index of 4 pages: %v", err)
	}
	if got, _ := x.Search("where do zebras live", search.Hybrid, "", 5); len(got) == 0 || !strings.HasPrefix(got[0].URL, site) {
		t.Errorf("got %+v", got)
	}
}

func TestQueue(t *testing.T) {
	site, release := slowSite(t)
	m, _ := manager(t, site)
	var ids []string
	for i := range 4 {
		id, place, err := m.Start(fmt.Sprint("visitor ", i), []string{site + "/0"})
		if err != nil || place != i {
			t.Fatalf("crawl %d got place %d, %v", i, place, err)
		}
		ids = append(ids, id)
	}
	if _, _, err := m.Start("visitor 5", []string{site + "/0"}); !errors.Is(err, ErrBusy) {
		t.Errorf("the fifth crawl got %v", err)
	}
	// A refused crawl must not use up the visitor's turn, and a stopped one makes room.
	m.Stop(ids[1])
	if _, place, err := m.Start("visitor 5", []string{site + "/0"}); err != nil || place != 3 {
		t.Errorf("after a place was freed: place %d, %v", place, err)
	}
	if got := all(t, m, ids[1], 0); got[len(got)-1].Reason != "the crawl was stopped" {
		t.Errorf("the stopped crawl ended with %+v", got[len(got)-1])
	}
	release()
	events := all(t, m, ids[2], 0)
	if events[0].Type != "queued" || events[0].Place != 2 || events[1].Type != "queued" || events[1].Place != 1 {
		t.Errorf("the waiting visitor saw %+v", events[:2])
	}
}

func TestStartIsChecked(t *testing.T) {
	site, _ := slowSite(t)
	m, now := manager(t, site)
	for _, seeds := range [][]string{nil, {"https://example.com/"}, {site + "/0", "file:///etc/passwd"}, {site + "/1", site + "/2", site + "/3", site + "/4", site + "/5", site + "/6"}} {
		if _, _, err := m.Start("a", seeds); !errors.Is(err, ErrSeeds) {
			t.Errorf("%v got %v", seeds, err)
		}
	}
	start(t, m, "a", site)
	var soon TooSoonError
	if _, _, err := m.Start("a", []string{site + "/0"}); !errors.As(err, &soon) || soon.Wait <= 9*time.Minute {
		t.Errorf("a second crawl got %v", err)
	}
	now.advance(10 * time.Minute)
	if _, _, err := m.Start("a", []string{site + "/0"}); err != nil {
		t.Errorf("ten minutes later: %v", err)
	}
}

func TestReconnect(t *testing.T) {
	site, release := slowSite(t)
	m, _ := manager(t, site)
	id := start(t, m, "a", site)
	ctx, leave := context.WithCancel(t.Context())
	events, err := m.Events(ctx, id, 0)
	if err != nil {
		t.Fatal(err)
	}
	var seen []crawl.Event
	for len(seen) < 3 {
		seen = append(seen, <-events)
	}
	leave()
	release()
	seen = append(seen, all(t, m, id, seen[2].Seq)...)
	for i, e := range seen {
		if e.Seq != i+1 {
			t.Fatalf("event %d has number %d", i+1, e.Seq)
		}
	}
	// Each of the four pages is fetched and then kept, and then the crawl ends.
	if len(seen) != 9 || seen[len(seen)-1].Type != "finished" {
		t.Errorf("saw %d events, ending with %s", len(seen), seen[len(seen)-1].Type)
	}
	if again := all(t, m, id, 7); len(again) == 0 || again[0].Seq != 8 {
		t.Errorf("after event 7 came %+v", again)
	}
}

func TestAbandonedCrawlStops(t *testing.T) {
	site, _ := slowSite(t)
	m, now := manager(t, site)
	first, second := start(t, m, "a", site), start(t, m, "b", site)
	ctx, leave := context.WithCancel(t.Context())
	events, err := m.Events(ctx, first, 0)
	if err != nil {
		t.Fatal(err)
	}
	<-events
	now.advance(time.Minute)
	m.sweep()
	if m.running == nil || m.running.id != first {
		t.Fatal("a crawl with a listener was stopped")
	}
	if len(m.queue) != 0 {
		t.Error("a queued crawl without a listener kept its place")
	}
	leave()
	eventually(t, "the listener left", func() bool { m.mu.Lock(); defer m.mu.Unlock(); return m.crawls[first].listeners == 0 })
	now.advance(29 * time.Second)
	m.sweep()
	if m.running == nil {
		t.Error("stopped before 30 seconds")
	}
	now.advance(2 * time.Second)
	m.sweep()
	eventually(t, "the place was freed", func() bool { m.mu.Lock(); defer m.mu.Unlock(); return m.running == nil })
	_ = second
}

func TestExpiry(t *testing.T) {
	site, release := slowSite(t)
	m, now := manager(t, site)
	release()
	id := start(t, m, "a", site)
	all(t, m, id, 0)
	now.advance(29 * time.Minute)
	m.sweep()
	if _, err := m.Index(id); err != nil {
		t.Error("gone before 30 minutes")
	}
	now.advance(2 * time.Minute)
	m.sweep()
	if _, err := m.Index(id); !errors.Is(err, ErrUnknown) {
		t.Error("still there after 30 minutes")
	}
	if _, err := m.Events(t.Context(), id, 0); !errors.Is(err, ErrUnknown) {
		t.Errorf("events got %v", err)
	}
	if len(m.crawls) != 0 || len(m.last) != 0 {
		t.Error("old crawls or visitors are still in memory")
	}
}

func TestIDsAreRandom(t *testing.T) {
	site, _ := slowSite(t)
	m, _ := manager(t, site)
	a, b := start(t, m, "a", site), start(t, m, "b", site)
	// 26 letters of base 32 hold 130 bits.
	if a == b || !regexp.MustCompile("^[A-Z2-7]{26,}$").MatchString(a) {
		t.Errorf("got %s and %s", a, b)
	}
}

func TestSearchGoesFirst(t *testing.T) {
	site, release := slowSite(t)
	m, _ := manager(t, site)
	release()
	done := m.Gate.Enter()
	id := start(t, m, "a", site)
	events, err := m.Events(t.Context(), id, 0)
	if err != nil {
		t.Fatal(err)
	}
	if e := <-events; e.Type != "fetching" {
		t.Fatalf("first event is %s", e.Type)
	}
	select {
	case e := <-events:
		t.Fatalf("%s happened during a search", e.Type)
	case <-time.After(150 * time.Millisecond):
	}
	done()
	if e := <-events; e.Type != "page" {
		t.Errorf("after the search came %s", e.Type)
	}
}

func TestFirstEventIsQuick(t *testing.T) {
	site, _ := slowSite(t)
	m, _ := manager(t, site)
	begin := time.Now()
	events, err := m.Events(t.Context(), start(t, m, "a", site), 0)
	if err != nil {
		t.Fatal(err)
	}
	<-events
	if took := time.Since(begin); took > 200*time.Millisecond {
		t.Errorf("took %v", took)
	}
}
