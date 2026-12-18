package main

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"
)

// The order is independent of the filtered row numbers. Images contribute
// only text from an OCR result that the user already requested.
var separators = [...]string{"\r\n", " ", ""}
var separatorNames = [...]string{"换行", "空格", "连写"}

func (e *entry) fragment() string {
	if e == nil {
		return ""
	}
	switch e.kind {
	case textKind:
		return e.text
	case imageKind:
		return e.recognized
	}
	return ""
}
func (p *panel) clearBatch() {
	p.batch = nil
	p.separator = 0
}
func (p *panel) syncBatch() {
	if len(p.batch) == 0 {
		return
	}
	live := p.batch[:0]
	for _, old := range p.batch {
		for _, e := range p.hist.items {
			if e == old || e.id == old.id && e.kind == old.kind && e.fragment() == old.fragment() {
				live = append(live, e)
				break
			}
		}
	}
	clear(p.batch[len(live):])
	p.batch = live
	if len(live) == 0 {
		p.clearBatch()
	}
}
func (p *panel) togglePart(e *entry) bool {
	if e.fragment() == "" {
		return false
	}
	if i := slices.Index(p.batch, e); i >= 0 {
		p.batch = slices.Delete(p.batch, i, i+1)
		if len(p.batch) == 0 {
			p.clearBatch()
		}
	} else {
		p.batch = append(p.batch, e)
	}
	return true
}

// Write each selection directly into the final UTF-16 payload, without
// retaining a second, potentially megabyte-sized UTF-8 concatenation.
func (p *panel) batchWide() []byte {
	if len(p.batch) == 0 {
		return nil
	}
	sep := separators[p.separator]
	n := 2 + 2*(len(p.batch)-1)*len(sep)
	for _, e := range p.batch {
		s := e.fragment()
		if s == "" || strings.IndexByte(s, 0) >= 0 {
			return nil
		}
		n += wideLen(s) - 2
		if n > maxTextBytes {
			return nil
		}
	}
	dst := make([]byte, 0, n)
	for i, e := range p.batch {
		if i > 0 {
			dst = appendWidePart(dst, sep)
		}
		dst = appendWidePart(dst, e.fragment())
		if len(dst) > n-2 {
			return nil
		}
	}
	if len(dst) != n-2 {
		return nil
	}
	return append(dst, 0, 0)
}
func (p *panel) shiftPart(step int) bool {
	i := slices.Index(p.batch, p.current())
	j := i + step
	if i < 0 || j < 0 || j >= len(p.batch) {
		return false
	}
	p.batch[i], p.batch[j] = p.batch[j], p.batch[i]
	return true
}

// Keep previews bounded even when the result exceeds the clipboard limit.
func (p *panel) excerpt() string {
	const limit = 4096
	var b strings.Builder
	for i, e := range p.batch {
		sep := ""
		if i > 0 {
			sep = separators[p.separator]
		}
		for _, s := range [...]string{sep, e.fragment()} {
			if remaining := limit - b.Len(); len(s) > remaining {
				for remaining > 0 && !utf8.RuneStart(s[remaining]) {
					remaining--
				}
				b.WriteString(s[:remaining])
				b.WriteString("…")
				return b.String()
			}
			b.WriteString(s)
		}
	}
	return b.String()
}
func (p *panel) batchCard(k float64) *canvas {
	c := newCanvas(peekW, peekH, k)
	c.frame(peekW, peekH)
	c.fill(17, 13, 31, 31, 10, light)
	c.icon("copy", 23, 19, 19, brand)
	c.text(57, 9, 130, 38, "合并预览", 16, true, ink, 0)
	info := fmt.Sprintf("%d 条  ·  %s", len(p.batch), separatorNames[p.separator])
	c.text(192, 9, 154, 38, info, 13, true, brand, 2)
	c.fill(15, 56, 338, 185, 13, field)
	lines := peekLines(p.excerpt())
	if len(lines) > 7 {
		lines = lines[:7]
		lines[6] += "…"
	}
	for i, line := range lines {
		c.text(28, 64+i*24, 312, 24, line, 14, false, ink, 0)
	}
	c.keycap(18, 259, 83, "Ctrl + ↑ / ↓")
	c.text(108, 247, 116, 45, "调整当前项顺序", 12, false, subtle, 0)
	c.keycap(240, 259, 49, "Enter")
	c.text(296, 247, 57, 45, "粘贴", 12, true, brand, 0)
	return c
}

func (p *panel) batchHit(x, y int) (string, int) {
	if y < panelH-40 || y >= panelH-7 {
		return "", 0
	}
	switch {
	case x >= 11 && x < 100:
		return "batchPeek", 0
	case x >= 105 && x < 276 && p.status == "":
		return "separator", (x - 105) / 57
	case x >= 289 && x < 343:
		return "batchCopy", 0
	case x >= 349 && x < 435:
		return "batchPaste", 0
	case x >= 444 && x < 477:
		return "batchCancel", 0
	}
	return "", 0
}
func (p *panel) batchFooter(c *canvas, y int) {
	if p.hover == "batchPeek" {
		c.fill(11, y+7, 88, 32, 10, hoverFill)
	}
	c.text(11, y, 88, 46, fmt.Sprintf("预览 · %d", len(p.batch)), 14, true, brand, 1)
	if p.status != "" {
		c.text(103, y, 180, 46, p.status, 12, false, subtle, 0)
	} else {
		c.fill(105, y+7, 171, 32, 11, field)
		for i, s := range separatorNames {
			fg := subtle
			x := 105 + 57*i
			if i == p.separator {
				c.fill(x+2, y+9, 53, 28, 9, bg)
				fg = brand
			}
			c.text(x, y, 57, 46, s, 13, i == p.separator, fg, 1)
		}
	}
	c.fill(289, y+7, 54, 32, 10, hoverFill)
	c.text(289, y, 54, 46, "复制", 13, true, brand, 1)
	c.fill(349, y+7, 86, 32, 10, accent)
	c.text(349, y, 86, 46, "合并粘贴", 13, true, white, 1)
	if p.hover == "batchCancel" {
		c.fill(444, y+7, 33, 32, 10, field)
	}
	c.icon("close", 452, y+15, 17, subtle)
}
func (p *panel) orderBadge(c *canvas, e *entry, y int) {
	i := slices.Index(p.batch, e)
	if i < 0 {
		if e.fragment() != "" {
			c.fill(436, y+26, 24, 24, 12, stroke)
			c.fill(438, y+28, 20, 20, 10, bg)
		}
		return
	}
	c.fill(434, y+24, 28, 28, 14, accent)
	c.text(434, y+23, 28, 29, strconv.Itoa(i+1), 12, true, white, 1)
}
