package api

import (
	"bytes"
	"fmt"
	"maps"
	"net/http"
	"runtime/debug"
	"slices"
	"strconv"
	"sync"
	"time"

	"github.com/sagarneeli/hybrid-search-engine/internal/search"
)

var buckets = []float64{0.001, 0.0025, 0.005, 0.01, 0.025, 0.05, 0.1, 0.25, 0.5, 1, 2.5, 5, 10}

type histogram struct {
	counts []int
	total  int
	sum    float64
}

func (h *histogram) add(d time.Duration) {
	if h.counts == nil {
		h.counts = make([]int, len(buckets))
	}
	for i, limit := range buckets {
		if d.Seconds() <= limit {
			h.counts[i]++
		}
	}
	h.total++
	h.sum += d.Seconds()
}

type requestKey struct{ route, status string }

// metrics holds counts and times only, in the Prometheus text format.
type metrics struct {
	mu       sync.Mutex
	requests map[requestKey]int
	times    map[string]*histogram
	stage    map[string]*histogram
	answers  map[string]int
}

func newMetrics() *metrics {
	return &metrics{requests: map[requestKey]int{}, times: map[string]*histogram{}, stage: map[string]*histogram{}, answers: map[string]int{}}
}

func observe(m map[string]*histogram, name string, d time.Duration) {
	if m[name] == nil {
		m[name] = &histogram{}
	}
	m[name].add(d)
}

func (m *metrics) request(route string, status int, took time.Duration) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.requests[requestKey{route, strconv.Itoa(status)}]++
	observe(m.times, route, took)
}

func (m *metrics) answer(outcome string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.answers[outcome]++
}

func (m *metrics) stages(t search.Timing) {
	m.mu.Lock()
	defer m.mu.Unlock()
	observe(m.stage, "keyword", t.Keyword)
	observe(m.stage, "meaning", t.Meaning)
	observe(m.stage, "fuse", t.Fuse)
}

func (m *metrics) serve(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "text/plain; version=0.0.4")
	w.Write(m.text())
}

// text holds the lock that every request needs, so it must not wait for a visitor.
func (m *metrics) text() []byte {
	m.mu.Lock()
	defer m.mu.Unlock()
	w := new(bytes.Buffer)
	fmt.Fprintln(w, "# TYPE hse_requests_total counter")
	for _, k := range slices.SortedFunc(maps.Keys(m.requests), func(a, b requestKey) int {
		return slices.Compare([]string{a.route, a.status}, []string{b.route, b.status})
	}) {
		fmt.Fprintf(w, "hse_requests_total{route=%q,status=%q} %d\n", k.route, k.status, m.requests[k])
	}
	fmt.Fprintln(w, "# TYPE hse_answers_total counter")
	for _, outcome := range slices.Sorted(maps.Keys(m.answers)) {
		fmt.Fprintf(w, "hse_answers_total{outcome=%q} %d\n", outcome, m.answers[outcome])
	}
	show := func(name, label string, all map[string]*histogram) {
		fmt.Fprintf(w, "# TYPE %s histogram\n", name)
		for _, key := range slices.Sorted(maps.Keys(all)) {
			h := all[key]
			for i, limit := range buckets {
				fmt.Fprintf(w, "%s_bucket{%s=%q,le=\"%v\"} %d\n", name, label, key, limit, h.counts[i])
			}
			fmt.Fprintf(w, "%s_bucket{%s=%q,le=\"+Inf\"} %d\n", name, label, key, h.total)
			fmt.Fprintf(w, "%s_sum{%s=%q} %v\n%s_count{%s=%q} %d\n", name, label, key, h.sum, name, label, key, h.total)
		}
	}
	show("hse_request_seconds", "route", m.times)
	show("hse_search_stage_seconds", "stage", m.stage)
	return w.Bytes()
}

// recorder remembers the status. Unwrap lets streams flush through it.
type recorder struct {
	http.ResponseWriter
	status int
}

func (r *recorder) WriteHeader(status int) {
	if r.status == 0 {
		r.status = status
	}
	r.ResponseWriter.WriteHeader(status)
}

func (r *recorder) Write(b []byte) (int, error) {
	if r.status == 0 {
		r.status = http.StatusOK
	}
	return r.ResponseWriter.Write(b)
}

func (r *recorder) Unwrap() http.ResponseWriter { return r.ResponseWriter }

// watch counts and logs a request by its route, never by its address or question.
func (s *server) watch(route string, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start, rec := time.Now(), &recorder{ResponseWriter: w}
		defer func() {
			if problem := recover(); problem != nil {
				if problem == http.ErrAbortHandler {
					panic(problem)
				}
				s.Log.Error("panic", "route", route, "problem", fmt.Sprintf("%T", problem), "stack", string(debug.Stack()))
				if rec.status == 0 {
					fail(rec, http.StatusInternalServerError, "internal", "Something went wrong here. Please try again.")
				}
			}
			took := time.Since(start)
			s.metrics.request(route, rec.status, took)
			s.Log.Info("request", "route", route, "status", rec.status, "ms", ms(took))
		}()
		next.ServeHTTP(rec, r)
	})
}
