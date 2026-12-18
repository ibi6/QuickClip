package main

import (
	"image"

	"strconv"
	"time"
)

const (
	brushPen = iota
	brushArrow
	brushBox
	brushIndex
	brushTrace
	brushColor
	brushSize
	brushUndo
	brushClear
	brushBoard
	brushThrough
	brushClose
	paletteW        = 588
	paletteH        = 56
	transparencyKey = 0x010203
)

var boardColors = [...]uint32{0xf4425b, 0x2369f3, 0x00af83, 0xffb619, 0x7854f5, 0x222337, 0xffffff}
var brushCells = [...]struct {
	x, w       int
	icon, name string
}{
	{26, 38, "pen", "画笔"}, {65, 38, "arrow", "箭头"}, {104, 38, "box", "矩形"}, {143, 38, "number", "序号"}, {182, 38, "trace", "短暂标记"},
	{232, 35, "", "颜色"}, {268, 35, "", "粗细"}, {316, 35, "undo", "撤销"}, {352, 35, "delete", "清空"},
	{399, 66, "lesson", "白板"}, {471, 70, "pointer", "穿透"}, {548, 34, "close", "退出"},
}

type boardStroke struct {
	shape  mark
	area   rect
	number int
	vanish time.Time
}
type boardScene struct {
	book                    [2][]boardStroke
	tool, color, width      int
	paper, through, drawing bool
	live                    boardStroke
}

func (b *boardScene) current() *[]boardStroke {
	if b.paper {
		return &b.book[1]
	}
	return &b.book[0]
}
func (b *boardScene) limit() bool { return len(*b.current()) >= 256 }
func (b *boardScene) begin(p pt, k float64) bool {
	if b.through || b.drawing || b.limit() {
		return false
	}
	width := max(1, int(float64([]int{2, 4, 7}[b.width])*k+.5))
	m := mark{from: p, to: p, weight: width, ink: boardColors[b.color], tool: penTool}
	if b.tool == brushArrow {
		m.tool = arrowTool
	}
	if b.tool == brushBox {
		m.tool = boxTool
	}
	b.live = boardStroke{shape: m}
	if b.tool == brushIndex {
		b.live.number = 1
		for _, s := range *b.current() {
			if s.number > 0 {
				b.live.number++
			}
		}
		b.live.shape.weight = max(10, int(15*k+.5))
	}
	b.drawing = true
	b.live.area = b.live.bounds()
	return true
}
func (s *boardStroke) bounds() rect {
	if s.number != 0 {
		return box(s.shape.to.X, s.shape.to.Y, s.shape.to.X+1, s.shape.to.Y+1).Inset(-s.shape.weight - 2)
	}
	return s.shape.bounds()
}
func (b *boardScene) move(p pt) rect {
	m := &b.live.shape
	if !b.drawing || m.to == p {
		return rect{}
	}
	prev := b.live.area
	if m.tool == penTool && b.live.number == 0 {
		if len(m.path) >= 4096 {
			return rect{}
		}
		dirty := mark{from: m.to, to: p, weight: m.weight, tool: penTool}
		m.to = p
		m.path = append(m.path, p)
		q := dirty.bounds()
		b.live.area = prev.Union(q)
		return q
	}
	m.to = p
	b.live.area = b.live.bounds()
	return prev.Union(b.live.area)
}
func (b *boardScene) finish(now time.Time) {
	if !b.drawing {
		return
	}
	if b.tool == brushTrace {
		b.live.vanish = now.Add(1800 * time.Millisecond)
	}
	list := b.current()
	*list = append(*list, b.live)
	b.drawing = false
	b.live = boardStroke{}
}
func (b *boardScene) expire(now time.Time) (dirty rect, more bool) {
	for i, list := range b.book {
		out := list[:0]
		for _, s := range list {
			if !s.vanish.IsZero() {
				if !now.Before(s.vanish) {
					if i == 0 && !b.paper || i == 1 && b.paper {
						dirty = dirty.Union(s.area)
					}
					continue
				}
				more = true
			}
			out = append(out, s)
		}
		clear(list[len(out):])
		b.book[i] = out
	}
	return
}
func (b *boardScene) choose(id int) {
	list := b.current()
	switch id {
	case brushPen, brushArrow, brushBox, brushIndex, brushTrace:
		b.tool = id
		b.through = false
	case brushColor:
		b.color = (b.color + 1) % len(boardColors)
	case brushSize:
		b.width = (b.width + 1) % 3
	case brushUndo:
		if n := len(*list); n > 0 {
			(*list)[n-1] = boardStroke{}
			*list = (*list)[:n-1]
		}
	case brushClear:
		*list = nil
	case brushBoard:
		b.paper = !b.paper
		b.through = false
	case brushThrough:
		b.through = !b.through
		b.paper = false
	}
}
func brushHit(p pt) int {
	if p.Y >= 6 && p.Y < 50 {
		for id, c := range brushCells {
			if p.X >= c.x && p.X < c.x+c.w {
				return id
			}
		}
	}
	return -1
}
func (b *boardScene) palette(k float64, hover int) *canvas {
	c := newCanvas(paletteW, paletteH, k)
	c.frame(paletteW, paletteH)
	for _, x := range []int{10, 15} {
		for _, y := range []int{22, 28, 34} {
			c.fill(x, y, 2, 2, 1, muted)
		}
	}
	for _, x := range []int{225, 309, 393} {
		c.fill(x, 17, 1, 22, 0, stroke)
	}
	for i, cell := range brushCells {
		x, w := cell.x, cell.w
		col := subtle
		if (i == b.tool && !b.through) || (i == brushBoard && b.paper) || (i == brushThrough && b.through) {
			c.fill(x, 10, w, 36, 10, light)
			col = brand
		} else if hover == i {
			c.fill(x, 10, w, 36, 10, hoverFill)
			col = brand
		}
		if (i == brushUndo || i == brushClear) && len(*b.current()) == 0 {
			col = muted
		}
		switch i {
		case brushColor:
			c.fill(x+6, 16, 24, 24, 12, stroke)
			c.fill(x+8, 18, 20, 20, 10, boardColors[b.color])
		case brushSize:
			r := []int{3, 5, 8}[b.width]
			c.fill(x+17-r, 28-r, 2*r, 2*r, r, col)
		case brushBoard, brushThrough:
			label := cell.name
			if b.paper && i == brushBoard {
				label = "桌面"
			}
			if b.through && i == brushThrough {
				label = "书写"
			}
			c.icon(cell.icon, x+5, 18, 20, col)
			c.text(x+28, 9, w-29, 37, label, 14, true, col, 0)
		case brushIndex:
			c.fill(x+9, 18, 20, 20, 10, col)
			c.text(x+9, 15, 20, 24, "1", 13, true, bg, 1)
		default:
			c.icon(cell.icon, x+(w-20)/2, 18, 20, col)
		}
	}
	return c
}

// Both the recording overlay and exported samples use the same rasterizer.
// Very large invalidations are painted in bands, without caching the desktop.
func (b *boardScene) paint(dst *image.RGBA) {
	bgColor := uint32(transparencyKey)
	if b.paper {
		bgColor = 0xfcfcff
	}
	c := canvas{RGBA: dst, scale: 1}
	c.solid(dst.Rect, rgb(bgColor))
	// Keep the step badges legible when a subsequent arrow crosses one.
	for _, badges := range [...]bool{false, true} {
		for _, stroke := range *b.current() {
			if (stroke.number != 0) == badges {
				stroke.paint(dst)
			}
		}
		if b.drawing && (b.live.number != 0) == badges {
			b.live.paint(dst)
		}
	}
}
func (s *boardStroke) paint(dst *image.RGBA) {
	if !s.area.Overlaps(dst.Rect) {
		return
	}
	m := s.shape
	if s.number != 0 {
		drawNumber(dst, m.to, m.weight, m.ink, s.number)
		return
	}
	if m.tool != penTool || len(m.path) == 0 {
		m.paint(dst, dst.Rect)
		return
	}
	// Replay only intersecting segments of a freehand path on local damage.
	p := m.from
	clip := dst.Rect.Inset(-m.weight - 1)
	m.path = nil
	for _, q := range s.shape.path {
		if max(p.X, q.X) >= clip.Min.X && min(p.X, q.X) < clip.Max.X && max(p.Y, q.Y) >= clip.Min.Y && min(p.Y, q.Y) < clip.Max.Y {
			m.from, m.to = p, q
			m.paint(dst, dst.Rect)
		}
		p = q
	}
}

// Single-stroke figures, in a 6 x 10 grid.
var digits = [10][]int{
	{2, 0, 4, 0, 6, 2, 6, 8, 4, 10, 2, 10, 0, 8, 0, 2, 2, 0},
	{1, 2, 3, 0, 3, 10, 1, 10, 5, 10},
	{0, 2, 2, 0, 4, 0, 6, 2, 6, 4, 0, 10, 6, 10},
	{0, 1, 2, 0, 5, 0, 6, 2, 5, 4, 3, 5, 5, 5, 6, 7, 6, 8, 4, 10, 2, 10, 0, 9},
	{5, 10, 5, 0, 0, 7, 6, 7},
	{6, 0, 1, 0, 0, 5, 2, 4, 4, 4, 6, 6, 6, 8, 4, 10, 2, 10, 0, 9},
	{5, 0, 3, 0, 0, 4, 0, 8, 2, 10, 4, 10, 6, 8, 6, 6, 4, 4, 2, 4, 0, 6},
	{0, 0, 6, 0, 2, 10},
	{2, 5, 0, 3, 0, 2, 2, 0, 4, 0, 6, 2, 6, 3, 4, 5, 2, 5, 0, 7, 0, 8, 2, 10, 4, 10, 6, 8, 6, 7, 4, 5},
	{1, 10, 3, 10, 6, 6, 6, 2, 4, 0, 2, 0, 0, 2, 0, 4, 2, 6, 4, 6, 6, 4},
}

func drawNumber(dst *image.RGBA, p pt, r int, col uint32, n int) {
	if n < 0 || n > 999 {
		return
	}
	text := strconv.Itoa(n)
	fg := uint32(white)
	if col == 0xffffff || col == 0xffb619 {
		fg = 0x2a2432
	}
	for y := -r; y <= r; y++ {
		for x := -r; x <= r; x++ {
			d := x*x + y*y
			if d <= r*r {
				v := col
				if d > (r-1)*(r-1) {
					v = fg
				}
				dst.SetRGBA(p.X+x, p.Y+y, rgb(v))
			}
		}
	}
	c := canvas{RGBA: dst, scale: 1}
	scale := float64(r) / []float64{0, 9.7, 12.3, 16.4}[len(text)]
	x0 := float64(p.X) + .5 - float64(10*len(text)-4)*scale/2
	y0 := float64(p.Y) + .5 - 5*scale
	for i, v := range text {
		x := x0 + 10*float64(i)*scale
		coords := digits[v-'0']
		for j := 2; j < len(coords); j += 2 {
			c.line(x+scale*float64(coords[j-2]), y0+scale*float64(coords[j-1]), x+scale*float64(coords[j]), y0+scale*float64(coords[j+1]), max(1., 1.95*scale), fg)
		}
	}
}
