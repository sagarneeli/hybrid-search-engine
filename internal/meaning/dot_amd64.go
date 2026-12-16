package meaning

import "golang.org/x/sys/cpu"

var hasAVX2 = cpu.X86.HasAVX2

// dotAVX2 needs n to be a multiple of 16, and more than zero.
//
//go:noescape
func dotAVX2(a, b *int8, n int) int32

// dot uses vector instructions where it can, because comparing every passage is most of a search.
func dot(a, b []int8) int32 {
	n := len(a) &^ 15
	if !hasAVX2 || n == 0 {
		return plainDot(a, b)
	}
	b = b[:len(a):len(b)]
	return dotAVX2(&a[0], &b[0], n) + plainDot(a[n:], b[n:])
}
