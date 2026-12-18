//go:build windows && (amd64 || arm64)

package main

import (
	"fmt"
	"image"
	"math"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"unsafe"
)

const (
	tRead = 1 + iota
	tPaste
	tFlash
	tRebind
	tPack
	tPeek
)
const (
	shortcutMsg   = 0x8004
	pasteMsg      = 0x8006
	trayMsg       = 0x8001
	openPanelMsg  = 0x8011
	panelProtocol = "QuickClip.Workspace"
	grabMsg       = 0x8003
	className     = "QuickClip.Desktop.1"
	overlayClass  = "QuickClip.Screen.1"
)

type app struct {
	center                                             settingsWindow
	prefs                                              options
	saveFailed                                         bool
	toolDirty                                          uint16
	partial                                            uint8
	autoPeek                                           bool
	packing                                            chan coldResult
	peek                                               peekUI
	long                                               scrollUI
	lastRegion                                         rect
	overlayHidden                                      bool
	board                                              boardUI
	movie                                              movieUI
	ocr                                                ocrWindow
	speech                                             speechWindow
	floating                                           floatWindow
	saving                                             chan saveResult
	reader                                             clipReader
	native                                             shortcutService
	hwnd, edit, overlay, instance, icon, target, brush handle
	pending                                            pasteRequest
	pasteTicket                                        uintptr
	tray                                               notifyIcon
	taskbar                                            uint32
	p                                                  panel
	k                                                  float64
	visible, listening, modal, shooting                bool
	retry                                              int
	lastSeq, ownSeq                                    uintptr
	panelBuf                                           buffer
	hot                                                [3]bool
	scheme                                             int
	shot                                               captureWindow
	listDrag                                           bool
	listGrip                                           int
}

var root app

func main() {
	runtime.LockOSThread()
	opt(user, "SetProcessDpiAwarenessContext", -4)
	if w := u("FindWindowW", className, 0); w != 0 {
		if u("GetPropW", w, panelProtocol) == 0 {
			popup(0, "旧版轻贴还在托盘运行。请右键旧版托盘图标，选择「退出轻贴」，然后重新双击这个版本。", 48)
		} else if u("PostMessageW", w, openPanelMsg, 0, 0) == 0 {
			popup(0, "无法打开正在运行的轻贴工作面板。", 48)
		}
		return
	}
	mutex, _, duplicate := kernel.NewProc("CreateMutexW").Call(0, 0, uintptr(unsafe.Pointer(utf("Local\\QuickClip.Desktop.Singleton"))))
	if mutex != 0 {
		defer kern("CloseHandle", mutex)
		if duplicate == syscall.Errno(183) {
			return
		}
	}
	a := &root
	a.instance = kern("GetModuleHandleW", 0)
	a.icon = u("LoadIconW", a.instance, 2)
	if a.icon == 0 {
		a.icon = u("LoadIconW", 0, 32512)
	}
	for _, s := range []struct {
		name   string
		fn     any
		cursor int
	}{{className, mainProc, 32512}, {centerClass, centerProc, 32512}, {peekClass, peekProc, 32512}, {overlayClass, shotProc, 32515}, {ocrClass, ocrProc, 32512}, {speechClass, speechProc, 32512}, {floatClass, floatProc, 32646}, {recClass, recProc, 32512}, {scrollClass, scrollProc, 32512}, {boardClass, boardProc, 32515}, {paletteClass, paletteProc, 32512}} {
		wc := winClass{cb: syscall.NewCallback(s.fn), instance: a.instance, icon: a.icon, smallIcon: a.icon, cursor: u("LoadCursorW", 0, s.cursor), name: utf(s.name), style: 8}
		wc.size = uint32(unsafe.Sizeof(wc))
		if u("RegisterClassExW", ptr(&wc)) == 0 {
			popup(0, "创建窗口类失败。", 16)
			return
		}
	}
	a.hwnd = u("CreateWindowExW", 0x88, className, "轻贴 · QuickClip", 0x82000000, 0, 0, panelW, panelH, 0, 0, a.instance, 0)
	if a.hwnd == 0 {
		popup(0, "无法创建历史窗口。", 16)
		return
	}
	data, _ := os.ReadFile(prefPath())
	a.autoPeek = len(data) >= 4 && data[3] == '1'
	a.prefs = decodeOptions(data)
	a.p.paused = a.prefs.Paused
	a.applyTheme()
	a.edit = u("CreateWindowExW", 0, "EDIT", "", 0x50010080, 61, 68, 360, 30, a.hwnd, 1, a.instance, 0)
	if a.edit == 0 {
		popup(0, "创建搜索框失败。", 16)
		return
	}
	send(a.edit, 0xc5, 256, 0)
	send(a.edit, 0x1501, 1, "搜索剪贴板和已识别文字")
	var corners uint32 = 2
	opt(dwm, "DwmSetWindowAttribute", a.hwnd, 33, ptr(&corners), 4)
	a.taskbar = uint32(u("RegisterWindowMessageW", "TaskbarCreated"))
	initFormats()
	a.reader.start(a.hwnd)
	a.listening = u("AddClipboardFormatListener", a.hwnd) != 0
	if !a.listening {
		popup(a.hwnd, "无法接收剪贴板更新，截图功能仍然可用。", 48)
	}
	a.tray = notifyIcon{hwnd: a.hwnd, id: 1, flags: 7, callback: trayMsg, icon: a.icon}
	a.tray.size = uint32(unsafe.Sizeof(a.tray))
	a.installTray()
	a.board.hot = u("RegisterHotKey", a.hwnd, boardKeyID, 0x4003, 'D') != 0
	a.movie.hot = u("RegisterHotKey", a.hwnd, recordKeyID, 0x4003, 'R') != 0
	a.p.recKey = "Ctrl + Alt + R"
	if !a.movie.hot {
		a.p.recKey = "快捷键被占用，请点击录屏"
	}
	scheme, on := parseKeys(data)
	if opt(wts, "WTSRegisterSessionNotification", a.hwnd, 0) != 0 {
		defer opt(wts, "WTSUnRegisterSessionNotification", a.hwnd)
	}
	a.bind(scheme)
	a.setNative(on)
	u("SetPropW", a.hwnd, panelProtocol, 1)
	if a.prefs.Startup != 2 {
		a.openCenter()
	}
	var m message
	for {
		if int32(u("GetMessageW", ptr(&m), 0, 0, 0)) <= 0 {
			break
		}
		if a.center.input(m) || a.center.key(m) {
			continue
		}
		if m.msg == 0x100 && !a.modal && a.ocr.w != 0 && (m.hwnd == a.ocr.w || m.hwnd == a.ocr.edit) && a.ocr.key(int(m.wp)) {
			continue
		}
		if m.msg == 0x100 && !a.modal && a.speech.w != 0 && (m.hwnd == a.speech.w || m.hwnd == a.speech.edit) && a.speech.key(int(m.wp)) {
			continue
		}
		if m.msg == 0x20a && m.hwnd == a.edit && a.visible && !a.modal {
			a.scrollHistory(int(int16(m.wp >> 16)))
			continue
		}
		if m.msg == 0x100 && (m.wp == 0x72 || m.wp == 0x73 || m.wp == 13 || a.p.tools && (m.wp == 32 || m.wp >= 49 && m.wp <= 57)) && (m.hwnd == a.edit || m.hwnd == a.hwnd) && (m.lp&(1<<30)) != 0 {
			continue
		}
		if m.msg == 0x100 && (m.hwnd == a.edit || m.hwnd == a.hwnd) && a.visible && !a.modal && a.key(int(m.wp)) {
			continue
		}
		u("TranslateMessage", ptr(&m))
		u("DispatchMessageW", ptr(&m))
	}
	a.ocr.jobs.Wait()
	a.speech.close()
	a.panelBuf.free()
	a.shot.release()
	g("DeleteObject", a.brush)
	for _, f := range fonts {
		g("DeleteObject", f)
	}
}

func (a *app) saveKeys() {
	path := prefPath()
	a.prefs.Paused = a.p.paused
	config := a.prefs.marshal(a.scheme, a.native.wanted, night, a.autoPeek)
	a.saveFailed = path == "" || saveConfig(path, config) != nil
	if a.saveFailed {
		a.notify("设置已应用，但未能保存。")
	}
	a.center.refresh()
}
func prefPath() string {
	home, err := os.UserConfigDir()
	if err != nil {
		return ""
	}
	return filepath.Join(home, "QuickClip", "hotkeys.ini")
}

type shortcut struct {
	mod, key int
	label    string
}

var schemes = [3][3]shortcut{
	{{3, 'V', "Ctrl + Alt + V"}, {3, 'A', "Ctrl + Alt + A"}, {3, 'T', "Ctrl + Alt + T"}},
	{{3, 'Q', "Ctrl + Alt + Q"}, {3, 'S', "Ctrl + Alt + S"}, {3, 'J', "Ctrl + Alt + J"}},
	{{6, 'X', "Ctrl + Shift + X"}, {6, 'A', "Ctrl + Shift + A"}, {6, 'J', "Ctrl + Shift + J"}},
}

func (a *app) bind(n int) {
	a.scheme = n

	var bad []string
	for i, h := range schemes[n] {
		if a.hot[i] {
			u("UnregisterHotKey", a.hwnd, i+1)
		}
		a.hot[i] = u("RegisterHotKey", a.hwnd, i+1, h.mod|0x4000, h.key) != 0
		if !a.hot[i] {
			bad = append(bad, h.label)
		}
	}
	if len(bad) > 0 {
		a.notify("快捷键已被占用，可在菜单切换方案。" + strings.Join(bad, "，"))
		a.p.status = "快捷键有冲突，请在快捷键设置更换方案"

	} else {
		a.p.status = ""
	}
	a.refreshHelp()
}
func putWide(buf []uint16, s string) {
	clear(buf)
	v, _ := syscall.UTF16FromString(s)
	copy(buf[:len(buf)-1], v)
}
func (a *app) installTray() {
	putWide(a.tray.tip[:], "轻贴  ·  QuickClip")
	if call(shell, "Shell_NotifyIconW", 0, ptr(&a.tray)) == 0 {
		a.p.status = "托盘图标不可用，请用快捷键唤起"
	}
}
func (a *app) tooltip() {
	keys := schemes[a.scheme]
	s := "轻贴  ·  历史 " + keys[0].label + "  /  截图 " + keys[1].label
	if a.native.routes.active() == allKeys {
		s = "轻贴  ·  Win + V 历史  /  Win + Shift + S 或 PrtSc 截图"
	}
	if a.p.paused {
		s = "轻贴  ·  已暂停记录"
	}
	if a.movie.active() {
		s = "轻贴  ·  正在录屏"
		if a.movie.state == onHold {
			s = "轻贴  ·  录屏暂停"
		}
		if a.movie.state == editing {
			s = "轻贴  ·  正在自动剪辑"
		} else if a.movie.hot {
			s += "  /  Ctrl + Alt + R 停止"
		}
	}
	putWide(a.tray.tip[:], s)
	a.tray.flags = 4
	call(shell, "Shell_NotifyIconW", 1, ptr(&a.tray))
	a.tray.flags = 7
}
func (a *app) notify(s string) {
	n := a.tray
	n.flags = 16
	n.infoFlags = 1
	putWide(n.title[:], "轻贴  ·  QuickClip")
	putWide(n.info[:], s)
	call(shell, "Shell_NotifyIconW", 1, ptr(&n))
}
func (a *app) flash(s string) {
	a.p.status = s
	u("SetTimer", a.hwnd, tFlash, 2800, 0)
	if a.visible {
		invalidate(a.hwnd)
	}
}
func (a *app) pasteTarget() handle {
	w := u("GetForegroundWindow")
	if w == 0 || w == a.center.w || w == a.hwnd || w == a.overlay || w == a.speech.w || w == a.board.w || w == a.movie.w || w == a.board.tools {
		return 0
	}
	var class [128]uint16
	u("GetClassNameW", w, ptr(&class[0]), len(class))
	switch syscall.UTF16ToString(class[:]) {
	case "Shell_TrayWnd", "Shell_SecondaryTrayWnd", "NotifyIconOverflowWindow", "Progman", "WorkerW":
		return 0
	}
	return w
}
func (a *app) open() { a.openTo(false) }
func (a *app) openTo(tools bool) {
	if a.shooting || a.modal {
		return
	}
	a.cancelPaste()
	if a.visible {
		if a.p.tools != tools {
			a.switchTools(tools)
		}
		u("SetForegroundWindow", a.hwnd)
		a.panelFocus()
		return
	}
	a.target = a.pasteTarget()
	pos := cursor()
	work := workArea(pos)
	// Move the hidden window to the destination monitor before querying its DPI.
	u("SetWindowPos", a.hwnd, -1, work.Min.X, work.Min.Y, 1, 1, 0x10)
	dpi := int(opt(user, "GetDpiForWindow", a.hwnd))
	if dpi < 72 {
		dpi = 96
	}
	a.k = min(float64(dpi)/96, float64(work.Dy()-8)/panelH, float64(work.Dx()-8)/panelW)
	a.k = max(.5, a.k)
	n := func(v int) int { return int(math.Round(float64(v) * a.k)) }
	w, h := n(panelW), n(panelH)
	x := clamp(pos.X-w/2, work.Min.X+3, work.Max.X-w-3)
	y := clamp(pos.Y-h/3, work.Min.Y+3, work.Max.Y-h-3)
	a.p.tools = tools
	a.p.tileSel = 0
	if tools {
		u("ShowWindow", a.edit, 0)
	} else {
		u("ShowWindow", a.edit, 4)
	}
	a.p.query = ""
	a.p.hover = ""
	a.p.changeTab(0)
	u("SetWindowTextW", a.edit, "")
	u("SetWindowPos", a.edit, 0, n(63), n(76), n(360), n(26), 0x14)
	send(a.edit, 0x30, fontHandle(n(16), false), 1)
	a.visible = true
	u("SetWindowPos", a.hwnd, -1, x, y, w, h, 0x40)
	u("ShowWindow", a.hwnd, 5)
	u("SetForegroundWindow", a.hwnd)
	a.panelFocus()
	invalidate(a.hwnd)
}
func (a *app) hide() {
	if a.visible {
		a.dismissPeek()
		a.partial = 0
		a.visible = false
		if a.listDrag {
			a.listDrag = false
			u("ReleaseCapture")
		}
		a.p.sticky = false
		a.p.clearBatch()
		a.p.tools = false
		a.toolDirty = 0
		u("ShowWindow", a.hwnd, 0)
		a.p.surface = nil
		a.panelBuf.free()
	}
}
func (a *app) scrollHistory(delta int) {
	p := &a.p
	if !a.visible || a.modal || p.tools || a.listDrag || len(p.rows) <= rowCount {
		return
	}
	steps := p.wheel.steps(delta)
	if steps != 0 {
		a.moveHistory(p.offset - steps*3)
	}
}
func (a *app) moveHistory(offset int) {
	p := &a.p
	old, top, hover := p.sel, p.offset, p.hover
	p.scrollTo(offset)
	if top == p.offset {
		return
	}
	p.hover = ""
	a.navigate(old, top, hover)
}

func (a *app) toggle() {
	if a.visible {
		a.hide()
	} else {
		a.open()
	}
}
func (a *app) pause() {
	a.cancelPaste()
	a.p.clearBatch()
	a.p.paused = !a.p.paused
	a.reader.cancel()
	u("KillTimer", a.hwnd, tRead)
	a.lastSeq = u("GetClipboardSequenceNumber")
	a.tooltip()
	if a.p.paused {
		a.flash("已暂停，新内容不会记入历史")
	} else {
		a.compactSoon()
		a.flash("已恢复记录")
	}
	a.center.refresh()
}
func (a *app) clear(all bool) {
	a.cancelPaste()
	s := "清除所有未置顶的记录？\n当前系统剪贴板不会改变。"
	if all {
		s = "清空全部记录，包括置顶内容？\n当前系统剪贴板不会改变。"
	}
	a.modal = true
	owner := a.hwnd
	if a.center.visible() && !a.visible {
		owner = a.center.w
	}
	ok := popup(owner, s, 4|0x20|0x100) == 6
	a.modal = false
	if ok {
		a.p.clearBatch()
		a.reader.cancel()
		a.lastSeq = u("GetClipboardSequenceNumber")
		if all {
			a.p.hist = history{}
		} else {
			a.p.hist.clearUnpinned()
		}
		a.p.refresh(true)
		a.p.surface = nil
		a.flash("已清除历史记录")
		a.center.refreshPage(pageHistory)
	}
}
func (a *app) replay(ok, copyOnly bool) {
	p := &a.p
	if !ok {
		a.flash("剪贴板正忙，请重试")
		return
	}
	if copyOnly {
		a.flash("已复制到剪贴板")
	} else {
		seq := a.ownSeq
		p.clearBatch()
		dest := a.target
		if p.sticky {
			// A non-activating click follows the current external app. Never
			// redirect to a previous target when the foreground is unavailable.
			if u("GetForegroundWindow") != a.hwnd {
				dest = a.pasteTarget()
			}
			invalidate(a.hwnd)
		} else {
			a.hide()
		}
		a.pasteInto(dest, seq)
	}
}
func (a *app) act(action string, n int) {
	if action == "batchPeek" {
		a.showPeek(true)
		return
	}
	a.dismissPeek()
	p := &a.p
	switch action {
	case "batchToggle":
		a.cancelPaste()
		p.choose(n)
		p.status = ""
		if !p.togglePart(p.current()) {
			a.flash("请选择文本或已识别图片")
		}
	case "batchCancel":
		p.clearBatch()
		p.status = ""
	case "separator":
		p.separator = n
	case "batchCopy", "batchPaste":
		a.cancelPaste()
		data := p.batchWide()
		if data == nil {
			a.flash("内容过长，请减少所选条目")
			return
		}
		p.status = ""
		a.replay(a.writeClip(cfText, globalData(data)), action == "batchCopy")
		return
	case "tools":
		a.switchTools(true)
		return
	case "history":
		a.switchTools(false)
		return
	case "launch":
		a.launchTool(n)
		return
	case "close":
		a.hide()
		return
	case "sticky":
		p.sticky = !p.sticky
	case "pause":
		a.pause()
		a.saveKeys()
	case "record":
		a.recordCommand()
		return
	case "board":
		a.toggleBoard()
		return
	case "shot":
		a.beginShot()
		return
	case "menu":
		a.openCenter()
		return
	case "search":
		a.panelFocus()
	case "reset":
		u("SetWindowTextW", a.edit, "")
		a.panelFocus()
	case "clear":
		a.clear(false)
	case "tab":
		p.changeTab(n)
	case "pin", "copy", "delete", "use", "export", "ocr", "float":
		p.choose(n)
		e := p.current()
		if e == nil {
			return
		}
		switch action {
		case "delete":
			p.hist.remove(p.rows[p.sel])
			p.refresh(false)
		case "pin":
			e.pinned = !e.pinned
			p.refresh(false)
			for i, id := range p.rows {
				if p.hist.items[id] == e {
					p.choose(i)
					break
				}
			}
		case "copy", "use":
			a.replay(a.put(e), action == "copy")
			return
		case "ocr", "float":
			if e.kind != imageKind {
				a.flash("请先选中一张图片")
				return
			}
			a.hide()
			if action == "ocr" {
				a.ocr.open(e)
			} else {
				a.floating.show(e, cursor())
			}
			return
		case "export":
			if e.kind != imageKind {
				a.flash("请选择一张图片")
				return
			}
			if path := a.choosePNG(a.hwnd); path != "" {
				a.saveLater(path, nil, e)
			}
		}
	}
	if a.visible {
		invalidate(a.hwnd)
	}
}
func (a *app) key(k int) bool {
	p := &a.p
	ctrl := held(0x11)
	if k == 0x73 {
		a.switchTools(!p.tools)
		return true
	}
	if p.tools {
		return a.toolsKey(k)
	}
	if k == 0x72 {
		a.showPeek(true)
		return true
	}
	if k == 27 && a.peek.w != 0 {
		a.dismissPeek()
		return true
	}
	if ctrl && len(p.batch) > 0 && (k == 38 || k == 40) {
		step := k - 39
		if p.shiftPart(step) {
			p.status = ""
			if a.peek.batch && a.peek.w != 0 {
				a.peek.frame = nil
				invalidate(a.peek.w)
			}
			invalidate(a.hwnd)
		} else if p.current() == nil || p.current().fragment() == "" {
			a.flash("请先选中一条文本")
		} else {
			a.flash("请选择可移动的编号项")
		}
		return true
	}
	if !a.peek.batch || !(k == 38 || k == 40 || k == 33 || k == 34) {
		a.dismissPeek()
	}
	if k == 38 || k == 40 || k == 33 || k == 34 {
		old, offset, hover := p.sel, p.offset, p.hover
		p.hover = ""
		d := 1
		if k == 33 || k == 34 {
			d = rowCount
		}
		if k == 33 || k == 38 {
			d = -d
		}
		p.choose(p.sel + d)
		a.navigate(old, offset, hover)
		return true
	}
	switch {
	case k == 27:
		if len(p.batch) > 0 {
			a.act("batchCancel", 0)
		} else if p.query != "" {
			a.act("reset", 0)
		} else {
			a.hide()
		}
	case k == 13 && ctrl:
		a.act("batchToggle", p.sel)
	case k == 13 && len(p.batch) > 0:
		a.act("batchPaste", 0)
	case k == 13:
		a.act("use", p.sel)
	case k == 9:
		dir := 1
		if held(0x10) {
			dir = -1
		}
		p.changeTab(p.tab + dir)
	case ctrl && k >= '1' && k <= '9':
		index := k - '1'
		if index < len(p.rows) {
			if len(p.batch) > 0 {
				a.act("batchToggle", index)
			} else {
				a.act("use", index)
			}
		} else {
			a.flash("当前列表没有这一项")
		}
	case ctrl && k == 'D':
		a.act("pin", p.sel)
	case ctrl && k == 'L':
		a.act("sticky", 0)
	case ctrl && k == 'C' && held(16) && p.current() != nil && p.current().recognized != "":
		if a.put(&entry{kind: textKind, text: p.current().recognized}) {
			a.flash("已复制识别文字")
		} else {
			a.flash("剪贴板忙，请再试一次")
		}
	case ctrl && k == 'C':
		sel := send(a.edit, 0xb0, 0, 0)
		if uint16(sel) != uint16(sel>>16) {
			return false
		}
		if len(p.batch) > 0 {
			a.act("batchCopy", 0)
		} else {
			a.act("copy", p.sel)
		}
	case ctrl && k == 'T':
		a.act("ocr", p.sel)
	case ctrl && k == 'F' && p.current() != nil && p.current().kind == imageKind:
		a.act("float", p.sel)
	case ctrl && k == 'S':
		a.act("export", p.sel)
	case ctrl && k == 46:
		a.act("delete", p.sel)
	case k == 0x71:
		a.openCenter()
	default:
		return false
	}
	if a.visible {
		invalidate(a.hwnd)
	}
	return true
}
func (a *app) menu() {
	a.dismissPeek()
	if a.modal || a.shooting {
		return
	}
	a.modal = true
	pos := cursor()
	m := u("CreatePopupMenu")
	defer u("DestroyMenu", m)
	add := func(id int, s string, checked bool) {
		f := 0
		if checked {
			f = 8
		}
		if id == 0 {
			f = 0x800
		}
		u("AppendMenuW", m, f, id, s)
	}
	add(25, "设置中心", false)
	add(0, "", false)
	keys := schemes[a.scheme]
	for i, s := range []string{"打开剪贴板", "框选截图", "粘贴为纯文本"} {
		shortcut := keys[i].label
		if !a.hot[i] {
			shortcut += " (冲突)"
		}
		add(1+i, s+"\t"+shortcut, false)
	}
	add(24, "打开工具箱", false)
	add(0, "", false)
	rec := "区域录屏"
	if a.movie.active() {
		rec = "停止录屏并保存"
	}
	if a.movie.hot {
		rec += "\tCtrl + Alt + R"
	} else {
		rec += "  (快捷键冲突)"
	}
	if a.movie.state != editing {
		add(15, rec, false)
	}
	if !a.movie.active() {
		add(19, "教学录屏", false)
	}
	if a.movie.state == running || a.movie.state == onHold {
		pause := "暂停录屏"
		if a.movie.state == onHold {
			pause = "继续录屏"
		}
		if a.movie.pauseHot {
			pause += "\tCtrl + Alt + P"
		}
		add(16, pause, false)
		if a.movie.config.lesson.enabled && a.movie.state == running {
			label := "标记课堂重点"
			if a.movie.markerHot {
				label += "\tCtrl + Alt + M"
			}
			add(20, label, false)
		}
	}
	add(17, "打开录屏目录", false)
	boardTitle := "演示画板"
	if a.board.w != 0 {
		boardTitle = "关闭演示画板"
	}
	if a.board.hot {
		boardTitle += "\tCtrl + Alt + D"
	}
	add(21, boardTitle, false)
	if a.board.w != 0 {
		label := "鼠标穿透"
		if a.board.passHot {
			label += "\tCtrl + Alt + X"
		}
		add(22, label, a.board.scene.through)
	}
	add(0, "", false)
	add(18, "深色外观", night)
	add(23, "悬停预览图片和色值", a.autoPeek)
	add(4, "暂停剪贴板记录", a.p.paused)
	add(5, "清除未置顶记录…", false)
	add(6, "清空全部历史…", false)
	add(0, "", false)
	add(9, "接管  Win + V、Win + Shift + S、PrtSc", a.native.wanted)
	add(13, "接管状态与备用键…", false)
	add(14, "重新接管快捷键", false)
	for i, set := range schemes {
		add(10+i, fmt.Sprintf("备用 %d    %s  /  %c  /  %c", i+1, set[0].label, set[1].key, set[2].key), a.scheme == i)
	}
	add(0, "", false)
	add(7, "使用说明与隐私", false)
	add(8, "退出轻贴", false)
	u("SetForegroundWindow", a.hwnd)
	id := u("TrackPopupMenu", m, 0x102, pos.X, pos.Y, 0, a.hwnd, 0)
	u("PostMessageW", a.hwnd, 0, 0, 0)
	a.modal = false
	switch id {
	case 1:
		a.open()
	case 2:
		a.beginShot()
	case 3:
		a.plain()
	case 4:
		a.pause()
		a.saveKeys()
	case 5, 6:
		a.clear(id == 6)
	case 7:
		a.modal = true
		popup(a.hwnd, "轻贴 QuickClip "+version+"\n\n菜单可开关 Win + V 历史与 Win + Shift + S / PrtSc 截图。\nCtrl + C 和 Ctrl + V 维持原操作。菜单里另有三组备用键。\n点击记录或按 Enter 回到原窗口粘贴。\nCtrl + 单击多选，F3 预览，Ctrl + ↑ ↓ 排序，Enter 合并粘贴。\nCtrl + L 连贴，Ctrl + Shift + C 复制已识别文字。\nF2 设置中心，F4 工具箱，数字 1 到 9 快速打开工具。\nF3 预览当前条目，Esc 关闭预览。\nTab 切换分类，↑ ↓ 选择，Ctrl + C 仅复制。\n面板内按 Ctrl + 1 至 9 粘贴当前列表对应项。\nCtrl + D 置顶，Ctrl + Delete 删除，Ctrl + S 导出图片。\n截图空格恢复上次选区，L 长截图。\nCtrl + Alt + D 打开画板，Ctrl + Alt + X 穿透。\n截图后 T 提取文字，F 贴图，K 取色，R 切换录屏。\nCtrl + Alt + R 选择录屏区域或停止，Enter 开始。\nCtrl + Alt + P 暂停或继续，默认不录声音。\n选区内按 J 开启教学录屏，点击麦克风录制讲解。\n教学时 Ctrl + Alt + M 标记重点，自动剪辑保留原片。\n历史图片用 Ctrl + T 提取文字、Ctrl + F 贴图。\n贴图滚轮缩放，Ctrl + 滚轮调透明度，0 复位。\n贴图按 T 提取文字，Ctrl + S 保存，右键关闭。\n\n历史仅保存在内存里，最多 100 条或 96 MiB。\n退出后清空，置顶也不保留。文件历史只记录路径。\n复制密码、验证码前请暂停记录。系统剪贴板独立保留。", 64)
		a.modal = false
	case 8:
		u("DestroyWindow", a.hwnd)
	case 9:
		a.setNative(!a.native.wanted)
		a.saveKeys()
	case 13:
		a.keyReport()
	case 14:
		a.setNative(true)
		a.saveKeys()
		if a.native.routes.active() == allKeys {
			a.flash("已重新接管快捷键")
			if !a.visible {
				a.notify("三组系统快捷键已重新绑定。")
			}
		}
	case 15:
		a.recordCommand()
	case 16:
		a.movie.pause()
	case 17:
		a.movie.openFolder()
	case 21:
		a.toggleBoard()
	case 22:
		a.board.choose(brushThrough)
	case 19:
		if !a.movie.active() {
			a.recordCommand()
			if a.shooting && a.shot.movie && !a.shot.lesson.enabled {
				a.prefs.toggleLesson(&a.shot.snip)
				if a.overlay != 0 {
					invalidate(a.overlay)
				}
			}
		}
	case 20:
		a.movie.mark()
	case 25:
		a.openCenter()
	case 24:
		a.openTo(true)
	case 23:
		a.autoPeek = !a.autoPeek
		a.saveKeys()
	case 18:
		if night {
			a.prefs.Theme = themeLight
		} else {
			a.prefs.Theme = themeDark
		}
		a.applyTheme()
		a.saveKeys()
	case 10, 11, 12:
		a.bind(int(id) - 10)
		a.saveKeys()
	}
	if a.visible {
		a.panelFocus()
		invalidate(a.hwnd)
	}
}
func mainProc(w handle, m uint32, wp, lp uintptr) uintptr {
	a := &root
	if m != 0 && m == a.taskbar {
		a.scheduleRebind()
		a.installTray()
		a.tooltip()
		return 0
	}
	switch m {
	case 0x1a, 0x31a:
		if a.prefs.Theme == themeSystem {
			a.applyTheme()
		}
		return 0
	case 0x14:
		return 1
	case 0x133:
		g("SetBkColor", wp, colorref(field))
		g("SetTextColor", wp, colorref(ink))
		return a.brush
	case 0xf:
		paint(w, func(dc handle, r rect) {
			if !a.visible {
				return
			}
			// Rasterize directly into the native DIB, then swizzle it in place.
			mask := a.partial
			dirty := a.toolDirty
			a.toolDirty = 0
			a.partial = 0
			grid := canvas{scale: a.k}
			bounds := grid.r(0, 0, panelW, panelH)
			if a.panelBuf.ensure(bounds.Dx(), bounds.Dy()) {
				g("GdiFlush")
				if a.p.surface == nil || a.p.surface.scale != a.k {
					mask = panelAll
					dirty = 0
					a.p.surface = &canvas{scale: a.k, RGBA: &image.RGBA{Pix: a.panelBuf.data, Stride: 4 * bounds.Dx(), Rect: bounds}}
				}
				if mask == 0 {
					mask = panelAll
				}
				var c *canvas
				if a.p.tools {
					a.p.boardOpen = a.board.w != 0
					a.p.boardKey = a.board.hot
					c = a.p.toolsPage(a.k, dirty)
					c.toolRegions(dirty, func(q rect) { a.panelBuf.setImage(c.RGBA, q, q.Min) })
				} else {
					c = a.p.repaint(a.k, mask)
					c.regions(mask, func(q rect) { a.panelBuf.setImage(c.RGBA, q, q.Min) })
				}
				for _, l := range c.labels {
					drawLabel(a.panelBuf.dc, l, pt{})
				}
				a.panelBuf.blit(dc, r)
			}
		})
		return 0
	case 0x111:
		if lp == a.edit && wp>>16 == 0x300 {
			var q [257]uint16
			u("GetWindowTextW", a.edit, ptr(&q[0]), len(q))
			a.dismissPeek()
			a.p.query = syscall.UTF16ToString(q[:])
			a.p.refresh(true)
			invalidate(w)
		}
		return 0
	case 0x21: // WM_MOUSEACTIVATE, before Windows switches focus to the popup
		if a.visible && a.p.sticky && !a.modal && u("GetForegroundWindow") != a.hwnd {
			a.target = a.pasteTarget()
			var at point32
			if u("GetCursorPos", ptr(&at)) != 0 && u("ScreenToClient", w, ptr(&at)) != 0 {
				action, _ := a.p.hit(int(float64(at.X)/a.k), int(float64(at.Y)/a.k))
				if action == "use" || action == "pin" || action == "copy" || action == "delete" || action == "tab" || action == "separator" || strings.HasPrefix(action, "batch") {
					return 3
				}
			}
		}
		return u("DefWindowProcW", w, m, wp, lp)
	case 0x1c:
		if wp == 0 {
			a.dismissPeek()
		}
		if wp == 0 && !a.modal && a.visible && !a.p.sticky {
			a.hide()
		}
		return 0
	case 0x2a3: // WM_MOUSELEAVE
		if a.visible {
			hover := a.p.hover
			a.p.hover = ""
			if a.p.tools {
				if hover != "" && hover != "launch" {
					invalidate(w)
				}
				return 0
			}
			if !a.peek.manual {
				a.dismissPeek()
			}
			a.navigate(a.p.sel, a.p.offset, hover)
		}
		return 0
	case 0x202, 0x215: // Release scrollbar capture.
		if a.listDrag {
			a.listDrag = false
			if m == 0x202 {
				u("ReleaseCapture")
			}
		}
		if m == 0x215 {
			return 0
		}
	case 0x200, 0x201, 0x204:
		if !a.visible {
			return 0
		}
		xy := clientPoint(lp)
		x, y := int(float64(xy.X)/a.k), int(float64(xy.Y)/a.k)
		if m == 0x201 && a.p.onScrollbar(x, y) && !a.modal {
			top, height := a.p.scrollbar()
			a.listGrip = y - top
			if y < top || y >= top+height {
				a.listGrip = height / 2
			}
			a.listDrag = true
			u("SetCapture", w)
		}
		if a.listDrag {
			_, h := a.p.scrollbar()
			a.moveHistory(scrollOffset(y-a.listGrip, listTop, rowCount*rowH-h, len(a.p.rows)-rowCount))
			return 0
		}
		name, n := a.p.hit(x, y)
		if m != 0x200 && name != "batchPeek" {
			a.dismissPeek()
		}
		if m == 0x200 && a.p.tools {
			old := a.p.hover
			if old != name {
				if old == "" {
					watchExit(w)
				}
				a.p.hover = name
				if old != "" && old != "launch" || name != "" && name != "launch" {
					invalidate(w)
				}
			}
			if name == "launch" {
				a.selectTile(n)
			}
			return 0
		}
		if m == 0x200 {
			old, offset, hover := a.p.sel, a.p.offset, a.p.hover
			if name == "use" && n != a.p.sel {
				a.p.choose(n)
				name, _ = a.p.hit(x, y)
			}
			if hover != name || old != a.p.sel {
				if hover == "" {
					watchExit(w)
				}
				a.p.hover = name
				a.navigate(old, offset, hover)
				a.queuePeek()
			}
		} else if m == 0x204 {
			if name == "use" || name == "pin" || name == "copy" || name == "delete" || name == "ocr" {
				a.act("copy", n)
			} else {
				a.menu()
			}
		} else if (name == "use" && len(a.p.batch) > 0) || (wp&8 != 0 && (name == "use" || name == "pin" || name == "copy" || name == "delete" || name == "ocr")) {
			a.act("batchToggle", n)
		} else if name == "" && y < 55 {
			u("ReleaseCapture")
			send(w, 0xa1, 2, 0)
		} else {
			a.act(name, n)
		}
		return 0
	case 0x20a:
		a.scrollHistory(int(int16(wp >> 16)))
		return 0
	case recordDone:
		a.movie.tick()
		return 0
	case saveReady:
		a.finishSave(false)
		return 0
	case readReady:
		a.receive()
		return 0
	case pasteMsg:
		if wp == a.pasteTicket {
			a.pasteWhenReady()
		}
		return 0
	case packedMsg:
		a.applyPacked()
		return 0
	case 0x31d:
		if !a.p.paused {
			a.retry = 0
			a.collect()
		}
		return 0
	case 0x113:
		u("KillTimer", w, wp)
		switch wp {
		case tPack:
			a.compactNext()
		case tPeek:
			a.showPeek(false)
		case tRebind:
			if a.native.wanted {
				a.setNative(true)
			}
		case tRead:
			a.collect()
		case tPaste:
			a.pasteWhenReady()
		case tFlash:
			a.p.status = ""
			if a.visible {
				invalidate(w)
			}

		}
		return 0
	case 0x2b1: // WM_WTSSESSION_CHANGE
		if wp == 7 || wp == 2 || wp == 4 {
			a.cancelPaste()
			if a.movie.active() {
				a.movie.stop()
			}
			a.speech.close()
			a.long.pause(true, "已暂停")
			a.board.close()
			a.hide()
			a.stopShot()
		}
		if wp == 8 || wp == 1 || wp == 3 {
			a.scheduleRebind()
		}
		return 0
	case 0x7e:
		a.long.pause(true, "屏幕已变化，请先保存")
		a.board.close()
		if a.movie.active() {
			a.movie.stop()
		}
		a.speech.close()
		return 0
	case 0x218: // WM_POWERBROADCAST
		if wp == 4 {
			a.long.pause(true, "已暂停")
			a.board.close()
		}
		if wp == 4 && a.movie.active() {
			a.movie.stop()
		}
		if wp == 4 {
			a.speech.close()
		}
		if wp == 0x12 || wp == 7 {
			a.scheduleRebind()
		}
		return 1
	case nativeStopped:
		if a.native.generation == lp {
			a.scheduleRebind()
		}
		return 0
	case 0x312, shortcutMsg:
		if m == 0x312 && wp == boardKeyID {
			a.toggleBoard()
			return 0
		}
		if m == 0x312 && wp == passKeyID {
			a.board.choose(brushThrough)
			return 0
		}
		if m == 0x312 && wp == recordKeyID {
			a.recordCommand()
			return 0
		}
		if m == 0x312 && wp == markerKeyID {
			a.movie.mark()
			return 0
		}
		if m == 0x312 && wp == pauseKeyID {
			a.movie.pause()
			return 0
		}
		if m == shortcutMsg && (a.native.thread == 0 || lp != a.native.generation) {
			return 0
		}
		if !a.modal && !a.shooting {
			switch wp {
			case 1:
				a.toggle()
			case 2:
				a.beginShot()
			case 3:
				a.plain()
			}
		}
		return 0
	case grabMsg:
		a.grab(lp != 0)
		return 0
	case openPanelMsg:
		a.openCenter()
		return 0
	case trayMsg:
		switch uint32(lp) {
		case 0x202:
			a.openCenter()
		case 0x205:
			a.menu()
		}
		return 0
	case 0x10:
		a.hide()
		return 0
	case 2:
		u("RemovePropW", w, panelProtocol)
		a.center.close()
		a.long.close()
		a.board.close()
		if a.board.hot {
			u("UnregisterHotKey", w, boardKeyID)
		}
		a.movie.shutdown()
		a.ocr.close()
		a.floating.close()
		a.native.wanted = false
		u("KillTimer", w, tRebind)
		a.native.stop()
		a.finishSave(true)
		if a.reader.tasks != nil {
			close(a.reader.tasks)
		}
		if a.listening {
			a.listening = false
			u("RemoveClipboardFormatListener", w)
		}
		for i := 1; i <= 3; i++ {
			u("UnregisterHotKey", w, i)
		}
		call(shell, "Shell_NotifyIconW", 2, ptr(&a.tray))
		u("PostQuitMessage", 0)
		return 0
	}
	return u("DefWindowProcW", w, m, wp, lp)
}

func boolInt(x bool) int {
	if x {
		return 1
	}
	return 0
}
