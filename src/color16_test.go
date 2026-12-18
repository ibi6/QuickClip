package main

import (
	"bytes"
	"math/rand"
	"testing"
)

func refNV12(dst, src []byte, w, h int) {
	uv := dst[w*h:]
	for y := 0; y < h; y += 2 {
		a, b := src[y*w*4:][:4*w], src[(y+1)*w*4:][:4*w]
		l0, l1 := dst[y*w:][:w], dst[(y+1)*w:][:w]
		for x := 0; x < w; x += 2 {
			j := x * 4
			b0, g0, r0 := int(a[j]), int(a[j+1]), int(a[j+2])
			b1, g1, r1 := int(a[j+4]), int(a[j+5]), int(a[j+6])
			b2, g2, r2 := int(b[j]), int(b[j+1]), int(b[j+2])
			b3, g3, r3 := int(b[j+4]), int(b[j+5]), int(b[j+6])
			l0[x] = byte(16 + ((66*r0 + 129*g0 + 25*b0 + 128) >> 8))
			l0[x+1] = byte(16 + ((66*r1 + 129*g1 + 25*b1 + 128) >> 8))
			l1[x] = byte(16 + ((66*r2 + 129*g2 + 25*b2 + 128) >> 8))
			l1[x+1] = byte(16 + ((66*r3 + 129*g3 + 25*b3 + 128) >> 8))
			red, green, blue := r0+r1+r2+r3, g0+g1+g2+g3, b0+b1+b2+b3
			uv[x] = byte(128 + ((-38*red - 74*green + 112*blue + 512) >> 10))
			uv[x+1] = byte(128 + ((112*red - 94*green - 18*blue + 512) >> 10))
		}
		uv = uv[w:]
	}
}

func TestNV12Exact(t *testing.T) {
	r := rand.New(rand.NewSource(53))
	for _, w := range []int{2, 4, 8, 18, 78, 320, 1918, 1920} {
		h := 160
		src := make([]byte, w*h*4)
		r.Read(src)
		a, b := make([]byte, w*h*3/2), make([]byte, w*h*3/2)
		refNV12(a, src, w, h)
		toNV12(b, src, w, h)
		if !bytes.Equal(a, b) {
			for i := range a {
				if a[i] != b[i] {
					t.Fatalf("width %d pos %d %d %d", w, i, a[i], b[i])
				}
			}
		}
	}
}
