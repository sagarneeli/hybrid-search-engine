package fetch

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"
)

type visit struct {
	path string
	at   time.Time
}

type site struct {
	*httptest.Server
	mu     sync.Mutex
	visits []visit
	mux    *http.ServeMux
}

// newSite answers every path with a small page unless the test adds its own.
func newSite(t *testing.T) *site {
	s := &site{mux: http.NewServeMux()}
	s.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		s.mu.Lock()
		s.visits = append(s.visits, visit{r.URL.Path, time.Now()})
		s.mu.Unlock()
		s.mux.ServeHTTP(w, r)
	}))
	s.mux.HandleFunc("/robots.txt", http.NotFound)
	s.mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) { page(w, "hello") })
	t.Cleanup(s.Close)
	return s
}

func (s *site) host() string { return strings.TrimPrefix(s.URL, "http://") }

func page(w http.ResponseWriter, text string) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	fmt.Fprint(w, text)
}

func client(delay time.Duration, sites ...*site) *Client {
	o := Options{MinDelay: delay, AllowPrivate: true, Agent: "test-bot"}
	for _, s := range sites {
		o.Hosts = append(o.Hosts, s.host())
	}
	return New(o)
}

func get(t *testing.T, c *Client, url string) (Response, error) {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	return c.Get(ctx, url)
}

func TestRobots(t *testing.T) {
	s := newSite(t)
	if _, err := get(t, client(0, s), s.URL+"/a"); err != nil {
		t.Errorf("no robots.txt should allow everything: %v", err)
	}
	for _, c := range []struct {
		status int
		body   string
		want   error
	}{{503, "", ErrRobots}, {429, "", ErrRobots}, {403, "", nil}, {200, "User-agent: test-bot\nDisallow: /a", ErrDisallowed}} {
		s := newSite(t)
		s.Config.Handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path == "/robots.txt" {
				w.WriteHeader(c.status)
				fmt.Fprint(w, c.body)
				return
			}
			page(w, "hello")
		})
		if _, err := get(t, client(0, s), s.URL+"/a"); !errors.Is(err, c.want) {
			t.Errorf("robots.txt %d %q: got %v, want %v", c.status, c.body, err, c.want)
		}
	}
}

func TestPrivateAddressesRefused(t *testing.T) {
	for _, a := range []string{"127.0.0.1", "10.0.0.1", "172.16.5.4", "192.168.1.1", "169.254.169.254", "100.64.0.1", "0.0.0.0", "224.0.0.1", "::1", "::", "fd00::1", "fe80::1", "::ffff:10.0.0.1", "64:ff9b::a00:1", "2002:a00:1::"} {
		if public(netip.MustParseAddr(a)) {
			t.Errorf("%s counts as public", a)
		}
	}
	for _, a := range []string{"142.250.80.46", "2607:f8b0:4006:80b::200e"} {
		if !public(netip.MustParseAddr(a)) {
			t.Errorf("%s counts as private", a)
		}
	}
	// "localhost" is a name that resolves to a private address.
	s := newSite(t)
	u, _ := url.Parse(s.URL)
	for _, host := range []string{"localhost:" + u.Port(), s.host()} {
		c := New(Options{Hosts: []string{host}, Agent: "test-bot"})
		if _, err := get(t, c, "http://"+host+"/"); !errors.Is(err, ErrPrivate) {
			t.Errorf("%s: got %v", host, err)
		}
	}
	if len(s.visits) != 0 {
		t.Errorf("the private server was contacted: %v", s.visits)
	}
}

func TestRedirectsAreChecked(t *testing.T) {
	s, other := newSite(t), newSite(t)
	s.mux.HandleFunc("/away", func(w http.ResponseWriter, r *http.Request) { http.Redirect(w, r, other.URL+"/x", http.StatusFound) })
	s.mux.HandleFunc("/file", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "file:///etc/passwd", http.StatusFound)
	})
	s.mux.HandleFunc("/blocked", func(w http.ResponseWriter, r *http.Request) { http.Redirect(w, r, "/secret", http.StatusFound) })
	s.mux.HandleFunc("/hop/{n}", func(w http.ResponseWriter, r *http.Request) {
		var n int
		fmt.Sscan(r.PathValue("n"), &n)
		if n == 0 {
			page(w, "arrived")
			return
		}
		http.Redirect(w, r, fmt.Sprintf("/hop/%d", n-1), http.StatusFound)
	})
	c := client(0, s)
	if _, err := get(t, c, s.URL+"/away"); !errors.Is(err, ErrHost) {
		t.Errorf("another host: got %v", err)
	}
	if len(other.visits) != 0 {
		t.Error("the other host was contacted")
	}
	if _, err := get(t, c, s.URL+"/file"); !errors.Is(err, ErrHost) {
		t.Errorf("another scheme: got %v", err)
	}
	got, err := get(t, c, s.URL+"/hop/5")
	if err != nil || got.URL != s.URL+"/hop/0" || string(got.Body) != "arrived" {
		t.Errorf("five redirects: got %+v, %v", got, err)
	}
	if _, err := get(t, c, s.URL+"/hop/6"); !errors.Is(err, ErrRedirects) {
		t.Errorf("six redirects: got %v", err)
	}
}

func TestRedirectsFollowRobots(t *testing.T) {
	s := newSite(t)
	s.Config.Handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/robots.txt":
			fmt.Fprint(w, "User-agent: *\nDisallow: /secret")
		case "/open":
			http.Redirect(w, r, "/secret", http.StatusFound)
		default:
			t.Error("the forbidden page was fetched")
		}
	})
	if _, err := get(t, client(0, s), s.URL+"/open"); !errors.Is(err, ErrDisallowed) {
		t.Errorf("got %v", err)
	}
}

func TestHostDelay(t *testing.T) {
	const delay = 60 * time.Millisecond
	a, b := newSite(t), newSite(t)
	c := client(delay, a, b)
	var wg sync.WaitGroup
	start := time.Now()
	for i := range 3 {
		for _, s := range []*site{a, b} {
			wg.Go(func() {
				if _, err := get(t, c, fmt.Sprintf("%s/%d", s.URL, i)); err != nil {
					t.Error(err)
				}
			})
		}
	}
	wg.Wait()
	for _, s := range []*site{a, b} {
		if len(s.visits) != 4 {
			t.Fatalf("%d visits, want robots.txt and 3 pages", len(s.visits))
		}
		for i := 1; i < len(s.visits); i++ {
			if gap := s.visits[i].at.Sub(s.visits[i-1].at); gap < delay {
				t.Errorf("visits were only %v apart", gap)
			}
		}
	}
	if took := time.Since(start); took > 6*delay {
		t.Errorf("two sites took %v, so they did not run side by side", took)
	}
}

func TestRobotsDelayWins(t *testing.T) {
	s := newSite(t)
	s.Config.Handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/robots.txt" {
			fmt.Fprint(w, "User-agent: *\nCrawl-delay: 0.2")
			return
		}
		page(w, "hello")
	})
	c := client(time.Millisecond, s)
	start := time.Now()
	for range 2 {
		if _, err := get(t, c, s.URL+"/"); err != nil {
			t.Fatal(err)
		}
	}
	if took := time.Since(start); took < 400*time.Millisecond {
		t.Errorf("took %v, want two waits of 200 ms", took)
	}
}

func TestLimits(t *testing.T) {
	s := newSite(t)
	s.mux.HandleFunc("/big", func(w http.ResponseWriter, r *http.Request) { page(w, strings.Repeat("a", MaxBody+1)) })
	s.mux.HandleFunc("/full", func(w http.ResponseWriter, r *http.Request) { page(w, strings.Repeat("a", MaxBody)) })
	s.mux.HandleFunc("/pdf", func(w http.ResponseWriter, r *http.Request) { w.Header().Set("Content-Type", "application/pdf") })
	c := client(0, s)
	for path, want := range map[string]error{"/big": ErrTooLarge, "/full": nil, "/pdf": ErrNotHTML} {
		if _, err := get(t, c, s.URL+path); !errors.Is(err, want) {
			t.Errorf("%s: got %v, want %v", path, err, want)
		}
	}
}

func TestRetries(t *testing.T) {
	s := newSite(t)
	tries := map[string]int{}
	s.mux.HandleFunc("/busy", func(w http.ResponseWriter, r *http.Request) {
		tries["busy"]++
		if tries["busy"] == 1 {
			w.Header().Set("Retry-After", "1")
			w.WriteHeader(429)
			return
		}
		page(w, "ready")
	})
	s.mux.HandleFunc("/broken", func(w http.ResponseWriter, r *http.Request) { tries["broken"]++; w.WriteHeader(500) })
	s.mux.HandleFunc("/missing", func(w http.ResponseWriter, r *http.Request) { tries["missing"]++; w.WriteHeader(404) })
	s.mux.HandleFunc("/later", func(w http.ResponseWriter, r *http.Request) {
		tries["later"]++
		w.Header().Set("Retry-After", "3600")
		w.WriteHeader(503)
	})
	c := client(0, s)
	start := time.Now()
	if got, err := get(t, c, s.URL+"/busy"); err != nil || string(got.Body) != "ready" || time.Since(start) < time.Second {
		t.Errorf("got %q, %v after %v", got.Body, err, time.Since(start))
	}
	for name, want := range map[string]int{"broken": 3, "missing": 1, "later": 1} {
		var status StatusError
		if _, err := get(t, c, s.URL+"/"+name); !errors.As(err, &status) {
			t.Errorf("%s: got %v", name, err)
		}
		if tries[name] != want {
			t.Errorf("%s: tried %d times, want %d", name, tries[name], want)
		}
	}
}

func TestRecentPagesAreReused(t *testing.T) {
	visits := map[string]int{}
	var mu sync.Mutex
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		visits[r.URL.Path]++
		if r.URL.Path == "/broken" {
			w.WriteHeader(404)
			return
		}
		page(w, strings.Repeat("a", 400))
	}))
	defer s.Close()
	c := New(Options{Hosts: []string{strings.TrimPrefix(s.URL, "http://")}, AllowPrivate: true, MinDelay: 50 * time.Millisecond,
		Keep: 200 * time.Millisecond, KeepBytes: 1000})
	read := func(path string) {
		t.Helper()
		if r, err := get(t, c, s.URL+path); path != "/broken" && (err != nil || r.URL != s.URL+path || len(r.Body) < 400) {
			t.Fatalf("%s: %d bytes from %s, %v", path, len(r.Body), r.URL, err)
		}
	}
	read("/a")
	if c.Wait(s.URL+"/a") != 0 || c.Wait(s.URL+"/b") == 0 {
		t.Error("only a kept page needs no wait")
	}
	read("/a")
	read("/broken")
	read("/broken")
	if visits["/a"] != 1 || visits["/broken"] != 2 {
		t.Errorf("visits: %v", visits)
	}
	// Only two pages fit, so the oldest goes.
	read("/b")
	read("/c")
	read("/a")
	if visits["/a"] != 2 {
		t.Errorf("a page beyond the memory limit was kept: %v", visits)
	}
	time.Sleep(250 * time.Millisecond)
	read("/a")
	if visits["/a"] != 3 {
		t.Errorf("an old page was reused: %v", visits)
	}
}

func TestWaitingCanBeCancelled(t *testing.T) {
	s := newSite(t)
	c := client(time.Minute, s)
	ctx, cancel := context.WithTimeout(t.Context(), 100*time.Millisecond)
	defer cancel()
	start := time.Now()
	if _, err := c.Get(ctx, s.URL+"/"); !errors.Is(err, context.DeadlineExceeded) || time.Since(start) > time.Second {
		t.Errorf("got %v after %v", err, time.Since(start))
	}
}
