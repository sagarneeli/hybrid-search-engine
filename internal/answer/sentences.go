package answer

import (
	"cmp"
	"regexp"
	"slices"
	"strings"
	"unicode/utf16"

	"github.com/sagarneeli/hybrid-search-engine/internal/keyword"
	"github.com/sagarneeli/hybrid-search-engine/internal/search"
)

// ending is the end of a sentence, with any sources written after the full stop.
var ending = regexp.MustCompile(`[.!?]["”')]*(?:\s*\[[\d,\s]+\])*\s+`)

// sentences cuts a text that arrives in pieces.
type sentences struct{ text string }

func (s *sentences) add(piece string) []string {
	s.text += piece
	var out []string
	from := 0
	for {
		at := ending.FindStringIndex(s.text[from:])
		// More sources may follow, so a sentence ends only when the next one begins.
		if at == nil || from+at[1] == len(s.text) || s.text[from+at[1]] == '[' {
			return out
		}
		end := from + at[1]
		if strings.Count(s.text[:end], "`")%2 == 1 {
			// This full stop is part of some code.
			from = end
			continue
		}
		out = append(out, strings.TrimSpace(s.text[:end]))
		s.text, from = s.text[end:], 0
	}
}

func (s *sentences) rest() []string {
	if last := strings.TrimSpace(s.text); last != "" {
		return []string{last}
	}
	return nil
}

// Highlight marks the sentence of a passage that fits a question best. Start and End count UTF-16 units, as browsers do.
type Highlight struct {
	Passage int `json:"passage"`
	Start   int `json:"start"`
	End     int `json:"end"`
}

var sentenceBreak = regexp.MustCompile(`[.!?]\s+|\n+`)

// KeySentences finds at most one sentence for each passage: the one that shares most words with the question.
func KeySentences(q string, passages []search.Result) []Highlight {
	wanted := keyword.QuestionWords(q)
	out := []Highlight{}
	for i, p := range passages {
		var best Highlight
		most, start := 0, 0
		consider := func(end int) {
			has := keyword.Tokens(p.Text[start:end])
			n := 0
			for _, w := range wanted {
				if slices.Contains(has, w) {
					n++
				}
			}
			if cmp.Compare(n, most) > 0 {
				most = n
				from := units(p.Text[:start])
				best = Highlight{i, from, from + units(strings.TrimSpace(p.Text[start:end]))}
			}
		}
		for _, at := range sentenceBreak.FindAllStringIndex(p.Text, -1) {
			consider(at[1])
			start = at[1]
		}
		consider(len(p.Text))
		if most > 0 {
			out = append(out, best)
		}
	}
	return out
}

func units(s string) int { return len(utf16.Encode([]rune(s))) }
