package main

import (
	"encoding/binary"
	"image"
)

// History owns one canonical 24-bit CF_DIB. Pasting this clip is just a
// byte copy, without reconstructing an RGBA image or re-encoding a bitmap.
func packedDIB(w, h int) ([]byte, int) {
	stride := (3*w + 3) &^ 3
	dst := make([]byte, 40+stride*h)
	put := func(i, n int) { binary.LittleEndian.PutUint32(dst[i:], uint32(n)) }
	put(0, 40)
	put(4, w)
	put(8, h)
	put(12, 24<<16|1)
	put(20, stride*h)
	return dst, stride
}
func packRow(dst, src []byte, bgra bool) {
	if bgra {
		n := vectorPack(dst, src)
		dst, src = dst[n*48:], src[n*64:]
		// Compress four adjacent BGRX pixels into three little-endian words.
		for len(src) >= 16 {
			_ = dst[11]
			a := binary.LittleEndian.Uint64(src)
			b := binary.LittleEndian.Uint64(src[8:])
			p := (a & 0xffffff) | ((a >> 8) & 0xffffff000000)
			q := (b & 0xffffff) | ((b >> 8) & 0xffffff000000)
			binary.LittleEndian.PutUint64(dst, p|(q<<48))
			binary.LittleEndian.PutUint32(dst[8:], uint32(q>>16))
			src = src[16:]
			dst = dst[12:]
		}
		for len(src) >= 4 {
			dst[0], dst[1], dst[2] = src[0], src[1], src[2]
			src = src[4:]
			dst = dst[3:]
		}
	} else {
		for len(src) >= 4 {
			dst[0], dst[1], dst[2] = src[2], src[1], src[0]
			src = src[4:]
			dst = dst[3:]
		}
	}
}
func (e *entry) prepareImage(img *image.RGBA, r rect, native bool) {
	r = r.Intersect(img.Rect)
	w, h := r.Dx(), r.Dy()
	if w == 0 || h == 0 {
		return
	}
	b, stride := packedDIB(w, h)
	for y := 0; y < h; y++ {
		off := img.PixOffset(r.Min.X, r.Min.Y+y)
		packRow(b[40+(h-y-1)*stride:][:3*w], img.Pix[off:off+4*w], native)
	}
	e.installImage(b, w, h)
}
func (e *entry) installImage(b []byte, w, h int) {
	e.kind = imageKind
	e.size = point(w, h)
	e.dib = b
	e.pic = nil
}
func entryFromDIB(raw []byte) *entry {
	l := inspectDIB(raw)
	if l == nil {
		return nil
	}
	// The clipboard worker already owns this snapshot. Reuse the backing
	// array when it matches our canonical DIB exactly, including row padding.
	if l.bits == 24 && !l.up && l.start == 40 && len(raw) == 40+l.stride*l.h &&
		binary.LittleEndian.Uint32(raw) == 40 && binary.LittleEndian.Uint32(raw[20:]) == uint32(l.stride*l.h) &&
		binary.LittleEndian.Uint64(raw[24:]) == 0 && binary.LittleEndian.Uint64(raw[32:]) == 0 {
		clean := true
		if l.stride != l.w*3 {
			for j := 40 + l.w*3; j < len(raw); j += l.stride {
				for _, p := range raw[j : j+l.stride-l.w*3] {
					if p != 0 {
						clean = false
						break
					}
				}
				if !clean {
					break
				}
			}
		}
		if clean {
			e := new(entry)
			e.installImage(raw, l.w, l.h)
			return e
		}
	}
	b, stride := packedDIB(l.w, l.h)
	for y := 0; y < l.h; y++ {
		sy := y
		if l.up {
			sy = l.h - y - 1
		}
		src := raw[l.start+sy*l.stride:][:l.stride]
		dst := b[40+y*stride:][:l.w*3]
		if l.bits == 24 {
			copy(dst, src)
		} else {
			packRow(dst, src, true)
		}
	}
	e := new(entry)
	e.installImage(b, l.w, l.h)
	return e
}
func (s *snip) clipEntry() *entry {
	var e entry
	if len(s.marks) == 0 && s.mode != marking {
		e.prepareImage(s.frame, s.selection, s.nativeBGRA)
	} else {
		// Paint directly on a copy of the cropped native rectangle. No full
		// desktop conversion and no inclusion of the overlay border or controls.
		img := s.result()
		e.prepareImage(img, img.Rect, false)
	}
	return &e
}
func (e *entry) exportImage() *image.RGBA {
	if e != nil && e.cold != nil {
		w, h := e.size.X, e.size.Y
		if !allowedPixels(w, h) {
			return nil
		}
		r := newPackedRows(e.cold, (3*w+3)&^3)
		dst := image.NewRGBA(box(0, 0, w, h))
		for y := 0; y < h; y++ {
			src := r.row(y)
			if src == nil {
				return nil
			}
			row := dst.Pix[(h-1-y)*dst.Stride:]
			for x := 0; x < w; x++ {
				i, j := x*3, x*4
				row[j], row[j+1], row[j+2], row[j+3] = src[i+2], src[i+1], src[i], 255
			}
		}
		return dst
	}
	if e == nil {
		return nil
	}
	if len(e.dib) > 0 {
		return decodeDIB(e.dib)
	}
	return e.pic
}

func drawNativeMarks(s *snip, dst *image.RGBA) {
	paint := func(m mark) { m.ink = colorref(m.ink); m.paint(dst, s.selection) }
	for _, m := range s.marks {
		paint(m)
	}
	if s.mode == marking {
		paint(s.live)
	}
}
