package main

import (
	"bufio"
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/sagarneeli/hybrid-search-engine/internal/crawl"
	"github.com/sagarneeli/hybrid-search-engine/internal/fetch"
	"github.com/sagarneeli/hybrid-search-engine/internal/page"
	"github.com/sagarneeli/hybrid-search-engine/internal/sites"
)

// manifest records where saved pages came from.
type manifest struct {
	Crawled time.Time      `json:"crawled"`
	Pages   map[string]int `json:"pages"`
}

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
	m := manifest{Crawled: started.UTC().Truncate(time.Second), Pages: map[string]int{}}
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
		if err := savePages(filepath.Join(*out, id+".jsonl"), pages); err != nil {
			return err
		}
	}
	text, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		return err
	}
	fmt.Printf("saved %v in %v\n", m.Pages, time.Since(started).Round(time.Second))
	return os.WriteFile(filepath.Join(*out, "manifest.json"), append(text, '\n'), 0o644)
}

func savePages(path string, pages []page.Page) error {
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	defer f.Close()
	w := bufio.NewWriter(f)
	encoder := json.NewEncoder(w)
	for _, p := range pages {
		if err := encoder.Encode(p); err != nil {
			return err
		}
	}
	if err := w.Flush(); err != nil {
		return err
	}
	return f.Close()
}
