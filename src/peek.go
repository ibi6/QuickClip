package main

import (
	"fmt"
	"math"
	"strconv"
	"strings"
)

const peekW, peekH = 368, 302

// Avoid covering the list on smaller work areas. A deliberate F3 press may
// use a centred card when neither side has enough horizontal space.
func placePeek(work, panel rect, k float64, row int, manual bool) (rect, float64) {
	gap := max(4, int(10*k))
	l, r := panel.Min.X-work.Min.X-gap, work.Max.X-panel.Max.X-gap
	scale := min(k, float64(max(l, r)-3)/peekW, float64(work.Dy()-6)/peekH)
	inside := scale < max(0.68, k*.65)
	if inside {
		if !manual {
			return rect{}, 0
		}
		scale = min(k, float64(work.Dx()-6)/peekW, float64(work.Dy()-6)/peekH)
	}
	if scale <= 0 {
		return rect{}, 0
	}
	w, h := int(math.Round(peekW*scale)), int(math.Round(peekH*scale))
	x := panel.Max.X + gap
	if l > r {
		x = panel.Min.X - gap - w
	}
	y := panel.Min.Y + int(k*float64(listTop+rowH*row+rowH/2)) - h/2
	if inside {
		x = (panel.Max.X + panel.Min.X - w) / 2
		y = (panel.Max.Y + panel.Min.Y - h) / 2
	}
	x = clamp(x, work.Min.X+3, work.Max.X-w-3)
	y = clamp(y, work.Min.Y+3, work.Max.Y-h-3)
	return box(x, y, x+w, y+h), scale
}

// Stop before the rest of a long clip, including runs of control characters.
func peekLines(s string) []string {
	var lines []string
	var buf strings.Builder
	n := 0
	flush := func() { lines = append(lines, buf.String()); buf.Reset(); n = 0 }
	for i, ch := range s {
		if i >= 4096 || len(lines) >= 8 {
			if len(lines) < 8 {
				flush()
			}
			lines[len(lines)-1] += "…"
			return lines
		}
		if ch == '\n' {
			flush()
			continue
		}
		if ch == '\r' {
			continue
		}
		if ch == '\t' {
			ch = ' '
		}
		if ch < ' ' {
			continue
		}
		step := 2
		if ch < 128 {
			step = 1
		}
		if n+step > 39 {
			flush()
			if len(lines) == 8 {
				lines[7] += "…"
				return lines
			}
		}
		n += step
		buf.WriteRune(ch)
	}
	if buf.Len() > 0 {
		flush()
	}
	return lines
}

func previewCard(e *entry, k float64) *canvas {
	c := newCanvas(peekW, peekH, k)
	c.frame(peekW, peekH)
	title, info, ic := "文本预览", fmt.Sprintf("%d 字符", e.chars), "text"
	switch {
	case e.kind == imageKind:
		title, info, ic = "图片预览", fmt.Sprintf("%d × %d", e.size.X, e.size.Y), "camera"
	case e.kind == fileKind:
		title, info, ic = "文件路径", fmt.Sprintf("%d 个文件", 1+strings.Count(e.text, "\n")), "copy"
	case e.isLink():
		title, ic = "链接预览", "link"
	case e.isSwatch():
		title, info, ic = "颜色预览", strings.ToUpper(e.text), "color"
	}
	c.icon(ic, 20, 18, 20, brand)
	c.text(48, 9, 150, 38, title, 16, true, ink, 0)
	c.text(196, 9, 151, 38, info, 13, false, subtle, 2)
	c.fill(15, 55, 338, 232, 14, field)
	switch {
	case e.kind == imageKind:
		c.thumb(e, 22, 62, 324, 218)
	case e.isSwatch():
		v, _ := strconv.ParseUint(e.text[1:], 16, 32)
		c.fill(23, 63, 322, 168, 11, uint32(v))
		c.text(28, 236, 312, 42, fmt.Sprintf("RGB     %d   /   %d   /   %d", v>>16, v>>8&255, v&255), 16, true, ink, 1)
	default:
		for i, line := range peekLines(e.text) {
			c.text(30, 66+i*26, 308, 26, line, 15, false, ink, 0)
		}
	}
	return c
}
