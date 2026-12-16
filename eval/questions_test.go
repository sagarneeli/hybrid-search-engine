package eval

import (
	"bufio"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestQuestionsAreValid(t *testing.T) {
	questions, err := Questions()
	if err != nil {
		t.Fatal(err)
	}
	counts, ids := map[[3]string]int{}, map[string]bool{}
	for _, q := range questions {
		counts[[3]string{q.Site, q.Kind, q.Half}]++
		if ids[q.ID] || q.Text == "" || len(q.Correct) == 0 {
			t.Errorf("%s is repeated or not complete", q.ID)
		}
		ids[q.ID] = true
	}
	for _, site := range []string{"go", "kubernetes", "postgresql", "python", "rust"} {
		for _, kind := range []string{"exact", "plain", "reworded"} {
			for _, half := range []string{"tune", "final"} {
				if n := counts[[3]string{site, kind, half}]; n != 4 {
					t.Errorf("%s %s %s has %d questions, not 4", site, kind, half, n)
				}
			}
		}
	}
	if len(questions) != 120 {
		t.Errorf("%d questions", len(questions))
	}

	// The saved pages are too large for Git, so this part runs only where they exist.
	files, _ := filepath.Glob("../data/pages/*.jsonl")
	if len(files) == 0 {
		return
	}
	saved := map[string]bool{}
	for _, name := range files {
		f, err := os.Open(name)
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()
		lines := bufio.NewScanner(f)
		lines.Buffer(nil, 64<<20)
		for lines.Scan() {
			var p struct{ URL string }
			if err := json.Unmarshal(lines.Bytes(), &p); err != nil {
				t.Fatal(err)
			}
			saved[p.URL] = true
		}
		if err := lines.Err(); err != nil {
			t.Fatal(err)
		}
	}
	for _, q := range questions {
		for _, c := range q.Correct {
			if !saved[c.URL] {
				t.Errorf("%s: %s was not saved", q.ID, c.URL)
			}
		}
	}
}
