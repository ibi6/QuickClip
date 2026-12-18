package main

import "math"

const (
	toolShot = iota
	toolText
	toolLong
	toolPin
	toolColor
	toolRecord
	toolTeach
	toolBoard
	toolLibrary
	toolSpeech
	toolCount
)

type launchTile struct {
	title, note, glyph                  string
	lightIcon, darkIcon, chip, darkChip uint32
}

var tiles = [toolCount]launchTile{
	{},
	{"提取文字", "框选后自动识别", "ocr", 0x2773cb, 0x8abcff, 0xe4f1ff, 0x213952},
	{"滚动长截图", "向下滚动拼接", "long", 0x7250c4, 0xcab4ff, 0xf1ebff, 0x392e52},
	{"贴图置顶", "框选后悬浮显示", "pin", 0x007c72, 0x67e8d3, 0xd9f6ef, 0x164442},
	{"屏幕取色", "点击复制色值", "color", 0xb86a12, 0xffc079, 0xffefd6, 0x49372b},
	{"区域录屏", "Ctrl + Alt + R", "video", 0xcc345a, 0xff97ac, 0xffe8f0, 0x4a293b},
	{"教学录屏", "标记重点 · 自动剪辑", "lesson", 0x6553d0, 0xc4b6ff, 0xeeeaff, 0x372e59},
	{"演示画板", "Ctrl + Alt + D", "pen", 0x087f99, 0x7ed6ec, 0xe0f5fb, 0x193c4e},
	{"录屏目录", "查看已保存的视频", "folder", 0xbb6f0f, 0xffc681, 0xfff1d8, 0x493825},
	{"实时语音转文字", "边说边生成可编辑文字", "mic", 0x0b9b78, 0x72e0b9, 0xe4faf4, 0x1f493c},
}

func tileBounds(i int) rect {
	if i == 0 {
		return box(20, 66, 476, 174)
	}
	if i >= 5 {
		// The lower tools use a compact three-row layout so the voice tool stays
		// above the fixed footer of the panel.
		row := (i - 5) / 2
		x := 20 + 233*((i-5)%2)
		if i >= 9 {
			x = 20
		}
		y := 384 + 52*row
		return box(x, y, x+223, y+52)
	}
	x, y := 20+233*((i-1)%2), 216+72*((i-1)/2)
	if i >= 5 {
		y += 40
	}
	return box(x, y, x+223, y+64)
}
func toolHit(x, y int) (string, int) {
	if y >= 12 && y < 53 {
		switch {
		case x >= 266 && x < 387:
			return "history", 0
		case x >= 396 && x < 434:
			return "menu", 0
		case x >= 440 && x < 479:
			return "close", 0
		}
	}
	for i := 0; i < toolCount; i++ {
		if point(x, y).In(tileBounds(i)) {
			return "launch", i
		}
	}
	return "", 0
}
func nextTile(i, k int, shift bool) int {
	switch k {
	case 9:
		if shift {
			return (i + toolCount - 1) % toolCount
		}
		return (i + 1) % toolCount
	case 37:
		return max(0, i-1)
	case 39:
		return min(toolCount-1, i+1)
	case 38:
		return max(0, i-2)
	case 40:
		if i == 0 {
			return 1
		}
		return min(toolCount-1, i+2)
	}
	return i
}
func (c *canvas) viewfinder(x, y int) {
	// A small landscape made from scanlines, clipped inside the finder.
	c.fill(x-10, y+7, 114, 62, 10, 0x075d59)
	c.fill(x, y, 114, 62, 9, 0xaffeeb)
	c.fill(x+1, y+1, 112, 60, 8, 0x9ce4dc)
	c.fill(x+69, y+10, 22, 22, 11, 0xffe397)
	// Sample the horizon at device resolution, even on fractional-DPI displays.
	q := c.r(x, y, 114, 62)
	for sx := q.Min.X + 1; sx < q.Max.X-1; sx++ {
		f := (float64(sx-q.Min.X) + .5) / c.scale
		inset := math.Max(0, 8-math.Min(f, 114-f))
		last := q.Max.Y - 1 - int(c.scale*(8-math.Sqrt(64-inset*inset)))
		heights := [3]float64{28 + 8*math.Cos(f*.065) - 5*math.Sin(f*.135), 42 - 7*math.Cos(f*.054) + 5*math.Sin(f*.078), 53 - 6*math.Sin(f*.066)}
		for j, h := range heights {
			col := [3]uint32{0x55bdb0, 0x1f968c, 0x0b6f70}[j]
			top := float64(q.Min.Y) + h*c.scale
			a := int(top)
			if a < last {
				c.pixel(sx, a, col, 1-(top-float64(a)))
				if a+1 < last {
					c.solid(box(sx, a+1, sx+1, last), rgb(col))
				}
			}
		}
	}
	for _, side := range []int{-1, 1} {
		for _, dir := range []int{-1, 1} {
			px, py := float64(x+57+side*63), float64(y+31+dir*37)
			c.line(px, py, px-float64(side*13), py, 2.4, white)
			c.line(px, py, px, py-float64(dir*12), 2.4, white)
		}
	}
	c.fill(x+94, y+41, 32, 32, 16, 0x083b42)
	c.icon("pointer", x+101, y+48, 19, white)
}
func (p *panel) tile(c *canvas, i int) {
	b := tileBounds(i)
	x, y, w, h := b.Min.X, b.Min.Y, b.Dx(), b.Dy()
	active := p.tileSel == i
	c.fill(x, y, w, h, 0, bg)
	if i == 0 {
		color := uint32(0x095753)
		if active {
			color = 0x006d64
		}
		c.fill(x, y, w, h, 18, color)

		c.text(x+422, y+8, 20, 20, "1", 12, false, 0xbbebe2, 1)
		for _, origin := range []pt{point(x+230, y+55), point(x+406, y+38)} {
			for row := 0; row < 4; row++ {
				for col := 0; col < 3; col++ {
					c.fill(origin.X+col*8, origin.Y+row*8, 2, 2, 1, 0x439b8e)
				}
			}
		}
		c.viewfinder(x+281, y+23)
		c.text(x+23, y+14, 164, 38, "区域截图", 23, true, white, 0)
		c.icon("arrow", x+126, y+24, 19, 0x91f3d8)
		label := p.shotKey
		if label == "" {
			label = "Win + Shift + S"
		}
		c.fill(x+23, y+60, 135, 29, 9, 0x09514e)
		c.text(x+24, y+60, 133, 28, label, 14, true, 0xddfff5, 1)
		return
	}
	t := tiles[i]
	if i == toolRecord {
		if p.recKey != "" {
			t.note = p.recKey
		}
		if p.recording {
			t.title = "停止录屏"
			t.note = "结束并保存视频"
		}
	}
	if i == toolTeach && p.recording {
		t.title = "录屏进行中"
		t.note = "结束后可重新录制"
	}
	if i == toolBoard {
		if !p.boardKey {
			t.note = "画笔 · 白板 · 标注"
		}
		if p.boardOpen {
			t.title = "关闭画板"
		}
	}
	fg, back, border := ink, base, stroke
	if active {
		fg, back, border = brand, light, brand
	}
	c.fill(x, y, w, h, 14, border)
	c.fill(x+1, y+1, w-2, h-2, 13, back)
	c.fill(x+12, y+12, 40, 40, 12, tone(t.chip, t.darkChip))
	c.icon(t.glyph, x+20, y+20, 24, tone(t.lightIcon, t.darkIcon))
	c.text(x+64, y+8, 139, 25, t.title, 16, true, fg, 0)
	c.text(x+64, y+33, 151, 23, t.note, 12, false, muted, 0)
	c.text(x+189, y+8, 20, 20, string(rune('1'+i)), 12, false, muted, 1)
}
func (p *panel) toolsPage(k float64, dirty uint16) *canvas {
	if p.surface == nil || p.surface.scale != k {
		p.surface = newCanvas(panelW, panelH, k)
		dirty = 0
	}
	c := p.surface
	clear(c.labels)
	c.labels = c.labels[:0]
	if dirty == 0 {
		c.frame(panelW, panelH)
		c.logo(21, 15)
		c.text(66, 10, 172, 43, "工具箱", 22, true, ink, 0)
		back := field
		if p.hover == "history" {
			back = hoverFill
		}
		c.fill(266, 15, 121, 34, 11, back)
		c.icon("back", 277, 23, 18, subtle)
		c.text(301, 14, 50, 35, "剪贴板", 14, true, ink, 0)
		c.text(356, 15, 22, 34, "F4", 12, false, muted, 1)
		for i, ic := range []string{"menu", "close"} {
			x := 397 + 44*i
			if p.hover == ic {
				c.fill(x, 14, 36, 36, 10, field)
			}
			if ic == "menu" {
				ic = "tune"
			}
			c.icon(ic, x+8, 22, 20, subtle)
		}
		for i, t := range []string{"截图辅助", "录屏与演示"} {
			y := 180 + 184*i
			c.text(22, y, 178, 35, t, 14, true, subtle, 0)
		}
		c.fill(1, panelH-47, panelW-2, 46, 0, base)
		c.fill(1, panelH-47, panelW-2, 1, 0, stroke)
		if p.status != "" {
			c.text(22, 548, 446, 46, p.status, 13, false, subtle, 1)
		} else {
			c.keycap(22, 561, 44, "1 – 9")
			c.text(75, 548, 90, 46, "直接打开", 13, false, subtle, 0)
			c.keycap(196, 561, 40, "Tab")
			c.text(245, 548, 66, 46, "选择", 13, false, subtle, 0)
			c.keycap(344, 561, 45, "Esc")
			c.text(398, 548, 80, 46, "返回历史", 13, false, subtle, 0)
		}
	}
	for i := 0; i < toolCount; i++ {
		if dirty == 0 || dirty&(1<<i) != 0 {
			p.tile(c, i)
		}
	}
	return c
}
func (c *canvas) toolRegions(dirty uint16, visit func(rect)) {
	if dirty == 0 {
		visit(c.Rect)
		return
	}
	for i := 0; i < toolCount; i++ {
		if dirty&(1<<i) != 0 {
			b := tileBounds(i)
			visit(c.r(b.Min.X, b.Min.Y, b.Dx(), b.Dy()))
		}
	}
}
