package main

import (
	"fmt"
	"strconv"
	"strings"
	"time"
)

const (
	panelW   = 496
	rowH     = 76
	listTop  = 161
	rowCount = 5
	panelH   = listTop + rowH*rowCount + 54
)

type panel struct {
	batch                      []*entry
	separator                  int
	tools, boardOpen, boardKey bool
	tileSel                    int
	sticky                     bool
	recording                  bool
	recKey                     string
	historyKey, shotKey        string
	hist                       history
	surface                    *canvas
	help                       string
	rows                       []int
	tab, sel, offset           int
	query, status, hover       string
	paused                     bool
	wheel                      wheelDelta
}

func (p *panel) refresh(reset bool) {
	p.syncBatch()
	p.rows = p.hist.filterInto(p.rows, p.tab, p.query)
	if reset {
		p.sel = 0
		p.offset = 0
		p.wheel = 0
	}
	p.choose(p.sel)
}
func (p *panel) choose(i int) {
	p.sel = clamp(i, 0, max(0, len(p.rows)-1))
	p.offset = clamp(p.offset, max(0, p.sel-rowCount+1), min(p.sel, max(0, len(p.rows)-rowCount)))
}
func (p *panel) scrollTo(offset int) {
	p.offset = clamp(offset, 0, max(0, len(p.rows)-rowCount))
	p.sel = clamp(p.sel, p.offset, min(p.offset+rowCount-1, max(0, len(p.rows)-1)))
}
func (p *panel) scrollbar() (int, int) {
	return scrollThumb(listTop, rowCount*rowH, rowCount, len(p.rows), p.offset, 22)
}
func (p *panel) onScrollbar(x, y int) bool {
	return !p.tools && len(p.rows) > rowCount && x >= panelW-14 && x < panelW-1 && y >= listTop && y < listTop+rowCount*rowH
}
func (p *panel) current() *entry {
	if p.sel < 0 || p.sel >= len(p.rows) {
		return nil
	}
	return p.hist.items[p.rows[p.sel]]
}
func (p *panel) changeTab(tab int) { p.tab = (tab + 7) % 7; p.refresh(true) }
func (p *panel) hit(x, y int) (string, int) {
	if p.tools {
		return toolHit(x, y)
	}
	if y >= 13 && y < 51 {
		switch {
		case x >= 129 && x < 201:
			return "tools", 0
		case x >= 207 && x < 291:
			return "shot", 0
		case x >= 299 && x < 383:
			return "record", 0
		case x >= 396 && x < 434:
			return "menu", 0
		case x >= 440 && x < 479:
			return "close", 0
		}
	}
	if y >= 65 && y < 109 {
		if x > 431 && x < 475 && p.query != "" {
			return "reset", 0
		}
		return "search", 0
	}
	if y >= 114 && y < 156 {
		if x >= 10 && x < 374 {
			return "tab", (x - 10) / 52
		}
		if x >= 378 && x < 438 {
			return "sticky", 0
		}
		if x >= 440 && x < 479 {
			return "clear", 0
		}
	}
	if y > panelH-48 && len(p.batch) > 0 {
		return p.batchHit(x, y)
	}
	if y > panelH-48 && x < 135 {
		return "pause", 0
	}
	if y >= listTop && y < listTop+rowCount*rowH && x >= 14 && x < panelW-14 {
		n := (y-listTop)/rowH + p.offset
		if n < len(p.rows) {
			if n == p.sel && len(p.batch) == 0 {
				switch {
				case x >= 442:
					return "delete", n
				case x >= 408:
					return "copy", n
				case x >= 374:
					return "pin", n
				case x >= 312 && p.current().kind == imageKind:
					return "ocr", n
				}
			}
			return "use", n
		}
	}
	return "", 0
}
func (c *canvas) entryIcon(e *entry, y int) {
	x := 26
	switch e.kind {
	case imageKind:
		c.fill(x, y, 46, 46, 11, stroke)
		c.thumb(e, x+2, y+2, 42, 42)
	case fileKind:
		c.fill(x, y, 46, 46, 13, tone(0xfff4df, 0x473825))
		c.fill(x+10, y+13, 12, 12, 3, 0xf4a72d)
		c.fill(x+10, y+16, 26, 17, 3, 0xf2a134)
		c.fill(x+12, y+18, 22, 9, 2, white)
		c.fill(x+10, y+20, 26, 13, 3, 0xffc352)
	default:
		switch {
		case e.isLink():
			c.fill(x, y, 46, 46, 13, tone(0xdef7f1, 0x1e413d))
			c.icon("link", x+11, y+11, 24, tone(0x089b82, 0x59d9bf))
		case e.isSwatch():
			raw, _ := strconv.ParseUint(e.text[1:], 16, 32)
			v := uint32(raw)
			c.fill(x, y, 46, 46, 13, stroke)
			c.fill(x+1, y+1, 44, 44, 12, v)
		default:
			c.fill(x, y, 46, 46, 13, tone(0xeaf2ff, 0x233650))
			c.icon("text", x+12, y+12, 22, tone(0x377ce5, 0x84bcff))
		}
	}
}
func isColor(s string) bool {
	for _, v := range s[1:] {
		if !strings.ContainsRune("0123456789abcdefABCDEF", v) {
			return false
		}
	}
	return true
}

// Bits 0..4 describe independent row interiors. The scrollbar and outside
// border must stay in their original native BGRA format on a partial pass.
const (
	panelFoot   uint8 = 1 << rowCount
	panelScroll uint8 = 1 << (rowCount + 1)
	panelList   uint8 = 1<<rowCount - 1 | panelFoot | panelScroll
	panelAll    uint8 = 0xff
)

func (p *panel) navigation(old, offset int, hover string) uint8 {
	if old == p.sel && hover == p.hover && offset == p.offset {
		return 0
	}
	if len(p.rows) == 0 {
		return panelAll
	}
	for _, h := range [...]string{hover, p.hover} {
		switch h {
		case "", "use", "copy", "pin", "ocr", "delete", "pause", "search", "batchPeek", "batchCopy", "batchPaste", "separator", "batchCancel":
		default:
			return panelAll
		}
	}
	if offset != p.offset {
		return panelList
	}
	return panelFoot | 1<<uint(old-offset) | 1<<uint(p.sel-offset)
}
func (c *canvas) band(i int) rect {
	if i == rowCount+1 {
		return c.r(panelW-12, listTop, 11, rowCount*rowH)
	}
	if i == rowCount {
		return c.r(1, panelH-47, panelW-2, 46)
	}
	return c.r(8, listTop+i*rowH, panelW-20, rowH)
}
func (c *canvas) regions(mask uint8, visit func(rect)) {
	if mask == panelAll {
		visit(c.Rect)
		return
	}
	for i := 0; i <= rowCount+1; i++ {
		if mask&(1<<i) != 0 {
			visit(c.band(i))
		}
	}
}
func (p *panel) render(k float64) *canvas {
	if p.tools {
		return p.toolsPage(k, 0)
	}
	return p.repaint(k, panelAll)
}
func (p *panel) repaint(k float64, mask uint8) *canvas {
	if p.surface == nil || p.surface.scale != k {
		p.surface = newCanvas(panelW, panelH, k)
		mask = panelAll
	}
	c := p.surface
	clear(c.labels)
	c.labels = c.labels[:0]
	if mask == panelAll {
		c.frame(panelW, panelH)
		c.logo(21, 15)
		c.text(65, 9, 60, 44, "轻贴", 22, true, ink, 0)
		c.fill(127, 12, 258, 40, 13, field)
		c.fill(203, 22, 1, 20, 0, stroke)
		c.fill(295, 22, 1, 20, 0, stroke)
		for i, name := range [...]string{"tools", "shot", "record"} {
			x := [...]int{129, 207, 299}[i]
			w := [...]int{72, 84, 84}[i]
			label := [...]string{"工具", "截图", "录屏"}[i]
			fg := subtle
			back := field
			if name == p.hover {
				back = bg
				fg = brand
			}
			if i == 2 {
				fg = rose
				if p.recording {
					label = "停止"
					back = rose
					fg = white
				}
			}
			if back != field {
				c.fill(x, 14, w, 36, 11, back)
			}
			x += (w - 54) / 2
			if i == 2 {
				c.recordDot(x+1, 24, fg, back)
			} else {
				c.icon([...]string{"grid", "camera"}[i], x, 22, 20, fg)
			}
			c.text(x+25, 13, 34, 37, label, 14, true, fg, 0)
		}
		for i, ic := range []string{"menu", "close"} {
			x := 397 + 44*i
			if ic == p.hover {
				c.fill(x, 14, 36, 36, 10, field)
			}
			if ic == "menu" {
				ic = "tune"
			}
			c.icon(ic, x+8, 22, 20, subtle)
		}
		c.fill(20, 65, 456, 43, 14, stroke)
		c.fill(21, 66, 454, 41, 13, field)
		c.icon("search", 34, 76, 20, muted)
		if p.query != "" {
			c.icon("close", 444, 78, 16, subtle)
		} else {
			c.keycap(429, 76, 36, "Esc")
		}
		for i, name := range []string{"全部", "文本", "图片", "文件", "置顶", "链接", "色值"} {
			v := subtle
			x := 10 + 52*i
			if p.tab == i {
				v = white
				c.fill(x+3, 119, 46, 29, 10, accent)
			}
			c.text(x, 112, 52, 41, name, 14, p.tab == i, v, 1)
		}
		v := muted
		if p.hover == "clear" {
			v = rose
		}
		fill, fg := field, subtle
		if p.sticky {
			fill, fg = accent, white
		} else if p.hover == "sticky" {
			fill, fg = hoverFill, brand
		}
		c.fill(380, 119, 57, 28, 9, fill)
		c.text(380, 118, 57, 29, "连贴", 13, true, fg, 1)
		c.icon("delete", 452, 124, 17, v)
		c.fill(20, 156, 456, 1, 0, stroke)
	}
	now := time.Now()
	for n := p.offset; n < min(len(p.rows), p.offset+rowCount); n++ {
		i := n - p.offset
		if mask&(1<<i) == 0 {
			continue
		}
		if mask != panelAll {
			c.solid(c.band(i), rgb(bg))
		}
		e := p.hist.items[p.rows[n]]
		y := listTop + (n-p.offset)*rowH
		active := p.sel == n
		width := 342
		if active {
			c.fill(14, y+3, 468, 70, 15, focus)
			c.fill(15, y+4, 466, 68, 14, light)
			c.fill(15, y+25, 4, 26, 2, brand)
			width = 281
			if len(p.batch) > 0 {
				width = 335
			} else if e.kind == imageKind {
				width = 222
				back := bg
				if p.hover == "ocr" {
					back = hoverFill
				}
				c.fill(312, y+23, 59, 30, 9, back)
				c.text(312, y+22, 59, 31, "提文字", 13, true, brand, 1)
			}
		}
		c.entryIcon(e, y+15)
		x := 86
		if e.pinned {
			c.icon("pin", x, y+18, 16, brand)
			x += 21
			width -= 21
		}
		title := e.title()
		detail := e.detail(now)
		if e.kind == imageKind {
			title = fmt.Sprintf("图片   %d × %d", e.size.X, e.size.Y)
			if e.recognized != "" {
				title = e.caption
				detail = fmt.Sprintf("已识别  ·  %d × %d", e.size.X, e.size.Y)
			}
		}
		c.text(x, y+11, width, 29, title, 16, active, ink, 0)
		c.text(86, y+40, width, 23, detail, 12, false, muted, 0)
		if len(p.batch) > 0 {
			p.orderBadge(c, e, y)
		} else if active {
			for i, ic := range []string{"pin", "copy", "delete"} {
				x := 375 + i*34
				v := subtle
				if i == 0 && e.pinned {
					v = brand
				}
				if p.hover == ic {
					c.fill(x, y+22, 32, 32, 9, bg)
					v = brand
					if i == 2 {
						v = rose
					}
				}
				c.icon(ic, x+7, y+29, 18, v)
			}
		} else if n < 9 {
			c.text(422, y+25, 44, 25, fmt.Sprintf("Ctrl %d", n+1), 12, false, muted, 2)
		}
	}
	if mask&panelScroll != 0 {
		if mask != panelAll {
			c.solid(c.band(rowCount+1), rgb(bg))
		}
		if len(p.rows) > rowCount {
			y, h := p.scrollbar()
			c.fill(panelW-10, listTop, 5, rowCount*rowH, 2, field)
			c.fill(panelW-11, y, 7, h, 3, tone(0x9db9c1, 0x5f8290))
		}
	}
	if mask == panelAll && len(p.rows) == 0 {
		title, desc := "剪贴板还是空的", "复制文字、图片或文件，就会在这里看到它们"
		if p.paused {
			title, desc = "记录已暂停", "点击左下角的播放按钮，继续记录"
		}
		if p.query != "" || p.tab != 0 {
			title, desc = "没有匹配的记录", "试试其他关键词，或切换到「全部」"
		}
		c.fill(191, 240, 114, 97, 36, base)
		c.fill(208, 251, 56, 61, 13, hoverFill)
		c.fill(226, 266, 57, 60, 13, brand)
		c.fill(236, 278, 37, 35, 7, bg)
		c.fill(243, 288, 22, 3, 1, brand)
		c.fill(243, 297, 13, 3, 1, brand)
		c.text(10, 347, panelW-20, 32, title, 18, true, ink, 1)
		c.text(10, 383, panelW-20, 26, desc, 14, false, subtle, 1)
		if p.tab == 0 && p.query == "" && !p.paused {
			c.text(18, 428, panelW-36, 26, p.help, 13, false, brand, 1)
		}
	}
	y := panelH - 47
	c.fill(1, y, panelW-2, 46, 0, base)
	c.fill(1, y, panelW-2, 1, 0, stroke)
	if len(p.batch) > 0 {
		p.batchFooter(c, y)
		return c
	}
	state, dot, ic := fmt.Sprintf("%d 条记录", len(p.rows)), good, "pause"
	if p.paused {
		state, dot, ic = "已暂停", uint32(0xe69a27), "play"
	}
	c.fill(23, y+20, 7, 7, 4, dot)
	c.text(38, y, 76, 46, state, 13, false, subtle, 0)
	c.icon(ic, 109, y+15, 16, subtle)
	hint := ""
	switch p.hover {
	case "pin":
		hint = "置顶或取消置顶    Ctrl + D"
	case "delete":
		hint = "删除此条记录    Ctrl + Delete"
	case "copy":
		hint = "只复制，不粘贴    Ctrl + C"
	case "pause":
		hint = "暂停或继续记录剪贴板"
	case "sticky":
		hint = "连续粘贴，选完保留面板    Ctrl + L"
	case "clear":
		hint = "清除未置顶的记录"
	case "menu":
		hint = "设置中心    F2"
	case "record":
		hint = "选择录屏区域    " + p.recKey
		if p.recording {
			hint = "停止录屏并保存"
		}
	case "tools":
		hint = "打开工具箱    F4"
	case "shot":
		hint = "截图与标注    " + p.shotKey
	case "ocr":
		hint = "识别图片中的文字    Ctrl + T"
	}
	if hint == "" && p.sticky {
		hint = "连贴中  ·  点击目标输入框，再选记录"
	}
	if hint == "" && p.current() != nil && p.current().recognized != "" {
		hint = "Ctrl + Shift + C  复制识别文字"
	}
	if p.status != "" {
		hint = p.status
	}
	if hint != "" {
		c.text(137, y, 336, 46, hint, 13, false, subtle, 2)
	} else {
		if e := p.current(); e != nil && e.kind == imageKind {
			c.keycap(182, y+13, 60, "Ctrl + T")
			c.text(250, y, 43, 46, "识别", 12, false, subtle, 0)
			c.keycap(294, y+13, 60, "Ctrl + F")
			c.text(360, y, 37, 46, "贴图", 12, false, subtle, 0)
		} else if e != nil && e.fragment() != "" {
			c.keycap(156, y+13, 76, "Ctrl + 单击")
			c.text(239, y, 61, 46, "多选", 12, false, subtle, 0)
			c.keycap(300, y+13, 35, "F3")
			c.text(342, y, 50, 46, "预览", 12, false, subtle, 0)
		} else {
			c.keycap(213, y+13, 32, "F3")
			c.text(252, y, 38, 46, "预览", 12, false, subtle, 0)
			c.keycap(299, y+13, 41, "Tab")
			c.text(347, y, 44, 46, "分类", 12, false, subtle, 0)
		}
		c.keycap(399, y+13, 42, "Enter")
		c.text(447, y, 38, 46, "粘贴", 12, false, subtle, 0)
	}
	return c
}
