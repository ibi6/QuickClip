package main

import (
	"fmt"
	"io"
	"os"
	"strings"
	"testing"
)

func BenchmarkLongFirst(b *testing.B) {
	var h history
	for i := 0; i < 40; i++ {
		h.add(clip(strings.Repeat("Step 01 课堂笔记 QUICKCLIP 文件\r\n", 1850) + fmt.Sprintf("Project-ID-%03d", i)))
	}
	rows := make([]int, 0, 40)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		for _, e := range h.items {
			e.hints = nil
		}
		rows = h.filterInto(rows, 0, "project-id-024")
	}
	if len(rows) != 1 || rows[0] != 15 {
		b.Fatal(rows)
	}
}
func BenchmarkLongFilter(b *testing.B) {
	var h history
	for i := 0; i < 40; i++ {
		h.add(clip(strings.Repeat("Step 01 课堂笔记 QUICKCLIP 文件\r\n", 1850) + fmt.Sprintf("Project-ID-%03d", i)))
	}
	rows := make([]int, 0, 40)
	qs := []string{"project-id-024", "project-id-023", "project-id-022", "project-id-021"}
	for _, q := range qs {
		rows = h.filterInto(rows, 0, q)
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		rows = h.filterInto(rows, 0, qs[i%4])
	}
	if len(rows) != 1 || rows[0] != 15+(b.N-1)%4 {
		b.Fatal(rows)
	}
}
func BenchmarkLongCopy(b *testing.B) {
	s := strings.Repeat("Step 01 课堂笔记 QUICKCLIP 文件\r\n", 1850)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		e := clip(s)
		e.stamp()
		benchStr = e.caption
	}
}
func BenchmarkPaddedText(b *testing.B) {
	p := make([]byte, 64<<10)
	copy(p, wideBytes("课程笔记 • QuickClip"))
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		benchStr = readWide(p)
	}
}
func BenchmarkDelay150(b *testing.B) {
	m := centerModel{o: defaults(), page: pageHome, focus: -1}
	c := newCanvas(centerW, centerH, 1.5)
	m.view(c)
	swapRB(c.Pix, c.Pix)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		m.o.HoverMS = 180 + (i%85)*10
		q := m.redrawDelay(c)
		for y := q.Min.Y; y < q.Max.Y; y++ {
			start := c.PixOffset(q.Min.X, y)
			row := c.Pix[start : start+4*q.Dx()]
			swapRB(row, row)
		}
	}
}
func BenchmarkStaticAVI(b *testing.B) {
	f, err := os.OpenFile(os.DevNull, os.O_WRONLY, 0)
	if err != nil {
		b.Fatal(err)
	}
	defer f.Close()
	cfg, err := configureMovie(box(0, 0, 1280, 720), 15, false, false)
	if err != nil {
		b.Fatal(err)
	}
	w, err := startAVI(f, cfg)
	if err != nil {
		b.Fatal(err)
	}
	img := pattern(1280, 720)
	if err = w.video(img.Pix, 0); err != nil {
		b.Fatal(err)
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		w.pos, w.index = 512, w.index[:0]
		if err = w.video(img.Pix, int64(i+1)); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkPNGExport4K(b *testing.B) {
	e := screenSample(3840, 2160, 7)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if err := encodePackedPNG(io.Discard, e); err != nil {
			b.Fatal(err)
		}
	}
}
