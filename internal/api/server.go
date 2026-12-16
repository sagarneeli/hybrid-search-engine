// Package api serves search over HTTP. It never records questions or addresses.
package api

import (
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/sagarneeli/hybrid-search-engine/internal/answer"
	"github.com/sagarneeli/hybrid-search-engine/internal/live"
	"github.com/sagarneeli/hybrid-search-engine/internal/search"
	"github.com/sagarneeli/hybrid-search-engine/internal/sites"
)

const (
	maxQuery   = 200
	maxResults = 20
)

type Config struct {
	Index   *search.Index
	Version string
	// Origins are the websites that may call this API from a browser.
	Origins []string
	// VisitorHeader is set by the host in front of the server. Empty means the connection's own address.
	VisitorHeader string
	Log           *slog.Logger
	// Answers writes answers from search results.
	Answers *answer.Answerer
	// Live runs crawls that visitors start.
	Live *live.Manager
	// Now replaces the clock in tests.
	Now func() time.Time
}

type server struct {
	Config
	metrics  *metrics
	searches *limiter
	answers  *limiter
}

func New(c Config) http.Handler {
	if c.Now == nil {
		c.Now = time.Now
	}
	s := &server{Config: c, metrics: newMetrics(), searches: newLimiter(60, time.Minute, c.Now), answers: newLimiter(5, time.Hour, c.Now)}
	mux := http.NewServeMux()
	handle := func(method, route string, h http.HandlerFunc) {
		mux.Handle(strings.TrimSpace(method+" "+route), s.watch(route, h))
	}
	handle("GET", "/healthz", s.health)
	handle("GET", "/metrics", s.metrics.serve)
	handle("GET", "/v1/search", s.search)
	if c.Answers != nil {
		handle("POST", "/v1/answer", s.answer)
	}
	if c.Live != nil {
		handle("POST", "/v1/crawls", s.startCrawl)
		handle("GET", "/v1/crawls/{id}/events", s.watchCrawl)
		handle("DELETE", "/v1/crawls/{id}", s.stopCrawl)
	}
	// The address may hold anything, so it is recorded only as "other".
	mux.Handle("/", s.watch("other", http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		fail(w, http.StatusNotFound, "not_found", "There is nothing at this address.")
	})))
	return s.headers(mux)
}

func (s *server) headers(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Content-Security-Policy", "default-src 'none'; frame-ancestors 'none'")
		h.Set("Cache-Control", "no-store")
		h.Set("Vary", "Origin")
		if origin := r.Header.Get("Origin"); slices.Contains(s.Origins, origin) {
			h.Set("Access-Control-Allow-Origin", origin)
			h.Set("Access-Control-Expose-Headers", "Retry-After, Server-Timing")
			h.Set("Timing-Allow-Origin", origin)
			if r.Method == http.MethodOptions {
				h.Set("Access-Control-Allow-Methods", "GET, POST, DELETE")
				h.Set("Access-Control-Allow-Headers", "Content-Type, Last-Event-ID")
				h.Set("Access-Control-Max-Age", "7200")
			}
		}
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func (s *server) health(w http.ResponseWriter, _ *http.Request) {
	reply(w, map[string]any{
		"status": "ok", "version": s.Version, "index": s.Index.ID(), "crawled": s.Index.Crawled(),
		"pages": s.Index.Pages(), "passages": s.Index.Passages(),
	})
}

type searchReply struct {
	Mode    search.Mode     `json:"mode"`
	Results []search.Result `json:"results"`
}

// maySearch runs before anything that searches, because searching is the costly part.
func (s *server) maySearch(w http.ResponseWriter, r *http.Request) bool {
	return s.within(w, r, s.searches, "too_many_searches", "You have searched a lot in the last minute. Please wait a little.")
}

func (s *server) search(w http.ResponseWriter, r *http.Request) {
	if !s.maySearch(w, r) {
		return
	}
	query := r.URL.Query()
	results, timing, mode, ok := s.find(w, query.Get("q"), query.Get("mode"), query.Get("site"), query.Get("crawl"), maxResults)
	if !ok {
		return
	}
	w.Header().Set("Server-Timing", fmt.Sprintf("keyword;dur=%.3f, meaning;dur=%.3f, fuse;dur=%.3f",
		ms(timing.Keyword), ms(timing.Meaning), ms(timing.Fuse)))
	reply(w, searchReply{mode, results})
}

// find checks what a visitor asked for and searches. If something is wrong, it answers with an error.
func (s *server) find(w http.ResponseWriter, q, mode, site, crawl string, n int) ([]search.Result, search.Timing, search.Mode, bool) {
	none := func() ([]search.Result, search.Timing, search.Mode, bool) { return nil, search.Timing{}, "", false }
	q, ok := question(w, q)
	if !ok {
		return none()
	}
	how := cmp.Or(search.Mode(mode), search.Hybrid)
	if how != search.Hybrid && how != search.Keyword && how != search.Meaning {
		fail(w, http.StatusBadRequest, "mode_unknown", "Choose hybrid, keyword or meaning.")
		return none()
	}
	if site != "" && !slices.ContainsFunc(sites.All, func(x sites.Site) bool { return x.ID == site }) {
		fail(w, http.StatusBadRequest, "site_unknown", "That site is not part of this search.")
		return none()
	}
	index, ok := s.chosenIndex(w, crawl)
	if !ok {
		return none()
	}
	if s.Live != nil {
		defer s.Live.Gate.Enter()()
	}
	results, timing := index.Search(q, how, site, n)
	if results == nil {
		results = []search.Result{}
	}
	s.metrics.stages(timing)
	return results, timing, how, true
}

// chosenIndex is the main index, or the pages of one visitor's crawl.
func (s *server) chosenIndex(w http.ResponseWriter, crawl string) (*search.Index, bool) {
	if crawl == "" {
		return s.Index, true
	}
	if s.Live == nil {
		crawlUnknown(w)
		return nil, false
	}
	index, err := s.Live.Index(crawl)
	switch {
	case errors.Is(err, live.ErrRunning):
		fail(w, http.StatusConflict, "crawl_running", "This crawl is still running. You can search its pages when it ends.")
	case err != nil:
		crawlUnknown(w)
	}
	return index, err == nil
}

// question checks the text a visitor typed.
func question(w http.ResponseWriter, q string) (string, bool) {
	q = strings.TrimSpace(q)
	if q == "" {
		fail(w, http.StatusBadRequest, "query_missing", "Type something to search for.")
		return "", false
	}
	if utf8.RuneCountInString(q) > maxQuery {
		fail(w, http.StatusBadRequest, "query_too_long", fmt.Sprintf("Use at most %d characters.", maxQuery))
		return "", false
	}
	return q, true
}

func ms(d time.Duration) float64 { return float64(d) / float64(time.Millisecond) }

func reply(w http.ResponseWriter, body any) {
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(body)
}

// fail sends the one error shape that every endpoint uses.
func fail(w http.ResponseWriter, status int, code, message string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(map[string]any{"error": map[string]string{"code": code, "message": message}})
}
