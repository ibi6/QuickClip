package main

import (
	"image"
	"image/draw"
)

// The desktop DIB is immutable. Paint damaged rectangles in height-limited
// bands. A single 1 MiB scratch slice suffices even for a 4K or 8K desktop.
const bandBudget = 1 << 20

func bandHeight(w int) int { return max(1, bandBudget/(4*w)) }
func composeBand(source *image.RGBA, area, sel rect, out []byte, layer *image.RGBA) {
	composeRows(source, area, sel, out, 4*area.Dx(), layer)
}
func composeRows(source *image.RGBA, area, sel rect, out []byte, pitch int, layer *image.RGBA) {
	stride := 4 * area.Dx()
	inside := area.Intersect(sel)
	for y := area.Min.Y; y < area.Max.Y; y++ {
		off := source.PixOffset(area.Min.X, y)
		src, dst := source.Pix[off:off+stride], out[:stride]
		if inside.Empty() || y < inside.Min.Y || y >= inside.Max.Y {
			dimRow(dst, src)
		} else {
			l, r := 4*(inside.Min.X-area.Min.X), 4*(inside.Max.X-area.Min.X)
			if l > 0 {
				dimRow(dst[:l], src[:l])
			}
			copy(dst[l:r], src[l:r])
			if r < stride {
				dimRow(dst[r:], src[r:])
			}
		}
		if layer != nil && y >= layer.Rect.Min.Y && y < layer.Rect.Max.Y {
			left, right := max(layer.Rect.Min.X, area.Min.X), min(layer.Rect.Max.X, area.Max.X)
			if left < right {
				start := layer.PixOffset(left, y)
				copy(dst[(left-area.Min.X)*4:], layer.Pix[start:start+4*(right-left)])
			}
		}
		out = out[pitch:]
	}
}

type annotations struct {
	img   *image.RGBA
	count int
	sel   rect
	live  bool
}

func (a *annotations) update(s *snip) *image.RGBA {
	if a.img != nil && a.sel == s.selection && a.count == len(s.marks) && !a.live && s.mode != marking {
		return a.img
	}
	region := s.decoration()
	if region.Empty() {
		*a = annotations{}
		return nil
	}
	n := region.Dx() * region.Dy() * 4
	if a.img == nil || cap(a.img.Pix) < n || cap(a.img.Pix) > max(1<<20, 3*n) {
		// Grow in 64 KiB steps while drawing, to avoid reallocating on each move.
		a.img = &image.RGBA{Pix: make([]byte, n, (n+65535)&^65535)}
	}
	img := a.img
	img.Rect = region
	img.Stride = 4 * region.Dx()
	img.Pix = img.Pix[:n]
	draw.Draw(img, region, s.frame, region.Min, draw.Src)
	drawNativeMarks(s, img)
	a.sel = s.selection
	a.count = len(s.marks)
	a.live = s.mode == marking
	return img
}
func (s *snip) clipWithLayer(a *annotations) *entry {
	if !s.nativeBGRA {
		return s.clipEntry()
	}
	layer := a.update(s)
	var e entry
	r := s.selection
	e.prepareImage(s.frame, r, true)
	if layer != nil {
		stride := (r.Dx()*3 + 3) &^ 3
		for y := layer.Rect.Min.Y; y < layer.Rect.Max.Y; y++ {
			offset := 40 + (r.Max.Y-1-y)*stride + 3*(layer.Rect.Min.X-r.Min.X)
			src := layer.PixOffset(layer.Rect.Min.X, y)
			packRow(e.dib[offset:], layer.Pix[src:src+layer.Stride], true)
		}
	}
	return &e
}
