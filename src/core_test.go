package main

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"strings"
	"testing"
)

func clip(s string) *entry { return &entry{kind: textKind, text: s} }
func pattern(w, h int) *image.RGBA {
	p := image.NewRGBA(box(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			p.SetRGBA(x, y, color.RGBA{byte(x * 19), byte(y * 37), byte(x + y), 255})
		}
	}
	return p
}
func TestHistoryDedupAndPins(t *testing.T) {
	var h history
	a := clip("One")
	a.pinned = true
	if !h.add(a) || !h.add(clip("Two")) || !h.add(clip("One")) {
		t.Fatal("insertion")
	}
	if len(h.items) != 2 || !h.items[0].pinned || h.used != 6 {
		t.Fatal(h)
	}
	if h.add(clip(" \n ")) {
		t.Fatal("whitespace")
	}
	h.add(&entry{kind: fileKind, text: "One"})
	if len(h.items) != 3 {
		t.Fatal("wrong type deduplication")
	}
	h.clearUnpinned()
	if h.used != 3 || len(h.items) != 1 || h.items[0].text != "One" {
		t.Fatal(h)
	}
}
func TestHistoryLimit(t *testing.T) {
	var h history
	a := clip("keep")
	a.pinned = true
	h.add(a)
	for i := 0; i < 150; i++ {
		h.add(clip(fmt.Sprint(i)))
	}
	if len(h.items) != maxItems || h.items[maxItems-1] != a || h.items[0].text != "149" {
		t.Fatal("eviction")
	}
	for _, e := range h.items {
		e.pinned = true
	}
	if h.add(clip("extra")) || len(h.items) != maxItems {
		t.Fatal("evicted pinned item")
	}
}
func TestHistoryByteLimit(t *testing.T) {
	var h history
	data := strings.Repeat("x", 1<<20)
	for i := 0; i < 98; i++ {
		if !h.add(clip(data + fmt.Sprint(i))) {
			t.Fatal(i)
		}
	}
	if h.used > maxHistoryBytes || len(h.items) != 95 {
		t.Fatal(len(h.items), h.used)
	}
	h.clearUnpinned()
	if h.used != 0 {
		t.Fatal(h.used)
	}
}
func TestImageIdentityAndSearch(t *testing.T) {
	var h history
	for i := 0; i < 2; i++ {
		h.add(&entry{kind: imageKind, pic: pattern(31, 17)})
	}
	h.add(&entry{kind: fileKind, text: "C:\\资料\\草稿.PDF\nD:\\文件.docx"})
	a := clip("Code 片段")
	a.pinned = true
	h.add(a)
	for _, v := range []struct {
		k int
		q string
		n int
	}{{0, "", 3}, {textKind, "code", 1}, {favKind, "段", 1}, {imageKind, "31", 1}, {fileKind, "稿.pdf", 1}, {fileKind, "文件", 1}, {0, "no match", 0}} {
		if rows := h.filter(v.k, v.q); len(rows) != v.n {
			t.Fatalf("%+v got %v", v, rows)
		}
	}
	if h.items[1].title() != "草稿.PDF 等 2 项" {
		t.Fatal(h.items[1].title())
	}
}
func TestUnicodeAndFileDrop(t *testing.T) {
	for _, s := range []string{"abc", "中文\r\n한글 𝄞 🥐", "テスト", ""} {
		if readWide(append(wideBytes(s), 1)) != s {
			t.Fatal(s)
		}
	}
	b := dropBytes("C:\\截图 1.png\nD:\\文档.txt")
	if binary.LittleEndian.Uint32(b) != 20 || binary.LittleEndian.Uint32(b[16:]) != 1 || !bytes.HasSuffix(b, make([]byte, 4)) {
		t.Fatal("DROPFILES header/terminator")
	}
	if readWide(b[20:]) != "C:\\截图 1.png" {
		t.Fatal("file name")
	}
}
func TestDIBRoundTrip(t *testing.T) {
	for _, wh := range []pt{point(1, 1), point(17, 9), point(1280, 720)} {
		p := pattern(wh.X, wh.Y)
		b := encodeDIB(p)
		img := decodeDIB(b)
		if img == nil || img.Rect != p.Rect || !bytes.Equal(p.Pix, img.Pix) {
			t.Fatal(wh)
		}
	}
}
func TestDIB24TopDown(t *testing.T) {
	b := make([]byte, 40+8)
	binary.LittleEndian.PutUint32(b, 40)
	binary.LittleEndian.PutUint32(b[4:], 1)
	binary.LittleEndian.PutUint32(b[8:], 0xfffffffe)
	b[12] = 1
	b[14] = 24
	copy(b[40:], []byte{3, 2, 1, 0, 6, 5, 4, 0})
	img := decodeDIB(b)
	if img == nil || !bytes.Equal(img.Pix, []byte{1, 2, 3, 255, 4, 5, 6, 255}) {
		t.Fatal("orientation, channels or row padding")
	}
}
func TestDIBBitFields(t *testing.T) {
	b := encodeDIB(pattern(3, 2))
	h := append([]byte(nil), b[:40]...)
	h[16] = 3
	h = append(h, []byte{0, 0, 255, 0, 0, 255, 0, 0, 255, 0, 0, 0}...)
	h = append(h, b[40:]...)
	if q := decodeDIB(h); q == nil || !bytes.Equal(q.Pix, pattern(3, 2).Pix) {
		t.Fatal("bitfields")
	}
	h[40] = 1
	if decodeDIB(h) != nil {
		t.Fatal("unsupported masks accepted")
	}
}
func TestInvalidBitmap(t *testing.T) {
	b := encodeDIB(pattern(5, 3))
	for n := 0; n < len(b); n++ {
		if decodeDIB(b[:n]) != nil {
			t.Fatal(n)
		}
	}
	for _, i := range []int{0, 4, 8, 12, 14, 16, 32} {
		raw := bytes.Clone(b)
		binary.LittleEndian.PutUint32(raw[i:], 0x80000000)
		if decodeDIB(raw) != nil {
			t.Fatal(i)
		}
	}
	if allowedPixels(65536, 65536) || allowedPixels(-1, 1) || allowedPixels(2, 0) {
		t.Fatal("unsafe dimensions")
	}
}
func FuzzDIB(f *testing.F) {
	f.Add(encodeDIB(pattern(3, 3)))
	f.Add([]byte{1, 2})
	f.Add(make([]byte, 124))
	f.Fuzz(func(t *testing.T, b []byte) {
		if p := decodeDIB(b); p != nil && (!allowedPixels(p.Rect.Dx(), p.Rect.Dy()) || len(p.Pix) != 4*p.Rect.Dx()*p.Rect.Dy()) {
			t.Fatal("bad bitmap")
		}
	})
}
func TestSelection(t *testing.T) {
	s := snip{frame: pattern(120, 90)}
	s.down(point(95, 75), 2)
	s.up(point(5, 15))
	if s.selection != box(5, 15, 95, 75) {
		t.Fatal(s.selection)
	}
	s.down(point(55, 55), 2)
	s.up(point(400, 500))
	if s.selection != box(30, 30, 120, 90) {
		t.Fatal(s.selection)
	}
	s.down(point(30, 30), 2)
	s.up(point(-2, 0))
	if s.selection != s.frame.Rect {
		t.Fatal(s.selection)
	}
	s.down(point(120, 90), 2)
	s.up(point(75, 60))
	if s.selection != box(0, 0, 75, 60) {
		t.Fatal(s.selection)
	}
}
func TestMarkupUndo(t *testing.T) {
	for _, tool := range []int{arrowTool, boxTool, penTool, mosaicTool} {
		s := snip{frame: pattern(200, 150), selection: box(25, 18, 156, 126), tool: tool, ink: swatches[0]}
		clean := s.result()
		s.down(point(32, 22), 2)
		s.drag(point(85, 80))
		s.up(point(155, 125))
		got := s.result()
		if got.Rect != box(0, 0, 131, 108) || bytes.Equal(got.Pix, clean.Pix) {
			t.Fatal(tool, got.Rect)
		}
		if !bytes.Equal(s.frame.Pix, pattern(200, 150).Pix) {
			t.Fatal("modified source")
		}
		s.undo()
		if !bytes.Equal(clean.Pix, s.result().Pix) {
			t.Fatal("undo")
		}
	}
}
func TestPreviewMatchesExport(t *testing.T) {
	s := snip{frame: pattern(180, 120), selection: box(35, 25, 146, 105), ink: swatches[1]}
	for i := 1; i <= 4; i++ {
		s.tool = i
		s.down(point(50, 40), 2)
		s.up(point(100+i*4, 80))
	}
	preview := image.NewRGBA(s.frame.Rect)
	draw.Draw(preview, s.frame.Rect, s.frame, pt{}, draw.Src)
	for _, m := range s.marks {
		m.paint(preview, s.selection)
	}
	if !bytes.Equal(crop(preview, s.selection).Pix, s.result().Pix) {
		t.Fatal("preview differs")
	}
}
func TestPanelAndToolbar(t *testing.T) {
	var p panel
	for i := 0; i < 17; i++ {
		p.hist.add(clip(fmt.Sprint(i)))
	}
	p.refresh(true)
	p.choose(18)
	if p.sel != 16 || p.offset != 12 || p.current().text != "0" {
		t.Fatal(p)
	}
	if id, n := p.hit(421, listTop+rowH*4+15); id != "copy" || n != 16 {
		t.Fatal(id, n)
	}
	for _, k := range []float64{.75, 1, 1.25, 1.5, 2, 2.5} {
		for _, c := range []*canvas{p.render(k), toolbar(&snip{ink: swatches[0]}, k, -1)} {
			for _, l := range c.labels {
				if !l.r.In(c.Rect) {
					t.Fatal(k, l)
				}
			}
		}
		screen := box(100, 0, 1800, 1000)
		for _, r := range []rect{box(120, 20, 300, 100), box(1500, 860, 1780, 980), screen} {
			origin := barPosition(&snip{selection: r}, k, screen)
			if !toolbar(&snip{}, k, -1).Rect.Add(origin).In(screen) {
				t.Fatal(k, origin)
			}
			if barHit(k, origin, origin.Add(point(int(590*k), int(24*k)))) != 9 {
				t.Fatal("copy button hit test")
			}
		}
	}
}
func BenchmarkPanel(b *testing.B) {
	p := panel{}
	for i := 0; i < 100; i++ {
		p.hist.add(clip(fmt.Sprintf("第 %d 条测试文本", i)))
	}
	p.refresh(true)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		p.render(1.5)
	}
}
