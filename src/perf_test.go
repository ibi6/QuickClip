package main

import (
	"fmt"
	"image"
	"strings"
	"testing"
)

var benchImg *image.RGBA
var benchDIB []byte
var benchStr string
var benchHits []int
var benchSample byte

func BenchmarkTextTransfer(b *testing.B) {
	s := strings.Repeat("Go QuickClip 测试文字🍵\r\n", 2048)
	b.SetBytes(int64(len(s)))
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		benchStr = readWide(wideBytes(s))
	}
	if benchStr != s {
		b.Fatal("text changed")
	}
}

func BenchmarkFilter100(b *testing.B) {
	var h history
	for i := 0; i < 100; i++ {
		h.add(clip(fmt.Sprintf("%03d", i) + strings.Repeat("DOC 测试 Example_ID\n", 192)))
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		benchHits = h.filter(0, "example_id")
	}
	if len(benchHits) != 100 {
		b.Fatal(len(benchHits))
	}
}

func BenchmarkDIBEncode4K(b *testing.B) {
	img := pattern(3840, 2160)
	b.SetBytes(int64(len(img.Pix)))
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		benchDIB = encodeDIB(img)
	}
}
func BenchmarkDIBDecode4K(b *testing.B) {
	raw := encodeDIB(pattern(3840, 2160))
	b.SetBytes(int64(len(raw)))
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		benchImg = decodeDIB(raw)
	}
}

func BenchmarkDrag4K(b *testing.B) {
	// Synthetic 3840x2160 desktop. Move the right edge from 3160 to 3168 and back.
	// Measures the pixel work only. Window management, GDI and labels are excluded.
	img := pattern(3840, 2160)
	dst := make([]byte, len(img.Pix))
	prev := box(160, 140, 3160, 1940)
	render := makeDragRenderer(img, dst)
	render(rect{}, prev)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		r := box(160, 140, 3160+(1-i%2)*8, 1940)
		render(prev, r)
		prev = r
	}
	benchSample = dst[img.PixOffset(3160, 500)]
}

// A preallocated output models the OS-owned destination. Timings exclude
// GlobalAlloc, clipboard contention and actual Windows message dispatch.
func BenchmarkReplay4K(b *testing.B) {
	img := pattern(3840, 2160)
	replay := makeReplay(img)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		benchSample = replay()
	}
}
func BenchmarkShotCopy4K(b *testing.B) {
	snap := makeShotCopy(pattern(3840, 2160))
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		benchSample = snap()
	}
}
