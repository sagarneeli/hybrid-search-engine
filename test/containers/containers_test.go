// Tests of the real API image with a local website and a stand-in AI provider.
// Build the images first: docker compose build
package containers

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/moby/moby/api/types/container"
	"github.com/testcontainers/testcontainers-go"
	"github.com/testcontainers/testcontainers-go/wait"

	"github.com/sagarneeli/hybrid-search-engine/test/site"
)

var (
	web     = site.New()
	webHost string
	api     string
	id      string
)

func TestMain(m *testing.M) {
	code, err := run(m)
	if err != nil {
		log.Fatal(err)
	}
	os.Exit(code)
}

func run(m *testing.M) (int, error) {
	listener, err := net.Listen("tcp", "0.0.0.0:0")
	if err != nil {
		return 0, err
	}
	go http.Serve(listener, web)
	webHost = fmt.Sprintf("host.docker.internal:%d", listener.Addr().(*net.TCPAddr).Port)

	ctx := context.Background()
	image := os.Getenv("IMAGE")
	if image == "" {
		image = "hybrid-search-engine-api"
	}
	c, err := testcontainers.Run(ctx, image,
		testcontainers.WithExposedPorts("8080/tcp"),
		testcontainers.WithEnv(map[string]string{
			"CRAWL_HOSTS": webHost, "OPENROUTER_URL": "http://" + webHost + "/ai", "OPENROUTER_API_KEY": "test",
			"ANSWER_DAILY_LIMIT": "1000", "VISITOR_HEADER": "X-Test-Visitor",
		}),
		testcontainers.WithHostConfigModifier(func(h *container.HostConfig) {
			h.ExtraHosts = []string{"host.docker.internal:host-gateway"}
			h.Memory, h.MemorySwap = 512<<20, 512<<20
			h.ReadonlyRootfs = true
			h.CapDrop = []string{"ALL"}
		}),
		testcontainers.WithWaitStrategy(wait.ForHTTP("/healthz").WithStartupTimeout(time.Minute)),
	)
	defer testcontainers.TerminateContainer(c)
	if err != nil {
		return 0, err
	}
	id = c.GetContainerID()
	if api, err = c.PortEndpoint(ctx, "8080/tcp", "http"); err != nil {
		return 0, err
	}
	return m.Run(), nil
}

type event struct {
	Type, URL, Title, Reason string
}

var visitors int

// send makes every request from a new visitor, so limits do not mix.
func send(t *testing.T, method, path, body string) *http.Response {
	t.Helper()
	r, err := http.NewRequestWithContext(t.Context(), method, api+path, strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	visitors++
	r.Header.Set("X-Test-Visitor", fmt.Sprintf("192.0.2.%d", visitors))
	res, err := http.DefaultClient.Do(r)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { res.Body.Close() })
	return res
}

func start(t *testing.T, path string) (id string) {
	t.Helper()
	res := send(t, http.MethodPost, "/v1/crawls", fmt.Sprintf(`{"seeds":["http://%s%s"]}`, webHost, path))
	var out struct{ ID string }
	if err := json.NewDecoder(res.Body).Decode(&out); err != nil || res.StatusCode != http.StatusAccepted {
		t.Fatalf("start: status %d, %v", res.StatusCode, err)
	}
	return out.ID
}

// stream calls each for every event until it returns false.
func stream(t *testing.T, body io.Reader, each func(name, data string) bool) {
	t.Helper()
	lines := bufio.NewScanner(body)
	lines.Buffer(nil, 1<<20)
	name := ""
	for lines.Scan() {
		if v, ok := strings.CutPrefix(lines.Text(), "event: "); ok {
			name = v
		} else if v, ok := strings.CutPrefix(lines.Text(), "data: "); ok && !each(name, v) {
			return
		}
	}
	t.Fatalf("the stream ended early: %v", lines.Err())
}

func watch(t *testing.T, crawl string, each func(event) bool) {
	t.Helper()
	stream(t, send(t, http.MethodGet, "/v1/crawls/"+crawl+"/events", "").Body, func(_, data string) bool {
		var e event
		if err := json.Unmarshal([]byte(data), &e); err != nil {
			t.Fatal(err)
		}
		return each(e) && e.Type != "finished"
	})
}

func TestCrawlKeepsItsDistance(t *testing.T) {
	web.Seen()
	crawl := start(t, "/manual/0")
	pages := 0
	watch(t, crawl, func(e event) bool {
		if e.Type == "page" {
			pages++
		}
		return true
	})
	if pages != 30 {
		t.Errorf("read %d pages, want 30", pages)
	}
	seen := web.Seen()
	if seen[0].Path != "/robots.txt" {
		t.Errorf("asked for %s before robots.txt", seen[0].Path)
	}
	for i, r := range seen {
		if strings.HasPrefix(r.Path, "/private") {
			t.Error("asked for a page that robots.txt forbids")
		}
		// The test setting is 100 ms. Arrival times may shift a little on the way.
		if i > 0 && r.At.Sub(seen[i-1].At) < 80*time.Millisecond {
			t.Errorf("%s came %v after %s", r.Path, r.At.Sub(seen[i-1].At), seen[i-1].Path)
		}
	}
	res := send(t, http.MethodGet, "/v1/search?q=compass&crawl="+crawl, "")
	var found struct{ Results []struct{ URL string } }
	if err := json.NewDecoder(res.Body).Decode(&found); err != nil || len(found.Results) == 0 {
		t.Fatalf("searching the crawl found %d pages, %v", len(found.Results), err)
	}
	for _, r := range found.Results {
		if !strings.Contains(r.URL, webHost) {
			t.Errorf("%s is not from this crawl", r.URL)
		}
	}
}

func TestTrapsDoNotHoldTheCrawl(t *testing.T) {
	ends := map[string]string{}
	watch(t, start(t, "/traps"), func(e event) bool {
		if u, err := url.Parse(e.URL); err == nil && (e.Type == "skipped" || e.Type == "repeat" || e.Type == "page") {
			ends[u.Path] = e.Type
		}
		if e.Type == "finished" && e.Reason == "the time limit was reached" {
			t.Error("a trap used up the time")
		}
		return true
	})
	want := map[string]string{
		"/traps": "page", "/trap/metadata": "skipped", "/trap/loop": "skipped", "/trap/slow": "skipped",
		"/trap/endless": "skipped", "/trap/repeat": "repeat", "/manual/0": "page",
	}
	for path, kind := range want {
		if ends[path] != kind {
			t.Errorf("%s ended as %q, want %q", path, ends[path], kind)
		}
	}
}

func TestBadAnswersAreNotShown(t *testing.T) {
	for question, want := range map[string]struct{ source, reason string }{
		"memory limits for pods":             {"model", ""},
		"invented memory limits for pods":    {"passages", "unsupported"},
		"garbled memory limits for pods":     {"passages", "unavailable"},
		"unavailable memory limits for pods": {"passages", "unavailable"},
	} {
		t.Run(question, func(t *testing.T) {
			res := send(t, http.MethodPost, "/v1/answer", fmt.Sprintf(`{"question":%q}`, question))
			said := 0
			stream(t, res.Body, func(name, data string) bool {
				switch name {
				case "sentence":
					said++
					if strings.Contains(data, "987654") {
						t.Error("showed an invented number")
					}
				case "reset":
					said = 0
				case "done":
					var done struct{ Source, Reason string }
					if err := json.Unmarshal([]byte(data), &done); err != nil {
						t.Fatal(err)
					}
					if done.Source != want.source || done.Reason != want.reason {
						t.Errorf("got %+v, want %+v", done, want)
					}
					if (said > 0) != (want.source == "model") {
						t.Errorf("%d sentences are left on the page", said)
					}
					return false
				}
				return true
			})
		})
	}
}

func TestFirstCrawlEventIsQuick(t *testing.T) {
	var times []time.Duration
	for range 20 {
		began := time.Now()
		crawl := start(t, "/steady/0")
		watch(t, crawl, func(event) bool { return false })
		times = append(times, time.Since(began))
		send(t, http.MethodDelete, "/v1/crawls/"+crawl, "")
		time.Sleep(50 * time.Millisecond)
	}
	slices.Sort(times)
	p95 := times[18]
	t.Logf("first crawl event: p50 %v, p95 %v", times[9], p95)
	if p95 > 200*time.Millisecond {
		t.Errorf("p95 is %v, want at most 200 ms", p95)
	}
}

// When the API is down, nginx would log each failed request with the visitor's address and question.
func TestWebsiteLogsNothingPrivate(t *testing.T) {
	image := os.Getenv("WEB_IMAGE")
	if image == "" {
		image = "hybrid-search-engine-web"
	}
	c, err := testcontainers.Run(t.Context(), image,
		testcontainers.WithExposedPorts("8080/tcp"),
		// Connections to this address fail at once.
		testcontainers.WithHostConfigModifier(func(h *container.HostConfig) { h.ExtraHosts = []string{"api:255.255.255.255"} }),
		testcontainers.WithWaitStrategy(wait.ForHTTP("/").WithStartupTimeout(time.Minute)),
	)
	testcontainers.CleanupContainer(t, c)
	if err != nil {
		t.Fatal(err)
	}
	address, err := c.PortEndpoint(t.Context(), "8080/tcp", "http")
	if err != nil {
		t.Fatal(err)
	}
	res, err := http.Get(address + "/v1/search?q=private-question")
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if res.StatusCode != http.StatusBadGateway {
		t.Errorf("status %d, want 502", res.StatusCode)
	}
	logs, err := c.Logs(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	defer logs.Close()
	all, err := io.ReadAll(logs)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(all), "private-question") || strings.Contains(string(all), "client:") {
		t.Errorf("the log holds a question or an address:\n%s", all)
	}
}

// Large pages and searches at the same time are the most memory this program should ever need.
func TestMemoryStaysLow(t *testing.T) {
	crawl := start(t, "/large/0")
	most := 0.0
	measure := func() {
		out, err := exec.Command("docker", "stats", "--no-stream", "--format", "{{.MemUsage}}", id).Output()
		if err != nil {
			t.Fatal(err)
		}
		used, _, _ := strings.Cut(string(out), "MiB")
		mb, err := strconv.ParseFloat(strings.TrimSpace(used), 64)
		if err != nil {
			t.Fatalf("cannot read %q", out)
		}
		most = max(most, mb)
	}
	pages := 0
	watch(t, crawl, func(e event) bool {
		if e.Type != "page" {
			return true
		}
		pages++
		if res := send(t, http.MethodGet, "/v1/search?q=how+do+I+limit+memory", ""); res.StatusCode != http.StatusOK {
			t.Errorf("search during the crawl: status %d", res.StatusCode)
		}
		if pages%6 == 0 {
			measure()
		}
		return true
	})
	measure()
	t.Logf("%d large pages, at most %.0f MiB", pages, most)
	if most > 350 {
		t.Errorf("used %.0f MiB, want at most 350", most)
	}
}
