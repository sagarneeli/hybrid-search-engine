package main

import (
	"cmp"
	"context"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"os"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/sagarneeli/hybrid-search-engine/internal/answer"
	"github.com/sagarneeli/hybrid-search-engine/internal/api"
	"github.com/sagarneeli/hybrid-search-engine/internal/fetch"
	"github.com/sagarneeli/hybrid-search-engine/internal/live"
	"github.com/sagarneeli/hybrid-search-engine/internal/meaning"
	"github.com/sagarneeli/hybrid-search-engine/internal/search"
	"github.com/sagarneeli/hybrid-search-engine/internal/sites"
)

// version is set when the image is built.
var version = "dev"

func port() string {
	if p := os.Getenv("PORT"); p != "" {
		return p
	}
	return "8080"
}

// list splits a setting at its commas.
func list(name, fallback string) []string {
	value := os.Getenv(name)
	if value == "" {
		value = fallback
	}
	var out []string
	for part := range strings.SplitSeq(value, ",") {
		if part = strings.TrimSpace(part); part != "" {
			out = append(out, part)
		}
	}
	return out
}

func serveCommand(ctx context.Context, args []string) error {
	flags := flag.NewFlagSet("serve", flag.ExitOnError)
	path := flags.String("index", "data/index.bin", "index file to serve")
	flags.Parse(args)

	log := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	started := time.Now()
	f, err := os.Open(*path)
	if err != nil {
		return err
	}
	index, err := search.Open(f)
	f.Close()
	if err != nil {
		return err
	}
	log.Info("index loaded", "id", index.ID(), "pages", index.Pages(), "passages", index.Passages(), "ms", time.Since(started).Milliseconds())

	daily, err := strconv.Atoi(cmp.Or(os.Getenv("ANSWER_DAILY_LIMIT"), "20"))
	if err != nil {
		return fmt.Errorf("ANSWER_DAILY_LIMIT: %w", err)
	}
	answers := answer.New(answer.Config{
		Key: os.Getenv("OPENROUTER_API_KEY"), URL: os.Getenv("OPENROUTER_URL"),
		Models: list("OPENROUTER_MODEL", "z-ai/glm-5.3:free,google/gemma-4-31b-it:free,google/gemma-4-26b-a4b-it:free"), Daily: daily,
	})

	// There is no write timeout, because answers and crawls are streamed. Each handler sets its own limit.
	server := &http.Server{
		Addr: ":" + port(),
		Handler: api.New(api.Config{
			Index: index, Version: version, Log: log, Live: crawls(ctx, index.Model()), Answers: answers,
			Origins:       list("ALLOWED_ORIGINS", "http://localhost:5173,http://localhost:4173"),
			VisitorHeader: os.Getenv("VISITOR_HEADER"),
		}),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       10 * time.Second,
		IdleTimeout:       2 * time.Minute,
		MaxHeaderBytes:    16 << 10,
		ErrorLog:          slog.NewLogLogger(slog.DiscardHandler, slog.LevelError),
	}
	failed := make(chan error, 1)
	go func() { failed <- server.ListenAndServe() }()
	log.Info("listening", "port", port())
	select {
	case err := <-failed:
		return err
	case <-ctx.Done():
	}
	closing, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := server.Shutdown(closing); err != nil && !errors.Is(err, context.DeadlineExceeded) {
		return err
	}
	return nil
}

// crawls prepares live crawls of the approved sites. CRAWL_HOSTS replaces them with test sites, which may be local.
func crawls(ctx context.Context, model *meaning.Compact) *live.Manager {
	options := fetch.Options{
		MinDelay: time.Second, HomePage: os.Getenv("CRAWLER_HOME"),
		Keep: time.Hour, KeepBytes: 24 << 20,
	}
	start := func(address string) bool { return sites.IsStart(sites.All, address) }
	scope := func(address string) bool {
		_, ok := sites.Find(sites.All, address)
		return ok
	}
	for _, s := range sites.All {
		options.Hosts = append(options.Hosts, s.Host)
	}
	if test := list("CRAWL_HOSTS", ""); len(test) > 0 {
		options.Hosts, options.AllowPrivate, options.MinDelay = test, true, 100*time.Millisecond
		scope = func(address string) bool {
			u, err := url.Parse(address)
			return err == nil && slices.Contains(test, u.Host)
		}
		start = scope
	}
	return live.New(ctx, live.Config{Client: fetch.New(options), Start: start, Scope: scope, Model: model, Limits: live.Limits})
}

// healthcheckCommand lets a container without a shell check itself.
func healthcheckCommand(ctx context.Context, _ []string) error {
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	r, err := http.NewRequestWithContext(ctx, http.MethodGet, "http://127.0.0.1:"+port()+"/healthz", nil)
	if err != nil {
		return err
	}
	res, err := http.DefaultClient.Do(r)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return fmt.Errorf("the server answered %d", res.StatusCode)
	}
	return nil
}
