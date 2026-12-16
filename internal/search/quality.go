package search

import (
	"github.com/sagarneeli/hybrid-search-engine/eval"
)

// Quality is how well one mode answered a set of questions.
type Quality struct {
	NDCG, MRR, Recall []float64
}

// Measure runs each question and scores the pages it finds.
func (x *Index) Measure(questions []eval.Question, mode Mode) Quality {
	var out Quality
	for _, q := range questions {
		results, _ := x.Search(q.Text, mode, "", 20)
		ranked := make([]eval.Target, len(results))
		for i, r := range results {
			ranked[i] = eval.Target{URL: r.URL}
		}
		out.Add(ranked, q.Correct)
	}
	return out
}

func (o *Quality) Add(ranked, correct []eval.Target) {
	o.NDCG = append(o.NDCG, eval.NDCG10(ranked, correct))
	o.MRR = append(o.MRR, eval.MRR10(ranked, correct))
	o.Recall = append(o.Recall, eval.Recall20(ranked, correct))
}
