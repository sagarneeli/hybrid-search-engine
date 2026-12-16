package sites

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/sagarneeli/hybrid-search-engine/internal/page"
)

// SavePages writes one site's pages, one JSON object on each line.
func SavePages(dir, id string, pages []page.Page) error {
	f, err := os.Create(filepath.Join(dir, id+".jsonl"))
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

// LoadPages reads the pages of every approved site.
func LoadPages(dir string) ([]page.Page, error) {
	var out []page.Page
	for _, s := range All {
		f, err := os.Open(filepath.Join(dir, s.ID+".jsonl"))
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			return nil, err
		}
		defer f.Close()
		lines := json.NewDecoder(bufio.NewReader(f))
		for lines.More() {
			var p page.Page
			if err := lines.Decode(&p); err != nil {
				return nil, fmt.Errorf("%s: %w", f.Name(), err)
			}
			out = append(out, p)
		}
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("no saved pages in %s: run hse crawl first", dir)
	}
	return out, nil
}
