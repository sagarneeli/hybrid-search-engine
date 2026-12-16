package meaning

import (
	"cmp"
	"errors"
	"slices"

	"github.com/sagarneeli/hybrid-search-engine/internal/raw"
)

// Vectors holds one packed vector for each passage.
type Vectors struct {
	dims   int
	scales []float32
	data   []int8
}

type Near struct {
	Doc   int
	Score float32
}

func NewVectors(dims int) *Vectors { return &Vectors{dims: dims} }

// Add stores the vector of the next passage.
func (v *Vectors) Add(vector []float32) {
	row, scale := pack(vector[:v.dims])
	v.data = append(v.data, row...)
	v.scales = append(v.scales, scale)
}

// VectorData is how Vectors are saved.
type VectorData struct {
	Dims         int
	Scales, Rows []byte
}

func (v *Vectors) Data() VectorData {
	return VectorData{v.dims, raw.Bytes(v.scales), raw.Bytes(v.data)}
}

func FromVectorData(d VectorData) (*Vectors, error) {
	v := &Vectors{d.Dims, raw.Numbers[float32](d.Scales), raw.Numbers[int8](d.Rows)}
	if d.Dims <= 0 || len(v.data) != d.Dims*len(v.scales) {
		return nil, errors.New("the vector data is damaged")
	}
	return v, nil
}

func (v *Vectors) Len() int { return len(v.scales) }

func closer(a, b Near) int {
	return cmp.Or(cmp.Compare(b.Score, a.Score), cmp.Compare(a.Doc, b.Doc))
}

// Nearest compares the query with every passage. If allowed is given, only those passages count.
func (v *Vectors) Nearest(query []float32, n int, allowed func(doc int) bool) []Near {
	q, scale := pack(query[:v.dims])
	if scale == 0 || n <= 0 {
		return nil
	}
	best := make([]Near, 0, n+1)
	for doc := range v.scales {
		// An empty passage has no meaning to compare.
		if v.scales[doc] == 0 {
			continue
		}
		m := Near{doc, v.similarity(q, scale, doc)}
		if len(best) == n && closer(m, best[n-1]) > 0 || allowed != nil && !allowed(doc) {
			continue
		}
		at, _ := slices.BinarySearchFunc(best, m, closer)
		best = slices.Insert(best, at, m)
		best = best[:min(n, len(best))]
	}
	return best
}

func (v *Vectors) similarity(q []int8, scale float32, doc int) float32 {
	return float32(dot(q, v.data[doc*v.dims:(doc+1)*v.dims])) * scale * v.scales[doc]
}

// plainDot adds eight products at a time, which is about twice as fast as a simple loop.
func plainDot(a, b []int8) int32 {
	var s0, s1, s2, s3 int32
	for len(a) >= 8 && len(b) >= 8 {
		s0 += int32(a[0])*int32(b[0]) + int32(a[4])*int32(b[4])
		s1 += int32(a[1])*int32(b[1]) + int32(a[5])*int32(b[5])
		s2 += int32(a[2])*int32(b[2]) + int32(a[6])*int32(b[6])
		s3 += int32(a[3])*int32(b[3]) + int32(a[7])*int32(b[7])
		a, b = a[8:], b[8:]
	}
	for i := range a {
		s0 += int32(a[i]) * int32(b[i])
	}
	return s0 + s1 + s2 + s3
}
