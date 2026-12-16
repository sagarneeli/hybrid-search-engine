package meaning

import (
	"bytes"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"math"
	"math/rand/v2"
	"os"
	"slices"
	"sync"
	"testing"
)

var full = sync.OnceValues(func() (*Model, error) { return Load("../../data/model") })

func model(t testing.TB) *Model {
	t.Helper()
	m, err := full()
	if errors.Is(err, fs.ErrNotExist) {
		t.Fatal("the model is missing: run scripts/model.sh")
	}
	if err != nil {
		t.Fatal(err)
	}
	return m
}

func cosine(a, b []float32) float64 {
	var dot, x, y float64
	for i := range a {
		dot += float64(a[i]) * float64(b[i])
		x += float64(a[i]) * float64(a[i])
		y += float64(b[i]) * float64(b[i])
	}
	if x == 0 && y == 0 {
		return 1
	}
	return dot / math.Sqrt(x*y)
}

func TestMatchesReference(t *testing.T) {
	m := model(t)
	file, err := os.ReadFile("testdata/reference.json")
	if err != nil {
		t.Fatal(err)
	}
	var cases []struct {
		Text   string
		IDs    []int
		Vector string
	}
	if err := json.Unmarshal(file, &cases); err != nil {
		t.Fatal(err)
	}
	if len(cases) != 50 {
		t.Fatalf("%d cases", len(cases))
	}
	for _, c := range cases {
		if got := m.words.split(c.Text); !slices.Equal(got, c.IDs) {
			t.Errorf("%.40q: tokens %v, want %v", c.Text, got, c.IDs)
			continue
		}
		raw, _ := base64.StdEncoding.DecodeString(c.Vector)
		want := make([]float32, len(raw)/4)
		binary.Read(bytes.NewReader(raw), binary.LittleEndian, want)
		if got := cosine(m.Embed(c.Text), want); got < 0.9999 {
			t.Errorf("%.40q: similarity %v", c.Text, got)
		}
	}
}

func sentencesFor(n int) []string {
	topics := []string{"pod", "memory", "channel", "goroutine", "index", "vacuum", "task", "ownership", "lifetime", "cluster", "query", "lock",
		"timeout", "deployment", "generic", "iterator", "trigger", "replica", "module", "test", "error", "stream", "buffer", "thread", "volume"}
	random := rand.New(rand.NewPCG(5, 6))
	out := make([]string, n)
	for i := range out {
		for range 8 {
			out[i] += topics[random.IntN(len(topics))] + " "
		}
	}
	return out
}

func TestDotIsExact(t *testing.T) {
	random := rand.New(rand.NewPCG(1, 2))
	for n := range 300 {
		a, b, low := make([]int8, n), make([]int8, n), make([]int8, n)
		want, most := int32(0), int32(0)
		for i := range n {
			a[i], b[i], low[i] = int8(random.IntN(256)-128), int8(random.IntN(256)-128), -128
			want += int32(a[i]) * int32(b[i])
			most += 128 * 128
		}
		if got := dot(a, b); got != want {
			t.Fatalf("%d numbers: got %d, want %d", n, got, want)
		}
		if got := dot(low, low); got != most {
			t.Fatalf("%d lowest numbers: got %d, want %d", n, got, most)
		}
	}
}

func TestEightBitsKeepOrder(t *testing.T) {
	m := model(t)
	small := m.Compact(256)
	passages := sentencesFor(1000)
	precise := make([][]float32, len(passages))
	stored := NewVectors(256)
	for i, p := range passages {
		precise[i] = unit(m.Embed(p)[:256])
		stored.Add(small.Embed(p))
	}
	shared := 0
	questions := sentencesFor(1050)[1000:]
	for _, q := range questions {
		want := make([]Near, len(passages))
		v := unit(m.Embed(q)[:256])
		for i := range precise {
			want[i] = Near{i, float32(cosine(v, precise[i]))}
		}
		slices.SortFunc(want, closer)
		for _, n := range stored.Nearest(small.Embed(q), 10, nil) {
			if slices.ContainsFunc(want[:10], func(w Near) bool { return w.Doc == n.Doc }) {
				shared++
			}
		}
	}
	if average := float64(shared) / float64(len(questions)); average < 9 {
		t.Errorf("only %.1f of 10 results survive 8-bit storage", average)
	}
}

func TestSavedModelIsTheSame(t *testing.T) {
	small := model(t).Compact(256)
	again, err := FromCompactData(small.Data())
	if err != nil {
		t.Fatal(err)
	}
	for _, text := range []string{"how do I limit memory for a pod", "???"} {
		if a, b := small.Embed(text), again.Embed(text); !slices.Equal(a, b) {
			t.Errorf("%q changed", text)
		}
	}
	short := small.Data()
	short.Rows = short.Rows[1:]
	if _, err := FromCompactData(short); err == nil {
		t.Error("a damaged model was accepted")
	}
}

func TestUnknownWords(t *testing.T) {
	m := model(t).Compact(256)
	v := NewVectors(256)
	v.Add(m.Embed("a pod"))
	v.Add(m.Embed(""))
	for _, text := range []string{"", " \n", "\x00\x01"} {
		if q := m.Embed(text); slices.ContainsFunc(q, func(x float32) bool { return x != 0 }) {
			t.Errorf("%q has a meaning", text)
		} else if got := v.Nearest(q, 5, nil); len(got) != 0 {
			t.Errorf("%q found %v", text, got)
		}
	}
	if got := v.Nearest(m.Embed("pod"), 5, nil); len(got) != 1 {
		t.Errorf("an empty passage was found: %v", got)
	}
}

func randomVectors(n, dims int) (*Vectors, []float32) {
	random := rand.New(rand.NewPCG(7, 8))
	one := func() []float32 {
		v := make([]float32, dims)
		for i := range v {
			v[i] = float32(random.NormFloat64())
		}
		return unit(v)
	}
	v := NewVectors(dims)
	for range n {
		v.Add(one())
	}
	return v, one()
}

func TestNearestIsExact(t *testing.T) {
	v, q := randomVectors(3000, 256)
	got := v.Nearest(q, 20, func(doc int) bool { return doc%2 == 0 })
	var want []Near
	packed, scale := pack(q)
	for i := 0; i < 3000; i += 2 {
		want = append(want, Near{i, v.similarity(packed, scale, i)})
	}
	slices.SortFunc(want, closer)
	if fmt.Sprint(got) != fmt.Sprint(want[:20]) {
		t.Errorf("got %v\nwant %v", got, want[:20])
	}
}

func BenchmarkNearest40k(b *testing.B) {
	for _, dims := range []int{128, 256} {
		v, q := randomVectors(40_000, dims)
		b.Run(fmt.Sprint(dims), func(b *testing.B) {
			for b.Loop() {
				v.Nearest(q, 100, nil)
			}
		})
	}
}
