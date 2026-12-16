// Package crawl reads linked pages with several workers, one request at a time per site.
package crawl

import (
	"context"
	"errors"
	"net/url"
	"sync"
	"time"

	"github.com/sagarneeli/hybrid-search-engine/internal/fetch"
	"github.com/sagarneeli/hybrid-search-engine/internal/page"
)

type Limits struct {
	Pages, Depth, Workers int
	Time                  time.Duration
	// Yield, if set, is called before each page is processed, so more urgent work can go first.
	Yield func(context.Context)
}

// Event types: queued, waiting, fetching, page, repeat, skipped and finished.
type Event struct {
	Seq    int    `json:"seq"`
	Type   string `json:"type"`
	Worker int    `json:"worker,omitempty"`
	URL    string `json:"url,omitempty"`
	// From is the page that led here.
	From   string `json:"from,omitempty"`
	Title  string `json:"title,omitempty"`
	Reason string `json:"reason,omitempty"`
	WaitMS int64  `json:"waitMs,omitempty"`
	// Place is the place in the queue, for a crawl that has not started.
	Place int `json:"place,omitempty"`
}

type item struct {
	url, from string
	depth     int
}

type crawler struct {
	client *fetch.Client
	scope  func(string) bool
	limits Limits
	emit   func(Event)

	mu   sync.Mutex
	wake *sync.Cond
	// sites keeps the order sites were found in, so each gets a fair turn.
	sites  []*site
	seen   map[string]bool
	done   map[string]bool
	repeat map[string]bool
	pages  []page.Page
	active int
	full   bool
	seq    int
}

type site struct {
	host   string
	queue  []item
	busy   bool
	prints []fingerprint
}

// Run reads pages until nothing is left or a limit is reached. Emit is called in order, one event at a time.
func Run(ctx context.Context, client *fetch.Client, seeds []string, scope func(string) bool, l Limits, emit func(Event)) ([]page.Page, error) {
	c := &crawler{client: client, scope: scope, limits: l, emit: emit,
		seen: map[string]bool{}, done: map[string]bool{}, repeat: map[string]bool{}}
	c.wake = sync.NewCond(&c.mu)
	for _, s := range seeds {
		c.add(s, s, "", 0)
	}
	timed, cancel := context.WithTimeout(ctx, l.Time)
	defer cancel()
	stop := context.AfterFunc(timed, func() {
		c.mu.Lock()
		defer c.mu.Unlock()
		c.wake.Broadcast()
	})
	defer stop()

	var workers sync.WaitGroup
	for n := range l.Workers {
		workers.Go(func() { c.work(timed, n+1) })
	}
	workers.Wait()

	c.mu.Lock()
	defer c.mu.Unlock()
	reason := "every page was read"
	switch {
	case ctx.Err() != nil:
		reason = "the crawl was stopped"
	case timed.Err() != nil:
		reason = "the time limit was reached"
	case c.full:
		reason = "the page limit was reached"
	}
	c.send(Event{Type: "finished", Reason: reason})
	return c.pages, ctx.Err()
}

// send must be called with the lock held, which keeps events in order.
func (c *crawler) send(e Event) {
	c.seq++
	e.Seq = c.seq
	c.emit(e)
}

func (c *crawler) event(e Event) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.send(e)
}

// add queues a link once, if it is in scope.
func (c *crawler) add(base, href, from string, depth int) {
	address, ok := Normalize(base, href)
	if !ok || c.seen[address] || !c.scope(address) {
		return
	}
	c.seen[address] = true
	s := c.siteOf(address)
	s.queue = append(s.queue, item{address, from, depth})
}

func (c *crawler) siteOf(address string) *site {
	u, _ := url.Parse(address)
	for _, s := range c.sites {
		if s.host == u.Host {
			return s
		}
	}
	s := &site{host: u.Host}
	c.sites = append(c.sites, s)
	return s
}

func (c *crawler) work(ctx context.Context, worker int) {
	for {
		s, next, ok := c.take(ctx)
		if !ok {
			return
		}
		p, final, err := c.read(ctx, worker, next)
		c.finish(ctx, worker, s, next, p, final, err)
	}
}

// take waits for a site that is free and has pages left.
func (c *crawler) take(ctx context.Context) (*site, item, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	for {
		if ctx.Err() != nil {
			return nil, item{}, false
		}
		waiting := false
		for i, s := range c.sites {
			for len(s.queue) > 0 && c.done[s.queue[0].url] {
				s.queue = s.queue[1:]
			}
			if len(s.queue) == 0 {
				continue
			}
			waiting = true
			if s.busy || len(c.pages)+c.active >= c.limits.Pages {
				continue
			}
			next := s.queue[0]
			s.queue = s.queue[1:]
			s.busy = true
			c.active++
			// The next worker starts with a different site.
			c.sites = append(append(c.sites[:i:i], c.sites[i+1:]...), s)
			return s, next, true
		}
		if c.active == 0 {
			c.full = waiting
			c.wake.Broadcast()
			return nil, item{}, false
		}
		c.wake.Wait()
	}
}

func (c *crawler) read(ctx context.Context, worker int, next item) (page.Page, string, error) {
	if wait := c.client.Wait(next.url); wait > 0 {
		c.event(Event{Type: "waiting", Worker: worker, URL: next.url, WaitMS: wait.Milliseconds()})
		select {
		case <-time.After(wait):
		case <-ctx.Done():
			return page.Page{}, "", ctx.Err()
		}
	}
	c.event(Event{Type: "fetching", Worker: worker, URL: next.url})
	res, err := c.client.Get(ctx, next.url)
	if err != nil {
		return page.Page{}, "", err
	}
	if c.limits.Yield != nil {
		c.limits.Yield(ctx)
	}
	p, err := page.Extract(res.URL, res.Body)
	return p, res.URL, err
}

func (c *crawler) finish(ctx context.Context, worker int, s *site, from item, p page.Page, final string, err error) {
	var print fingerprint
	if err == nil {
		print = fingerprintOf(p)
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	defer c.wake.Broadcast()
	s.busy = false
	c.active--
	c.done[from.url] = true
	e := Event{Worker: worker, URL: from.url, From: from.from}
	if err != nil {
		if ctx.Err() != nil {
			return
		}
		if errors.Is(err, fetch.ErrRobots) {
			s.queue = nil
		}
		e.Type, e.Reason = "skipped", reasonFor(err)
		c.send(e)
		return
	}
	address, ok := Normalize(final, final)
	if !ok || !c.scope(address) {
		e.Type, e.Reason = "skipped", "it leads outside the approved pages"
		c.send(e)
		return
	}
	if address != from.url && c.done[address] {
		c.same(e, address)
		return
	}
	e.URL, p.URL = address, address
	c.seen[address], c.done[address] = true, true
	if main, ok := Normalize(address, p.Canonical); ok && p.Canonical != "" && main != address && c.scope(main) && !c.repeat[main] {
		c.add(main, main, from.from, from.depth)
		c.repeat[address] = true
		c.same(e, main)
		return
	}
	if from.depth < c.limits.Depth {
		for _, link := range p.Links {
			c.add(address, link, address, from.depth+1)
		}
	}
	if print.words == 0 {
		e.Type, e.Reason = "skipped", "it only lists links"
		c.send(e)
		return
	}
	for _, other := range s.prints {
		if print.matches(other) {
			c.same(e, "")
			return
		}
	}
	s.prints = append(s.prints, print)
	c.pages = append(c.pages, p)
	e.Type, e.Title = "page", p.Title
	c.send(e)
}

func (c *crawler) same(e Event, address string) {
	e.Type, e.Reason = "repeat", "it repeats another page"
	if address != "" {
		e.Reason = "it is the same page as " + address
	}
	c.send(e)
}

func reasonFor(err error) string {
	for _, known := range []error{fetch.ErrHost, fetch.ErrPrivate, fetch.ErrRobots, fetch.ErrDisallowed, fetch.ErrRedirects, fetch.ErrTooLarge, fetch.ErrNotHTML} {
		if errors.Is(err, known) {
			return known.Error()
		}
	}
	var status fetch.StatusError
	if errors.As(err, &status) {
		return status.Error()
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return "the site took too long to answer"
	}
	return "the site could not be reached"
}
