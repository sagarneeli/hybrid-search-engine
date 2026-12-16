// Package raw views number slices as bytes, so a large index loads without converting each number.
//
// It assumes a little-endian processor, which is true of every machine this runs on.
package raw

import "unsafe"

type Number interface {
	~int8 | ~uint32 | ~float32
}

func Bytes[T Number](s []T) []byte {
	return unsafe.Slice((*byte)(unsafe.Pointer(unsafe.SliceData(s))), len(s)*int(unsafe.Sizeof(*new(T))))
}

// Numbers shares memory with b. Bytes left over at the end are ignored.
func Numbers[T Number](b []byte) []T {
	return unsafe.Slice((*T)(unsafe.Pointer(unsafe.SliceData(b))), len(b)/int(unsafe.Sizeof(*new(T))))
}
