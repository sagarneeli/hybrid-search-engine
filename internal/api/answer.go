package api

import (
	"net/http"

	"github.com/sagarneeli/hybrid-search-engine/internal/answer"
)

func (s *server) answer(w http.ResponseWriter, r *http.Request) {
	if !s.maySearch(w, r) {
		return
	}
	var body struct{ Question, Mode, Site, Crawl string }
	if !read(w, r, &body) {
		return
	}
	results, _, mode, ok := s.find(w, body.Question, body.Mode, body.Site, body.Crawl, answer.Passages)
	if !ok || !s.within(w, r, s.answers, "too_many_answers", "You can ask for 5 answers an hour. Searching still works.") {
		return
	}
	out := openStream(w)
	// A failed send means the visitor left. That also ends r.Context(), which stops the AI request.
	out.send(0, "sources", searchReply{mode, results})
	outcome := "left"
	s.Answers.Stream(r.Context(), body.Question, results, func(e answer.Event) {
		if e.Type == "done" {
			outcome = e.Source
			if e.Reason != "" {
				outcome = e.Reason
			}
		}
		out.send(0, e.Type, e)
	})
	s.metrics.answer(outcome)
}
