package main

import (
	"bytes"
	"encoding/binary"
	"image"
	"math/rand"
	"strings"
	"testing"
	"unicode/utf16"
)

func TestReservedShortcuts(t *testing.T) {
	for _, v := range []struct{ key, mod, want int }{
		{'V', 8, 1}, {'S', 12, 2}, {0x2c, 0, 2}, {0x2c, 1, 0}, {0x2c, 8, 0}, {'V', 2, 0}, {'C', 2, 0}, {'V', 12, 0}, {'S', 8, 0}, {'V', 0, 0}, {'S', 0, 0}, {'A', 12, 0},
	} {
		var l shortcutLatch
		action, swallow := l.event(v.key, v.mod, false, false)
		if action != v.want || swallow != (v.want != 0) {
			t.Fatal(v, action, swallow)
		}
		if a, b := l.event(v.key, v.mod, false, false); a != 0 || b != swallow {
			t.Fatal("repeat", v)
		}
		if a, b := l.event(v.key, 0, true, false); a != 0 || b != swallow {
			t.Fatal("key up", v)
		}
		if a, b := l.event(v.key, v.mod, false, true); a != 0 || b {
			t.Fatal("injected input", v)
		}
		if a, b := l.event(v.key, v.mod, false, false); a != action || b != swallow {
			t.Fatal("re-arm", v)
		}
	}
}
func TestShortcutPreferences(t *testing.T) {
	for _, v := range []struct {
		raw    string
		scheme int
		on     bool
	}{{"", 0, true}, {"1", 1, true}, {"21", 2, true}, {"20", 2, false}, {"90", 0, false}} {
		i, on := parseKeys([]byte(v.raw))
		if i != v.scheme || on != v.on {
			t.Fatal(v, i, on)
		}
	}
}
func TestPartialRepaintMatchesFull(t *testing.T) {
	img := pattern(153, 95)
	dst := make([]byte, len(img.Pix))
	randSrc := rand.New(rand.NewSource(312))
	old := rect{}
	var ps patches
	ps.add(img.Rect)
	ps.restore(img, dst, old)
	for n := 0; n < 500; n++ {
		r := box(randSrc.Intn(154), randSrc.Intn(96), randSrc.Intn(154), randSrc.Intn(96))
		if n%25 == 0 {
			r = rect{}
		} else if n%25 == 2 {
			r = img.Rect
		}
		p := selectionPatches(old, r, 6)
		p.restore(img, dst, r)
		for y := 0; y < img.Rect.Dy(); y++ {
			for x := 0; x < img.Rect.Dx(); x++ {
				off := img.PixOffset(x, y)
				w := binary.LittleEndian.Uint32(img.Pix[off:])
				if !point(x, y).In(r) {
					w = (w>>1)&0x007f7f7f | 0xff000000
				}
				if got := binary.LittleEndian.Uint32(dst[off:]); got != w {
					t.Fatal(n, old, r, x, y, w, got)
				}
			}
		}
		old = r
	}
}
func TestNativeCropAndMarkup(t *testing.T) {
	sample := pattern(137, 91)
	raw := image.NewRGBA(sample.Rect)
	swapRB(raw.Pix, sample.Pix)
	for i := 3; i < len(raw.Pix); i += 4 {
		raw.Pix[i] = 0
	}
	var layer annotations
	for tool := 0; tool < 5; tool++ {
		s := snip{frame: raw, nativeBGRA: true, selection: box(4, 3, 119, 89), ink: 0x1234ef, tool: tool}
		if tool != 0 {
			s.down(point(9, 12), 2)
			s.drag(point(39, 72))
			s.up(point(106, 47))
		}
		layer = annotations{}
		e := s.clipWithLayer(&layer)
		expected := s.result()
		got := e.exportImage()
		if got == nil || got.Rect != expected.Rect || !bytes.Equal(got.Pix, expected.Pix) {
			t.Fatal("preview/export mismatch", tool)
		}
		if tool == 0 && !bytes.Equal(got.Pix, crop(sample, s.selection).Pix) {
			t.Fatal("crop channel order")
		}
	}
}
func TestPackedImagesAndDedup(t *testing.T) {
	for _, w := range []int{1, 2, 3, 4, 5, 127, 1920} {
		src := pattern(w, 103)
		e := entryFromDIB(encodeDIB(src))
		if e == nil {
			t.Fatal(w)
		}
		var h history
		h.add(e)
		if !bytes.Equal(e.exportImage().Pix, src.Pix) {
			t.Fatal(w)
		}
		again := entryFromDIB(e.dib)
		if !h.add(again) || len(h.items) != 1 {
			t.Fatal(w, "dedup")
		}
		if again.pic != nil || h.used != len(again.dib) {
			t.Fatal("accounting")
		}
		if w > 100 && h.used >= len(src.Pix) {
			t.Fatal("memory", w, h.used)
		}
	}
}
func TestPackedDIBTopDown(t *testing.T) {
	src := pattern(27, 18)
	b := encodeDIB(src)
	binary.LittleEndian.PutUint32(b[8:], uint32(0xffffffff-17))
	for y := 0; y < 18; y++ {
		swapRB(b[40+y*src.Stride:], src.Pix[y*src.Stride:(y+1)*src.Stride])
	}
	e := entryFromDIB(b)
	if e == nil || !bytes.Equal(e.exportImage().Pix, src.Pix) {
		t.Fatal("top down")
	}
}
func TestLongSearchAndMalformedWideText(t *testing.T) {
	var h history
	h.add(clip(strings.Repeat("我", 5461) + "EXaMpLe_ПрИвЕт" + strings.Repeat("x", 33000)))
	if len(h.filter(0, "example_привет")) != 1 || len(h.filter(0, "неверно")) != 0 {
		t.Fatal("chunk search")
	}
	for _, a := range [][]uint16{{0xd801, 0x41, 0xdc00}, {0xd800, 0xd801, 0xdc00}, {0xde00, 0xe000}, {0xd800}} {
		b := make([]byte, len(a)*2)
		for i, v := range a {
			binary.LittleEndian.PutUint16(b[i*2:], v)
		}
		if readWide(b) != string(utf16.Decode(a)) {
			t.Fatal(a, readWide(b))
		}
	}
}
func TestInPlacePanelTransfer(t *testing.T) {
	var p panel
	p.hist.add(clip("图形测试"))
	p.refresh(true)
	for _, k := range []float64{1, 1.25, 1.5, 2} {
		c := p.render(k)
		expected := bytes.Clone(c.Pix)
		swapRB(c.Pix, c.Pix)
		swapRB(c.Pix, c.Pix)
		if !bytes.Equal(expected, c.Pix) {
			t.Fatal("channel swap", k)
		}
		swapRB(c.Pix, c.Pix)
		if !bytes.Equal(expected, p.render(k).Pix) {
			t.Fatal("redraw", k)
		}
	}
}
