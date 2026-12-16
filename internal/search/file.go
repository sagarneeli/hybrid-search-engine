package search

import (
	"bufio"
	"bytes"
	"encoding/binary"
	"encoding/gob"
	"errors"
	"fmt"
	"hash/crc32"
	"io"
	"time"

	"github.com/sagarneeli/hybrid-search-engine/internal/keyword"
	"github.com/sagarneeli/hybrid-search-engine/internal/meaning"
)

// A file is the name, a checksum of the rest, and the rest. The number in the name changes with the layout.
const fileName = "hse-index-1\n"

var table = crc32.MakeTable(crc32.Castagnoli)

var errDamaged = errors.New("the index file is damaged")

type contents struct {
	Crawled  time.Time
	Sources  []source
	Passages []passage
	Words    keyword.Data
	Model    meaning.CompactData
	Vectors  meaning.VectorData
}

func (x *Index) Save(w io.Writer) error {
	var body bytes.Buffer
	if err := gob.NewEncoder(&body).Encode(contents{x.crawled, x.sources, x.passages, x.words.Data(), x.model.Data(), x.vectors.Data()}); err != nil {
		return err
	}
	out := bufio.NewWriter(w)
	out.WriteString(fileName)
	binary.Write(out, binary.LittleEndian, crc32.Checksum(body.Bytes(), table))
	out.Write(body.Bytes())
	return out.Flush()
}

// Open reads a saved index and refuses one that has changed since.
func Open(r io.Reader) (*Index, error) {
	head := make([]byte, len(fileName)+4)
	if _, err := io.ReadFull(r, head); err != nil {
		return nil, errDamaged
	}
	if string(head[:len(fileName)]) != fileName {
		return nil, errors.New("this is not an index file for this version")
	}
	sum := crc32.New(table)
	body := bufio.NewReaderSize(io.TeeReader(r, sum), 1<<20)
	var c contents
	err := gob.NewDecoder(body).Decode(&c)
	// Read to the end, so the checksum covers the whole file.
	if _, rest := io.Copy(io.Discard, body); rest != nil {
		return nil, rest
	}
	if err != nil || sum.Sum32() != binary.LittleEndian.Uint32(head[len(fileName):]) {
		return nil, errDamaged
	}
	x := &Index{sources: c.Sources, passages: c.Passages, crawled: c.Crawled, id: fmt.Sprintf("%08x", sum.Sum32())}
	if x.words, err = keyword.FromData(c.Words); err != nil {
		return nil, err
	}
	if x.model, err = meaning.FromCompactData(c.Model); err != nil {
		return nil, err
	}
	if x.vectors, err = meaning.FromVectorData(c.Vectors); err != nil {
		return nil, err
	}
	if x.vectors.Len() != len(x.passages) {
		return nil, fmt.Errorf("%w: %d vectors for %d passages", errDamaged, x.vectors.Len(), len(x.passages))
	}
	return x, nil
}
