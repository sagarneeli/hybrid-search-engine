package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/sagarneeli/hybrid-search-engine/internal/crawl"
	"github.com/sagarneeli/hybrid-search-engine/internal/fetch"
	"github.com/sagarneeli/hybrid-search-engine/internal/page"
	"github.com/sagarneeli/hybrid-search-engine/internal/sites"
)

func crawlCommand(ctx context.Context, args []string) error {
	flags := flag.NewFlagSet("crawl", flag.ExitOnError)
	out := flags.String("out", "data/pages", "folder for saved pages")
	limit := flags.Int("pages", 4000, "most pages to keep")
	home := flags.String("home", "", "public page that explains this crawler")
	flags.Parse(args)

	options := fetch.Options{MinDelay: time.Second, HomePage: *home}
	var seeds []string
	for _, s := range sites.All {
		options.Hosts = append(options.Hosts, s.Host)
		seeds = append(seeds, s.Seeds...)
	}
	scope := func(address string) bool {
		_, ok := sites.Find(sites.All, address)
		return ok
	}
	counts := map[string]int{}
	emit := func(e crawl.Event) {
		counts[e.Type]++
		if e.Type == "skipped" || e.Type == "repeat" || e.Type == "finished" {
			fmt.Printf("%s %s %s\n", e.Type, e.URL, e.Reason)
		}
		if e.Type == "page" && counts["page"]%100 == 0 {
			fmt.Printf("%d pages\n", counts["page"])
		}
	}
	started := time.Now()
	pages, err := crawl.Run(ctx, fetch.New(options), seeds, scope,
		crawl.Limits{Pages: *limit, Depth: 100, Workers: 8, Time: 3 * time.Hour}, emit)
	if err != nil {
		return err
	}
	m := sites.Manifest{Crawled: started.UTC().Truncate(time.Second), Pages: map[string]int{}}
	bySite := map[string][]page.Page{}
	for _, p := range pages {
		// These pages only list links.
		if strings.HasSuffix(p.URL, "/toc.html") || strings.HasSuffix(p.URL, "/contents.html") {
			continue
		}
		s, _ := sites.Find(sites.All, p.URL)
		bySite[s.ID] = append(bySite[s.ID], p)
		m.Pages[s.ID]++
	}
	if err := os.MkdirAll(*out, 0o755); err != nil {
		return err
	}
	for id, pages := range bySite {
		if err := sites.SavePages(*out, id, pages); err != nil {
			return err
		}
	}
	fmt.Printf("saved %v in %v\n", m.Pages, time.Since(started).Round(time.Second))
	return sites.SaveManifest(*out, m)
}
