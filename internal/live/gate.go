package live

import (
	"context"
	"sync/atomic"
	"time"
)

// Gate lets searches go before crawl work, because the free server has very little processor time.
type Gate struct{ searches atomic.Int32 }

// Enter marks a search as running until the returned function is called.
func (g *Gate) Enter() (leave func()) {
	g.searches.Add(1)
	return func() { g.searches.Add(-1) }
}

// Wait returns once no search is running.
func (g *Gate) Wait(ctx context.Context) {
	// ponytail: checks every 2 ms, which costs nothing next to reading a page.
	for g.searches.Load() > 0 && ctx.Err() == nil {
		time.Sleep(2 * time.Millisecond)
	}
}
