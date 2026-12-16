package api

import (
	"math"
	"net"
	"net/http"
	"net/netip"
	"strconv"
	"sync"
	"time"
)

// limiter counts each visitor's requests in windows of fixed length. It forgets visitors when their window ends.
type limiter struct {
	limit  int
	length time.Duration
	now    func() time.Time

	mu       sync.Mutex
	visitors map[string]*window
	swept    time.Time
}

type window struct {
	start time.Time
	count int
}

func newLimiter(limit int, length time.Duration, now func() time.Time) *limiter {
	return &limiter{limit: limit, length: length, now: now, visitors: map[string]*window{}, swept: now()}
}

// allow counts one request. If there are too many, it returns how long to wait.
func (l *limiter) allow(visitor string) (time.Duration, bool) {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := l.now()
	if now.Sub(l.swept) >= l.length {
		for v, w := range l.visitors {
			if now.Sub(w.start) >= l.length {
				delete(l.visitors, v)
			}
		}
		l.swept = now
	}
	w := l.visitors[visitor]
	if w == nil || now.Sub(w.start) >= l.length {
		w = &window{start: now}
		l.visitors[visitor] = w
	}
	if w.count >= l.limit {
		return w.start.Add(l.length).Sub(now), false
	}
	w.count++
	return 0, true
}

// within answers with an error if the visitor is over a limit.
func (s *server) within(w http.ResponseWriter, r *http.Request, l *limiter, code, message string) bool {
	wait, ok := l.allow(s.visitor(r))
	if !ok {
		w.Header().Set("Retry-After", strconv.Itoa(int(math.Ceil(wait.Seconds()))))
		fail(w, http.StatusTooManyRequests, code, message)
	}
	return ok
}

// visitor names who is asking. IPv6 visitors share their /64, because one home usually has all of it.
func (s *server) visitor(r *http.Request) string {
	address := ""
	if s.VisitorHeader != "" {
		address = r.Header.Get(s.VisitorHeader)
	}
	if address == "" {
		address, _, _ = net.SplitHostPort(r.RemoteAddr)
	}
	ip, err := netip.ParseAddr(address)
	if err != nil {
		return "unknown"
	}
	ip = ip.Unmap().WithZone("")
	if ip.Is6() {
		prefix, _ := ip.Prefix(64)
		return prefix.String()
	}
	return ip.String()
}
