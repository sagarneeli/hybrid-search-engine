// Package eval measures how often search finds the right page.
package eval

import (
	_ "embed"
	"encoding/json"
	"math"
	"math/rand/v2"
	"slices"
)

// Question was written before any ranking existed, so it cannot favour one method.
type Question struct {
	ID   string `json:"id"`
	Text string `json:"text"`
	Site string `json:"site"`
	// Kind is exact (a name or code), plain (everyday words) or reworded (avoids the page's own words).
	Kind string `json:"kind"`
	// Half is tune (used to choose settings) or final (used once, to report results).
	Half    string   `json:"half"`
	Correct []Target `json:"correct"`
}

// Target is a page, or one part of a page if Heading is set.
type Target struct {
	URL     string `json:"url"`
	Heading string `json:"heading,omitempty"`
}

//go:embed questions.json
var file []byte

func Questions() ([]Question, error) {
	var out []Question
	err := json.Unmarshal(file, &out)
	return out, err
}

// hits returns the positions, from 0, where each correct target first appears in the top n.
func hits(ranked, correct []Target, n int) []int {
	ranked = ranked[:min(n, len(ranked))]
	var out []int
	for _, c := range correct {
		at := slices.IndexFunc(ranked, func(r Target) bool {
			return r.URL == c.URL && (c.Heading == "" || r.Heading == c.Heading)
		})
		if at >= 0 {
			out = append(out, at)
		}
	}
	return out
}

func gain(position int) float64 { return 1 / math.Log2(float64(position)+2) }

// NDCG10 is 1 when the correct results come first, and less the lower they are.
func NDCG10(ranked, correct []Target) float64 {
	got, best := 0.0, 0.0
	for _, at := range hits(ranked, correct, 10) {
		got += gain(at)
	}
	for i := range min(10, len(correct)) {
		best += gain(i)
	}
	if best == 0 {
		return 0
	}
	return got / best
}

// MRR10 is 1 divided by the place of the first correct result.
func MRR10(ranked, correct []Target) float64 {
	found := hits(ranked, correct, 10)
	if len(found) == 0 {
		return 0
	}
	return 1 / float64(slices.Min(found)+1)
}

// Recall20 is the share of correct results in the first 20.
func Recall20(ranked, correct []Target) float64 {
	if len(correct) == 0 {
		return 0
	}
	return float64(len(hits(ranked, correct, 20))) / float64(len(correct))
}

// Interval gives a 95% range for the average, by drawing the questions again 10,000 times.
func Interval(values []float64, seed uint64) (low, high float64) {
	if len(values) == 0 {
		return 0, 0
	}
	random := rand.New(rand.NewPCG(seed, 0))
	averages := make([]float64, 10_000)
	for i := range averages {
		sum := 0.0
		for range values {
			sum += values[random.IntN(len(values))]
		}
		averages[i] = sum / float64(len(values))
	}
	slices.Sort(averages)
	return averages[249], averages[9749]
}
