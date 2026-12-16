package meaning

import (
	"encoding/binary"
	"encoding/gob"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"unsafe"
)

// Model holds one full-precision vector for each word piece.
type Model struct {
	words *wordPieces
	list  []string
	dims  int
	rows  []float32
}

// Load reads the files that scripts/model.sh downloads.
func Load(dir string) (*Model, error) {
	text, err := os.ReadFile(filepath.Join(dir, "tokenizer.json"))
	if err != nil {
		return nil, err
	}
	var tokenizer struct {
		Model struct{ Vocab map[string]int }
	}
	if err := json.Unmarshal(text, &tokenizer); err != nil {
		return nil, fmt.Errorf("tokenizer.json: %w", err)
	}
	list := make([]string, len(tokenizer.Model.Vocab))
	for word, id := range tokenizer.Model.Vocab {
		if id < 0 || id >= len(list) {
			return nil, fmt.Errorf("tokenizer.json: word number %d is out of range", id)
		}
		list[id] = word
	}
	raw, err := os.ReadFile(filepath.Join(dir, "model.safetensors"))
	if err != nil {
		return nil, err
	}
	rows, dims, err := readEmbeddings(raw)
	if err != nil {
		return nil, fmt.Errorf("model.safetensors: %w", err)
	}
	if len(rows) != dims*len(list) {
		return nil, errors.New("the model and its word list have different sizes")
	}
	return &Model{newWordPieces(list), list, dims, rows}, nil
}

// readEmbeddings reads the one table in a safetensors file: a length, a JSON header, then numbers.
func readEmbeddings(raw []byte) ([]float32, int, error) {
	if len(raw) < 8 {
		return nil, 0, io.ErrUnexpectedEOF
	}
	size := binary.LittleEndian.Uint64(raw)
	body := raw[8:]
	if size > uint64(len(body)) {
		return nil, 0, io.ErrUnexpectedEOF
	}
	var header struct {
		Embeddings struct {
			DType   string
			Shape   []int
			Offsets []int `json:"data_offsets"`
		}
	}
	if err := json.Unmarshal(body[:size], &header); err != nil {
		return nil, 0, err
	}
	body = body[size:]
	e := header.Embeddings
	if e.DType != "F32" || len(e.Shape) != 2 || len(e.Offsets) != 2 || e.Offsets[0] != 0 ||
		e.Offsets[1] != 4*e.Shape[0]*e.Shape[1] || e.Offsets[1] > len(body) {
		return nil, 0, errors.New("unexpected table layout")
	}
	rows := make([]float32, e.Shape[0]*e.Shape[1])
	for i := range rows {
		rows[i] = math.Float32frombits(binary.LittleEndian.Uint32(body[4*i:]))
	}
	return rows, e.Shape[1], nil
}

// Embed returns a vector of length 1, or all zeros if no word is known.
func (m *Model) Embed(text string) []float32 {
	out := make([]float32, m.dims)
	for _, id := range m.words.split(text) {
		for i, x := range m.rows[id*m.dims : (id+1)*m.dims] {
			out[i] += x
		}
	}
	return unit(out)
}

// Compact is the small model the server uses. Each number takes one byte.
type Compact struct {
	words  *wordPieces
	list   []string
	dims   int
	scales []float32
	rows   []int8
}

// Compact keeps the first dims numbers of each vector, which carry the most meaning.
func (m *Model) Compact(dims int) *Compact {
	c := &Compact{words: m.words, list: m.list, dims: dims}
	for id := range m.list {
		row, scale := pack(m.rows[id*m.dims : id*m.dims+dims])
		c.rows = append(c.rows, row...)
		c.scales = append(c.scales, scale)
	}
	return c
}

func (c *Compact) Dims() int { return c.dims }

// Embed returns a vector of length 1, or all zeros if no word is known.
func (c *Compact) Embed(text string) []float32 {
	out := make([]float32, c.dims)
	for _, id := range c.words.split(text) {
		scale := c.scales[id]
		for i, x := range c.rows[id*c.dims : (id+1)*c.dims] {
			out[i] += scale * float32(x)
		}
	}
	return unit(out)
}

type compactFile struct {
	Dims   int
	Words  []string
	Scales []float32
	Rows   []byte
}

func (c *Compact) Save(w io.Writer) error {
	return gob.NewEncoder(w).Encode(compactFile{c.dims, c.list, c.scales, asBytes(c.rows)})
}

func OpenCompact(r io.Reader) (*Compact, error) {
	var f compactFile
	if err := gob.NewDecoder(r).Decode(&f); err != nil {
		return nil, err
	}
	if f.Dims <= 0 || len(f.Scales) != len(f.Words) || len(f.Rows) != f.Dims*len(f.Words) {
		return nil, errors.New("the model file is damaged")
	}
	return &Compact{newWordPieces(f.Words), f.Words, f.Dims, f.Scales, asNumbers(f.Rows)}, nil
}

// asBytes and asNumbers view the same memory, because both types are one byte.
func asBytes(x []int8) []byte {
	return unsafe.Slice((*byte)(unsafe.Pointer(unsafe.SliceData(x))), len(x))
}
func asNumbers(x []byte) []int8 {
	return unsafe.Slice((*int8)(unsafe.Pointer(unsafe.SliceData(x))), len(x))
}

// unit scales v in place to length 1. Zeros stay zeros.
func unit(v []float32) []float32 {
	sum := 0.0
	for _, x := range v {
		sum += float64(x) * float64(x)
	}
	if sum == 0 {
		return v
	}
	scale := float32(1 / math.Sqrt(sum))
	for i := range v {
		v[i] *= scale
	}
	return v
}

// pack stores numbers in one byte each. Multiply by the scale to get them back.
func pack(v []float32) ([]int8, float32) {
	largest := float32(0)
	for _, x := range v {
		largest = max(largest, x, -x)
	}
	out := make([]int8, len(v))
	if largest == 0 {
		return out, 0
	}
	scale := largest / 127
	for i, x := range v {
		out[i] = int8(math.Round(float64(x / scale)))
	}
	return out, scale
}
