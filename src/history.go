package main

import (
	"encoding/binary"
	"fmt"
	"hash/maphash"
	"image"
	"path/filepath"
	"strings"
	"time"
	"unicode/utf8"
)

const (
	textKind        = 1
	imageKind       = 2
	fileKind        = 3
	favKind         = 4
	linkKind        = 5
	colorKind       = 6
	maxItems        = 100
	maxHistoryBytes = 96 << 20
	maxPixels       = 16 << 20
	maxTextBytes    = 1 << 20
)

type entry struct {
	cold       *coldImage
	tried      bool
	recognized string // explicit OCR only, kept with this image in RAM
	kind       int
	text       string // one full path per line for CF_HDROP
	pic        *image.RGBA
	when       time.Time
	pinned     bool
	chars      int
	id         uint64
	prepared   bool
	search     string
	hints      *textHints
	caption    string
	dib        []byte
	size       pt
}

var identitySeed = maphash.MakeSeed()

func (e *entry) stamp() {
	if e.prepared {
		return
	}
	if e.kind == imageKind {
		if e.dib == nil && e.pic != nil {
			e.prepareImage(e.pic, e.pic.Rect, false)
		}
		e.id = maphash.Bytes(identitySeed, e.dib)
	} else {
		e.id = maphash.String(identitySeed, e.text)
		e.chars = utf8.RuneCountInString(e.text)
		if len(e.text) <= 8192 {
			e.search = strings.ToLower(e.text)
		}
	}
	e.caption = e.title()
	e.prepared = true
}
func (e *entry) same(old *entry) bool {
	return e.kind == old.kind && e.id == old.id && e.text == old.text && e.samePhoto(old)
}
func (e *entry) bytes() int {
	if e.cold != nil {
		return e.cold.original + len(e.recognized)
	}
	if e.dib != nil {
		return len(e.dib) + len(e.recognized)
	}
	if e.pic != nil {
		return len(e.pic.Pix)
	}
	return len(e.text)
}
func (e *entry) title() string {
	if e.prepared {
		return e.caption
	}
	switch e.kind {
	case imageKind:
		return fmt.Sprintf("图片  ·  %d × %d", e.size.X, e.size.Y)
	case fileKind:
		first, _, many := strings.Cut(e.text, "\n")
		name := filepath.Base(strings.ReplaceAll(first, "\\", "/"))
		if many {
			return fmt.Sprintf("%s 等 %d 项", name, strings.Count(e.text, "\n")+1)
		}
		return name
	}
	s := e.text
	if len(s) > 850 {
		s = s[:850]
		for !utf8.ValidString(s) {
			s = s[:len(s)-1]
		}
	}
	return strings.Join(strings.Fields(s), " ")
}
func (e *entry) detail(now time.Time) string {
	var meta string
	switch e.kind {
	case imageKind:
		meta = fmt.Sprintf("%.1f MiB", float64(e.bytes())/(1<<20))
	case fileKind:
		meta = "文件"
	case textKind:
		switch {
		case e.isSwatch():
			meta = "色值"
		case e.isLink():
			meta = "链接"
		default:
			meta = fmt.Sprintf("文本  ·  %d 字符", e.chars)
		}
	}
	d := now.Sub(e.when)
	at := e.when.Format("01/02 15:04")
	if d < time.Minute {
		at = "刚刚"
	} else if d < time.Hour {
		at = fmt.Sprintf("%d 分钟前", int(d.Minutes()))
	} else if d < 24*time.Hour {
		at = e.when.Format("15:04")
	}
	return at + "     " + meta
}

type history struct {
	items []*entry
	used  int
}

func (h *history) remove(i int) {
	h.used -= h.items[i].bytes()
	h.items = append(h.items[:i], h.items[i+1:]...)
	h.items[:len(h.items)+1][len(h.items)] = nil
}

// Never sacrifice pinned clips if the new clip cannot fit.
func (h *history) add(e *entry) bool {
	if e == nil || (e.pic == nil && e.dib == nil && e.cold == nil && strings.TrimSpace(e.text) == "") {
		return false
	}
	e.stamp()
	for i, old := range h.items {
		if e.same(old) {
			e.pinned = old.pinned
			if e.recognized == "" {
				e.recognized = old.recognized
				e.hints = old.hints
				e.caption = old.caption
			}
			h.remove(i)
			break
		}
	}
	space, count := e.bytes(), 1
	for _, old := range h.items {
		if old.pinned {
			space += old.bytes()
			count++
		}
	}
	if space > maxHistoryBytes || count > maxItems {
		return false
	}
	for i := len(h.items) - 1; i >= 0 && (h.used+e.bytes() > maxHistoryBytes || len(h.items) >= maxItems); i-- {
		if !h.items[i].pinned {
			h.remove(i)
		}
	}
	e.when = time.Now()
	h.items = append(h.items, nil)
	copy(h.items[1:], h.items)
	h.items[0] = e
	h.used += e.bytes()
	return true
}
func (e *entry) isLink() bool {
	return e.kind == textKind && (len(e.text) >= 8 && strings.EqualFold(e.text[:8], "https://") || len(e.text) >= 7 && strings.EqualFold(e.text[:7], "http://"))
}
func (e *entry) isSwatch() bool {
	return e.kind == textKind && len(e.text) == 7 && e.text[0] == '#' && isColor(e.text)
}

// Never create a new history record just because OCR finished. Limit the
// result per image and charge it to the same budget as the original DIB.
func (h *history) indexText(source *entry, body string) bool {
	if source == nil || source.kind != imageKind || len(body) > 64<<10 || strings.TrimSpace(body) == "" {
		return false
	}
	for _, e := range h.items {
		if e == source || source.prepared && e.same(source) {
			delta := len(body) - len(e.recognized)
			if h.used+delta > maxHistoryBytes {
				return false
			}
			h.used += delta
			e.recognized = strings.Clone(body)
			e.hints = nil
			e.caption = (&entry{text: e.recognized}).title()
			return true
		}
	}
	return false
}
func (h *history) clearUnpinned() {
	for i := len(h.items) - 1; i >= 0; i-- {
		if !h.items[i].pinned {
			h.remove(i)
		}
	}
}
func (h *history) filter(kind int, q string) []int { return h.filterInto(nil, kind, q) }
func (h *history) filterInto(rows []int, kind int, q string) []int {
	q = strings.ToLower(strings.TrimSpace(q))
	if cap(rows) < len(h.items) {
		rows = make([]int, 0, len(h.items))
	} else {
		rows = rows[:0]
	}
	for _, p := range []bool{true, false} {
		for i, e := range h.items {
			if e.pinned != p || !(kind == 0 || kind == e.kind || kind == favKind && p || kind == linkKind && e.isLink() || kind == colorKind && e.isSwatch()) {
				continue
			}
			if q != "" {
				candidate := e.search
				if e.kind == imageKind {
					if e.recognized != "" && e.matchesText(e.recognized, q) {
						rows = append(rows, i)
						continue
					}
					candidate = fmt.Sprintf("图片  ·  %d × %d", e.size.X, e.size.Y)
				}
				if candidate != "" {
					if !strings.Contains(candidate, q) {
						continue
					}
				} else if !e.matchesText(e.text, q) {
					continue
				}
			}
			rows = append(rows, i)
		}
	}
	return rows
}

func dropBytes(paths string) []byte {
	b := make([]byte, 20, 22+wideLen(paths))
	binary.LittleEndian.PutUint32(b, 20)
	binary.LittleEndian.PutUint32(b[16:], 1)
	for {
		s, rest, more := strings.Cut(paths, "\n")
		b = appendWide(b, s)
		if !more {
			break
		}
		paths = rest
	}
	return append(b, 0, 0)
}
func allowedPixels(w, h int) bool {
	return w > 0 && h > 0 && w <= 65536 && h <= 65536 && w <= maxPixels/h
}

// Clipboard DIBs may be untrusted. Validate all offsets, masks, row strides
// and multiplication bounds before allocating or slicing.
type bitmapLayout struct {
	w, h, bits, start, stride int
	up                        bool
}

func inspectDIB(b []byte) *bitmapLayout {
	if len(b) < 40 {
		return nil
	}
	get := func(off int) uint32 { return binary.LittleEndian.Uint32(b[off:]) }
	header := int(get(0))
	if (header != 40 && header != 52 && header != 56 && header != 108 && header != 124) || header > len(b) {
		return nil
	}
	w, h := int(int32(get(4))), int(int32(get(8)))
	up := h < 0
	if up {
		h = -h
	}
	if !allowedPixels(w, h) || binary.LittleEndian.Uint16(b[12:]) != 1 {
		return nil
	}
	bits := int(binary.LittleEndian.Uint16(b[14:]))
	if bits != 24 && bits != 32 {
		return nil
	}
	start := header
	switch get(16) {
	case 0:
	case 3:
		if bits != 32 || len(b) < 52 || get(40) != 0xff0000 || get(44) != 0xff00 || get(48) != 0xff {
			return nil
		}
		if header == 40 {
			start += 12
		}
	default:
		return nil
	}
	if get(32) > 256 {
		return nil
	}
	start += int(get(32)) * 4
	stride := (w*bits/8 + 3) &^ 3
	if start > len(b) || h > (len(b)-start)/stride {
		return nil
	}
	return &bitmapLayout{w, h, bits, start, stride, up}
}
func decodeDIB(b []byte) *image.RGBA {
	l := inspectDIB(b)
	if l == nil {
		return nil
	}
	w, h, bits, start, stride, up := l.w, l.h, l.bits, l.start, l.stride, l.up
	dst := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		sy := h - y - 1
		if up {
			sy = y
		}
		src := b[start+sy*stride:][:stride]
		row := dst.Pix[dst.Stride*y:][:w*4]
		if bits == 32 {
			swapRB(row, src)
			continue
		}
		for x := 0; x < w; x++ {
			i, j := x*3, x*4
			row[j], row[j+1], row[j+2], row[j+3] = src[i+2], src[i+1], src[i], 255
		}
	}
	return dst
}
func encodeDIB(img *image.RGBA) []byte {
	w, h := img.Rect.Dx(), img.Rect.Dy()
	b := make([]byte, 40+w*h*4)
	put := func(i, n int) { binary.LittleEndian.PutUint32(b[i:], uint32(n)) }
	put(0, 40)
	put(4, w)
	put(8, h)
	put(12, 32<<16|1)
	put(20, w*h*4)
	for y := 0; y < h; y++ {
		off := img.PixOffset(img.Rect.Min.X, img.Rect.Min.Y+y)
		row := img.Pix[off:][:w*4]
		dst := b[40+(h-y-1)*w*4:][:w*4]
		swapRB(dst, row)
	}
	return b
}
