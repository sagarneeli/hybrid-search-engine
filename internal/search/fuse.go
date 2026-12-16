package search

import (
	"cmp"
	"slices"
)

// steadiness is the usual constant in reciprocal rank fusion. It keeps a first place from winning alone.
const steadiness = 60

// fused is one passage with its place in each list, counted from 1. Zero means it was not found.
type fused struct {
	passage, byWord, byMeaning int
	score                      float64
}

// share is what a place in one list adds to the combined score.
func share(rank int) float64 {
	if rank == 0 {
		return 0
	}
	return 1 / float64(steadiness+rank)
}

// fuse combines two ranked lists by place, because their scores cannot be compared.
func fuse(byWord, byMeaning []int) []fused {
	at := map[int]int{}
	var out []fused
	find := func(passage int) *fused {
		i, ok := at[passage]
		if !ok {
			i = len(out)
			at[passage] = i
			out = append(out, fused{passage: passage})
		}
		return &out[i]
	}
	for i, p := range byWord {
		find(p).byWord = i + 1
	}
	for i, p := range byMeaning {
		find(p).byMeaning = i + 1
	}
	for i := range out {
		out[i].score = share(out[i].byWord) + share(out[i].byMeaning)
	}
	slices.SortFunc(out, func(a, b fused) int {
		return cmp.Or(cmp.Compare(b.score, a.score), cmp.Compare(a.passage, b.passage))
	})
	return out
}
