package main

import (
	"image"
	"math/rand"
	"testing"
)

func referencePixel(img *image.RGBA, x, y int, v uint32, a float64) {
	if !point(x, y).In(img.Rect) || a <= 0 {
		return
	}
	if a >= 1 {
		img.SetRGBA(x, y, rgb(v))
		return
	}
	d := img.RGBAAt(x, y)
	t := rgb(v)
	t.R = byte(float64(t.R)*a + float64(d.R)*(1-a))
	t.G = byte(float64(t.G)*a + float64(d.G)*(1-a))
	t.B = byte(float64(t.B)*a + float64(d.B)*(1-a))
	t.A = byte(255*a + float64(d.A)*(1-a))
	img.SetRGBA(x, y, t)
}

func TestCanvasPixelMatchesRGBA(t *testing.T) {
	const w, h = 37, 29
	got := newCanvas(w, h, 1)
	want := image.NewRGBA(got.Rect)
	r := rand.New(rand.NewSource(20261213))
	for i := 0; i < 4000; i++ {
		x, y := r.Intn(w+8)-4, r.Intn(h+8)-4
		v := uint32(r.Intn(1 << 24))
		a := []float64{0, .125, .25, .5, .75, .999, 1, 1.5}[r.Intn(8)]
		got.pixel(x, y, v, a)
		referencePixel(want, x, y, v, a)
	}
	if len(got.Pix) != len(want.Pix) {
		t.Fatalf("pixel lengths differ: %d != %d", len(got.Pix), len(want.Pix))
	}
	for i := range got.Pix {
		if got.Pix[i] != want.Pix[i] {
			t.Fatalf("pixel %d differs: got %d want %d", i, got.Pix[i], want.Pix[i])
		}
	}
}

func BenchmarkCanvasPixel(b *testing.B) {
	c := newCanvas(240, 160, 1)
	r := rand.New(rand.NewSource(20261213))
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		c.pixel(r.Intn(240), r.Intn(160), uint32(r.Intn(1<<24)), .5)
	}
}

func BenchmarkReferencePixel(b *testing.B) {
	img := image.NewRGBA(image.Rect(0, 0, 240, 160))
	r := rand.New(rand.NewSource(20261213))
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		referencePixel(img, r.Intn(240), r.Intn(160), uint32(r.Intn(1<<24)), .5)
	}
}
