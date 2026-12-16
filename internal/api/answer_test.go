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

	"github.com/sagarneeli/hybrid-search-engine/internal/answer"
)

func answerServer(t *testing.T, reply http.HandlerFunc) (string, http.Handler) {
	t.Helper()
	model := httptest.NewServer(reply)
	t.Cleanup(model.Close)
	c := config(t)
	c.Answers = answer.New(answer.Config{Key: "secret", URL: model.URL, Models: []string{"a"}, Daily: 20})
	h := New(c)
	api := httptest.NewServer(h)
	t.Cleanup(func() { api.CloseClientConnections(); api.Close() })
	return api.URL, h
}

func events(t *testing.T, res *http.Response) []sent {
	t.Helper()
	var all []sent
	lines := bufio.NewScanner(res.Body)
	lines.Buffer(nil, 1<<20)
	for s, ok := next(t, lines); ok; s, ok = next(t, lines) {
		all = append(all, s)
	}
	return all
}

func TestAnswer(t *testing.T) {
	url, h := answerServer(t, func(w http.ResponseWriter, _ *http.Request) {
		fmt.Fprint(w, "data: {\"choices\":[{\"delta\":{\"content\":\"It is in the first source [1].\"},\"finish_reason\":\"stop\"}]}\n\n")
	})
	res := call(t, "POST", url+"/v1/answer", `{"question":"memory limit"}`)
	got := events(t, res)
	if len(got) != 3 || got[0].event != "sources" || got[1].event != "sentence" || got[2].event != "done" {
		t.Fatalf("got %+v", got)
	}
	var sources struct{ Results []struct{ URL, Text string } }
	json.Unmarshal([]byte(got[0].data), &sources)
	if len(sources.Results) == 0 || len(sources.Results) > answer.Passages || sources.Results[0].Text == "" {
		t.Errorf("sources are %s", got[0].data)
	}
	if got[1].data != `{"text":"It is in the first source [1]."}` {
		t.Errorf("sentence is %s", got[1].data)
	}
	if m := get(h, "/metrics").Body.String(); !strings.Contains(m, `hse_answers_total{outcome="model"} 1`) {
		t.Error("the answer was not counted")
	}
}

func TestAnswerErrorsAndLimit(t *testing.T) {
	url, _ := answerServer(t, func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusTooManyRequests) })
	for body, want := range map[string]string{
		"{":                            "400 body_invalid",
		"{}":                           "400 query_missing",
		`{"question":"a","site":"x"}`:  "400 site_unknown",
		`{"question":"a","mode":"x"}`:  "400 mode_unknown",
		`{"question":"a","crawl":"x"}`: "404 crawl_unknown",
		`{"question":"` + strings.Repeat("a", 201) + `"}`: "400 query_too_long",
	} {
		if got := errorOf(t, call(t, "POST", url+"/v1/answer", body, "cf-connecting-ip", "203.0.113.7")); got != want {
			t.Errorf("%.40s got %s, want %s", body, got, want)
		}
	}
	// Mistakes do not count towards the limit.
	for range 5 {
		got := events(t, call(t, "POST", url+"/v1/answer", `{"question":"memory"}`, "cf-connecting-ip", "203.0.113.7"))
		if last := got[len(got)-1]; last.event != "done" || !strings.Contains(last.data, "rate_limited") {
			t.Fatalf("ended with %+v", last)
		}
	}
	res := call(t, "POST", url+"/v1/answer", `{"question":"memory"}`, "cf-connecting-ip", "203.0.113.7")
	if after := res.Header.Get("Retry-After"); errorOf(t, res) != "429 too_many_answers" || after == "" {
		t.Errorf("the sixth answer got %d", res.StatusCode)
	}
}

func TestAnswersCountAsSearches(t *testing.T) {
	url, h := answerServer(t, func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusTooManyRequests) })
	var last string
	for range 70 {
		res := call(t, "POST", url+"/v1/answer", `{"question":"memory"}`, "cf-connecting-ip", "203.0.113.8")
		if res.StatusCode != http.StatusOK {
			last = errorOf(t, res)
		} else {
			events(t, res)
		}
	}
	if last != "429 too_many_searches" {
		t.Errorf("request 70 got %s", last)
	}
	// A refused request must not cost a search.
	if m := get(h, "/metrics").Body.String(); !strings.Contains(m, `hse_search_stage_seconds_count{stage="keyword"} 60`) {
		t.Error("more than 60 searches ran")
	}
}

func TestLeavingAnAnswerStopsTheModel(t *testing.T) {
	left := make(chan struct{})
	url, _ := answerServer(t, func(w http.ResponseWriter, r *http.Request) {
		bufio.NewReader(r.Body).WriteTo(nopWriter{})
		<-r.Context().Done()
		close(left)
	})
	res := call(t, "POST", url+"/v1/answer", `{"question":"memory"}`)
	next(t, bufio.NewScanner(res.Body))
	res.Body.Close()
	select {
	case <-left:
	case <-time.After(5 * time.Second):
		t.Error("the AI request went on")
	}
}

type nopWriter struct{}

func (nopWriter) Write(b []byte) (int, error) { return len(b), nil }
