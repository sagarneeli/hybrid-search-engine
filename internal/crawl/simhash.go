package crawl

import (
	"hash/fnv"
	"math/bits"
	"strings"

	"github.com/sagarneeli/hybrid-search-engine/internal/page"
)

// fingerprint is nearly the same for nearly the same text.
type fingerprint struct {
	similar uint64
	exact   uint64
	words   int
	title   string
}

const (
	// Short pages can differ in one important word, so they must match exactly.
	shortPage   = 100
	maxDistance = 3
)

func fingerprintOf(p page.Page) fingerprint {
	var words []string
	for _, b := range p.Blocks {
		words = append(words, strings.Fields(b.Text)...)
	}
	var counts [64]int
	for i := range max(1, len(words)-2) {
		h := hash(strings.Join(words[i:min(len(words), i+3)], " "))
		for bit := range counts {
			if h>>bit&1 == 1 {
				counts[bit]++
			} else {
				counts[bit]--
			}
		}
	}
	f := fingerprint{title: p.Title, exact: hash(strings.Join(words, " ")), words: len(words)}
	for bit, n := range counts {
		if n > 0 {
			f.similar |= 1 << bit
		}
	}
	return f
}

func (f fingerprint) matches(g fingerprint) bool {
	if f.words < shortPage || g.words < shortPage {
		return f.exact == g.exact
	}
	// Reference pages made from one template can differ in only a few words, but their titles differ too.
	return f.title == g.title && bits.OnesCount64(f.similar^g.similar) <= maxDistance
}

func hash(s string) uint64 {
	h := fnv.New64a()
	h.Write([]byte(s))
	// FNV leaves its high bits weak on short text, so mix them.
	x := h.Sum64()
	x ^= x >> 33
	x *= 0xff51afd7ed558ccd
	x ^= x >> 33
	return x
}
