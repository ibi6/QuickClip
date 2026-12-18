//go:build !qcscalar

package main

// SSE2 is available on every supported x64 CPU. Use the additional byte
// shuffle on CPUs reporting SSSE3. Fall back to Go on older processors.
var byteShuffle = hasShuffle()

func hasShuffle() bool

//go:noescape
func nvBlocks(top, bottom, uv, a, b *byte, groups int)

//go:noescape
func packBlocks(dst, src *byte, groups int)

//go:noescape
func swapBlocks(dst, src *byte, groups int)

func vectorYUV(top, bottom, uv, a, b []byte) int {
	n := len(top) &^ 3
	if n == 0 {
		return 0
	}
	_ = bottom[n-1]
	_ = uv[n-1]
	_ = a[n*4-1]
	_ = b[n*4-1]
	nvBlocks(&top[0], &bottom[0], &uv[0], &a[0], &b[0], n/4)
	return n
}
func vectorPack(dst, src []byte) int {
	if !byteShuffle || len(src) < 64 {
		return 0
	}
	n := len(src) / 64
	_ = dst[n*48-1]
	packBlocks(&dst[0], &src[0], n)
	return n
}
func vectorSwap(dst, src []byte) int {
	if !byteShuffle || len(src) < 64 {
		return 0
	}
	n := len(src) / 64
	_ = dst[n*64-1]
	swapBlocks(&dst[0], &src[0], n)
	return n * 64
}
