package eval

import (
	"math"
	"testing"
)

func targets(names ...string) []Target {
	var out []Target
	for _, n := range names {
		out = append(out, Target{URL: n})
	}
	return out
}

func TestScores(t *testing.T) {
	eleven := targets("1", "2", "3", "4", "5", "6", "7", "8", "9", "10", "a")
	for name, c := range map[string]struct {
		got, want float64
	}{
		"first":              {NDCG10(targets("a", "x"), targets("a")), 1},
		"third":              {NDCG10(targets("x", "y", "a"), targets("a")), 0.5},
		"missed":             {NDCG10(targets("x"), targets("a")), 0},
		"eleventh":           {NDCG10(eleven, targets("a")), 0},
		"both, best order":   {NDCG10(targets("b", "a"), targets("a", "b")), 1},
		"one of two":         {NDCG10(targets("a", "x"), targets("a", "b")), 1 / (1 + 1/math.Log2(3))},
		"a repeat is no win": {NDCG10(targets("a", "a"), targets("a", "b")), 1 / (1 + 1/math.Log2(3))},
		"nothing found":      {NDCG10(nil, targets("a")), 0},
		"mrr at four":        {MRR10(targets("x", "y", "z", "a"), targets("a")), 0.25},
		"mrr missed":         {MRR10(eleven, targets("a")), 0},
		"recall half":        {Recall20(append(eleven, targets("b")...), targets("b", "c")), 0.5},
	} {
		if math.Abs(c.got-c.want) > 1e-12 {
			t.Errorf("%s: got %v, want %v", name, c.got, c.want)
		}
	}
}

func TestHeadingsMustMatchWhenGiven(t *testing.T) {
	found := []Target{{"a", "Intro"}, {"a", "Limits"}}
	if got := MRR10(found, []Target{{"a", "Limits"}}); got != 0.5 {
		t.Errorf("got %v", got)
	}
	if got := MRR10(found, []Target{{"a", ""}}); got != 1 {
		t.Errorf("any part of the page should count, got %v", got)
	}
}

func TestInterval(t *testing.T) {
	values := []float64{0, 0, 1, 1, 0.5, 0.5, 1, 0, 0.3, 0.7}
	low, high := Interval(values, 1)
	if again, other := Interval(values, 1); again != low || other != high {
		t.Error("the same seed gave another answer")
	}
	if !(low > 0.2 && low < 0.5 && high > 0.5 && high < 0.8) {
		t.Errorf("got %v to %v around an average of 0.5", low, high)
	}
	if low, high := Interval([]float64{0.4, 0.4, 0.4}, 1); math.Abs(low-0.4) > 1e-12 || math.Abs(high-0.4) > 1e-12 {
		t.Errorf("equal values gave %v to %v", low, high)
	}
}
