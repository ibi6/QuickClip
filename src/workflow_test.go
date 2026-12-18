package main

import (
	"bytes"
	"image"
	"math/rand"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"unicode/utf16"
)

func TestPasteRequest(t *testing.T) {
	r := pasteRequest{target: 30, seq: 42}
	for range 22 {
		if r.next(42, 20, 20, 20, true) != pasteRetry {
			t.Fatal("holding Ctrl")
		}
	}
	for range 5 {
		if r.next(42, 20, 0, 20, false) != pasteRetry {
			t.Fatal("focus budget used by modifiers")
		}
	}
	if r.next(42, 20, 30, 20, false) != pasteSend || r.next(42, 20, 20, 20, false) != pasteCancel {
		t.Fatal("focus")
	}
	for _, v := range [][3]uintptr{{43, 20, 30}, {42, 21, 30}, {42, 20, 31}, {0, 20, 30}} {
		for _, held := range []bool{false, true} {
			if r.next(v[0], v[1], v[2], 20, held) != pasteCancel {
				t.Fatal(v)
			}
		}
	}
	r = pasteRequest{target: 30, seq: 41}
	for range 75 {
		if r.next(41, 20, 30, 20, true) != pasteRetry {
			t.Fatal("early timeout")
		}
	}
	if r.next(41, 20, 30, 20, true) != pasteManual {
		t.Fatal("stuck key")
	}
	if (&pasteRequest{}).next(42, 20, 30, 20, false) != pasteCancel {
		t.Fatal("stale")
	}
}
func TestBatchSelection(t *testing.T) {
	var p panel
	x, y, z := clip("第一节"), clip("https://example.org/"), &entry{pic: image.NewRGBA(box(0, 0, 8, 8)), kind: imageKind}
	for _, e := range []*entry{x, y, z} {
		p.hist.add(e)
	}
	p.refresh(true)
	if p.togglePart(z) || p.togglePart(nil) || p.togglePart(&entry{kind: fileKind, text: "C:\\demo"}) {
		t.Fatal("not text")
	}
	if !p.hist.indexText(z, "识别内容🚀") {
		t.Fatal("ocr")
	}
	p.togglePart(y)
	p.changeTab(imageKind)
	p.togglePart(p.current())
	p.changeTab(textKind)
	p.query = "一"
	p.refresh(true)
	p.togglePart(p.current())
	if got := readWide(p.batchWide()); got != "https://example.org/\r\n识别内容🚀\r\n第一节" {
		t.Fatal(got)
	}
	p.togglePart(z)
	p.separator = 1
	again := clip(y.text)
	p.hist.add(again)
	p.refresh(true)
	if p.batch[0] != again || readWide(p.batchWide()) != y.text+" "+x.text {
		t.Fatal("duplicate or reorder")
	}
	p.hist.remove(0)
	p.refresh(true)
	if len(p.batch) != 1 || readWide(p.batchWide()) != x.text || p.batch[:2][1] != nil {
		t.Fatal("removed entry retained")
	}
	p.hist.clearUnpinned()
	p.refresh(true)
	if p.batch != nil || p.separator != 0 || p.batchWide() != nil {
		t.Fatal("not cleared")
	}
}
func TestBatchLimitAndHit(t *testing.T) {
	var p panel
	p.togglePart(clip(strings.Repeat("我", maxTextBytes/2-3)))
	p.togglePart(clip("😀"))
	if p.batchWide() != nil {
		t.Fatal("separator not counted")
	}
	p.separator = 2
	if got := p.batchWide(); got == nil || len(got) != maxTextBytes {
		t.Fatal("utf16 limit")
	}
	for x, action := range map[int]string{52: "batchPeek", 115: "separator", 180: "separator", 253: "separator", 309: "batchCopy", 410: "batchPaste", 456: "batchCancel"} {
		op, i := p.hit(x, panelH-24)
		if op != action || op == "separator" && i != (x-105)/57 {
			t.Fatal(x, op, i)
		}
	}
	p.clearBatch()
	if op, _ := p.hit(52, panelH-24); op != "pause" {
		t.Fatal(op)
	}
}
func TestBatchPaint(t *testing.T) {
	defer setTheme(false)
	for _, dark := range []bool{true, false} {
		setTheme(dark)
		var p panel
		for _, s := range []string{"A", "B", "C", "D", "E"} {
			p.hist.add(clip(s))
		}
		p.refresh(true)
		p.togglePart(p.hist.items[3])
		p.togglePart(p.hist.items[0])
		for _, k := range []float64{.75, 1, 1.25, 1.5, 1.75, 2} {
			p.choose(0)
			c := p.render(k)
			swapRB(c.Pix, c.Pix)
			p.choose(3)
			mask := p.navigation(0, 0, "")
			p.repaint(k, mask)
			c.regions(mask, func(r rect) { switchArea(c, r) })
			check := bytes.Clone(c.Pix)
			all := p.render(k)
			swapRB(all.Pix, all.Pix)
			if !bytes.Equal(check, all.Pix) {
				t.Fatal(k, dark, "row repaint")
			}
			if op, _ := p.hit(450, listTop+3*rowH+38); op != "use" {
				t.Fatal("hidden delete", op)
			}
			for _, l := range all.labels {
				if !l.r.In(all.Rect) {
					t.Fatal(l)
				}
			}
		}
	}
}
func switchArea(c *canvas, q rect) {
	for y := q.Min.Y; y < q.Max.Y; y++ {
		off := c.PixOffset(q.Min.X, y)
		row := c.Pix[off : off+4*q.Dx()]
		swapRB(row, row)
	}
}
func TestPartialDelay(t *testing.T) {
	defer setTheme(false)
	for _, dark := range []bool{true, false} {
		setTheme(dark)
		for _, page := range []int{pageHome, pageHistory} {
			for _, k := range []float64{.75, 1, 1.25, 1.5, 1.75, 2} {
				m := centerModel{o: defaults(), page: page, focus: -1}
				c, full := newCanvas(centerW, centerH, k), newCanvas(centerW, centerH, k)
				m.view(c)
				swapRB(c.Pix, c.Pix)
				spots := slices.Clone(m.spots)
				for _, v := range []int{1020, 180, 530} {
					m.o.HoverMS = v
					q := m.redrawDelay(c)
					switchArea(c, q)
					if len(c.labels) != 1 || !c.labels[0].r.In(q) || !slices.Equal(m.spots, spots) {
						t.Fatal("patch changed hit targets")
					}
					m.view(full)
					swapRB(full.Pix, full.Pix)
					if !bytes.Equal(full.Pix, c.Pix) || !slices.Contains(full.labels, c.labels[0]) {
						t.Fatal(page, dark, k, v)
					}
				}
				m.query = "搜索"
				if !m.delayPatch(c).Empty() {
					t.Fatal("should repaint full window")
				}
			}
		}
	}
}
func TestSearchBoundaries(t *testing.T) {
	for _, n := range []int{8187, 8188, 8189, 8190, 16381, 16400, 33001} {
		s := strings.Repeat("B", n) + "K燕İПрИвЕт🦉ẞ" + strings.Repeat("Á", 5000)
		e := clip(s)
		e.stamp()
		if e.hints != nil || e.matchesText(s, "missing") {
			t.Fatal("unexpected eager index or hit")
		}
		h := e.hints
		if h == nil {
			t.Fatal("expected usable hints")
		}
		for _, q := range []string{"bk燕iпривет🦉ßá", "k", "燕", "b", "🦉ß", "燕燕", "语", "π", "ii", "привет", strings.Repeat("b", 4096), strings.Repeat("á", 3000)} {
			want := strings.Contains(strings.ToLower(s), q)
			if got := h.possible(q) && containsLower(s, q); got != want {
				t.Fatal(n, len(q), want)
			}
		}
	}
	var h history
	h.add(clip("HTTPS://example.org/" + strings.Repeat("X", 10000)))
	if len(h.filter(linkKind, "example")) != 1 {
		t.Fatal("long links")
	}
	s := strings.Repeat("Long TEXT 0123 ", 6000)
	if v := testing.AllocsPerRun(8, func() {
		if containsLower(s, "not here") {
			panic("unexpected")
		}
	}); v > 0 {
		t.Fatal(v)
	}
}
func TestReadWideSizes(t *testing.T) {
	r := rand.New(rand.NewSource(190))
	for range 100 {
		u := make([]uint16, 1+r.Intn(500))
		data := make([]byte, len(u)*2+1234)
		for i := range u {
			u[i] = uint16(1 + r.Intn(65535))
			put16(data, i*2, int(u[i]))
		}
		s := string(utf16.Decode(u))
		if readWide(data) != s || len(wideBytes(s)) != 2+2*len(utf16.Encode([]rune(s))) {
			t.Fatal("wide text")
		}
	}
	if !bytes.Equal(dropBytes("文件\n🍀"), append(append(append(dropBytes("文件")[:20], wideBytes("文件")...), wideBytes("🍀")...), 0, 0)) {
		t.Fatal("file paths")
	}
}
func TestStaticAVICache(t *testing.T) {
	for n := 1; n <= 21; n++ {
		raw := pattern(n, 1).Pix
		dst := make([]byte, len(raw))
		swapRB(dst, raw)
		for i := range raw {
			raw[i] ^= 0x20
			if sameFrame(dst, raw) != (i%4 == 3) {
				t.Fatal(n, i)
			}
			raw[i] ^= 0x20
		}
	}
	dir := t.TempDir()
	if d := os.Getenv("QC_TEST_VIDEO"); d != "" {
		dir = d
	}
	f, err := os.Create(filepath.Join(dir, "still.avi"))
	if err != nil {
		t.Fatal(err)
	}
	c, _ := configureMovie(box(0, 0, 128, 72), 15, false, false)
	w, err := startAVI(f, c)
	if err != nil {
		t.Fatal(err)
	}
	src := pattern(128, 72).Pix
	if err = w.video(src, 0); err != nil {
		t.Fatal(err)
	}
	old := bytes.Clone(w.jpg.Bytes())
	for i := 1; i < 15; i++ {
		if i == 9 {
			continue
		}
		if i == 12 {
			clear(src[len(src)/2:])
		}
		if err = w.video(src, int64(i)); err != nil {
			t.Fatal(err)
		}
		if bytes.Equal(old, w.jpg.Bytes()) != (i < 12) {
			t.Fatal("frame", i)
		}
	}
	if w.frames != 15 || len(w.index) != 15*16 {
		t.Fatal("timestamps")
	}
	if err = w.finish(); err != nil {
		t.Fatal(err)
	}
}
