package main

import (
	"encoding/binary"
	"image"
)

// Convert four-channel Windows BGRX to opaque RGBA, or the reverse.
// One word per pixel, with explicit little-endian reads for unaligned DIB rows.
func swapRB(dst, src []byte) {
	if len(src) == 0 {
		return
	}
	dst = dst[:len(src)]
	k := vectorSwap(dst, src)
	dst, src = dst[k:], src[k:]
	n := len(src)
	for i := 0; i <= n-8; i += 8 {
		v := binary.LittleEndian.Uint64(src[i:])
		v = 0xff000000ff000000 | (v & 0x0000ff000000ff00) | ((v & 0x00ff000000ff0000) >> 16) | ((v & 0x000000ff000000ff) << 16)
		binary.LittleEndian.PutUint64(dst[i:], v)
	}
	if n%8 != 0 {
		i := n - 4
		dst[i], dst[i+1], dst[i+2], dst[i+3] = src[i+2], src[i+1], src[i], 255
	}
}
func dimRow(dst, src []byte) {
	dst = dst[:len(src)]
	for len(src) >= 8 {
		v := binary.LittleEndian.Uint64(src)
		binary.LittleEndian.PutUint64(dst, (v>>1)&0x007f7f7f007f7f7f|0xff000000ff000000)
		src = src[8:]
		dst = dst[8:]
	}
	if len(src) == 4 {
		v := binary.LittleEndian.Uint32(src)
		binary.LittleEndian.PutUint32(dst, (v>>1)&0x007f7f7f|0xff000000)
	}
}

// The frozen original and the displayed surface stay in BGRX. Only pixels
// outside the stable common interior of two selections need to change.
type patches struct {
	n     int
	areas [16]rect
}

func (ps *patches) add(r rect) {
	if r.Empty() {
		return
	}
	for i := 0; i < ps.n; i++ {
		if r.In(ps.areas[i]) {
			return
		}
		if ps.areas[i].In(r) {
			ps.areas[i] = r
			return
		}
	}
	if ps.n == len(ps.areas) {
		ps.areas[0] = ps.areas[0].Union(r)
		return
	}
	ps.areas[ps.n] = r
	ps.n++
}
func (ps *patches) except(outer, inner rect) {
	if outer.Empty() {
		return
	}
	in := outer.Intersect(inner)
	if in.Empty() {
		ps.add(outer)
		return
	}
	a, z := outer.Min, outer.Max
	b, y := in.Min, in.Max
	ps.add(box(a.X, a.Y, z.X, b.Y))
	ps.add(box(a.X, y.Y, z.X, z.Y))
	ps.add(box(a.X, b.Y, b.X, y.Y))
	ps.add(box(y.X, b.Y, z.X, y.Y))
}
func selectionPatches(old, next rect, pad int) patches {
	var ps patches
	// During a drag there are no resize handles. A single moving edge
	// only changes its swept strip, including the outline at both positions.
	if !old.Empty() && !next.Empty() {
		if old == next {
			return ps
		}
		if old.Min.Y == next.Min.Y && old.Max.Y == next.Max.Y {
			if old.Min.X == next.Min.X {
				ps.add(box(old.Max.X, old.Min.Y, next.Max.X, next.Max.Y).Inset(-pad))
				return ps
			}
			if old.Max.X == next.Max.X {
				ps.add(box(old.Min.X, old.Min.Y, next.Min.X, next.Max.Y).Inset(-pad))
				return ps
			}
		}
		if old.Min.X == next.Min.X && old.Max.X == next.Max.X {
			if old.Min.Y == next.Min.Y {
				ps.add(box(old.Min.X, old.Max.Y, next.Max.X, next.Max.Y).Inset(-pad))
				return ps
			}
			if old.Max.Y == next.Max.Y {
				ps.add(box(old.Min.X, old.Min.Y, next.Max.X, next.Min.Y).Inset(-pad))
				return ps
			}
		}
	}
	inside := old.Intersect(next).Inset(pad)
	if !old.Empty() {
		ps.except(old.Inset(-pad), inside)
	}
	if !next.Empty() {
		ps.except(next.Inset(-pad), inside)
	}
	return ps
}
func (ps *patches) restore(src *image.RGBA, dst []byte, sel rect) {
	for _, raw := range ps.areas[:ps.n] {
		r := raw.Intersect(src.Rect)
		if r.Empty() {
			continue
		}
		light := r.Intersect(sel)
		off := src.PixOffset(r.Min.X, r.Min.Y)
		length := r.Dx() * 4
		for y := r.Min.Y; y < r.Max.Y; y++ {
			d, s := dst[off:off+length], src.Pix[off:off+length]
			if y < light.Min.Y || y >= light.Max.Y || light.Empty() {
				dimRow(d, s)
			} else {
				i, j := 4*(light.Min.X-r.Min.X), 4*(light.Max.X-r.Min.X)
				if i > 0 {
					dimRow(d[:i], s[:i])
				}
				copy(d[i:j], s[i:j])
				if j < length {
					dimRow(d[j:], s[j:])
				}
			}
			off += src.Stride
		}
	}
}
func (m *mark) bounds() rect {
	r := box(m.from.X, m.from.Y, m.to.X, m.to.Y)
	r.Max = r.Max.Add(point(1, 1))
	if m.tool == penTool {
		for _, p := range m.path {
			r = r.Union(rect{Min: p, Max: p.Add(point(1, 1))})
		}
	}
	pad := m.weight + 1
	if m.tool == arrowTool {
		pad += m.weight * 10
	}
	return r.Inset(-pad)
}
func (s *snip) decoration() rect {
	var r rect
	for i := range s.marks {
		r = r.Union(s.marks[i].bounds())
	}
	if s.mode == marking {
		r = r.Union(s.live.bounds())
	}
	return r.Intersect(s.selection)
}
func colorref(v uint32) uint32 { return v>>16 | (v & 0xff00) | ((v & 255) << 16) }
