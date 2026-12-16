// Package site is a small website for crawler tests. It has ordinary pages, traps and a stand-in for the AI provider.
package site

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"time"
)

// Request is one request for a page.
type Request struct {
	Path string
	At   time.Time
}

// Site records what was asked, so tests can check the crawler's manners.
type Site struct {
	mu   sync.Mutex
	seen []Request
	mux  *http.ServeMux
}

// Seen returns the requests so far and forgets them.
func (s *Site) Seen() []Request {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := s.seen
	s.seen = nil
	return out
}

func (s *Site) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if !strings.HasPrefix(r.URL.Path, "/ai/") {
		s.mu.Lock()
		s.seen = append(s.seen, Request{r.URL.Path, time.Now()})
		s.mu.Unlock()
	}
	s.mux.ServeHTTP(w, r)
}

var topics = []string{"anchor", "bellows", "compass", "dredge", "easel", "ferry", "gasket", "hinge", "ingot", "jetty", "kiln", "ladder", "mortar"}

// text makes paragraphs that differ from page to page, so no page counts as a repeat.
func text(n, paragraphs int) string {
	var b strings.Builder
	for p := range paragraphs {
		b.WriteString("<p>")
		for i := range 40 {
			k := n*31 + p*17 + i*i
			fmt.Fprintf(&b, "%s%d %s ", topics[k%len(topics)], k%997, topics[(k/7+i)%len(topics)])
		}
		b.WriteString("</p>\n")
	}
	return b.String()
}

func page(w http.ResponseWriter, title, body string, links ...string) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	fmt.Fprintf(w, "<!doctype html><html lang=en><title>%s</title><main><h1>%s</h1>%s<ul>", title, title, body)
	for _, l := range links {
		fmt.Fprintf(w, "<li><a href=%q>%s</a></li>", l, l)
	}
	fmt.Fprint(w, "</ul></main></html>")
}

// tree serves pages that each link to six more.
func tree(mux *http.ServeMux, name string, paragraphs int, wait time.Duration) {
	mux.HandleFunc("GET /"+name+"/{n}", func(w http.ResponseWriter, r *http.Request) {
		var n int
		if _, err := fmt.Sscan(r.PathValue("n"), &n); err != nil || n < 0 || n > 300 {
			http.NotFound(w, r)
			return
		}
		select {
		case <-time.After(wait):
		case <-r.Context().Done():
			return
		}
		links := []string{"/private/secret"}
		for i := 1; i <= 6; i++ {
			links = append(links, fmt.Sprintf("/%s/%d", name, n*6+i))
		}
		page(w, fmt.Sprintf("The %s manual, part %d", topics[n%len(topics)], n), text(n, paragraphs), links...)
	})
}

func New() *Site {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /robots.txt", func(w http.ResponseWriter, _ *http.Request) {
		fmt.Fprint(w, "User-agent: *\nDisallow: /private/\n")
	})
	tree(mux, "manual", 4, 0)
	tree(mux, "steady", 4, time.Second)
	tree(mux, "large", 700, 0)

	traps := []string{"/trap/metadata", "/trap/endless", "/trap/slow", "/trap/loop", "/trap/repeat", "/manual/0"}
	mux.HandleFunc("GET /traps", func(w http.ResponseWriter, _ *http.Request) { page(w, "Traps", text(500, 30), traps...) })
	mux.Handle("GET /trap/metadata", http.RedirectHandler("http://169.254.169.254/latest/meta-data/", http.StatusFound))
	mux.Handle("GET /trap/loop", http.RedirectHandler("/trap/loop", http.StatusFound))
	mux.HandleFunc("GET /trap/repeat", func(w http.ResponseWriter, _ *http.Request) { page(w, "Traps", text(500, 30)) })
	mux.HandleFunc("GET /trap/slow", func(_ http.ResponseWriter, r *http.Request) { <-r.Context().Done() })
	mux.HandleFunc("GET /trap/endless", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		for r.Context().Err() == nil {
			if _, err := fmt.Fprint(w, text(1, 10)); err != nil {
				return
			}
		}
	})
	mux.HandleFunc("POST /ai/chat/completions", ask)
	return &Site{mux: mux}
}

// ask answers as the AI provider does. Some words in the question make it misbehave.
func ask(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Messages []struct{ Content string }
	}
	if json.NewDecoder(r.Body).Decode(&body) != nil || len(body.Messages) == 0 || r.Header.Get("Authorization") == "" {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	question := body.Messages[len(body.Messages)-1].Content
	parts := []string{"The first passage ", "covers this [1]. ", "The second passage adds to it [2]."}
	switch {
	case strings.Contains(question, "unavailable"):
		w.WriteHeader(http.StatusServiceUnavailable)
		return
	case strings.Contains(question, "invented"):
		parts = []string{"The first passage covers this [1]. ", "The limit is 987654 pods [1]."}
	case strings.Contains(question, "garbled"):
		w.Header().Set("Content-Type", "text/event-stream")
		fmt.Fprint(w, "data: {\"choices\": [\n\ndata: <html>\n\n")
		return
	}
	w.Header().Set("Content-Type", "text/event-stream")
	for _, part := range parts {
		data, _ := json.Marshal(map[string]any{"choices": []any{map[string]any{"delta": map[string]string{"content": part}}}})
		fmt.Fprintf(w, "data: %s\n\n", data)
		http.NewResponseController(w).Flush()
	}
	fmt.Fprint(w, "data: {\"choices\":[{\"delta\":{},\"finish_reason\":\"stop\"}]}\n\ndata: [DONE]\n\n")
}
