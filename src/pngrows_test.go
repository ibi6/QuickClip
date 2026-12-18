package main

import (
	"bytes"
	"errors"
	"image"
	"image/png"
	"math/rand"
	"os"
	"path/filepath"
	"testing"
)

func checkPNG(t *testing.T, e *entry, want *image.RGBA) {
	t.Helper()
	var raw bytes.Buffer
	if err := encodePackedPNG(&raw, e); err != nil {
		t.Fatal(err)
	}
	im, err := png.Decode(&raw)
	if err != nil {
		t.Fatal(err)
	}
	got, ok := im.(*image.RGBA)
	if !ok || got.Rect != want.Rect || !bytes.Equal(got.Pix, want.Pix) {
		t.Fatalf("pixels differ %v", want.Rect)
	}
}
func TestPackedPNG(t *testing.T) {
	for _, w := range []int{1, 2, 3, 4, 127, 511, 1920} {
		img := pattern(w, 96)
		r := rand.New(rand.NewSource(22))
		for i := 0; i < len(img.Pix); i += 4 {
			r.Read(img.Pix[i : i+3])
		}
		clear(img.Pix[:img.Stride])
		for i := 3; i < img.Stride; i += 4 {
			img.Pix[i] = 255
		}
		copy(img.Pix[2*img.Stride:], img.Pix[img.Stride:2*img.Stride])
		e := new(entry)
		e.prepareImage(img, img.Rect, false)
		checkPNG(t, e, img)
	}
}

type failWriter struct{ remain int }

func (w *failWriter) Write(b []byte) (int, error) {
	if len(b) > w.remain {
		return 0, errors.New("full")
	}
	w.remain -= len(b)
	return len(b), nil
}
func TestCompressedPNGAndFailure(t *testing.T) {
	img := image.NewRGBA(box(0, 0, 22001, 15))
	for i := 0; i < len(img.Pix); i += 4 {
		img.Pix[i], img.Pix[i+1], img.Pix[i+3] = byte(i>>17), byte(i>>14), 255
	}
	e := new(entry)
	e.prepareImage(img, img.Rect, false)
	e.cold = compactDIB(e.dib, e.size)
	if e.cold == nil {
		t.Fatal("compression")
	}
	e.dib = nil
	checkPNG(t, e, img)
	for _, n := range []int{0, 10, 29, 35, 70} {
		if encodePackedPNG(&failWriter{n}, e) == nil {
			t.Fatal("failed writer")
		}
	}
	tmp := filepath.Join(t.TempDir(), "save.png")
	if err := writeEntryPNG(tmp, e); err != nil {
		t.Fatal(err)
	}
	prior, err := os.ReadFile(tmp)
	if err != nil {
		t.Fatal(err)
	}
	e.cold.blocks[2] = nil
	if writeEntryPNG(tmp, e) == nil {
		t.Fatal("corruption ignored")
	}
	got, err := os.ReadFile(tmp)
	if err != nil || !bytes.Equal(got, prior) {
		t.Fatal("previous file lost")
	}
}
