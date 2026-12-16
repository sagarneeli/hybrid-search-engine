package page

import (
	"regexp"
	"slices"
	"strings"
)

// Passage is the unit that search ranks. Code is kept between ``` lines.
type Passage struct {
	Title    string   `json:"title"`
	Headings []string `json:"headings,omitempty"`
	Text     string   `json:"text"`
}

const (
	maxCode     = 400
	maxSentence = 100
	// scrap is too short to answer anything, such as a date or a lone link.
	scrap = 8
)

// unit is the smallest piece a passage is built from: a sentence or a code sample.
type unit struct {
	text  string
	words int
	code  bool
	// starts marks the first sentence of a paragraph.
	starts bool
}

// Passages splits a page at its headings, then into pieces of about the given number of words.
func Passages(p Page, words int) []Passage {
	var out []Passage
	for start := 0; start < len(p.Blocks); {
		end := start + 1
		for end < len(p.Blocks) && slices.Equal(p.Blocks[end].Headings, p.Blocks[start].Headings) {
			end++
		}
		for _, group := range groups(units(p.Blocks[start:end]), words) {
			if size(group) < scrap && !hasCode(group) || isLinkList(p.Blocks[start].Headings) {
				continue
			}
			out = append(out, Passage{Title: p.Title, Headings: p.Blocks[start].Headings, Text: join(group)})
		}
		start = end
	}
	return out
}

func units(blocks []Block) []unit {
	var out []unit
	for _, b := range blocks {
		if b.Code {
			for _, part := range splitCode(b.Text) {
				out = append(out, unit{text: part, words: count(part), code: true, starts: true})
			}
			continue
		}
		for i, s := range sentences(b.Text) {
			out = append(out, unit{text: s, words: count(s), starts: i == 0})
		}
	}
	return out
}

func groups(all []unit, target int) [][]unit {
	least := target * 2 / 5
	var out [][]unit
	var current []unit
	for _, u := range all {
		if size(current) >= least && size(current)+u.words > limit(append(slices.Clip(current), u), target) {
			out = append(out, current)
			current = nil
		}
		current = append(current, u)
	}
	if len(current) == 0 {
		return out
	}
	// A short ending borrows from the passage before it.
	for len(out) > 0 && size(current) < least {
		before := out[len(out)-1]
		moved := before[len(before)-1]
		if moved.code || size(before)-moved.words < least {
			break
		}
		out[len(out)-1] = before[:len(before)-1]
		current = append([]unit{moved}, current...)
	}
	return append(out, current)
}

// limit lets code stay with the words that introduce it.
func limit(group []unit, target int) int {
	if hasCode(group) {
		return maxCode
	}
	return target
}

func hasCode(group []unit) bool {
	return slices.ContainsFunc(group, func(u unit) bool { return u.code })
}

// isLinkList finds the closing section that only points to other pages.
func isLinkList(headings []string) bool {
	return len(headings) > 0 && slices.Contains([]string{"What's next", "What’s next"}, headings[len(headings)-1])
}

func size(group []unit) int {
	n := 0
	for _, u := range group {
		n += u.words
	}
	return n
}

func join(group []unit) string {
	var b strings.Builder
	for i, u := range group {
		switch {
		case i == 0:
		case u.starts || group[i-1].code:
			b.WriteByte('\n')
		default:
			b.WriteByte(' ')
		}
		if u.code {
			b.WriteString("```\n" + u.text + "\n```")
		} else {
			b.WriteString(u.text)
		}
	}
	return b.String()
}

func count(s string) int { return len(strings.Fields(s)) }

func splitCode(code string) []string {
	if count(code) <= maxCode {
		return []string{code}
	}
	var out []string
	var part []string
	words := 0
	for line := range strings.SplitSeq(code, "\n") {
		n := count(line)
		if words > 0 && words+n > maxCode {
			out = append(out, strings.Join(part, "\n"))
			part, words = nil, 0
		}
		part = append(part, line)
		words += n
	}
	return append(out, strings.Join(part, "\n"))
}

var sentenceEnd = regexp.MustCompile(`[.!?][)"'”]*\s+`)

func sentences(text string) []string {
	var out []string
	add := func(s string) {
		fields := strings.Fields(s)
		for len(fields) > maxSentence {
			out = append(out, strings.Join(fields[:maxSentence], " "))
			fields = fields[maxSentence:]
		}
		if len(fields) > 0 {
			out = append(out, strings.Join(fields, " "))
		}
	}
	start := 0
	for _, m := range sentenceEnd.FindAllStringIndex(text, -1) {
		add(text[start:m[1]])
		start = m[1]
	}
	add(text[start:])
	return out
}
