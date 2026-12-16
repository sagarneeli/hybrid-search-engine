package crawl_test

import (
	"net/http/httptest"
	"net/url"
	"testing"
	"time"

	"github.com/sagarneeli/hybrid-search-engine/internal/crawl"
	"github.com/sagarneeli/hybrid-search-engine/internal/fetch"
	"github.com/sagarneeli/hybrid-search-engine/test/site"
)

// BenchmarkCrawl shows what the crawler could do if it did not wait between requests. It never runs like this on a real site.
// go test ./internal/crawl -bench . -run '^$'
func BenchmarkCrawl(b *testing.B) {
	web := httptest.NewServer(site.New())
	defer web.Close()
	address, _ := url.Parse(web.URL)
	pages := 0
	for b.Loop() {
		client := fetch.New(fetch.Options{Hosts: []string{address.Host}, AllowPrivate: true})
		scope := func(a string) bool { u, err := url.Parse(a); return err == nil && u.Host == address.Host }
		read, err := crawl.Run(b.Context(), client, []string{web.URL + "/manual/0"}, scope, crawl.Limits{Pages: 200, Depth: 10, Workers: 8, Time: time.Minute}, func(crawl.Event) {})
		if err != nil {
			b.Fatal(err)
		}
		pages += len(read)
	}
	b.ReportMetric(float64(pages)/b.Elapsed().Seconds(), "pages/s")
}
