// Package live runs small crawls that visitors start and watch, one at a time for everyone.
package live

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"slices"
	"sync"
	"time"

	"github.com/sagarneeli/hybrid-search-engine/internal/crawl"
	"github.com/sagarneeli/hybrid-search-engine/internal/fetch"
	"github.com/sagarneeli/hybrid-search-engine/internal/meaning"
	"github.com/sagarneeli/hybrid-search-engine/internal/search"
)

var (
	ErrBusy    = errors.New("too many crawls are waiting")
	ErrSeeds   = errors.New("choose one to five approved start pages")
	ErrUnknown = errors.New("there is no such crawl")
	ErrRunning = errors.New("the crawl is still running")
)

// TooSoonError says how long a visitor must wait before another crawl.
type TooSoonError struct{ Wait time.Duration }

func (e TooSoonError) Error() string { return "this visitor started a crawl recently" }

const (
	maxSeeds   = 5
	maxWaiting = 3
	// pause is the time between crawls by one visitor.
	pause = 10 * time.Minute
	// patience is how long a crawl goes on without anyone watching.
	patience = 30 * time.Second
	// lifetime is how long a finished crawl can be searched.
	lifetime = 30 * time.Minute
)

// Limits are for the public site.
var Limits = crawl.Limits{Pages: 30, Depth: 2, Workers: 8, Time: 90 * time.Second}

type Config struct {
	// Client is shared by every crawl, so each site's delay holds across all of them.
	Client *fetch.Client
	// Start says where a crawl may begin, and Scope where it may go.
	Start, Scope func(address string) bool
	Model        *meaning.Compact
	Limits       crawl.Limits
	Now          func() time.Time
}

type Manager struct {
	Config
	// Gate makes crawls wait while a search runs.
	Gate Gate

	ctx     context.Context
	mu      sync.Mutex
	crawls  map[string]*job
	queue   []*job
	running *job
	// last is when each visitor last started a crawl.
	last map[string]time.Time
}

type job struct {
	id     string
	seeds  []string
	events []crawl.Event
	// changed is closed and replaced whenever an event is added.
	changed   chan struct{}
	cancel    context.CancelFunc
	listeners int
	// quiet is when the last listener left.
	quiet time.Time
	// ended is zero until the crawl is over.
	ended time.Time
	index *search.Index
}

// New starts a manager that stops with the context.
func New(ctx context.Context, c Config) *Manager {
	if c.Now == nil {
		c.Now = time.Now
	}
	m := &Manager{Config: c, ctx: ctx, crawls: map[string]*job{}, last: map[string]time.Time{}}
	go func() {
		tick := time.NewTicker(time.Second)
		defer tick.Stop()
		for {
			select {
			case <-tick.C:
				m.sweep()
			case <-ctx.Done():
				return
			}
		}
	}()
	return m
}

// Start begins a crawl or adds it to the queue. Place 0 means it runs now.
func (m *Manager) Start(visitor string, seeds []string) (id string, place int, err error) {
	if len(seeds) == 0 || len(seeds) > maxSeeds || slices.ContainsFunc(seeds, func(s string) bool { return !m.Config.Start(s) }) {
		return "", 0, ErrSeeds
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	now := m.Now()
	if last, ok := m.last[visitor]; ok && now.Sub(last) < pause {
		return "", 0, TooSoonError{pause - now.Sub(last)}
	}
	if len(m.queue) >= maxWaiting {
		return "", 0, ErrBusy
	}
	m.last[visitor] = now
	j := &job{id: rand.Text(), seeds: seeds, changed: make(chan struct{}), quiet: now}
	m.crawls[j.id] = j
	if m.running == nil {
		m.run(j)
		return j.id, 0, nil
	}
	m.queue = append(m.queue, j)
	place = len(m.queue)
	m.add(j, crawl.Event{Type: "queued", Place: place})
	return j.id, place, nil
}

// run must be called with the lock held, as must add, finish and next.
func (m *Manager) run(j *job) {
	ctx, cancel := context.WithCancel(m.ctx)
	j.cancel = cancel
	m.running = j
	limits := m.Limits
	limits.Yield = m.Gate.Wait
	go func() {
		defer cancel()
		var last crawl.Event
		pages, _ := crawl.Run(ctx, m.Client, j.seeds, m.Scope, limits, func(e crawl.Event) {
			if e.Type == "finished" {
				// Hold it back until the pages can be searched.
				last = e
				return
			}
			m.mu.Lock()
			defer m.mu.Unlock()
			m.add(j, e)
		})
		m.Gate.Wait(ctx)
		index := search.Build(pages, m.Model, search.Defaults)
		m.mu.Lock()
		defer m.mu.Unlock()
		j.index = index
		m.finish(j, last)
		m.running = nil
		m.next()
	}()
}

func (m *Manager) next() {
	if m.running != nil || len(m.queue) == 0 || m.ctx.Err() != nil {
		return
	}
	j := m.queue[0]
	m.queue = m.queue[1:]
	m.run(j)
	m.places()
}

// places tells everyone still waiting where they are now.
func (m *Manager) places() {
	for i, j := range m.queue {
		if last := j.events[len(j.events)-1]; last.Place != i+1 {
			m.add(j, crawl.Event{Type: "queued", Place: i + 1})
		}
	}
}

func (m *Manager) add(j *job, e crawl.Event) {
	e.Seq = len(j.events) + 1
	j.events = append(j.events, e)
	close(j.changed)
	j.changed = make(chan struct{})
}

func (m *Manager) finish(j *job, e crawl.Event) {
	j.ended = m.Now()
	m.add(j, e)
}

// Stop ends a crawl. An unknown one is ignored.
func (m *Manager) Stop(id string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if j := m.crawls[id]; j != nil {
		m.stop(j)
	}
}

func (m *Manager) stop(j *job) {
	if i := slices.Index(m.queue, j); i >= 0 {
		m.queue = slices.Delete(m.queue, i, i+1)
		j.index = search.Build(nil, m.Model, search.Defaults)
		m.finish(j, crawl.Event{Type: "finished", Reason: "the crawl was stopped"})
		m.places()
		return
	}
	if j == m.running {
		j.cancel()
	}
}

// Events sends every event after the given number, then new ones as they happen. It closes after the last one.
func (m *Manager) Events(ctx context.Context, id string, after int) (<-chan crawl.Event, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	j := m.crawls[id]
	if j == nil {
		return nil, fmt.Errorf("%w: %d events asked", ErrUnknown, after)
	}
	j.listeners++
	out := make(chan crawl.Event)
	go func() {
		defer close(out)
		defer func() {
			m.mu.Lock()
			defer m.mu.Unlock()
			j.listeners--
			j.quiet = m.Now()
		}()
		at := max(0, after)
		for {
			m.mu.Lock()
			fresh := slices.Clone(j.events[min(at, len(j.events)):])
			changed, over := j.changed, !j.ended.IsZero()
			m.mu.Unlock()
			for _, e := range fresh {
				select {
				case out <- e:
				case <-ctx.Done():
					return
				}
			}
			at += len(fresh)
			if over {
				return
			}
			select {
			case <-changed:
			case <-ctx.Done():
				return
			}
		}
	}()
	return out, nil
}

// Index returns the pages of a finished crawl, ready to search. It may be empty.
func (m *Manager) Index(id string) (*search.Index, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	j := m.crawls[id]
	switch {
	case j == nil:
		return nil, ErrUnknown
	case j.ended.IsZero():
		return nil, ErrRunning
	}
	return j.index, nil
}

// sweep stops crawls that nobody watches and forgets old ones.
func (m *Manager) sweep() {
	m.mu.Lock()
	defer m.mu.Unlock()
	now := m.Now()
	for id, j := range m.crawls {
		switch {
		case j.ended.IsZero():
			if j.listeners == 0 && now.Sub(j.quiet) > patience {
				m.stop(j)
			}
		case now.Sub(j.ended) > lifetime:
			delete(m.crawls, id)
		}
	}
	for visitor, at := range m.last {
		if now.Sub(at) >= pause {
			delete(m.last, visitor)
		}
	}
}
