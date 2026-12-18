package main

import (
	"image"
	"image/color"
	"image/draw"
	"math"
)

type pt = image.Point
type rect = image.Rectangle

var box = image.Rect
var point = image.Pt

func clamp(x, a, b int) int { return min(max(x, a), b) }
func bound(p pt, r rect) pt { return point(clamp(p.X, r.Min.X, r.Max.X), clamp(p.Y, r.Min.Y, r.Max.Y)) }
func crop(src *image.RGBA, r rect) *image.RGBA {
	r = r.Intersect(src.Bounds())
	dst := image.NewRGBA(box(0, 0, r.Dx(), r.Dy()))
	draw.Draw(dst, dst.Rect, src, r.Min, draw.Src)
	return dst
}

const (
	moveTool = iota
	arrowTool
	boxTool
	penTool
	mosaicTool
)

type mark struct {
	tool     int
	from, to pt
	path     []pt
	ink      uint32
	weight   int
}

func rgb(c uint32) color.RGBA { return color.RGBA{byte(c >> 16), byte(c >> 8), byte(c), 255} }
func (m mark) paint(dst *image.RGBA, clip rect) {
	clip = clip.Intersect(dst.Rect)
	if clip.Empty() {
		return
	}
	c := rgb(m.ink)
	fill := func(r rect, col color.RGBA) {
		r = r.Intersect(clip)
		if !r.Empty() {
			draw.Draw(dst, r, &image.Uniform{col}, pt{}, draw.Src)
		}
	}
	w := max(1, m.weight)
	line := func(a, b pt) {
		dx, dy := b.X-a.X, b.Y-a.Y
		n := max(1, max(abs(dx), abs(dy)))
		for i := 0; i <= n; i++ {
			x, y := a.X+dx*i/n, a.Y+dy*i/n
			for v := -w; v <= w; v++ {
				for u := -w; u <= w; u++ {
					if u*u+v*v <= w*w && (point(x+u, y+v)).In(clip) {
						dst.SetRGBA(x+u, y+v, c)
					}
				}
			}
		}
	}
	a, b := m.from, m.to
	r := box(a.X, a.Y, b.X, b.Y)
	switch m.tool {
	case arrowTool:
		line(a, b)
		alpha := math.Atan2(float64(b.Y-a.Y), float64(b.X-a.X))
		l := min(10*float64(w), math.Hypot(float64(a.X-b.X), float64(a.Y-b.Y))*.42)
		for _, t := range []float64{alpha + .51, alpha - .51} {
			line(b, point(b.X-int(l*math.Cos(t)), b.Y-int(l*math.Sin(t))))
		}
	case boxTool:
		for _, v := range []pt{point(a.X, b.Y), point(b.X, a.Y)} {
			line(a, v)
			line(b, v)
		}
	case penTool:
		p := a
		for _, v := range m.path {
			line(p, v)
			p = v
		}
		line(p, b)
	case mosaicTool:
		r = r.Intersect(clip)
		d := max(12, w*8)
		for y := r.Min.Y; y < r.Max.Y; y += d {
			for x := r.Min.X; x < r.Max.X; x += d {
				q := box(x, y, x+d, y+d).Intersect(r)
				var rr, gg, bb, n int
				for j := q.Min.Y; j < q.Max.Y; j++ {
					for i := q.Min.X; i < q.Max.X; i++ {
						col := dst.RGBAAt(i, j)
						rr += int(col.R)
						gg += int(col.G)
						bb += int(col.B)
						n++
					}
				}
				fill(q, color.RGBA{byte(rr / n), byte(gg / n), byte(bb / n), 255})
			}
		}
	}
}
func abs(x int) int {
	if x < 0 {
		return -x
	}
	return x
}

type snip struct {
	quick                 int
	lesson                lessonOptions
	movie, sound, pointer bool
	fps                   int
	frame                 *image.RGBA
	nativeBGRA            bool
	selection, initial    rect
	origin                pt
	mode, tool, edges     int
	marks                 []mark
	live                  mark
	ink                   uint32
}

const (
	idle = iota
	selecting
	moving
	resizing
	marking
)

func (s *snip) hit(p pt, tol int) int {
	r := s.selection
	if r.Empty() || !p.In(r.Inset(-tol-1)) {
		return 0
	}
	var edges int
	if abs(p.X-r.Min.X) <= tol {
		edges |= 1
	} else if abs(p.X-r.Max.X) <= tol {
		edges |= 2
	}
	if abs(p.Y-r.Min.Y) <= tol {
		edges |= 4
	} else if abs(p.Y-r.Max.Y) <= tol {
		edges |= 8
	}
	return edges
}
func (s *snip) down(p pt, scale int) {
	s.origin = p
	s.initial = s.selection
	s.edges = s.hit(p, scale*3)
	switch {
	case s.tool != moveTool && p.In(s.selection):
		s.mode = marking
		s.live = mark{tool: s.tool, from: p, to: p, weight: scale, ink: s.ink}
	case s.edges != 0:
		s.mode = resizing
	case p.In(s.selection):
		s.mode = moving
	default:
		s.mode = selecting
		s.selection = rect{Min: p, Max: p}
		s.tool = moveTool
	}
}
func (s *snip) drag(p pt) {
	if s.frame == nil {
		return
	}
	p = bound(p, s.frame.Rect)
	switch s.mode {
	case selecting:
		s.selection = box(s.origin.X, s.origin.Y, p.X, p.Y)
	case moving:
		d := p.Sub(s.origin)
		r := s.initial
		d.X = clamp(d.X, -r.Min.X, s.frame.Rect.Max.X-r.Max.X)
		d.Y = clamp(d.Y, -r.Min.Y, s.frame.Rect.Max.Y-r.Max.Y)
		s.selection = r.Add(d)
	case resizing:
		a, b := s.initial.Min, s.initial.Max
		if s.edges&1 != 0 {
			a.X = min(b.X-2, p.X)
		}
		if s.edges&2 != 0 {
			b.X = max(a.X+2, p.X)
		}
		if s.edges&4 != 0 {
			a.Y = min(b.Y-2, p.Y)
		}
		if s.edges&8 != 0 {
			b.Y = max(a.Y+2, p.Y)
		}
		s.selection = rect{Min: a, Max: b}
	case marking:
		p = bound(p, s.selection)
		if s.tool == penTool && s.live.to != p && len(s.live.path) < 12000 {
			s.live.path = append(s.live.path, p)
		}
		s.live.to = p
	}
}
func (s *snip) up(p pt) {
	s.drag(p)
	if s.mode == marking && len(s.marks) < 150 {
		s.marks = append(s.marks, s.live)
	}
	if s.selection.Dx() < 2 || s.selection.Dy() < 2 {
		s.selection = rect{}
	}
	s.mode = idle
	s.live = mark{}
}
func (s *snip) undo() {
	if len(s.marks) > 0 {
		s.marks = s.marks[:len(s.marks)-1]
	}
}
func (s *snip) result() *image.RGBA {
	r := s.selection.Intersect(s.frame.Rect)
	img := image.NewRGBA(r)
	if s.nativeBGRA {
		for y := r.Min.Y; y < r.Max.Y; y++ {
			off := s.frame.PixOffset(r.Min.X, y)
			swapRB(img.Pix[(y-r.Min.Y)*img.Stride:], s.frame.Pix[off:off+img.Stride])
		}
	} else {
		draw.Draw(img, r, s.frame, r.Min, draw.Src)
	}
	for _, m := range s.marks {
		m.paint(img, r)
	}
	if s.mode == marking {
		s.live.paint(img, r)
	}
	img.Rect = img.Rect.Sub(img.Rect.Min)
	return img
}
