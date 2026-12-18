package main

import "fmt"

var swatches = []uint32{0xff434f, 0x1988ff, 0x00bb89, 0xffba18, 0x202331, 0xffffff}

const barW = 642
const barH = 56

var toolOrder = [...]int{0, 1, 2, 3, 4, 5, 6, 11, 7, 22, 8}
var toolNames = [...]string{"move", "arrow", "box", "pen", "mosaic", "color", "undo", "save", "close", "check", "ocr", "pin"}
var recCells = [...]struct{ x, y, w, id int }{
	{10, 10, 74, 12}, {96, 10, 86, 18}, {182, 10, 108, 19}, {312, 10, 81, 15}, {401, 10, 70, 16}, {484, 10, 108, 17}, {601, 10, 32, 8},
	{13, 59, 137, 20}, {158, 59, 143, 13}, {309, 59, 143, 14}, {460, 59, 169, 21},
}

func barHeight(record bool) int {
	if record {
		return 108
	}
	return barH
}

func toolbar(s *snip, k float64, hover int) *canvas { return renderToolbar(s, k, hover, nil) }
func renderToolbar(s *snip, k float64, hover int, c *canvas) *canvas {
	height := barHeight(s.movie)
	if c == nil || c.scale != k || c.Rect.Dy() != c.n(height) {
		c = newCanvas(barW, height, k)
	} else {
		c.labels = c.labels[:0]
	}
	c.frame(barW, height)
	if s.movie {
		recordBar(s, c, hover)
		return c
	}
	for idx, id := range toolOrder {
		x := 8 + 33*idx
		v := subtle
		if id == s.tool {
			c.fill(x, 11, 33, 34, 9, light)
			v = brand
		} else if id == hover {
			c.fill(x, 11, 33, 34, 9, field)
			v = brand
		}
		if id == 5 {
			c.fill(x+6, 17, 22, 22, 11, stroke)
			c.fill(x+8, 19, 18, 18, 9, s.ink)
			continue
		}
		if id == 6 && len(s.marks) == 0 {
			v = tone(0xbfc2d0, 0x575870)
		}
		if id == 22 {
			c.icon("long", x+6, 18, 20, v)
		} else {
			c.icon(toolNames[id], x+7, 18, 20, v)
		}
	}
	c.fill(372, 16, 1, 24, 0, stroke)
	col := light
	if hover == 10 {
		col = hoverFill
	}
	c.fill(382, 10, 81, 36, 10, col)
	c.icon("ocr", 391, 18, 20, brand)
	c.text(415, 9, 46, 37, "提文字", 13, true, brand, 0)
	col = blush
	if hover == 12 {
		col = tone(0xffdce4, 0x5c3542)
	}
	c.fill(470, 10, 74, 36, 10, col)
	c.recordDot(481, 20, rose, col)
	c.text(505, 9, 39, 37, "录屏", 14, true, rose, 0)
	col = accent
	if hover == 9 {
		col = 0x006159
	}
	c.fill(551, 10, 81, 36, 10, col)
	c.icon("check", 562, 18, 19, white)
	c.text(589, 9, 40, 37, "复制", 14, true, white, 0)
	return c
}
func recordBar(s *snip, c *canvas, hover int) {
	o := s.lesson
	c.fill(95, 9, 196, 38, 11, field)
	c.fill(14, 51, 614, 1, 0, stroke)
	for _, cell := range recCells {
		x, y, w, id := cell.x, cell.y, cell.w, cell.id
		active := (id == 18 && !o.enabled) || (id == 19 && o.enabled)
		fill, col := field, subtle
		if id == 12 || id == 8 || id >= 13 && id <= 14 || id >= 20 {
			fill = bg
		}
		if active || id == 13 && s.sound || id == 14 && s.pointer || id == 20 && o.mic || id == 21 && o.gap > 0 {
			fill, col = light, brand
		}
		if hover == id {
			fill, col = hoverFill, brand
		}
		if active {
			fill, col = accent, white
		}
		if id == 17 {
			fill, col = 0xe13556, white
			if hover == id {
				fill = 0xc32d4e
			}
		}
		c.fill(x, y, w, 36, 10, fill)
		switch id {
		case 12:
			c.icon("back", x+7, y+8, 20, col)
			c.text(x+33, y-1, 39, 37, "截图", 14, false, col, 0)
		case 18:
			c.text(x, y-1, w, 37, "普通", 14, true, col, 1)
		case 19:
			c.icon("lesson", x+11, y+8, 20, col)
			c.text(x+38, y-1, 66, 37, "教学录屏", 14, true, col, 0)
		case 13, 14, 20, 21:
			var ic, label string
			switch id {
			case 13:
				ic, label = "silent", "系统声音  关"
				if s.sound {
					ic, label = "sound", "系统声音  开"
				}
			case 14:
				ic, label = "pointer", "隐藏鼠标"
				if s.pointer {
					label = []string{"显示鼠标", "点击高亮", "点击放大"}[o.effect]
				}
			case 20:
				ic, label = "mic", "麦克风  关"
				if o.mic {
					label = "麦克风  开"
				}
			case 21:
				ic, label = "cut", "自动剪辑  关"
				if o.gap > 0 {
					label = fmt.Sprintf("自动剪辑  %d 秒", o.gap)
				}
			}
			off := 15
			if id == 14 {
				off = 26
			}
			c.icon(ic, x+off, y+8, 20, col)
			c.text(x+off+28, y-1, w-off-30, 37, label, 14, true, col, 0)
		case 15:
			c.text(x, y-1, w, 37, fmt.Sprintf("%d FPS", s.fps), 14, true, col, 1)
		case 16:
			c.text(x, y-1, w, 37, "全屏", 14, false, col, 1)
		case 17:
			c.fill(x+14, y+13, 10, 10, 5, white)
			c.text(x+32, y-1, 70, 37, "开始录制", 14, true, col, 0)
		case 8:
			c.icon("close", x+7, y+9, 18, col)
		}
	}
}
func hitToolbar(k float64, origin, p pt, record bool) int {
	if p.X < origin.X || p.Y < origin.Y {
		return -1
	}
	x, y := int(float64(p.X-origin.X)/k), int(float64(p.Y-origin.Y)/k)
	if x >= barW || y >= barHeight(record) {
		return -1
	}
	if !record && (y < 6 || y >= 50) {
		return -2
	}
	if record {
		for _, cell := range recCells {
			if x >= cell.x && x < cell.x+cell.w && y >= cell.y && y < cell.y+36 {
				return cell.id
			}
		}
		return -2
	}
	switch {
	case x >= 8 && x < 371:
		return toolOrder[(x-8)/33]
	case x >= 382 && x < 463:
		return 10
	case x >= 470 && x < 544:
		return 12
	case x >= 551 && x < 632:
		return 9
	}
	return -2
}
func barHit(k float64, origin, p pt) int { return hitToolbar(k, origin, p, false) }
func barPosition(s *snip, k float64, screen rect) pt {
	r := s.selection
	w, h := int(barW*k+.5), int(float64(barHeight(s.movie))*k+.5)
	x, y := r.Max.X-w, r.Max.Y+10
	if y+h > screen.Max.Y-4 {
		y = r.Min.Y - h - 10
		if y < screen.Min.Y {
			y = r.Max.Y - h - 10
		}
	}
	maxX := max(screen.Min.X+2, screen.Max.X-w-2)
	maxY := max(screen.Min.Y+2, screen.Max.Y-h-2)
	return point(clamp(x, screen.Min.X+2, maxX), clamp(y, screen.Min.Y+2, maxY))
}
func shotLabel(s *snip, k float64, hover int, c *canvas) *canvas {
	t := fmt.Sprintf("选区  ·  %d × %d", s.selection.Dx(), s.selection.Dy())
	if s.movie {
		t = fmt.Sprintf("录屏区域  ·  %d × %d", s.selection.Dx(), s.selection.Dy())
	}
	w := 210
	empty := s.selection.Empty()
	if s.selection.Empty() {
		// The first frame of a capture used to look almost identical to a
		// dimmed desktop. Make the mode explicit and keep the instruction
		// short enough to remain readable on small and fractional-DPI screens.
		w = 560
		t = "截图模式  ·  拖动框选区域    Enter 复制    Esc 取消"
		if s.movie {
			t = "录屏模式  ·  拖动框选区域    Enter 开始    Esc 取消"
		}
		if !s.movie {
			switch s.quick {
			case toolText:
				t = "提取文字  ·  拖动框选文字区域，松开自动识别    Esc 取消"
			case toolLong:
				t = "长截图  ·  框选滚动区域，控制条留在选区外    Esc 取消"
			case toolPin:
				t = "贴图置顶  ·  拖动框选区域，松开后贴到桌面    Esc 取消"
			case toolColor:
				t = "屏幕取色  ·  单击目标像素，复制 #RRGGBB    Esc 取消"
			}
		}
	} else if hover >= 0 && hover <= 22 {
		t = []string{"移动或调整选区", "箭头", "矩形", "画笔", "马赛克", "切换颜色", "撤销  Ctrl + Z", "保存  Ctrl + S", "取消  Esc", "复制  Enter", "提取文字  T", "贴图置顶  F", "区域录屏  R", "切换系统声音", "切换录制鼠标", "15 / 30 帧", "全屏  Ctrl + A", "开始录制  Enter", "切换普通录屏", "教学录屏  J", "开关麦克风", "调整停顿时长", "滚动长截图  L"}[hover]
		if s.movie && !s.lesson.enabled && hover == 21 {
			t = "开启教学剪辑"
		}
		if s.movie && hover == 14 && s.lesson.enabled {
			t = "切换点击效果"
		}
		if hover == 12 && s.movie {
			t = "返回截图模式"
		}
	}
	if c == nil || c.scale != k || c.Rect.Dx() != c.n(w) {
		c = newCanvas(w, 32, k)
	} else {
		c.labels = c.labels[:0]
	}
	if empty {
		bgColor, accentColor, icon := uint32(0x102a36), brand, "camera"
		if s.movie {
			bgColor, accentColor, icon = 0x321e2b, rose, "video"
		}
		c.fill(0, 0, w, 32, 0, bgColor)
		c.fill(0, 0, 5, 32, 2, accentColor)
		c.icon(icon, 14, 6, 20, accentColor)
		c.text(43, 0, w-49, 32, t, 14, true, white, 0)
	} else {
		c.fill(0, 0, w, 32, 0, 0x142e37)
		c.text(2, 0, w-4, 32, t, 14, true, white, 1)
	}
	return c
}

func (s *snip) hexAt(pos pt) string {
	px := s.frame.RGBAAt(pos.X, pos.Y)
	if s.nativeBGRA {
		return fmt.Sprintf("#%02X%02X%02X", px.B, px.G, px.R)
	}
	return fmt.Sprintf("#%02X%02X%02X", px.R, px.G, px.B)
}
func (s *snip) takeQuick() int {
	if s.movie || s.selection.Empty() || s.mode != idle {
		return 0
	}
	q := s.quick
	s.quick = 0
	switch q {
	case toolText:
		return 10
	case toolLong:
		return 22
	case toolPin:
		return 11
	}
	return 0
}
