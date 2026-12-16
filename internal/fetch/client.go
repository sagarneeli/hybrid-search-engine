// Package fetch downloads pages from approved hosts, one at a time per host and no faster than allowed.
package fetch

import (
	"context"
	"errors"
	"fmt"
	"io"
	"mime"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/sagarneeli/hybrid-search-engine/internal/robots"
)

var (
	ErrHost       = errors.New("this site is not approved")
	ErrPrivate    = errors.New("this address is private")
	ErrRobots     = errors.New("robots.txt could not be read")
	ErrDisallowed = errors.New("robots.txt does not allow this page")
	ErrRedirects  = errors.New("too many redirects")
	ErrTooLarge   = errors.New("the page is larger than 2 MB")
	ErrNotHTML    = errors.New("this is not an HTML page")
)

// StatusError is an answer other than 200, after any retries.
type StatusError int

func (e StatusError) Error() string { return fmt.Sprintf("the site answered %d", int(e)) }

const (
	MaxBody      = 2 << 20
	maxRobots    = 500 << 10
	maxRedirects = 5
	maxRetries   = 2
	maxRetryWait = 30 * time.Second
	timeout      = 10 * time.Second
	robotsFresh  = time.Hour
	robotsRetry  = 5 * time.Minute
	defaultAgent = "HybridSearchBot"
)

type Options struct {
	// Hosts are the only ones contacted. Add the port if it is unusual.
	Hosts    []string
	MinDelay time.Duration
	// AllowPrivate is for tests that run a local site.
	AllowPrivate bool
	Agent        string
	// HomePage tells site owners what the crawler is for.
	HomePage string
	// Keep is how long to reuse a page, using at most KeepBytes of memory.
	Keep      time.Duration
	KeepBytes int
}

type Response struct {
	// URL is the final address, after redirects.
	URL  string
	Body []byte
}

type Client struct {
	options Options
	http    *http.Client
	hosts   map[string]*host

	mu sync.Mutex
	// kept is in the order the pages were read.
	kept []keptPage
}

type keptPage struct {
	asked string
	page  Response
	until time.Time
}

type host struct {
	// turn holds one token, so a host gets one request at a time.
	turn chan struct{}

	// The holder of the turn owns the rest.
	rules    robots.Rules
	rulesErr error
	rulesEnd time.Time

	mu   sync.Mutex
	next time.Time
}

func New(o Options) *Client {
	if o.Agent == "" {
		o.Agent = defaultAgent
	}
	dialer := &net.Dialer{Timeout: timeout}
	if !o.AllowPrivate {
		dialer.Control = refusePrivate
	}
	c := &Client{options: o, hosts: map[string]*host{}}
	for _, name := range o.Hosts {
		c.hosts[strings.ToLower(name)] = &host{turn: make(chan struct{}, 1)}
	}
	c.http = &http.Client{
		// No proxy: it would connect on our behalf and skip the address check.
		Transport: &http.Transport{
			DialContext:            dialer.DialContext,
			TLSHandshakeTimeout:    timeout,
			MaxResponseHeaderBytes: 64 << 10,
			MaxIdleConnsPerHost:    1,
			IdleConnTimeout:        30 * time.Second,
		},
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
	return c
}

// Wait estimates how long a host asks us to hold back right now.
func (c *Client) Wait(rawURL string) time.Duration {
	u, err := url.Parse(rawURL)
	if err != nil {
		return 0
	}
	if _, ok := c.recall(rawURL); ok {
		return 0
	}
	h := c.hosts[strings.ToLower(u.Host)]
	if h == nil {
		return 0
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	return max(0, time.Until(h.next))
}

// Get waits for the host's turn, then downloads one HTML page.
func (c *Client) Get(ctx context.Context, rawURL string) (Response, error) {
	u, err := url.Parse(rawURL)
	if err != nil {
		return Response{}, err
	}
	if page, ok := c.recall(rawURL); ok {
		return page, nil
	}
	for range maxRedirects + 1 {
		body, next, err := c.visit(ctx, u)
		if err != nil {
			return Response{}, err
		}
		if next == nil {
			page := Response{URL: u.String(), Body: body}
			c.remember(rawURL, page)
			return page, nil
		}
		u = next
	}
	return Response{}, ErrRedirects
}

func (c *Client) recall(asked string) (Response, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	for _, k := range c.kept {
		if k.asked == asked && time.Now().Before(k.until) {
			return k.page, true
		}
	}
	return Response{}, false
}

func (c *Client) remember(asked string, page Response) {
	if c.options.Keep <= 0 {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	c.kept = append(c.kept, keptPage{asked, page, time.Now().Add(c.options.Keep)})
	size := 0
	for _, k := range c.kept {
		size += len(k.page.Body)
	}
	for size > c.options.KeepBytes || len(c.kept) > 0 && time.Now().After(c.kept[0].until) {
		size -= len(c.kept[0].page.Body)
		c.kept[0] = keptPage{}
		c.kept = c.kept[1:]
	}
}

func (c *Client) find(u *url.URL) (*host, error) {
	h := c.hosts[strings.ToLower(u.Host)]
	if h == nil || u.User != nil || u.Scheme != "https" && u.Scheme != "http" {
		return nil, fmt.Errorf("%w: %s", ErrHost, u.Host)
	}
	return h, nil
}

// visit returns a page, or the address it redirects to.
func (c *Client) visit(ctx context.Context, u *url.URL) ([]byte, *url.URL, error) {
	h, err := c.find(u)
	if err != nil {
		return nil, nil, err
	}
	select {
	case h.turn <- struct{}{}:
		defer func() { <-h.turn }()
	case <-ctx.Done():
		return nil, nil, ctx.Err()
	}
	if err := c.readRobots(ctx, h, u); err != nil {
		return nil, nil, err
	}
	if !h.rules.Allowed(u.RequestURI()) {
		return nil, nil, ErrDisallowed
	}
	for try := 0; ; try++ {
		a, err := c.request(ctx, h, u, MaxBody, true)
		if err != nil {
			return nil, nil, err
		}
		if a.redirect != nil {
			return nil, a.redirect, nil
		}
		if a.status == http.StatusOK {
			return a.body, nil, nil
		}
		temporary := a.status == http.StatusTooManyRequests || a.status >= 500
		if !temporary || try == maxRetries || a.retryAfter > maxRetryWait {
			return nil, nil, StatusError(a.status)
		}
		h.holdBack(max(a.retryAfter, c.delay(h)<<(try+1)))
	}
}

func (c *Client) delay(h *host) time.Duration { return max(c.options.MinDelay, h.rules.Delay()) }

func (h *host) holdBack(d time.Duration) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if next := time.Now().Add(d); next.After(h.next) {
		h.next = next
	}
}

// readRobots must run during the host's turn.
func (c *Client) readRobots(ctx context.Context, h *host, page *url.URL) error {
	if time.Now().Before(h.rulesEnd) {
		return h.rulesErr
	}
	rules, err := c.downloadRobots(ctx, h, page)
	if ctx.Err() != nil {
		return ctx.Err()
	}
	h.rules, h.rulesErr, h.rulesEnd = rules, err, time.Now().Add(robotsFresh)
	if err != nil {
		h.rulesEnd = time.Now().Add(robotsRetry)
		return err
	}
	// The download itself counts, so apply the delay the file just asked for.
	h.holdBack(c.delay(h))
	return nil
}

func (c *Client) downloadRobots(ctx context.Context, h *host, page *url.URL) (robots.Rules, error) {
	u := &url.URL{Scheme: page.Scheme, Host: page.Host, Path: "/robots.txt"}
	for range maxRedirects + 1 {
		a, err := c.request(ctx, h, u, maxRobots, false)
		switch {
		case err != nil:
			return robots.Rules{}, fmt.Errorf("%w: %w", ErrRobots, err)
		case a.redirect != nil:
			if !strings.EqualFold(a.redirect.Host, page.Host) {
				return robots.Rules{}, fmt.Errorf("%w: it moved to %s", ErrRobots, a.redirect.Host)
			}
			u = a.redirect
		case a.status == http.StatusOK:
			return robots.Parse(a.body, c.options.Agent), nil
		case a.status >= 400 && a.status < 500 && a.status != http.StatusTooManyRequests:
			return robots.Rules{}, nil
		default:
			return robots.Rules{}, fmt.Errorf("%w: %w", ErrRobots, StatusError(a.status))
		}
	}
	return robots.Rules{}, fmt.Errorf("%w: %w", ErrRobots, ErrRedirects)
}

type answer struct {
	status     int
	body       []byte
	redirect   *url.URL
	retryAfter time.Duration
}

// request waits out the host's delay and sends one request.
func (c *Client) request(ctx context.Context, h *host, u *url.URL, limit int64, html bool) (answer, error) {
	h.mu.Lock()
	wait := time.Until(h.next)
	h.mu.Unlock()
	if wait > 0 {
		timer := time.NewTimer(wait)
		defer timer.Stop()
		select {
		case <-timer.C:
		case <-ctx.Done():
			return answer{}, ctx.Err()
		}
	}
	defer func() { h.holdBack(c.delay(h)) }()

	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return answer{}, err
	}
	agent := c.options.Agent + "/1.0"
	if c.options.HomePage != "" {
		agent += " (+" + c.options.HomePage + ")"
	}
	req.Header.Set("User-Agent", agent)
	res, err := c.http.Do(req)
	if err != nil {
		return answer{}, err
	}
	defer res.Body.Close()
	a := answer{status: res.StatusCode, retryAfter: retryAfter(res.Header.Get("Retry-After"))}
	if location := res.Header.Get("Location"); location != "" && res.StatusCode >= 300 && res.StatusCode < 400 {
		next, err := u.Parse(location)
		if err != nil {
			return answer{}, err
		}
		next.Fragment = ""
		a.redirect = next
		return a, nil
	}
	if res.StatusCode != http.StatusOK {
		return a, nil
	}
	if html {
		kind, _, _ := mime.ParseMediaType(res.Header.Get("Content-Type"))
		if kind != "text/html" && kind != "application/xhtml+xml" {
			return answer{}, ErrNotHTML
		}
	}
	body, err := io.ReadAll(io.LimitReader(res.Body, limit+1))
	if err != nil {
		return answer{}, err
	}
	if int64(len(body)) > limit {
		if html {
			return answer{}, ErrTooLarge
		}
		body = body[:limit]
	}
	a.body = body
	return a, nil
}

func retryAfter(value string) time.Duration {
	if seconds, err := strconv.Atoi(value); err == nil {
		return time.Duration(min(max(seconds, 0), 86400)) * time.Second
	}
	if at, err := http.ParseTime(value); err == nil {
		return max(0, time.Until(at))
	}
	return 0
}
