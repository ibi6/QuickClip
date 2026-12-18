package main

import (
	"bytes"
	"image"
	"image/color"
	"math/rand"
	"strings"
	"testing"
	"time"
)

func scriptPage(w, h int) []byte {
	r := rand.New(rand.NewSource(71))
	out := make([]byte, w*h*4)
	for row := 0; row < h; row++ {
		for x := 0; x < w; x++ {
			i := (row*w + x) * 4
			value := byte(249)
			if row%32 >= 7 && row%32 <= 24 && x > 10 && x < 2*w/3 && r.Intn(4) == 1 {
				value = byte(r.Intn(100))
			}
			out[i], out[i+1], out[i+2], out[i+3] = value, value-7, value-12, 255
		}
	}
	return out
}
func TestScrollStitch(t *testing.T) {
	for _, w := range []int{171, 300, 701} {
		const h = 350
		r := rand.New(rand.NewSource(49))
		content := scriptPage(w, 9000)
		pos := 0
		frame := func(start int, sticky bool) []byte {
			b := append([]byte(nil), content[start*w*4:(start+h)*w*4]...)
			if sticky {
				copy(b[:w*4*34], content[:w*4*34])
				copy(b[w*4*(h-20):], content[(h-20)*w*4:h*w*4])
			}
			return b
		}
		var s scrollPage
		s.init(frame(0, true), w, h)
		for i := 0; i < 32; i++ {
			delta := 8 + r.Intn(192)
			pos += delta
			b := frame(pos, true)
			// A changing scrollbar to the far right must not shift the join.
			b[(h-2)*w*4-4] = byte(i)
			if result := s.feed(b); result != appendedPage || s.total != pos+h {
				t.Fatalf("width %d page %d advanced %d: state %d, height %d want %d", w, i, delta, result, s.total, pos+h)
			}
			if s.feed(b) != noMove {
				t.Fatal("duplicated frame")
			}
		}
		e := s.entry()
		pic := e.exportImage()
		if e.size != point(w, h+pos) {
			t.Fatal(e.size)
		}
		for y := 0; y < h+pos; y++ {
			off := y
			if y >= pos+h-20 {
				off = y - pos
			}
			for x := 0; x < w-1; x++ {
				i := 4 * (off*w + x)
				if pic.RGBAAt(x, y) != (color.RGBA{R: content[i+2], G: content[i+1], B: content[i], A: 255}) {
					t.Fatal("missing or repeated pixels", w, x, y)
				}
			}
		}
	}
}
func TestScrollRejectsAmbiguity(t *testing.T) {
	const w, h = 160, 240
	var s scrollPage
	data := scriptPage(w, h*4)
	s.init(data[:w*h*4], w, h)
	start := s.entry()
	if s.feed(data[2*w*h*4:3*w*h*4]) == appendedPage {
		t.Fatal("unrelated page")
	}
	if !bytes.Equal(start.dib, s.entry().dib) {
		t.Fatal("modified on mismatch")
	}
	same := bytes.Repeat(data[:w*4*30], 9)
	s.init(same[:w*4*h], w, h)
	if s.feed(same[w*4*13:w*4*(h+13)]) == appendedPage {
		t.Fatal("repeated pattern")
	}
	s = scrollPage{}
	s.init(data[:w*4*h], w, h)
	s.total = 65500
	if s.feed(data[w*4*60:w*4*(h+60)]) != scrollLimit {
		t.Fatal("height limit")
	}
	work := box(-1920, -200, 0, 880)
	if _, ok := scrollPosition(work, work, point(460, 58)); ok {
		t.Fatal("HUD in capture")
	}
	q := box(-1820, -20, -300, 800)
	if p, ok := scrollPosition(q, work, point(460, 58)); !ok || box(p.X, p.Y, p.X+460, p.Y+58).Overlaps(q) {
		t.Fatal(p)
	}
}
func TestLiveBoard(t *testing.T) {
	var b boardScene
	a := time.Unix(1234, 0)
	add := func(tool int, at, until pt) {
		b.choose(tool)
		if !b.begin(at, 1) {
			t.Fatal(tool)
		}
		b.move(until)
		b.finish(a)
	}
	add(brushPen, point(8, 8), point(199, 64))
	add(brushArrow, point(0, 125), point(299, 60))
	add(brushBox, point(30, 10), point(188, 100))
	add(brushIndex, point(85, 85), point(85, 85))
	add(brushIndex, point(297, 139), point(297, 139))
	add(brushTrace, point(1, 101), point(200, 129))
	if b.book[0][4].number != 2 {
		t.Fatal("numbering")
	}
	full := image.NewRGBA(box(0, 0, 300, 140))
	b.paint(full)
	if full.RGBAAt(195, 129) == rgb(transparencyKey) && full.RGBAAt(200, 129) == rgb(transparencyKey) {
		t.Fatal("trace missing")
	}
	bands := image.NewRGBA(full.Rect)
	for y := 0; y < 140; y += 23 {
		for x := 0; x < 300; x += 17 {
			b.paint(bands.SubImage(box(x, y, x+17, y+23)).(*image.RGBA))
		}
	}
	if !bytes.Equal(full.Pix, bands.Pix) {
		t.Fatal("local invalidation mismatch")
	}
	b.choose(brushBoard)
	b.paint(full)
	if full.RGBAAt(0, 0) != rgb(0xfcfcff) || len(*b.current()) != 0 {
		t.Fatal("whiteboard")
	}
	add(brushIndex, point(20, 40), point(20, 40))
	if b.book[1][0].number != 1 {
		t.Fatal("independent page")
	}
	b.choose(brushThrough)
	if !b.through || b.paper || b.begin(point(10, 11), 1) {
		t.Fatal("pass through")
	}
	if q, active := b.expire(a.Add(time.Second)); !active || !q.Empty() {
		t.Fatal("expired too soon")
	}
	if q, active := b.expire(a.Add(time.Second * 2)); active || q.Empty() || len(b.book[0]) != 5 {
		t.Fatal("stale pointer")
	}
	b.choose(brushUndo)
	b.choose(brushClear)
	if b.book[0] != nil || len(b.book[1]) != 1 {
		t.Fatal("clear")
	}
	for _, k := range []float64{.75, 1, 1.25, 1.5, 2, 2.5} {
		c := b.palette(k, -1)
		for i, el := range brushCells {
			at := point(int(float64(c.n(el.x+el.w/2))/k), int(float64(c.n(28))/k))
			if brushHit(at) != i {
				t.Fatal(i)
			}
		}
		for _, v := range []*canvas{c, scrollHUD(k, 1200, 1632, 3, "", false), recordControl(k, running, 73*time.Minute, 0, true, false, lessonHUD{lessonOptions: lessonOptions{enabled: true, mic: true}})} {
			for _, l := range v.labels {
				if !l.r.In(v.Rect) {
					t.Fatal("overflow", l.text)
				}
			}
		}
	}
}
func TestHistoryIndexAndCategories(t *testing.T) {
	var p panel
	e := &entry{kind: imageKind, pic: pattern(65, 65)}
	p.hist.add(e)
	used := p.hist.used
	if !p.hist.indexText(e, "第三课 MergeSort") || p.hist.used != used+len(e.recognized) {
		t.Fatal("index")
	}
	for _, s := range []string{"普通", "HTTPS://site.invalid", "#eeD100", "#PQ3458"} {
		p.hist.add(&entry{kind: textKind, text: s})
	}
	if len(p.hist.filter(linkKind, "")) != 1 || len(p.hist.filter(colorKind, "")) != 1 || len(p.hist.filter(textKind, "")) != 4 {
		t.Fatal("categories")
	}
	again := &entry{kind: imageKind, pic: pattern(65, 65)}
	p.hist.add(again)
	if len(p.hist.filter(imageKind, "MERGE")) != 1 || len(p.hist.filter(0, "第三课")) != 1 || again.recognized == "" {
		t.Fatal("missing OCR")
	}
	if p.hist.indexText(e, strings.Repeat("a", 65537)) {
		t.Fatal("unbounded OCR")
	}
	for i := 0; i < 7; i++ {
		a, n := p.hit(35+i*52, 130)
		if a != "tab" || n != i {
			t.Fatal(i)
		}
	}
	if a, _ := p.hit(401, 124); a != "sticky" {
		t.Fatal("sticky paste")
	}
	p.changeTab(-1)
	if p.tab != 6 {
		t.Fatal(p.tab)
	}
	p.hist.clearUnpinned()
	if p.hist.used != 0 || p.hist.indexText(e, "stale") {
		t.Fatal("reintroduced cleared content")
	}
}
func BenchmarkScroll1080p(b *testing.B) {
	data := scriptPage(1920, 1400)
	var s scrollPage
	s.init(data[:1920*1080*4], 1920, 1080)
	pix := data[1920*320*4:]
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if d, _ := s.matcher.shift(pix, 1920, 1080); d != 320 {
			b.Fatal(d)
		}
	}
}
func BenchmarkBoardPen(b *testing.B) {
	var s boardScene
	s.begin(point(2, 100), 1.5)
	for x := 3; x < 1100; x++ {
		s.move(point(x, 100+x%8))
	}
	dst := image.NewRGBA(box(1070, 90, 1110, 116))
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		s.paint(dst)
	}
}
func TestReadableBadges(t *testing.T) {
	b := boardScene{tool: brushIndex}
	b.begin(point(32, 32), 1)
	b.finish(time.Unix(1, 0))
	frame := image.NewRGBA(box(0, 0, 64, 64))
	b.paint(frame)
	original := crop(frame, box(22, 22, 42, 42))
	b.color = 3
	b.choose(brushArrow)
	b.begin(point(0, 32), 1)
	b.move(point(63, 32))
	b.finish(time.Unix(2, 0))
	b.paint(frame)
	if !bytes.Equal(original.Pix, crop(frame, box(22, 22, 42, 42)).Pix) {
		t.Fatal("arrow hid number")
	}
}
