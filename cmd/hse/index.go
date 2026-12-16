package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"time"

	"github.com/sagarneeli/hybrid-search-engine/internal/meaning"
	"github.com/sagarneeli/hybrid-search-engine/internal/search"
	"github.com/sagarneeli/hybrid-search-engine/internal/sites"
)

// modelSize is how many of the model's 512 numbers are kept.
const modelSize = 256

func indexCommand(_ context.Context, args []string) error {
	flags := flag.NewFlagSet("index", flag.ExitOnError)
	from := flags.String("pages", "data/pages", "folder of saved pages")
	model := flags.String("model", "data/model", "folder that scripts/model.sh fills")
	out := flags.String("out", "data/index.bin", "index file to write")
	flags.Parse(args)

	started := time.Now()
	pages, err := sites.LoadPages(*from)
	if err != nil {
		return err
	}
	m, err := meaning.Load(*model)
	if err != nil {
		return err
	}
	crawled, err := sites.LoadManifest(*from)
	if err != nil {
		return err
	}
	options := search.Defaults
	options.Crawled = crawled.Crawled
	x := search.Build(pages, m.Compact(modelSize), options)
	f, err := os.Create(*out)
	if err != nil {
		return err
	}
	defer f.Close()
	if err := x.Save(f); err != nil {
		return err
	}
	size, err := f.Seek(0, 1)
	if err != nil {
		return err
	}
	fmt.Printf("%d pages, %d passages, %.1f MB in %v\n", x.Pages(), x.Passages(), float64(size)/1e6, time.Since(started).Round(time.Millisecond))
	return f.Close()
}
