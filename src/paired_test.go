package main

import (
	"fmt"
	"testing"
)

func benchNative(c *canvas, q rect) {
	for y := q.Min.Y; y < q.Max.Y; y++ {
		o := c.PixOffset(q.Min.X, y)
		row := c.Pix[o : o+q.Dx()*4]
		swapRB(row, row)
	}
}

// Includes CPU rasterization and the actual pixel channel swap. The Windows
// calls drawing the labels and final BitBlt are outside the timed loop.
func BenchmarkHover150(b *testing.B) {
	p := panel{hover: "use"}
	for i := 0; i < 30; i++ {
		p.hist.add(clip(fmt.Sprintf("第 %d 条记录 · QuickClip 界面渲染", i)))
	}
	p.refresh(true)
	c := p.render(1.5)
	benchNative(c, c.Rect)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		old := p.sel
		p.choose(1 + i%2)
		mask := p.navigation(old, 0, "use")
		c = p.repaint(1.5, mask)
		c.regions(mask, func(q rect) { benchNative(c, q) })
	}
}
func BenchmarkScrollStill(b *testing.B) {
	src := scriptPage(1920, 1080)
	var m scrollMatcher
	m.init(src, 1920, 1080)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if d, flat := m.shift(src, 1920, 1080); !flat || d != 0 {
			b.Fatal(d)
		}
	}
}
