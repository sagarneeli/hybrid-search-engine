// Package keyword ranks passages by the words they share with a question, using BM25.
package keyword

import (
	"regexp"
	"strings"
	"unicode"

	"github.com/kljensen/snowball/english"
	"golang.org/x/text/runes"
	"golang.org/x/text/transform"
	"golang.org/x/text/unicode/norm"
)

// token is one searchable form of a word.
type token struct {
	// key is what must match. It ignores case, accents and word endings.
	key string
	// word is the text to show people.
	word string
}

var (
	// Words may be joined, as in sync.WaitGroup, pg_dump, kube-apiserver and std::vec.
	wordPattern   = regexp.MustCompile(`[\p{L}\p{N}]+(?:(?:[_.'’-]|::)[\p{L}\p{N}]+)*(?:\+\+|#)?`)
	numberPattern = regexp.MustCompile(`^v?\d+(\.\d+)+$`)
	joins         = regexp.MustCompile(`[_.-]|::`)
)

// Tokens lists the searchable forms of a text. Joined words are kept whole and in parts.
func Tokens(s string) []string {
	var out []string
	for _, t := range tokens(s) {
		out = append(out, t.key)
	}
	return out
}

func tokens(s string) []token {
	s = strings.ReplaceAll(fold(s), "’", "'")
	var out []token
	for _, word := range wordPattern.FindAllString(s, -1) {
		word = strings.TrimSuffix(strings.TrimSuffix(word, "'s"), "'S")
		word = strings.ReplaceAll(word, "'", "")
		lower := strings.ToLower(word)
		if numberPattern.MatchString(lower) || strings.HasSuffix(lower, "+") || strings.HasSuffix(lower, "#") {
			out = append(out, token{lower, lower})
			continue
		}
		parts := joins.Split(word, -1)
		if len(parts) > 1 {
			out = append(out, token{lower, lower})
		}
		for _, part := range parts {
			out = append(out, simple(part)...)
		}
	}
	return out
}

// simple handles a word without joins, splitting WaitGroup into wait and group.
func simple(word string) []token {
	lower := strings.ToLower(word)
	out := []token{{stem(lower), lower}}
	if pieces := splitCamel(word); len(pieces) > 1 {
		for _, p := range pieces {
			p = strings.ToLower(p)
			out = append(out, token{stem(p), p})
		}
	}
	return out
}

func splitCamel(word string) []string {
	var out []string
	start := 0
	letters := []rune(word)
	for i := 1; i < len(letters); i++ {
		starts := unicode.IsUpper(letters[i]) && (unicode.IsLower(letters[i-1]) ||
			unicode.IsUpper(letters[i-1]) && i+1 < len(letters) && unicode.IsLower(letters[i+1]))
		if starts {
			out = append(out, string(letters[start:i]))
			start = i
		}
	}
	return append(out, string(letters[start:]))
}

func stem(word string) string {
	if strings.ContainsFunc(word, unicode.IsDigit) {
		return word
	}
	return english.Stem(word, true)
}

func fold(s string) string {
	plain := true
	for i := range len(s) {
		if s[i] >= 0x80 {
			plain = false
			break
		}
	}
	if plain {
		return s
	}
	t := transform.Chain(norm.NFD, runes.Remove(runes.In(unicode.Mn)), norm.NFC)
	folded, _, err := transform.String(t, s)
	if err != nil {
		return s
	}
	return folded
}

// common words are left out of a question that also has other words.
var common = func() map[string]bool {
	out := map[string]bool{}
	for _, w := range strings.Fields("a an the of to and or be is are was it its this that i my me we you your how what which when where why do does did can could should would there") {
		out[w] = true
	}
	return out
}()

// QuestionWords lists the distinct searchable words of a question, without common ones if others remain.
func QuestionWords(q string) []string {
	var out []string
	for _, t := range queryTokens(q) {
		out = append(out, t.key)
	}
	return out
}

// queryTokens returns each distinct word once, in order.
func queryTokens(q string) []token {
	all := tokens(q)
	var out []token
	for _, keepCommon := range []bool{false, true} {
		seen := map[string]bool{}
		for _, t := range all {
			if seen[t.key] || !keepCommon && common[t.word] {
				continue
			}
			seen[t.key] = true
			out = append(out, t)
		}
		if len(out) > 0 {
			break
		}
	}
	return out
}
