package main

import (
	"bytes"
	"context"
	"fmt"
	"image"
	"math/rand"
	"os"
	"runtime"
	"strings"
	"testing"
	"unicode/utf8"
)

func TestPanelBandParity(t *testing.T) {
	defer setTheme(false)
	for _, k := range []float64{.75, 1, 1.25, 1.5, 1.75, 2} {
		for _, dark := range []bool{false, true} {
			setTheme(dark)
			p := panel{hover: "use", boardKey: true}
			for i := 0; i < 7; i++ {
				p.hist.add(clip(fmt.Sprintf("内容 %d", i)))
			}
			p.hist.add(clip("#B02088"))
			p.hist.add(&entry{kind: imageKind, pic: pattern(211, 80)})
			p.refresh(true)
			c := p.render(k)
			benchNative(c, c.Rect)
			check := func(id int) {
				ref := p
				ref.surface = nil
				full := ref.render(k)
				benchNative(full, full.Rect)
				if !bytes.Equal(c.Pix, full.Pix) {
					for j, v := range c.Pix {
						if v != full.Pix[j] {
							t.Fatalf("scale %v dark %v tools %v item %d at (%d,%d) got %d want %d", k, dark, p.tools, id, j%c.Stride/4, j/c.Stride, v, full.Pix[j])
						}
					}
				}
			}
			for i, name := range []string{"ocr", "copy", "pin", "delete", "use", "use"} {
				old, offset, hover := p.sel, p.offset, p.hover
				p.choose(i)
				p.hover = name
				mask := p.navigation(old, offset, hover)
				c = p.repaint(k, mask)
				c.regions(mask, func(q rect) { benchNative(c, q) })
				check(i)
			}
			p.tools = true
			p.hover = ""
			c = p.render(k)
			benchNative(c, c.Rect)
			for i := 1; i < toolCount; i++ {
				dirty := uint16(1<<p.tileSel | 1<<i)
				p.tileSel = i
				c = p.toolsPage(k, dirty)
				c.toolRegions(dirty, func(q rect) { benchNative(c, q) })
				check(i)
			}
		}
	}
}
func TestToolsAndPeek(t *testing.T) {
	var p panel
	if name, _ := p.hit(151, 22); name != "tools" {
		t.Fatal(name)
	}
	p.tools = true
	for i := 0; i < toolCount; i++ {
		b := tileBounds(i)
		if name, j := p.hit(b.Min.X+1, b.Max.Y-1); name != "launch" || j != i {
			t.Fatal(i, j, name)
		}
		if nextTile(nextTile(i, 9, false), 9, true) != i {
			t.Fatal(i)
		}
		for j := 0; j < i; j++ {
			if b.Overlaps(tileBounds(j)) {
				t.Fatal("overlap", i, j)
			}
		}
	}
	for mode, id := range map[int]int{toolText: 10, toolPin: 11, toolLong: 22, toolShot: 0} {
		s := snip{quick: mode}
		if s.takeQuick() != 0 {
			t.Fatal("empty")
		}
		s.selection = box(0, 0, 220, 330)
		if s.takeQuick() != id || s.takeQuick() != 0 {
			t.Fatal(mode)
		}
	}
	im := image.NewRGBA(box(0, 0, 1, 1))
	im.SetRGBA(0, 0, rgb(0x123456))
	s := snip{frame: im, nativeBGRA: true}
	if s.hexAt(pt{}) != "#563412" {
		t.Fatal("channel order")
	}
	for _, r := range []rect{box(-1500, -200, 0, 780), box(0, 0, 580, 605), box(0, 0, 3840, 2160)} {
		q := box(r.Min.X+15, r.Min.Y+5, r.Min.X+511, r.Min.Y+600)
		for _, man := range []bool{true, false} {
			card, k := placePeek(r, q, 1, 4, man)
			if man && (card.Empty() || k <= 0) || !card.In(r) || !man && q.Overlaps(card) {
				t.Fatal(r, card, k)
			}
		}
	}
	for _, str := range []string{strings.Repeat("扫码😀", 300000), strings.Repeat("\r", 550000), strings.Repeat("文件\n", 200), strings.Repeat("x", 64)} {
		lines := peekLines(str)
		if len(lines) > 8 || !utf8.ValidString(strings.Join(lines, "")) {
			t.Fatal(len(lines))
		}
	}
}
func TestPixelTails(t *testing.T) {
	r := rand.New(rand.NewSource(6))
	for w := 1; w < 301; w++ {
		m := make([]byte, w*4+1)
		src := m[1:]
		r.Read(src)
		out := make([]byte, w*3+2)
		out[0], out[len(out)-1] = 42, 42
		packRow(out[1:len(out)-1], src, true)
		if out[0] != 42 || out[len(out)-1] != 42 {
			t.Fatal("boundary")
		}
		swapped := make([]byte, len(src))
		swapRB(swapped, src)
		for i := 0; i < w; i++ {
			j := 4 * i
			if !bytes.Equal(out[1+3*i:4+3*i], src[j:j+3]) || !bytes.Equal(swapped[j:j+4], []byte{src[j+2], src[j+1], src[j], 255}) {
				t.Fatal(w, i)
			}
		}
		swapRB(src, src)
		if !bytes.Equal(src, swapped) {
			t.Fatal("alias", w)
		}
	}
}

// Deterministic mixed screen: a sidebar, rows of UI bars and text-like runs,
// with a noisy 3/16-width strip, intentionally hard to compress.
func screenSample(w, h, seed int) *entry {
	raw, stride := packedDIB(w, h)
	r := rand.New(rand.NewSource(int64(seed)))
	for y := 0; y < h; y++ {
		row := raw[40+y*stride:][:w*3]
		for x := 0; x < w*13/16; x++ {
			v := byte(246 - y%31/4)
			if x < w/7 {
				v = 56
			} else if y%68 < 9 && x%170 < 120 {
				v = 124
			} else if y%68 > 30 && y%68 < 46 && x%11 < 7 {
				v = 79
			}
			row[3*x], row[3*x+1], row[3*x+2] = v+5, v, v-8
		}
		r.Read(row[(w*13/16)*3:])
	}
	e := new(entry)
	e.installImage(raw, w, h)
	return e
}
func TestColdImage(t *testing.T) {
	var h history
	e, hot := screenSample(929, 541, 5), screenSample(920, 610, 7)
	h.add(e)
	e.pinned = true
	if h.toPack() != nil {
		t.Fatal("newest image compressed")
	}
	h.add(hot)
	budget := h.used
	twin := history{items: []*entry{e}}
	if twin.finishPack(e, nil) || e.tried {
		t.Fatal("worker demoted newest after deletion")
	}
	if h.toPack() != e {
		t.Fatal("wrong candidate")
	}
	c := compactDIB(e.dib, e.size)
	if c == nil || c.cost >= len(e.dib)*3/4 || !h.finishPack(e, c) || h.used != budget || len(h.items[1].dib) != 0 {
		t.Fatal("packing")
	}
	old := h.items[1]
	if old.miniature().size.X > 360 || !old.same(e) || !bytes.Equal(e.dib, old.unpacked().dib) || !bytes.Equal(e.exportImage().Pix, old.exportImage().Pix) {
		t.Fatal("unpack")
	}
	in1, err1 := ocrInput(context.Background(), e)
	in2, err2 := ocrInput(context.Background(), old)
	if err1 != nil || err2 != nil || !bytes.Equal(in1, in2) {
		t.Fatal("ocr", err1, err2)
	}
	if !h.indexText(e, "捕获文字") || old.recognized != "捕获文字" {
		t.Fatal("index")
	}
	if h.finishPack(e, c) {
		t.Fatal("stale worker")
	}
	if !h.add(screenSample(929, 541, 5)) || len(h.items) != 2 || !h.items[0].pinned || h.items[0].recognized != "捕获文字" {
		t.Fatal("dedup")
	}
	if h.finishPack(old, c) {
		t.Fatal("deleted entry returned")
	}
	c.blocks[0] = []byte{0}
	if old.unpacked() != nil || old.exportImage() != nil || old.same(e) {
		t.Fatal("corrupt")
	}
	if _, err := ocrInput(context.Background(), old); err == nil {
		t.Fatal("invalid OCR input")
	}
	n, stride := packedDIB(890, 611)
	rand.New(rand.NewSource(42)).Read(n[40:])
	if compactDIB(n, point(890, 611)) != nil || compactDIB(n[:stride], point(890, 611)) != nil {
		t.Fatal("incompressible")
	}
	wide := screenSample(34001, 11, 1)
	v := compactDIB(wide.dib, wide.size)
	if v == nil {
		t.Fatal("wide")
	}
	if !bytes.Equal(newPackedRows(v, 102004).row(5), wide.dib[40+5*102004:40+6*102004]) {
		t.Fatal("wide row")
	}
}
func TestImageHistoryHeap(t *testing.T) {
	if os.Getenv("QC_MEASURE") == "" {
		t.Skip("set QC_MEASURE=1 to allocate four 4K DIBs")
	}
	heap := func() uint64 { runtime.GC(); var s runtime.MemStats; runtime.ReadMemStats(&s); return s.HeapAlloc }
	var h history
	begin := heap()
	for i := 0; i < 4; i++ {
		if !h.add(screenSample(3840, 2160, 10+i)) {
			t.Fatal(i)
		}
	}
	before := heap()
	for e := h.toPack(); e != nil; e = h.toPack() {
		if !h.finishPack(e, compactDIB(e.dib, e.size)) {
			t.Fatal("could not pack")
		}
	}
	after := heap()
	live := 0
	for _, e := range h.items {
		if e.cold != nil {
			live += e.cold.cost
		} else {
			live += len(e.dib)
		}
	}
	t.Logf("4 x 3840x2160 | retained Go heap delta, GC before measurement: %.2f -> %.2f MiB | payload incl. thumbnails and block descriptors: %.2f -> %.2f MiB", float64(before-begin)/(1<<20), float64(after-begin)/(1<<20), float64(h.used)/(1<<20), float64(live)/(1<<20))
	runtime.KeepAlive(h)
}
func TestCircleBoundary(t *testing.T) {
	for r := 1; r <= 46; r++ {
		c := newCanvas(2*r, 2*r, 1)
		c.fill(0, 0, r*2, r*2, 0, white)
		c.fill(0, 0, r*2, r*2, r, accent)
		want := newCanvas(2*r, 2*r, 1)
		want.fill(0, 0, r*2, r*2, 0, white)
		for y := 0; y < r*2; y++ {
			for x := 0; x < r*2; x++ {
				want.pixel(x, y, accent, float64(r)+.5-distance(float64(x-r)+.5, float64(y-r)+.5))
			}
		}
		if !bytes.Equal(c.Pix, want.Pix) {
			t.Fatal("invalid corner coverage at radius", r)
		}
	}
}
