package main

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"math/bits"
	"time"
)

// A normalised row signature covers one of three independent regions. Large
// flat backgrounds deliberately do not vote. Comparing lanes lets a blinking
// caret, hover highlight or a moving scrollbar invalidate just one lane.
type rowPrint [3]uint64

func rowPrints(dst []rowPrint, pix []byte, w, h int) {
	type span struct{ left, right, step int }
	var lanes [3]span
	for part := 0; part < 3; part++ {
		start, end := w*(part*30+4)/100, w*(part*30+34)/100
		lanes[part] = span{4 * start, 4 * end, 4 * max(1, (end-start+79)/80)}
	}
	const mask = 0xf8f8f8
	const prime = 1099511628211
	for y := 0; y < h; y++ {
		row := pix[y*w*4 : (y+1)*w*4]
		for part, l := range lanes {
			if l.right <= l.left {
				dst[y][part] = 0
				continue
			}
			first := binary.LittleEndian.Uint32(row[l.left:]) & mask
			x := l.left
			var changed uint32
			var hash uint64 = 14695981039346656037
			// Fold each pair of samples in a single 64-bit multiply. OR-ing
			// differences preserves the flat-row rule without a per-pixel branch.
			for ; x+l.step < l.right; x += 2 * l.step {
				a := binary.LittleEndian.Uint32(row[x:]) & mask
				b := binary.LittleEndian.Uint32(row[x+l.step:]) & mask
				changed |= (a ^ first) | (b ^ first)
				hash = (hash ^ uint64(a) ^ (uint64(b) << 32)) * prime
			}
			if x < l.right {
				v := binary.LittleEndian.Uint32(row[x:]) & mask
				changed |= v ^ first
				hash = (hash ^ uint64(v)) * prime
			}
			if changed == 0 {
				hash = 0
			}
			dst[y][part] = hash
		}
	}
}

// A positive tag is a unique source row + 1. A negative tag marks a
// duplicate. Keep keys in last, not in a second allocation.
func rowSlot(index []int32, rows []rowPrint, lane int, k uint64) int {
	mask := len(index) - 1
	s := int(k^(k>>32)^(k>>17)) & mask
	for {
		t := index[s]
		if t == 0 {
			return s
		}
		if t < 0 {
			t = -t
		}
		if rows[t-1][lane] == k {
			return s
		}
		s = (s + 1) & mask
	}
}

type scrollMatcher struct {
	last, next []rowPrint
	index      []int32
	vote       []int
}

func (m *scrollMatcher) init(p []byte, w, h int) {
	m.last = make([]rowPrint, h)
	m.next = make([]rowPrint, h)
	m.index = make([]int32, 1<<bits.Len(uint(2*h)))
	m.vote = make([]int, h)
	rowPrints(m.last, p, w, h)
}

// Estimate a vertical offset from unique, textured rows. Require a strong
// consensus from the overlap and reject repeated or conflicting candidates.
func (m *scrollMatcher) shift(p []byte, w, h int) (delta int, flat bool) {
	rowPrints(m.next, p, w, h)
	if unchanged(m.next, m.last) {
		return 0, true
	}
	clear(m.vote)
	changed := 0
	for lane := 0; lane < 3; lane++ {
		clear(m.index)
		for y, r := range m.last {
			k := r[lane]
			if k == 0 {
				continue
			}
			slot := rowSlot(m.index, m.last, lane, k)
			if m.index[slot] == 0 {
				m.index[slot] = int32(y + 1)
			} else {
				m.index[slot] = -int32(y + 1)
			}
		}
		for y, r := range m.next {
			k := r[lane]
			if k == m.last[y][lane] {
				continue
			}
			changed++
			if k == 0 {
				continue
			}
			pos := int(m.index[rowSlot(m.index, m.last, lane, k)]) - 1
			if pos > y {
				m.vote[pos-y]++
			}
		}
	}
	if changed < 5 {
		return 0, true
	}
	first, second := 0, 0
	for d, n := range m.vote {
		if d == 0 || h-d < max(36, h/6) {
			continue
		}
		if n > first {
			second, first, delta = first, n, d
		} else if n > second {
			second = n
		}
	}
	if first < 6 || second*2 >= first {
		return 0, false
	}
	hits, bad := 0, 0
	lo, hi := h, 0
	for y := 0; y < h-delta; y++ {
		a, b := m.last[y+delta], m.next[y]
		same, diff := false, false
		for lane, k := range b {
			if k == m.last[y][lane] {
				continue
			}
			if k != 0 && k == a[lane] {
				same = true
			} else if k != 0 || a[lane] != 0 {
				diff = true
			}
		}
		if same {
			hits++
			lo = min(lo, y)
			hi = max(hi, y)
		} else if diff {
			bad++
		}
	}
	if hits < 5 || hi-lo < min(16, (h-delta)/5) || hits*2 < bad*3 {
		return 0, false
	}
	return delta, false
}

const (
	noMove = iota
	appendedPage
	uncertain
	scrollLimit
)

type scrollPage struct {
	width, height, skip, total, stride int
	matcher                            scrollMatcher
	last                               []byte
	joins                              int
	strips                             []scrollStrip
	work, encoded                      []byte
}

func (s *scrollPage) init(raw []byte, w, h int) {
	s.initRows(raw, w, h, w*4)
}
func (s *scrollPage) initRows(raw []byte, w, h, stride int) {
	*s = scrollPage{width: w, height: h, total: h, stride: (3*w + 3) &^ 3, last: make([]byte, 4*w*h)}
	for y := 0; y < h; y++ {
		copy(s.last[y*4*w:], raw[y*stride:y*stride+4*w])
	}
	s.matcher.init(s.last, w, h)
}
func (s *scrollPage) feed(raw []byte) int {
	w, h := s.width, s.height
	if len(raw) != len(s.last) {
		return uncertain
	}
	if bytes.Equal(raw, s.last) {
		return noMove
	}
	d, flat := s.matcher.shift(raw, w, h)
	if d == 0 {
		if flat {
			return noMove
		}
		return uncertain
	}
	if w*(s.total+d) > maxPixels || s.total+d > 65535 || s.joins >= 600 {
		return scrollLimit
	}
	// Retain the upper half of the overlap, leaving any fixed footer for the
	// final viewport only. Store just committed BGR rows with DIB padding.
	end := (h + d) / 2
	start := end - d
	if end <= s.skip {
		return uncertain
	}
	s.commit(s.skip, end)
	s.joins++
	s.skip = start
	s.total += d
	copy(s.last, raw)
	s.matcher.last, s.matcher.next = s.matcher.next, s.matcher.last
	return appendedPage
}
func scrollPosition(r, work rect, size pt) (pt, bool) {
	c := controlPosition(r, work, size.X, size.Y)
	if !(rect{Min: c, Max: c.Add(size)}).Overlaps(r) {
		return c, true
	}
	for _, x := range []int{work.Min.X + 1, work.Max.X - size.X - 1} {
		for _, y := range []int{work.Min.Y + 1, work.Max.Y - size.Y - 1} {
			b := rect{Min: point(x, y), Max: point(x+size.X, y+size.Y)}
			if b.In(work) && !b.Overlaps(r) {
				return b.Min, true
			}
		}
	}
	return pt{}, false
}

const scrollW, scrollH = 460, 58
const scrollIdle = 3 * time.Minute

func scrollHUD(k float64, w, h, pages int, status string, paused bool) *canvas {
	c := newCanvas(scrollW, scrollH, k)
	c.frame(scrollW, scrollH)
	c.icon("long", 15, 17, 24, brand)
	c.text(50, 4, 202, 25, fmt.Sprintf("长截图    %d × %d", w, h), 15, true, ink, 0)
	if status == "" {
		status = "向下滚动，保留部分重叠"
		if pages > 1 {
			status = fmt.Sprintf("已拼接 %d 次  ·  继续滚动", pages-1)
		}
	}
	col := subtle
	if paused {
		col = rose
	}
	c.text(50, 28, 202, 22, status, 12, false, col, 0)
	text := "暂停"
	if paused {
		text = "继续"
	}
	c.fill(250, 11, 53, 36, 9, field)
	c.text(250, 10, 53, 37, text, 13, true, subtle, 1)
	c.fill(309, 11, 51, 36, 9, light)
	c.text(309, 10, 51, 37, "保存", 13, true, brand, 1)
	c.fill(366, 11, 51, 36, 9, accent)
	c.text(366, 10, 51, 37, "复制", 13, true, white, 1)
	c.icon("close", 427, 19, 20, subtle)
	return c
}

func unchanged(a, b []rowPrint) bool {
	for i, v := range a {
		if b[i] != v {
			return false
		}
	}
	return true
}
