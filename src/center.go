package main

import (
	"fmt"
	"math"
)

const (
	centerW      = 998
	centerH      = 722
	centerHeader = 116
	centerMinH   = 488
	railW        = 224
	bodyX        = 250
	bodyW        = 722
)

// Convert physical input coordinates to the logical model. Only the
// content below the header and to the right of the sidebar can scroll.
func centerPoint(p pt, c *canvas, body rect, offset int) pt {
	if p.In(body) {
		p.Y += offset
	}
	return point(int(math.Floor(float64(p.X)/c.scale)), int(math.Floor(float64(p.Y)/c.scale)))
}

type centerPaint struct {
	*canvas
	*centerModel
	pageBG, side, sheet, edge, gray, sub, txt, blue, tint, green uint32
}

func (m *centerModel) painter(c *canvas) centerPaint {
	return centerPaint{c, m, tone(0xf7f9fc, 0x151a24), tone(0xeef2f8, 0x1b2230), tone(0xffffff, 0x222b39), tone(0xe1e7ef, 0x303b4e), tone(0xf1f4f8, 0x2b3546), tone(0x65738a, 0xa8b5c9), tone(0x172235, 0xeff4fe), tone(0x0879ec, 0x70baff), tone(0xe6f2ff, 0x203b5d), tone(0x14985a, 0x57da9b)}
}
func (m *centerModel) view(c *canvas) {
	d := m.painter(c)
	clear(c.labels)
	c.labels = c.labels[:0]
	m.spots = m.spots[:0]
	c.fill(0, 0, centerW, centerH, 0, d.pageBG)
	d.sidebar()
	d.titleBar()
	if m.searching() {
		d.results()
	} else {
		switch m.page {
		case pageHome:
			d.overview()
		case pageHistory:
			d.historySettings()
		case pageShortcuts:
			d.keysPage()
		case pageStyle:
			d.appearance()
		case pageImage:
			d.imageSettings()
		case pageVideo:
			d.recordSettings()
		case pageTools:
			d.toolGrid()
		case pageAbout:
			d.aboutPage()
		}
	}
	if m.focus >= 0 && m.focus < len(m.spots) {
		q := m.spots[m.focus].r
		x, y, w, h := q.Min.X, q.Min.Y, q.Dx(), q.Dy()
		c.fill(x+4, y+h-3, w-8, 2, 1, d.blue)
		c.fill(x+1, y+4, 2, h-8, 1, d.blue)
	}
}
func (d *centerPaint) card(x, y, w, h, r int, fill, border uint32) {
	d.fill(x, y, w, h, r, border)
	d.fill(x+1, y+1, w-2, h-2, r-1, fill)
}
func (d *centerPaint) slab(y, h int) {
	d.fill(bodyX+2, y+2, bodyW-4, h, 15, tone(0xeff2f6, 0x11151d))
	d.card(bodyX, y, bodyW, h, 15, d.sheet, d.edge)
}
func (d *centerPaint) glyph(glyph string, x, y, size int, fill, fg uint32) {
	d.fill(x, y, size, size, size*30/100, fill)
	a := size * 57 / 100
	off := (size - a) / 2
	d.icon(glyph, x+off, y+off, a, fg)
}
func (d *centerPaint) group(x, y int, name string) {
	d.text(x, y, 240, 28, name, 14, true, d.txt, 0)
}
func (m *centerModel) sidebarHeight() int {
	if m.viewport == 0 {
		return centerH
	}
	return m.viewport
}
func (d *centerPaint) sidebar() {
	d.fill(0, 0, railW, centerH, 0, d.side)
	d.fill(railW-1, 0, 1, centerH, 0, d.edge)
	for i, v := range []uint32{0xff6159, 0xffb42c, 0x28c842} {
		x := 19 + 21*i
		d.fill(x, 16, 13, 13, 7, v)
		d.add([]int{doClose, doMin, doZoom}[i], 0, x-3, 12, 20, 21)
	}
	d.logo(21, 52)
	d.text(66, 46, 152, 26, "QuickClip", 19, true, d.txt, 0)
	d.text(67, 71, 144, 20, "轻贴  ·  工作面板", 12, false, d.sub, 0)
	group := []string{"常用设置", "工作方式", "更多"}
	ys := []int{133, 176, 219, 305, 348, 391, 477, 520}
	h := d.sidebarHeight()
	yAt := func(y int) int { return 102 + (y-102)*(h-262)/(centerH-262) }
	itemHeight := max(17, yAt(140)-102)
	for i, y := range []int{102, 274, 446} {
		d.text(23, yAt(y), 158, min(26, itemHeight), group[i], 12, true, d.sub, 0)
	}
	for i, s := range sections {
		y := yAt(ys[i])
		fg, ch, ic := d.sub, tone(0xe1e7f0, 0x2a3445), tone(0x65758c, 0xa9b7ce)
		selected := d.page == i && !d.searching()
		if selected {
			d.card(13, y, 198, itemHeight, 10, d.sheet, tone(0xe1e8f1, 0x2a3a52))
			d.fill(14, y+5, 3, itemHeight-10, 2, d.blue)
			fg, ch, ic = d.blue, d.tint, d.blue
		}
		glyph := min(25, itemHeight-4)
		d.glyph(s.icon, 24, y+(itemHeight-glyph)/2, glyph, ch, ic)
		d.text(61, y, 138, itemHeight, s.title, 14, selected, fg, 0)
		d.add(doPage, i, 13, y, 198, itemHeight)
	}
	repo, sample := d.o.repo()
	shift := h - centerH
	d.text(22, 589+shift, 110, 27, "作者   "+author, 13, true, d.sub, 0)
	d.text(136, 589+shift, 65, 27, "v"+version, 12, false, d.sub, 2)
	d.card(14, 622+shift, 196, 80, 14, d.sheet, d.edge)
	d.icon("branch", 26, 636+shift, 21, d.txt)
	d.text(53, 631+shift, 74, 30, "GitHub", 15, true, d.txt, 0)
	if sample {
		d.fill(150, 635+shift, 45, 21, 8, d.tint)
		d.text(150, 634+shift, 45, 22, "官方", 14, true, d.blue, 1)
	} else if repo == "" {
		repo = "点击设置仓库"
		d.icon("pen", 178, 638+shift, 16, d.sub)
	} else {
		d.icon("arrow", 178, 638+shift, 17, d.sub)
	}
	d.text(28, 663+shift, 169, 25, repo, 14, true, d.blue, 0)
	d.add(doRepo, 0, 14, 622+shift, 196, 80)
}
func (d *centerPaint) titleBar() {
	s := sections[d.page]
	d.glyph(s.icon, bodyX, 20, 43, d.tint, d.blue)
	d.text(306, 14, 450, 31, s.title, 23, true, d.txt, 0)
	d.text(307, 46, 462, 20, s.hint, 12, false, d.sub, 0)
	for i, op := range []int{doMin, doZoom, doClose} {
		x := 866 + 38*i
		d.fill(x, 20, 30, 30, 9, tone(0xebeff5, 0x2a3444))
		if i == 0 {
			d.fill(x+10, 35, 11, 2, 1, d.sub)
		} else if i == 1 {
			if d.zoom {
				d.icon("copy", x+7, 27, 16, d.sub)
			} else {
				d.card(x+10, 30, 11, 11, 3, tone(0xebeff5, 0x2a3444), d.sub)
			}
		} else {
			d.icon("close", x+7, 27, 16, d.sub)
		}
		d.add(op, 0, x, 20, 30, 30)
	}
	d.card(bodyX, 76, 321, 35, 18, d.sheet, d.edge)
	d.icon("search", 263, 85, 17, d.sub)
	if d.query == "" {
		d.fill(504, 82, 56, 23, 7, d.gray)
		d.text(504, 82, 56, 22, "Ctrl K", 12, false, d.sub, 1)
	} else {
		d.icon("close", 543, 85, 16, d.sub)
		d.add(doResetSearch, 0, 531, 77, 38, 33)
	}
	msg, col := "自动保存", d.green
	if d.notice != "" {
		msg = d.notice
	}
	if d.failed {
		msg = "未保存，请检查目录权限"
		col = rose
	}
	if d.repoDirty && d.editing() && !d.failed {
		msg = "仓库地址待保存"
		col = d.blue
	}
	if d.repoError != "" && d.editing() {
		msg = "地址未保存"
		col = rose
	}
	if msg == "自动保存" {
		d.fill(877, 79, 95, 29, 14, tone(0xe6f7ee, 0x19392f))
		d.fill(892, 90, 7, 7, 4, col)
		d.text(906, 78, 63, 30, msg, 12, true, col, 0)
	} else {
		d.text(589, 78, 381, 30, msg, 13, true, col, 2)
	}
}
func (d *centerPaint) button(x, y, w, h int, label string, op, arg int, primary bool) {
	fill, fg := d.gray, d.sub
	if primary {
		fill, fg = 0x0879ec, white
	}
	d.fill(x, y, w, h, 10, fill)
	d.text(x+3, y, w-6, h, label, 13, true, fg, 1)
	d.add(op, arg, x, y, w, h)
}
func (d *centerPaint) hero(title, sub, glyph, button string, op, arg int) {
	d.slab(124, 81)
	d.glyph(glyph, 268, 142, 44, d.tint, d.blue)
	d.text(326, 137, 480, 29, title, 17, true, d.txt, 0)
	d.text(326, 167, 490, 24, sub, 13, false, d.sub, 0)
	if button != "" {
		d.button(833, 147, 120, 35, button, op, arg, false)
	}
}
func (d *centerPaint) segment(x, y, w int, titles []string, on, op int) {
	d.fill(x, y, w, 34, 17, d.gray)
	for i, t := range titles {
		l := x + 3 + (w-6)*i/len(titles)
		h := x + 3 + (w-6)*(i+1)/len(titles)
		v := d.sub
		if i == on {
			d.fill(l, y+3, h-l, 28, 14, 0x0879ec)
			v = white
		}
		d.text(l+1, y+1, h-l-2, 32, t, 13, i == on, v, 1)
		d.add(op, i, l, y, h-l, 34)
	}
}
func (d *centerPaint) menuRow(y int, name string, titles []string, on, op int) {
	d.slab(y, 55)
	d.text(270, y, 234, 55, name, 14, true, d.txt, 0)
	w := min(448, 100*len(titles)+35)
	d.segment(952-w, y+10, w, titles, on, op)
}
func (d *centerPaint) toggle(x, y, w, h int, label string, v bool, op int) {
	d.text(x, y, w-60, h, label, 14, true, d.txt, 0)
	col := tone(0xd0d7e1, 0x4b5667)
	q := x + w - 44
	t := y + (h-24)/2
	if v {
		col = 0x25bb70
	}
	d.fill(q, t, 44, 24, 12, col)
	if v {
		q += 20
	}
	d.fill(q+3, t+3, 18, 18, 9, white)
	d.add(op, 0, x, y, w, h)
}
func (d *centerPaint) pair(y int, a, b string, av, bv bool, ai, bi int) {
	d.slab(y, 61)
	d.toggle(270, y, 313, 61, a, av, ai)
	d.fill(611, y+16, 1, 29, 0, d.edge)
	d.toggle(636, y, 316, 61, b, bv, bi)
}
func (d *centerPaint) action(y int, title, sub, button string, op, arg int) {
	d.slab(y, 71)
	d.text(270, y+9, 505, 27, title, 15, true, d.txt, 0)
	d.text(270, y+36, 539, 24, sub, 12, false, d.sub, 0)
	d.button(826, y+18, 126, 35, button, op, arg, false)
}

var themes = []string{"跟随系统", "浅色", "深色"}
var rates = []string{"15 FPS", "30 FPS"}

func (d *centerPaint) overview() {
	status := "系统快捷键已就绪"
	if !d.native {
		status = "正在使用备用快捷键"
	} else if d.active != allKeys {
		status = "部分系统快捷键不可用"
	}
	d.hero(status, "剪贴板   "+d.clips+"       截图   "+d.shots, "keyboard", "管理快捷键", doPage, pageShortcuts)
	for i, item := range [...]struct {
		icon, title, key string
		op, arg          int
	}{
		{"copy", "剪贴板", d.clips, doClipboard, 0},
		{"camera", "区域截图", d.shots, doLaunch, toolShot},
		{"video", "区域录屏", "Ctrl + Alt + R", doLaunch, toolRecord},
		{"grid", "工具箱", "全部工具", doPage, pageTools},
	} {
		x := bodyX + 183*i
		d.card(x, 217, 173, 67, 14, d.sheet, d.edge)
		d.glyph(item.icon, x+12, 232, 36, d.tint, d.blue)
		d.text(x+57, 224, 108, 26, item.title, 15, true, d.txt, 0)
		d.text(x+57, 250, 108, 21, item.key, 11, false, d.sub, 0)
		d.add(item.op, item.arg, x, 217, 173, 67)
	}
	d.group(253, 291, "使用方案")
	for i, m := range modes {
		x, y := bodyX+(i%2)*366, 326+(i/2)*87
		chip, fg := d.gray, d.sub
		active := d.o.mode() == i
		back, border := d.sheet, d.edge
		label := "应用"
		if active {
			back, border, fg, chip = d.tint, d.blue, d.blue, tone(0xcfe7ff, 0x244d79)
			label = "已应用"
		}
		d.card(x, y, 356, 78, 15, back, border)
		d.glyph(m.glyph, x+14, y+20, 38, chip, fg)
		d.text(x+64, y+11, 194, 29, m.title, 15, true, d.txt, 0)
		d.text(x+64, y+40, 279, 24, m.desc, 12, false, d.sub, 0)
		d.text(x+258, y+12, 82, 25, label, 12, true, fg, 2)
		d.add(doMode, i, x, y, 356, 78)
	}
	d.pair(505, "记录剪贴板", "悬停预览图片和色值", !d.o.Paused, d.auto, doHistory, doPeek)
	d.menuRow(573, "界面主题", themes, d.o.Theme, doTheme)
	d.delay(638)
}
func (d *centerPaint) delay(y int) {
	d.slab(y, 62)
	d.text(270, y, 184, 62, "悬停预览延迟", 14, true, d.txt, 0)
	d.delayValue(y)
	d.add(doDelay, 0, 582, y+6, 360, 50)
}
func (d *centerPaint) delayValue(y int) {
	d.text(457, y+9, 99, 44, fmt.Sprintf("%d 毫秒", d.o.HoverMS), 13, true, d.blue, 2)
	x := 594 + (d.o.HoverMS-180)*336/840
	d.fill(594, y+29, 336, 5, 3, d.edge)
	d.fill(594, y+29, x-594, 5, 3, d.blue)
	d.fill(x-10, y+21, 20, 20, 10, d.blue)
	d.fill(x-8, y+23, 16, 16, 8, white)
}

// While dragging, the rest of the surface already contains native BGRA
// pixels, including text from GDI. Never swap those channels a second time.
func (m *centerModel) delayPatch(c *canvas) rect {
	if m.focus >= 0 || m.searching() {
		return rect{}
	}
	y := 638
	if m.page == pageHistory {
		y = 293
	} else if m.page != pageHome {
		return rect{}
	}
	return c.r(456, y+5, 492, 52).Intersect(c.Rect)
}
func (m *centerModel) redrawDelay(c *canvas) rect {
	r := m.delayPatch(c)
	if r.Empty() {
		return r
	}
	y := 638
	if m.page == pageHistory {
		y = 293
	}
	clear(c.labels)
	c.labels = c.labels[:0]
	d := m.painter(c)
	c.solid(r, rgb(d.sheet))
	d.delayValue(y)
	return r
}
func (d *centerPaint) results() {
	pages := matchingPages(d.query)
	if len(pages) == 0 {
		d.hero("没有匹配项", "试试「截图」「录屏」「GitHub」或「主题」", "search", "清空搜索", doResetSearch, 0)
		return
	}
	d.group(253, 121, fmt.Sprintf("找到 %d 个设置页", len(pages)))
	for j, i := range pages {
		y := 159 + j*67
		d.slab(y, 59)
		s := sections[i]
		d.glyph(s.icon, 265, y+12, 35, d.tint, d.blue)
		d.text(313, y, 159, 59, s.title, 15, true, d.txt, 0)
		d.text(467, y, 437, 59, s.hint, 13, false, d.sub, 0)
		d.icon("arrow", 927, y+19, 20, d.blue)
		d.add(doPage, i, bodyX, y, bodyW, 59)
	}
}
func (d *centerPaint) historySettings() {
	d.hero(fmt.Sprintf("%d 条历史记录，%d 条置顶", d.recent, d.pinned), fmt.Sprintf("已有 %d 张图片压缩保存。历史数据约 %.1f MiB，退出后清空。", d.packed, float64(d.cost)/(1<<20)), "copy", "打开剪贴板", doClipboard, 0)
	d.pair(220, "记录剪贴板", "悬停预览图片和色值", !d.o.Paused, d.auto, doHistory, doPeek)
	d.delay(293)
	d.slab(367, 60)
	d.toggle(270, 367, 682, 60, "轻量模式 · 更早压缩旧图，缩小缩略图缓存", d.o.Lean, doMemory)
	d.action(439, "清理历史记录", "保留置顶项，系统剪贴板内容保持不变。", "清理未置顶", doClear, 0)
	d.action(522, "清空轻贴历史", "包含置顶内容。清空前会再次确认。", "清空全部", doClear, 1)
	d.action(605, "合并粘贴与连贴", "Ctrl + 单击多选，F3 预览，Ctrl + ↑ ↓ 排序，Enter 粘贴。", "查看说明", doHelp, 0)
}
func (d *centerPaint) keysPage() {
	d.hero("系统组合键", "开启接管后，退出轻贴会自动释放按键。", "keyboard", "重新绑定", doRebind, 0)
	d.slab(220, 55)
	d.toggle(270, 220, 682, 55, "接管 Win + V、Win + Shift + S 和 PrtSc", d.native, doNative)
	d.slab(287, 156)
	for i, k := range []string{"Win + V", "Win + Shift + S", "PrtSc"} {
		y := 287 + i*52
		if i > 0 {
			d.fill(270, y, 682, 1, 0, d.edge)
		}
		d.text(270, y, 208, 52, []string{"剪贴板历史", "区域截图", "快速截图"}[i], 14, true, d.txt, 0)
		d.text(512, y, 258, 52, k, 14, false, d.sub, 0)
		status, col := "已关闭", d.sub
		if d.native {
			status, col = "未绑定", rose
			if d.active&(1<<i) != 0 {
				status, col = "已绑定", d.green
			}
		}
		d.text(819, y, 132, 52, status, 13, true, col, 2)
	}
	d.menuRow(457, "备用方案", []string{"方案 1", "方案 2", "方案 3"}, d.groupIndex(), doGroup)
	d.slab(525, 159)
	for i, k := range d.shortcut {
		y := 525 + i*53
		if i > 0 {
			d.fill(270, y, 682, 1, 0, d.edge)
		}
		d.text(270, y, 210, 53, []string{"剪贴板", "区域截图", "粘贴纯文本"}[i], 14, true, d.txt, 0)
		d.text(512, y, 259, 53, k, 14, false, d.sub, 0)
		status, col := "已占用", rose
		if d.keyOK[i] {
			status, col = "可用", d.green
		}
		d.text(839, y, 112, 53, status, 13, true, col, 2)
	}
}
func (d *centerPaint) groupIndex() int { return d.centerModel.group }
func (d *centerPaint) appearance() {
	d.hero("外观偏好", "主题会同时应用到剪贴板、截图工具栏和录屏控制条。", "sun", "查看工具箱", doPage, pageTools)
	d.menuRow(220, "界面主题", themes, d.o.Theme, doTheme)
	d.menuRow(288, "启动后显示", []string{"工作面板", "仅托盘"}, boolIndex(d.o.Startup == 2), doStartup)
	d.action(356, "打开设置中心", "按 Win + V 后按 F2，或单击托盘图标。", "工作面板", doPage, pageHome)
	d.action(440, "偏好设置", "更改会保存到当前用户的配置文件，剪贴板历史只保存在内存中。", "剪贴板设置", doPage, pageHistory)
	d.action(524, "大屏与小屏", "双击标题栏切换窗口大小，也可使用右上角的方框按钮。", "切换大小", doZoom, 0)
	d.action(608, "项目地址", "左下角显示 GitHub 仓库。你可以修改或移除链接。", "管理仓库", doPage, pageAbout)
}
func (d *centerPaint) imageSettings() {
	d.hero("区域截图", d.shots+"    ·    框选后按 Enter 复制，Ctrl + S 保存。", "camera", "开始截图", doLaunch, toolShot)
	d.menuRow(220, "OCR 默认语言", []string{"简体中文", "English"}, boolIndex(d.o.English), doOCR)
	d.slab(288, 56)
	d.toggle(270, 288, 682, 56, "记住上次选区，截图时按空格恢复", !d.o.ForgetSelection, doLast)
	d.action(358, "提取文字", "框选后直接识别，支持合并换行和导出 TXT。", "开始识别", doLaunch, toolText)
	d.action(442, "滚动长截图", "框选滚动区域，向下滚动自动拼接。", "开始长截图", doLaunch, toolLong)
	d.action(526, "贴图置顶", "框选后悬浮显示，按住 Ctrl 并滚动滚轮调整透明度。", "创建贴图", doLaunch, toolPin)
	d.action(610, "屏幕取色", "点击任意像素，复制 #RRGGBB 色值。", "开始取色", doLaunch, toolColor)
}
func boolIndex(v bool) int {
	if v {
		return 1
	}
	return 0
}
func (d *centerPaint) recordSettings() {
	title, act := "录屏与演示", "区域录屏"
	if d.recording {
		title, act = "录屏进行中", "停止录屏"
	}
	d.hero(title, "录音默认关闭。每次开始前，可在选区工具栏选择麦克风或系统声音。", "video", act, doLaunch, toolRecord)
	d.menuRow(220, "录屏帧率", rates, d.o.FPS/15-1, doFPS)
	d.slab(288, 55)
	d.toggle(270, 288, 682, 55, "普通录屏显示鼠标指针", !d.o.NoPointer, doPointer)
	d.menuRow(356, "教学录屏鼠标效果", []string{"普通指针", "点击高亮", "高亮并放大"}, d.o.Effect, doEffect)
	d.menuRow(424, "自动剪辑停顿阈值", []string{"关闭", "3 秒", "5 秒", "8 秒"}, gapIdx(d.o.Gap), doGap)
	d.action(493, "教学录屏", "剪辑会保留原片。录制时按 Ctrl + Alt + M 标记重点。", "选择区域", doLaunch, toolTeach)
	d.action(577, "录屏目录", "打开当前用户的视频文件夹，查看原片、精剪版与课堂笔记。", "打开目录", doLaunch, toolLibrary)
	d.text(263, 660, 680, 26, "默认参数从下一次开始录制时生效。", 12, false, d.sub, 0)
}

var gaps = []int{0, 3, 5, 8}

func gapIdx(s int) int {
	for i, v := range gaps {
		if s == v {
			return i
		}
	}
	return 2
}
func (d *centerPaint) toolGrid() {
	d.hero("常用工具", "点击卡片立即使用。数字键 1 至 9 也能启动对应工具。", "grid", "录屏设置", doPage, pageVideo)
	for i, t := range tiles {
		if i == 0 {
			continue
		}
		j := i - 1
		x := bodyX + (j%3)*244
		y := 221 + (j/3)*155
		if i == 0 {
			t = launchTile{"区域截图", d.shots, "camera", 0x0578ea, 0x81bdff, 0xe3f1ff, 0x254162}
		}
		if i == toolRecord {
			if d.recording {
				t.title = "停止录屏"
				t.note = "保存当前录像"
			} else if !d.recHot {
				t.note = "点击选择区域"
			}
		}
		if i == toolBoard {
			if d.board {
				t.title = "关闭画板"
				t.note = "清除当前笔迹"
			} else if !d.boardHot {
				t.note = "桌面标注与白板"
			}
		}
		d.card(x, y, 234, 144, 16, d.sheet, d.edge)
		d.glyph(t.glyph, x+18, y+16, 43, tone(t.chip, t.darkChip), tone(t.lightIcon, t.darkIcon))
		d.text(x+186, y+14, 30, 23, fmt.Sprint(i+1), 13, true, d.sub, 2)
		d.text(x+18, y+70, 202, 28, t.title, 17, true, d.txt, 0)
		d.text(x+18, y+101, 203, 25, t.note, 13, false, d.sub, 0)
		d.add(doLaunch, i, x, y, 234, 144)
	}
}
func (d *centerPaint) aboutPage() {
	d.hero("轻贴  QuickClip  v"+version, "作者   "+author+"     ·     Windows 10 / 11     ·     本机离线识别", "info", "使用说明", doHelp, 0)
	d.slab(221, 253)
	repo, sample := d.o.repo()
	status := "当前仓库"
	if repo == "" {
		status = "尚未关联"
		repo = "填写 GitHub 仓库后，左下角将显示链接。"
	} else if sample {
		status = "官方仓库"
	}
	d.text(270, 235, 142, 29, status, 15, true, d.txt, 0)
	d.text(270, 268, 545, 26, repo, 14, false, d.blue, 0)
	if status != "尚未关联" {
		d.button(827, 249, 124, 35, "浏览器打开", doRepo, 0, false)
	}
	d.fill(270, 304, 681, 1, 0, d.edge)
	d.text(270, 314, 666, 28, "关联 GitHub 仓库", 14, true, d.txt, 0)
	d.card(270, 350, 538, 41, 10, d.gray, d.edge)
	d.button(822, 351, 129, 39, "保存地址", doRepoSave, 0, true)
	note, col := "支持 GitHub 仓库网址或「用户名/仓库名」。仅修改本机链接。", d.sub
	if d.repoError != "" {
		note, col = d.repoError, rose
	}
	d.text(270, 394, 675, 27, note, 12, false, col, 0)
	d.button(270, 427, 140, 32, "恢复官方仓库", doRepoReset, 0, false)
	d.button(420, 427, 110, 32, "移除链接", doRepoClear, 0, false)
	d.action(490, "随包源码", "打开解压目录中的 src，查看 Go 源码和离线构建说明。", "打开源码", doCode, 0)
	d.action(574, "快捷键与隐私", "复制记录只保存在内存中。共享屏幕前可以暂停记录。", "管理记录", doPage, pageHistory)

}
