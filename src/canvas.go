package main

import (
	"image"
	"image/color"
	"math"
)

// All panel geometry uses 96-DPI units. Text is handed to Windows so IME,
// font fallback, ClearType and user-installed fonts stay native.
type label struct {
	r           rect
	text        string
	size, align int
	bold        bool
	ink         uint32
}
type canvas struct {
	*image.RGBA
	scale  float64
	labels []label
}

func newCanvas(w, h int, k float64) *canvas {
	c := &canvas{scale: k}
	c.RGBA = image.NewRGBA(c.r(0, 0, w, h))
	return c
}
func (c *canvas) n(x int) int           { return int(math.Round(float64(x) * c.scale)) }
func (c *canvas) r(x, y, w, h int) rect { return box(c.n(x), c.n(y), c.n(x+w), c.n(y+h)) }
func (c *canvas) text(x, y, w, h int, s string, size int, bold bool, ink uint32, align int) {
	c.labels = append(c.labels, label{c.r(x, y, w, h), s, c.n(size), align, bold, ink})
}
func (c *canvas) pixel(x, y int, v uint32, a float64) {
	if x < c.Rect.Min.X || x >= c.Rect.Max.X || y < c.Rect.Min.Y || y >= c.Rect.Max.Y || a <= 0 {
		return
	}
	off := c.PixOffset(x, y)
	p := c.Pix[off : off+4]
	if a >= 1 {
		p[0], p[1], p[2], p[3] = byte(v>>16), byte(v>>8), byte(v), 255
		return
	}
	inv := 1 - a
	p[0] = byte(float64(byte(v>>16))*a + float64(p[0])*inv)
	p[1] = byte(float64(byte(v>>8))*a + float64(p[1])*inv)
	p[2] = byte(float64(byte(v))*a + float64(p[2])*inv)
	p[3] = byte(255*a + float64(p[3])*inv)
}
func (c *canvas) solid(q rect, col color.RGBA) {
	q = q.Intersect(c.Rect)
	if q.Empty() {
		return
	}
	start := c.PixOffset(q.Min.X, q.Min.Y)
	width := q.Dx() * 4
	row := c.Pix[start : start+width]
	row[0], row[1], row[2], row[3] = col.R, col.G, col.B, col.A
	for i := 4; i < width; i *= 2 {
		copy(row[i:], row[:i])
	}
	for y := 1; y < q.Dy(); y++ {
		start += c.Stride
		copy(c.Pix[start:start+width], row)
	}
}
func distance(a, b float64) float64 { return math.Sqrt(a*a + b*b) }
func (c *canvas) fill(x, y, w, h, r int, v uint32) {
	q := c.r(x, y, w, h)
	radius := min(c.n(r), q.Dx()/2, q.Dy()/2)
	col := rgb(v)
	if radius <= 0 {
		c.solid(q, col)
		return
	}
	l, t, rr, b := q.Min.X, q.Min.Y, q.Max.X, q.Max.Y
	c.solid(box(l, t+radius, rr, b-radius), col)
	c.solid(box(l+radius, t, rr-radius, t+radius), col)
	c.solid(box(l+radius, b-radius, rr-radius, b), col)
	for i := 0; i < radius; i++ {
		// Limit the expensive blend loop to the antialiased boundary.
		dy := float64(radius-i) - .5
		r := float64(radius)
		start := max(0, int(r-.5-math.Sqrt((r+.5)*(r+.5)-dy*dy)))
		solid := min(radius, int(math.Ceil(r-.5-math.Sqrt((r-.5)*(r-.5)-dy*dy))))
		if solid < radius {
			c.solid(box(l+solid, t+i, l+radius, t+i+1), col)
			c.solid(box(rr-radius, t+i, rr-solid, t+i+1), col)
			c.solid(box(l+solid, b-i-1, l+radius, b-i), col)
			c.solid(box(rr-radius, b-i-1, rr-solid, b-i), col)
		}
		for j := start; j < solid; j++ {
			a := float64(radius) + .5 - distance(float64(radius-i)-.5, float64(radius-j)-.5)
			c.pixel(l+j, t+i, v, a)
			c.pixel(rr-j-1, t+i, v, a)
			c.pixel(l+j, b-i-1, v, a)
			c.pixel(rr-j-1, b-i-1, v, a)
		}
	}
}
func (c *canvas) line(x, y, u, v, t float64, col uint32) {
	k := c.scale
	x *= k
	y *= k
	u *= k
	v *= k
	t *= k * .5
	dx, dy := u-x, v-y
	for j := int(min(y, v) - t - 1); j <= int(max(y, v)+t+1); j++ {
		for i := int(min(x, u) - t - 1); i <= int(max(x, u)+t+1); i++ {
			a, b := float64(i)+.5-x, float64(j)+.5-y
			f := min(1., max(0., (a*dx+b*dy)/max(.001, dx*dx+dy*dy)))
			c.pixel(i, j, col, t+.5-distance(a-dx*f, b-dy*f))
		}
	}
}
func (c *canvas) icon(name string, x, y, size int, v uint32) {
	k := float64(size) / 24
	stroke := func(coords ...int) {
		for i := 2; i < len(coords); i += 2 {
			c.line(float64(x)+k*float64(coords[i-2]), float64(y)+k*float64(coords[i-1]), float64(x)+k*float64(coords[i]), float64(y)+k*float64(coords[i+1]), max(1.5, 2*k), v)
		}
	}
	switch name {
	case "tune":
		stroke(3, 6, 8, 6)
		stroke(12, 6, 21, 6)
		stroke(8, 4, 12, 4, 12, 8, 8, 8, 8, 4)
		stroke(3, 17, 13, 17)
		stroke(17, 17, 21, 17)
		stroke(13, 15, 17, 15, 17, 19, 13, 19, 13, 15)
	case "branch":
		stroke(6, 8, 6, 16)
		stroke(6, 15, 9, 12, 15, 11, 18, 8)
		for _, p := range []pt{point(6, 5), point(6, 19), point(18, 5)} {
			x, y := p.X, p.Y
			stroke(x-2, y-2, x+2, y-2, x+2, y+2, x-2, y+2, x-2, y-2)
		}
	case "sun":
		stroke(8, 10, 10, 8, 14, 8, 16, 10, 16, 14, 14, 16, 10, 16, 8, 14, 8, 10)
		stroke(12, 1, 12, 4)
		stroke(12, 20, 12, 23)
		stroke(1, 12, 4, 12)
		stroke(20, 12, 23, 12)
		stroke(4, 4, 6, 6)
		stroke(18, 18, 20, 20)
		stroke(18, 6, 20, 4)
		stroke(4, 20, 6, 18)
	case "info":
		stroke(3, 9, 5, 5, 9, 3, 15, 3, 19, 5, 21, 9, 21, 15, 19, 19, 15, 21, 9, 21, 5, 19, 3, 15, 3, 9)
		stroke(12, 7, 12, 8)
		stroke(11, 11, 12, 11, 12, 17)
	case "leaf":
		stroke(6, 18, 4, 15, 4, 11, 7, 7, 12, 6, 17, 5, 21, 3, 20, 12, 18, 17, 15, 19, 10, 20, 6, 18)
		stroke(3, 21, 14, 11)
	case "keyboard":
		stroke(3, 5, 21, 5, 21, 19, 3, 19, 3, 5)
		for i := 6; i <= 18; i += 4 {
			stroke(i, 9, i, 10)
		}
		stroke(6, 14, 6, 15)
		stroke(18, 14, 18, 15)
		stroke(10, 15, 14, 15)
	case "grid":
		for _, i := range []int{4, 14} {
			for _, j := range []int{4, 14} {
				stroke(i, j, i+6, j, i+6, j+6, i, j+6, i, j)
			}
		}
	case "color":
		stroke(6, 15, 16, 5, 19, 8, 9, 18, 6, 18, 6, 15)
		stroke(12, 6, 18, 12)
		stroke(6, 18, 4, 20)
		stroke(17, 4, 19, 3, 21, 5, 20, 7)
	case "ocr":
		stroke(3, 9, 3, 4, 8, 4)
		stroke(16, 4, 21, 4, 21, 9)
		stroke(3, 15, 3, 20, 8, 20)
		stroke(16, 20, 21, 20, 21, 15)
		stroke(8, 9, 16, 9)
		stroke(12, 9, 12, 16)
	case "link":
		stroke(9, 8, 14, 3, 18, 3, 21, 6, 21, 10, 16, 15)
		stroke(8, 9, 3, 14, 3, 18, 6, 21, 10, 21, 15, 16)
		stroke(8, 16, 16, 8)
	case "video":
		stroke(3, 6, 15, 6, 15, 18, 3, 18, 3, 6)
		stroke(15, 10, 21, 7, 21, 17, 15, 14)
	case "pointer":
		stroke(4, 3, 10, 21, 13, 14, 20, 11, 4, 3)
	case "mic":
		stroke(9, 6, 9, 11, 10, 13, 12, 14, 14, 13, 15, 11, 15, 6, 14, 4, 12, 3, 10, 4, 9, 6)
		stroke(5, 10, 6, 14, 9, 17, 15, 17, 18, 14, 19, 10)
		stroke(12, 17, 12, 21)
		stroke(9, 21, 15, 21)
	case "lesson":
		stroke(3, 16, 3, 4, 21, 4, 21, 16, 3, 16)
		stroke(9, 21, 12, 16, 15, 21)
		stroke(10, 7, 15, 10, 10, 13, 10, 7)
	case "cut":
		stroke(9, 7, 7, 4, 4, 4, 2, 7, 4, 10, 7, 10, 9, 7, 21, 20)
		stroke(9, 17, 7, 14, 4, 14, 2, 17, 4, 20, 7, 20, 9, 17, 21, 4)
	case "flag":
		stroke(5, 21, 5, 4, 12, 4, 14, 6, 21, 6, 21, 15, 14, 15, 12, 13, 5, 13)
	case "sound":
		stroke(3, 9, 7, 9, 12, 5, 12, 19, 7, 15, 3, 15, 3, 9)
		stroke(16, 9, 18, 12, 16, 15)
		stroke(19, 6, 22, 10, 22, 14, 19, 18)
	case "silent":
		stroke(2, 9, 6, 9, 11, 5, 11, 19, 6, 15, 2, 15, 2, 9)
		stroke(16, 10, 21, 15)
		stroke(21, 10, 16, 15)
	case "back":
		stroke(20, 12, 4, 12, 11, 5)
		stroke(4, 12, 11, 19)
	case "doc":
		stroke(5, 3, 14, 3, 19, 8, 19, 21, 5, 21, 5, 3)
		stroke(14, 3, 14, 8, 19, 8)
		stroke(9, 12, 15, 12)
		stroke(9, 16, 13, 16)
	case "text":
		stroke(4, 7, 4, 4, 20, 4, 20, 7)
		stroke(12, 5, 12, 20)
		stroke(8, 20, 16, 20)
	case "folder":
		stroke(3, 19, 3, 5, 10, 5, 12, 8, 21, 8, 21, 19, 3, 19)
		stroke(4, 11, 20, 11)
	case "clip":
		stroke(9, 14, 15, 8, 17, 8, 18, 9, 18, 11, 10, 19, 6, 19, 4, 17, 4, 13, 15, 2)
	case "search":
		for i := 0; i < 20; i++ {
			z := float64(i) * math.Pi / 10
			z2 := z + math.Pi/10
			c.line(float64(x)+(10+7*math.Cos(z))*k, float64(y)+(10+7*math.Sin(z))*k, float64(x)+(10+7*math.Cos(z2))*k, float64(y)+(10+7*math.Sin(z2))*k, 1.9*k, v)
		}
		stroke(15, 15, 21, 21)
	case "close":
		stroke(5, 5, 19, 19)
		stroke(5, 19, 19, 5)
	case "pause":
		stroke(8, 5, 8, 19)
		stroke(16, 5, 16, 19)
	case "play":
		stroke(6, 4, 19, 12, 6, 20, 6, 4)
	case "menu":
		for _, a := range []int{4, 11, 18} {
			stroke(a, 12, a+1, 12)
		}
	case "pin":
		stroke(14, 3, 21, 10)
		stroke(15, 5, 9, 11, 5, 11, 13, 19, 13, 15, 19, 9)
		stroke(9, 15, 3, 21)
	case "copy":
		stroke(9, 9, 21, 9, 21, 21, 9, 21, 9, 9)
		stroke(15, 5, 15, 3, 3, 3, 3, 15, 5, 15)
	case "delete":
		stroke(3, 6, 21, 6)
		stroke(6, 7, 7, 21, 17, 21, 18, 7)
		stroke(9, 5, 9, 3, 15, 3, 15, 5)
		stroke(10, 10, 10, 16)
		stroke(14, 10, 14, 16)
	case "camera":
		stroke(3, 9, 3, 4, 9, 4)
		stroke(15, 4, 21, 4, 21, 9)
		stroke(3, 15, 3, 20, 9, 20)
		stroke(15, 20, 21, 20, 21, 15)
		stroke(9, 9, 15, 9, 15, 15, 9, 15, 9, 9)
	case "arrow":
		stroke(4, 20, 20, 4, 20, 13)
		stroke(20, 4, 11, 4)
	case "long":
		stroke(3, 7, 3, 3, 9, 3)
		stroke(15, 3, 21, 3, 21, 7)
		stroke(3, 17, 3, 21, 9, 21)
		stroke(15, 21, 21, 21, 21, 17)
		stroke(8, 9, 12, 5, 16, 9)
		stroke(12, 5, 12, 19)
		stroke(8, 15, 12, 19, 16, 15)
	case "box":
		stroke(3, 5, 21, 5, 21, 19, 3, 19, 3, 5)
	case "trace":
		stroke(3, 20, 14, 9)
		stroke(17, 7, 21, 3)
		stroke(16, 2, 16, 4)
		stroke(20, 9, 22, 9)
		stroke(13, 5, 11, 3)
		stroke(19, 12, 21, 14)
	case "pen":
		stroke(4, 20, 5, 15, 16, 4, 20, 8, 9, 19, 4, 20)
		stroke(13, 7, 17, 11)
	case "mosaic":
		for j := 0; j < 3; j++ {
			for i := 0; i < 3; i++ {
				if (i+j)%2 == 0 {
					c.fill(x+int(float64(i*6+3)*k), y+int(float64(j*6+3)*k), int(6*k), int(6*k), 0, v)
				}
			}
		}
	case "move":
		stroke(12, 2, 12, 22)
		stroke(2, 12, 22, 12)
		stroke(8, 6, 12, 2, 16, 6)
		stroke(8, 18, 12, 22, 16, 18)
		stroke(6, 8, 2, 12, 6, 16)
		stroke(18, 8, 22, 12, 18, 16)
	case "undo":
		stroke(8, 5, 3, 10, 8, 15)
		stroke(3, 10, 15, 10, 19, 12, 20, 15, 19, 18, 16, 20)
	case "save":
		stroke(12, 3, 12, 15, 7, 10)
		stroke(12, 15, 17, 10)
		stroke(4, 15, 4, 20, 20, 20, 20, 15)
	case "check":
		stroke(3, 12, 9, 18, 21, 5)
	}
}

const accent uint32 = 0x007c72
const white uint32 = 0xffffff

var (
	night                                                                                          bool
	bg, field, brand, ink, subtle, muted, light, stroke, focus, rose, blush, hoverFill, base, good uint32
)

func init() { setTheme(false) }
func setTheme(dark bool) {
	night = dark
	if dark {
		bg, field, brand, ink, subtle, muted = 0x151f28, 0x202f3a, 0x65e3c9, 0xf0f6fa, 0xb9cad4, 0x97aebc
		light, stroke, focus, rose, blush, hoverFill, base, good = 0x193a3b, 0x2a3c47, 0x33605e, 0xff8597, 0x432937, 0x2a484c, 0x192630, 0x5bdfb3
	} else {
		bg, field, brand, ink, subtle, muted = 0xffffff, 0xf1f5f7, 0x00786c, 0x132937, 0x425c6c, 0x657e8b
		light, stroke, focus, rose, blush, hoverFill, base, good = 0xe7f8f3, 0xe2eaee, 0xb3e5da, 0xd13352, 0xffeef1, 0xd4f1ea, 0xf7fafb, 0x10af89
	}
}
func tone(day, dark uint32) uint32 {
	if night {
		return dark
	}
	return day
}
func (c *canvas) logo(x, y int) {
	c.fill(x, y, 34, 34, 11, accent)
	c.fill(x+6, y+6, 16, 19, 4, 0x6de5c1)
	c.fill(x+10, y+9, 19, 21, 5, accent)
	c.fill(x+12, y+11, 16, 17, 4, white)
	c.line(float64(x+15), float64(y+19), float64(x+19), float64(y+23), 2.3, accent)
	c.line(float64(x+19), float64(y+23), float64(x+25), float64(y+16), 2.3, accent)
}
func (c *canvas) recordDot(x, y int, v, inner uint32) {
	c.fill(x, y, 16, 16, 8, v)
	c.fill(x+2, y+2, 12, 12, 6, inner)
	c.fill(x+4, y+4, 8, 8, 4, v)
}
func (c *canvas) frame(w, h int) {
	c.fill(0, 0, w, 1, 0, stroke)
	c.fill(0, h-1, w, 1, 0, stroke)
	c.fill(0, 1, 1, h-2, 0, stroke)
	c.fill(w-1, 1, 1, h-2, 0, stroke)
	c.fill(1, 1, w-2, h-2, 0, bg)
}
func (c *canvas) keycap(x, y, w int, text string) {
	c.fill(x, y, w, 22, 6, stroke)
	c.fill(x+1, y+1, w-2, 19, 5, bg)
	c.text(x, y-1, w, 22, text, 12, false, subtle, 1)
}

// Decode only the pixels actually visible in the list, directly from CF_DIB.
func (c *canvas) thumb(e *entry, x, y, w, h int) {
	r := c.r(x, y, w, h)
	e = e.miniature()
	iw, ih := e.size.X, e.size.Y
	if iw <= 0 || ih <= 0 {
		return
	}
	stride := (iw*3 + 3) &^ 3
	k := min(float64(r.Dx())/float64(iw), float64(r.Dy())/float64(ih))
	dx, dy := max(1, int(k*float64(iw))), max(1, int(k*float64(ih)))
	a, b := r.Min.X+(r.Dx()-dx)/2, r.Min.Y+(r.Dy()-dy)/2
	for i := 0; i < dy; i++ {
		src := e.dib[40+(ih-1-i*ih/dy)*stride:]
		for j := 0; j < dx; j++ {
			off := j * iw / dx * 3
			c.SetRGBA(a+j, b+i, color.RGBA{R: src[off+2], G: src[off+1], B: src[off], A: 255})
		}
	}
}
