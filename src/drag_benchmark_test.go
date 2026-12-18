package main

import "image"

func makeDragRenderer(img *image.RGBA, dst []byte) func(rect, rect) {
	return func(old, r rect) {
		q := selectionPatches(old, r, 6)
		for _, raw := range q.areas[:q.n] {
			area := raw.Intersect(img.Rect)
			if area.Empty() {
				continue
			}
			step := bandHeight(area.Dx())
			for y := area.Min.Y; y < area.Max.Y; y += step {
				band := box(area.Min.X, y, area.Max.X, min(area.Max.Y, y+step))
				composeBand(img, band, r, dst[:bandBudget], nil)
			}
		}
	}
}
func makeReplay(img *image.RGBA) func() byte {
	e := &entry{kind: imageKind, pic: img}
	e.stamp()
	osData := make([]byte, len(e.dib))
	return func() byte { copy(osData, e.dib); return osData[len(osData)-1] }
}
func makeShotCopy(img *image.RGBA) func() byte {
	swapRB(img.Pix, img.Pix)
	s := snip{frame: img, nativeBGRA: true, selection: img.Rect}
	osData := make([]byte, 40+img.Rect.Dx()*img.Rect.Dy()*3)
	return func() byte {
		e := s.clipWithLayer(&annotations{})
		copy(osData, e.dib)
		var h history
		h.add(e)
		return osData[len(osData)-1]
	}
}
