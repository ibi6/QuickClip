package main

import (
	"bytes"
	"io"
	"strings"
	"testing"
)

func BenchmarkBatchReplay(b *testing.B) {
	var p panel
	for i := 0; i < 12; i++ {
		p.togglePart(clip(strings.Repeat("课堂笔记 Step 1 · 轻贴截图🍵\r\n", 575)))
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		benchDIB = p.batchWide()
	}
	if len(benchDIB) < 200000 {
		b.Fatal(len(benchDIB))
	}
}
func BenchmarkLessonChange(b *testing.B) {
	var l lessonScan
	a := bytes.Repeat([]byte{5, 60, 225, 255}, 1920*1080)
	c := bytes.Repeat([]byte{121, 98, 3, 255}, 1920*1080)
	frames := [][]byte{a, c}
	l.screen(c, point(1920, 1080), 0)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		l.screen(frames[i%2], point(1920, 1080), 1+i%2)
	}
}

const docW, docH, docGap, docCount = 1001, 900, 400, 20

func docSample(b *testing.B, src []byte) scrollPage {
	var p scrollPage
	w := docW * 4
	p.init(src[:docH*w], docW, docH)
	for j := 1; j <= docCount; j++ {
		base := j * docGap * w
		if p.feed(src[base:base+w*docH]) != appendedPage {
			b.Fatal("stitch", j)
		}
	}
	return p
}
func BenchmarkDocumentScroll(b *testing.B) {
	src := scriptPage(docW, docH+docCount*docGap)
	var p scrollPage
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		p = docSample(b, src)
	}
	b.StopTimer()
	sz := cap(p.last) + cap(p.work) + cap(p.encoded)
	for _, strip := range p.strips {
		sz += cap(strip.data)
	}
	b.ReportMetric(float64(sz), "pixel-B")
}
func BenchmarkDocumentSave(b *testing.B) {
	p := docSample(b, scriptPage(docW, docH+docCount*docGap))
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if err := p.encodePNG(io.Discard); err != nil {
			b.Fatal(err)
		}
	}
}
