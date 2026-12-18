//go:build windows && (amd64 || arm64)

package main

import (
	"image"
	"unsafe"
)

// RGNDATAHEADER followed by a bounded array. If the update region is more
// complex than this, paint its bounding rectangle with the DC's clip intact.
type regionData struct {
	size, kind, count, bytes uint32
	bounds                   rect32
	rects                    [64]rect32
}

func (s *captureWindow) paintWindow(w handle) {
	if s.region == 0 {
		s.region = g("CreateRectRgn", 0, 0, 0, 0)
	}
	s.updates.count = 0
	if s.region != 0 && u("GetUpdateRgn", w, s.region, 0) == 3 {
		if g("GetRegionData", s.region, int(unsafe.Sizeof(s.updates)), ptr(&s.updates)) == 0 || s.updates.count > 64 {
			s.updates.count = 0
		}
	}
	paint(w, s.draw)
}
func (s *captureWindow) drawArea(dc handle, area rect, layer *image.RGBA) {
	area = area.Intersect(s.frame.Rect)
	if area.Empty() {
		return
	}
	if area.In(s.selection) && (layer == nil || !area.Overlaps(layer.Rect)) {
		s.raw.blit(dc, area)
		return
	}
	w := area.Dx()

	// Reuse one DIB for all dirty rectangles, including narrow resize strips.
	width := s.frame.Rect.Dx()
	step := bandHeight(width)
	ready := s.staging.ensure(width, step)
	for y := area.Min.Y; y < area.Max.Y; y += step {
		q := box(area.Min.X, y, area.Max.X, min(y+step, area.Max.Y))
		if ready {
			// Finish any queued reads before writing into the shared DIB.
			g("GdiFlush")
			composeRows(s.frame, q, s.selection, s.staging.data, 4*width, layer)
			if g("BitBlt", dc, q.Min.X, q.Min.Y, w, q.Dy(), s.staging.dc, 0, 0, 0xcc0020) != 0 {
				continue
			}
		}
		n := 4 * w * q.Dy()
		if len(s.band) < n {
			s.band = make([]byte, max(bandBudget, n))
		}
		composeBand(s.frame, q, s.selection, s.band[:n], layer)
		info := bmi(w, q.Dy())
		// Both source and destination are top-down with identical dimensions.
		g("SetDIBitsToDevice", dc, q.Min.X, q.Min.Y, w, q.Dy(), 0, 0, 0, q.Dy(), ptr(&s.band[0]), ptr(&info), 0)
	}
}
func drawHUD(dc handle, c *canvas, pos pt) {
	swapRB(c.Pix, c.Pix)
	drawNativeHUD(dc, c, pos)
}
func drawNativeHUD(dc handle, c *canvas, pos pt) {
	info := bmi(c.Rect.Dx(), c.Rect.Dy())
	g("StretchDIBits", dc, pos.X, pos.Y, c.Rect.Dx(), c.Rect.Dy(), 0, 0, c.Rect.Dx(), c.Rect.Dy(), ptr(&c.Pix[0]), ptr(&info), 0, 0xcc0020)
	for _, l := range c.labels {
		drawLabel(dc, l, pos)
	}
}
