//go:build !amd64

package meaning

func dot(a, b []int8) int32 { return plainDot(a, b) }
