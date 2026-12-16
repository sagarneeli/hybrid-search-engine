package api

import (
	"encoding/json"
	"errors"
	"math"
	"net/http"
	"strconv"
	"time"

	"github.com/sagarneeli/hybrid-search-engine/internal/live"
)

const maxBody = 4 << 10

// read decodes a small JSON body.
func read(w http.ResponseWriter, r *http.Request, into any) bool {
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxBody)).Decode(into); err != nil {
		fail(w, http.StatusBadRequest, "body_invalid", "The request could not be read.")
		return false
	}
	return true
}

func (s *server) startCrawl(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Seeds []string `json:"seeds"`
	}
	if !read(w, r, &body) {
		return
	}
	id, place, err := s.Live.Start(s.visitor(r), body.Seeds)
	var soon live.TooSoonError
	switch {
	case errors.Is(err, live.ErrSeeds):
		fail(w, http.StatusBadRequest, "seeds_refused", "Choose one to five of the listed start pages.")
	case errors.As(err, &soon):
		w.Header().Set("Retry-After", strconv.Itoa(int(math.Ceil(soon.Wait.Seconds()))))
		fail(w, http.StatusTooManyRequests, "crawl_too_soon", "You can start one crawl every 10 minutes.")
	case errors.Is(err, live.ErrBusy):
		w.Header().Set("Retry-After", "60")
		fail(w, http.StatusServiceUnavailable, "crawl_busy", "Several crawls are already waiting. Please try again in a minute.")
	case err != nil:
		panic(err)
	default:
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusAccepted)
		json.NewEncoder(w).Encode(map[string]any{"id": id, "place": place})
	}
}

func (s *server) watchCrawl(w http.ResponseWriter, r *http.Request) {
	after, _ := strconv.Atoi(r.Header.Get("Last-Event-ID"))
	events, err := s.Live.Events(r.Context(), r.PathValue("id"), after)
	if err != nil {
		crawlUnknown(w)
		return
	}
	out := openStream(w)
	beat := time.NewTicker(heartbeat)
	defer beat.Stop()
	for {
		select {
		case e, ok := <-events:
			if !ok || out.send(e.Seq, e.Type, e) != nil {
				return
			}
		case <-beat.C:
			if out.ping() != nil {
				return
			}
		}
	}
}

func (s *server) stopCrawl(w http.ResponseWriter, r *http.Request) {
	s.Live.Stop(r.PathValue("id"))
	w.WriteHeader(http.StatusNoContent)
}

func crawlUnknown(w http.ResponseWriter) {
	fail(w, http.StatusNotFound, "crawl_unknown", "This crawl is over. Its pages are kept for 30 minutes.")
}
