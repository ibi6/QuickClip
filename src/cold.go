package main

import (
	"bytes"
	"github.com/golang/snappy"
)

// Only old pictures are candidates. Blocks are independent, so a paste can
// decode directly into a locked clipboard allocation without a second DIB.
const (
	coldThreshold = 768 << 10
	coldBlock     = 64 << 10
)

type coldImage struct {
	blocks         [][]byte
	original, cost int
	thumb          *entry
}

func compactDIB(data []byte, size pt) *coldImage { return compactFor(data, size, false) }
func packThreshold(lean bool) int {
	if lean {
		return coldThreshold / 3
	}
	return coldThreshold
}
func compactFor(data []byte, size pt, lean bool) *coldImage {
	w, h := size.X, size.Y
	if len(data) < packThreshold(lean) || !allowedPixels(w, h) || len(data) != 40+h*((3*w+3)&^3) {
		return nil
	}
	scratch := make([]byte, snappy.MaxEncodedLen(coldBlock))
	// Avoid compressing photos and noise when three distant blocks are large.
	sum := 0
	for _, i := range [...]int{len(data) / 6, len(data) / 2, min(len(data)-coldBlock, len(data)*5/6)} {
		sum += len(snappy.Encode(scratch, data[i:i+coldBlock]))
	}
	if sum > coldBlock*3*82/100 {
		return nil
	}
	scale := max(1, (w+359)/360, (h+259)/260)
	if lean {
		scale = max(scale, (w+179)/180, (h+129)/130)
	}
	tw, th := max(1, w/scale), max(1, h/scale)
	stride := (tw*3 + 3) &^ 3
	count := (len(data) + coldBlock - 1) / coldBlock
	cost := 40 + stride*th + 24*count
	limit := len(data) * 3 / 4
	c := &coldImage{blocks: make([][]byte, 0, count), original: len(data)}
	for b := data; len(b) > 0; {
		n := min(coldBlock, len(b))
		enc := snappy.Encode(scratch, b[:n])
		cost += len(enc)
		if cost >= limit {
			return nil
		}
		out := make([]byte, len(enc))
		copy(out, enc)
		c.blocks = append(c.blocks, out)
		b = b[n:]
	}
	dib, _ := packedDIB(tw, th)
	for y := 0; y < th; y++ {
		row := data[40+(y*h/th)*((w*3+3)&^3):]
		for x := 0; x < tw; x++ {
			j := 40 + y*stride + x*3
			copy(dib[j:j+3], row[(x*w/tw)*3:])
		}
	}
	c.thumb = &entry{}
	c.thumb.installImage(dib, tw, th)
	c.cost = cost
	return c
}
func (c *coldImage) inflate(dst []byte) bool {
	if c == nil || len(dst) != c.original {
		return false
	}
	for _, b := range c.blocks {
		n := min(coldBlock, len(dst))
		if k, err := snappy.DecodedLen(b); err != nil || n == 0 || k != n {
			return false
		}
		if _, err := snappy.Decode(dst[:n], b); err != nil {
			return false
		}
		dst = dst[n:]
	}
	return len(dst) == 0
}
func (c *coldImage) matches(raw []byte) bool {
	if c.original != len(raw) {
		return false
	}
	tmp := make([]byte, coldBlock)
	for _, b := range c.blocks {
		n := min(len(raw), coldBlock)
		if k, err := snappy.DecodedLen(b); err != nil || k != n {
			return false
		}
		plain, err := snappy.Decode(tmp[:n], b)
		if err != nil || !bytes.Equal(plain, raw[:n]) {
			return false
		}
		raw = raw[n:]
	}
	return len(raw) == 0
}

// Keep the nominal capacity based on uncompressed bytes. Memory reductions
// should not silently change which items are retained or evicted.
func (e *entry) samePhoto(other *entry) bool {
	if e.cold == nil && other.cold == nil {
		return bytes.Equal(e.dib, other.dib)
	}
	if e.cold == nil {
		return other.cold.matches(e.dib)
	}
	if other.cold == nil {
		return e.cold.matches(other.dib)
	}
	if e.cold == other.cold {
		return true
	}
	if len(e.cold.blocks) != len(other.cold.blocks) {
		return false
	}
	for i, v := range e.cold.blocks {
		if !bytes.Equal(v, other.cold.blocks[i]) {
			return false
		}
	}
	return true
}
func (e *entry) unpacked() *entry {
	if e == nil || e.cold == nil {
		return e
	}
	x := *e
	x.dib = make([]byte, e.cold.original)
	if !e.cold.inflate(x.dib) {
		return nil
	}
	x.cold = nil
	return &x
}
func (e *entry) miniature() *entry {
	if e.cold != nil {
		return e.cold.thumb
	}
	return e
}
func (h *history) toPack() *entry { return h.nextPack(false) }
func (h *history) nextPack(lean bool) *entry {
	first := true
	for _, e := range h.items {
		if e.kind != imageKind {
			continue
		}
		if first {
			first = false
			continue
		}
		if e.cold == nil && !e.tried && len(e.dib) >= packThreshold(lean) {
			return e
		}
	}
	return nil
}
func (h *history) finishPack(src *entry, c *coldImage) bool {
	first := true
	for i, old := range h.items {
		if old.kind != imageKind {
			continue
		}
		if first {
			first = false
			if src == old {
				return false
			}
		}
		if src != old {
			continue
		}
		if c == nil {
			old.tried = true
			return false
		}
		// Clone on the UI thread. OCR, export, and desktop pins can still be
		// reading the original snapshot even after the history no longer needs it.
		v := *old
		v.cold = c
		v.dib = nil
		v.tried = true
		h.items[i] = &v
		return true
	}
	return false
}

// Sequential row access for OCR and PNG export. Keep a single block and one
// scanline, even when a padded row spans multiple compression blocks.
type packedRows struct {
	c           *coldImage
	id          int
	cache, line []byte
}

func newPackedRows(c *coldImage, stride int) *packedRows {
	return &packedRows{c: c, id: -1, cache: make([]byte, coldBlock), line: make([]byte, stride)}
}
func (r *packedRows) row(y int) []byte {
	left := r.line
	off := 40 + y*len(left)
	if y < 0 || off+len(left) > r.c.original {
		return nil
	}
	for len(left) > 0 {
		id, start := off/coldBlock, off%coldBlock
		if id >= len(r.c.blocks) {
			return nil
		}
		if r.id != id {
			data := r.c.blocks[id]
			size, err := snappy.DecodedLen(data)
			if err != nil || size != min(coldBlock, r.c.original-id*coldBlock) {
				return nil
			}
			part, err := snappy.Decode(r.cache[:size], data)
			if err != nil {
				return nil
			}
			r.cache = part
			r.id = id
		}
		if start >= len(r.cache) {
			return nil
		}
		k := copy(left, r.cache[start:])
		off += k
		left = left[k:]
	}
	return r.line
}
