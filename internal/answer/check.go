package answer

import (
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/sagarneeli/hybrid-search-engine/internal/search"
)

var (
	ErrNoSource    = errors.New("the sentence does not name a source")
	ErrNotInSource = errors.New("the source does not contain this")
	ErrLink        = errors.New("the sentence contains a link")
)

var (
	citation = regexp.MustCompile(`\[(\d+(?:\s*,\s*\d+)*)\]`)
	link     = regexp.MustCompile(`(?i)\w+://|\bwww\.|\]\(`)
	quoted   = regexp.MustCompile("`([^`]+)`")
)

// Check accepts a sentence only if it cites the numbered passages, and every number and code word in it
// appears in a passage it cites. It cannot tell whether the sentence reads its source correctly.
func Check(sentence string, passages []search.Result) error {
	if link.MatchString(sentence) {
		return ErrLink
	}
	var source strings.Builder
	found := citation.FindAllStringSubmatch(sentence, -1)
	if len(found) == 0 {
		return ErrNoSource
	}
	for _, group := range found {
		for number := range strings.SplitSeq(group[1], ",") {
			n, err := strconv.Atoi(strings.TrimSpace(number))
			if err != nil || n < 1 || n > len(passages) {
				return ErrNoSource
			}
			p := passages[n-1]
			fmt.Fprintln(&source, p.Title)
			fmt.Fprintln(&source, strings.Join(p.Headings, "\n"))
			fmt.Fprintln(&source, p.Text)
		}
	}
	text := plain(source.String())
	sentence = citation.ReplaceAllString(sentence, " ")
	for _, part := range quoted.FindAllStringSubmatch(sentence, -1) {
		if !contains(text, plain(part[1])) {
			return fmt.Errorf("%w: %s", ErrNotInSource, part[1])
		}
	}
	for word := range strings.FieldsSeq(quoted.ReplaceAllString(sentence, " ")) {
		word = strings.Trim(word, ".,;:!?\"“”‘’'()[]{}<>*")
		word = strings.TrimSuffix(strings.TrimSuffix(word, "'s"), "’s")
		if isCode(word) && !contains(text, plain(word)) {
			return fmt.Errorf("%w: %s", ErrNotInSource, word)
		}
	}
	return nil
}

// plain makes case, spaces and code marks irrelevant.
func plain(s string) string {
	return strings.Join(strings.Fields(strings.ToLower(strings.ReplaceAll(s, "`", ""))), " ")
}

// isCode finds numbers and words that ordinary prose does not contain, such as max_memory, --all and memoryQoS.
func isCode(word string) bool {
	if strings.ContainsFunc(word, unicode.IsDigit) || strings.ContainsAny(word, "_=$") ||
		strings.Contains(word, "::") || strings.HasPrefix(word, "--") || strings.HasPrefix(word, "/") {
		return true
	}
	var before rune
	for i, r := range word {
		// A capital after a small letter, as in memoryQoS.
		if unicode.IsUpper(r) && unicode.IsLower(before) {
			return true
		}
		// A dot inside a word, as in resources.limits, but not in e.g.
		if before == '.' && unicode.IsLetter(r) && i > 2 {
			return true
		}
		before = r
	}
	return false
}

// contains looks for a whole word, so that 5 is not found in 1.5, 15 or 5Mi.
func contains(text, word string) bool {
	for from := 0; ; {
		at := strings.Index(text[from:], word)
		if at < 0 || word == "" {
			return false
		}
		start := from + at
		end := start + len(word)
		if !joined(text[:start], true) && !joined(text[end:], false) {
			return true
		}
		// The last rune may be long, but searching from its middle finds nothing new.
		from = start + 1
	}
}

// joined reports whether the text beside a match continues the same word.
func joined(text string, before bool) bool {
	next := utf8.DecodeRuneInString
	if before {
		next = utf8.DecodeLastRuneInString
	}
	r, size := next(text)
	if r == '.' || r == ',' {
		if before {
			text = text[:len(text)-size]
		} else {
			text = text[size:]
		}
		r, _ = next(text)
		return unicode.IsDigit(r)
	}
	return unicode.IsLetter(r) || unicode.IsDigit(r) || r == '_'
}
