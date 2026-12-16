// Package meaning finds passages about the same thing as a question, even in other words.
package meaning

import (
	"strings"
	"unicode"
	"unicode/utf8"

	"golang.org/x/text/unicode/norm"
)

// longest is the most letters a word may have before the model ignores it.
const longest = 100

// wordPieces splits text the way the model was trained: BERT's lower-case WordPiece.
type wordPieces struct {
	ids     map[string]int
	unknown int
}

func newWordPieces(words []string) *wordPieces {
	w := &wordPieces{ids: make(map[string]int, len(words))}
	for id, word := range words {
		w.ids[word] = id
	}
	w.unknown = w.ids["[UNK]"]
	return w
}

// split returns the numbers of the known word pieces.
func (w *wordPieces) split(text string) []int {
	var out []int
	for _, word := range strings.Fields(clean(text)) {
		start := 0
		for i, r := range word {
			if isPunctuation(r) {
				out = w.pieces(out, word[start:i])
				start = i + utf8.RuneLen(r)
				out = w.pieces(out, word[i:start])
			}
		}
		out = w.pieces(out, word[start:])
	}
	return out
}

// pieces adds the longest known pieces of a word, or nothing if a part is unknown.
func (w *wordPieces) pieces(out []int, word string) []int {
	if word == "" || utf8.RuneCountInString(word) > longest {
		return out
	}
	before := len(out)
	for start := 0; start < len(word); {
		prefix := ""
		if start > 0 {
			prefix = "##"
		}
		end, id, ok := len(word), 0, false
		for ; end > start; end-- {
			if id, ok = w.ids[prefix+word[start:end]]; ok {
				break
			}
		}
		if !ok || id == w.unknown {
			return out[:before]
		}
		out = append(out, id)
		start = end
	}
	return out
}

func clean(text string) string {
	var b strings.Builder
	for _, r := range text {
		switch {
		case r == '\t' || r == '\n' || r == '\r' || unicode.IsSpace(r):
			b.WriteByte(' ')
		case r == 0 || r == utf8.RuneError || unicode.Is(unicode.C, r):
		case isChinese(r):
			b.WriteByte(' ')
			b.WriteRune(r)
			b.WriteByte(' ')
		default:
			b.WriteRune(r)
		}
	}
	return strings.Map(func(r rune) rune {
		if unicode.Is(unicode.Mn, r) {
			return -1
		}
		return unicode.ToLower(r)
	}, norm.NFD.String(b.String()))
}

func isPunctuation(r rune) bool {
	if r < utf8.RuneSelf {
		return r > ' ' && r < 0x7f && !unicode.IsLetter(r) && !unicode.IsDigit(r)
	}
	return unicode.IsPunct(r)
}

func isChinese(r rune) bool {
	return r >= 0x4E00 && r <= 0x9FFF || r >= 0x3400 && r <= 0x4DBF || r >= 0x20000 && r <= 0x2A6DF ||
		r >= 0x2A700 && r <= 0x2B73F || r >= 0x2B740 && r <= 0x2B81F || r >= 0x2B920 && r <= 0x2CEAF ||
		r >= 0xF900 && r <= 0xFAFF || r >= 0x2F800 && r <= 0x2FA1F
}
