//go:build windows && (amd64 || arm64)

package main

import (
	"image"
	"math"
	"os"
	"path/filepath"
)

const centerClass = "QuickClip.Preferences.1"

var preferencesDLL = systemDLL("advapi32.dll")

func systemDark() bool {
	var value uint32
	n := uint32(4)
	const hkcu = ^uintptr(0x7ffffffe)
	return call(preferencesDLL, "RegGetValueW", hkcu, "Software\\Microsoft\\Windows\\CurrentVersion\\Themes\\Personalize", "AppsUseLightTheme", 0x10, 0, ptr(&value), ptr(&n)) == 0 && value == 0
}
func (a *app) applyTheme() {
	dark := a.prefs.Theme == themeDark || a.prefs.Theme == themeSystem && systemDark()
	if dark == night && a.brush != 0 {
		return
	}
	setTheme(dark)
	old := a.brush
	a.brush = g("CreateSolidBrush", colorref(field))
	if old != 0 {
		g("DeleteObject", old)
	}
	a.dismissPeek()
	for _, w := range []handle{a.hwnd, a.edit, a.ocr.w, a.ocr.edit, a.speech.w, a.speech.edit, a.movie.w, a.board.tools, a.long.w, a.center.search, a.center.repo} {
		if w != 0 {
			invalidate(w)
		}
	}
	a.center.refresh()
}

type settingsWindow struct {
	w, search, repo      handle
	grid                 canvas
	buf                  buffer
	model                centerModel
	pressed              choice
	dragStart            int
	dirty, placing, down bool
	delayDirty           bool
	client               rect
	offset               int
	wheel                wheelDelta
	scrollDrag           bool
	scrollGrip           int
}

func (s *settingsWindow) visible() bool {
	return s.w != 0 && u("IsWindowVisible", s.w) != 0 && u("IsIconic", s.w) == 0
}
func (s *settingsWindow) refresh() {
	s.dirty = true
	if s.visible() {
		invalidate(s.w)
	}
}
func (s *settingsWindow) refreshPage(page int) {
	if s.w != 0 && s.model.page == page {
		s.refresh()
	}
}
func (s *settingsWindow) minimize() {
	if s.visible() {
		u("ShowWindow", s.w, 6)
	}
}
func (s *settingsWindow) close() {
	if w := s.w; w != 0 {
		u("DestroyWindow", w)
	}
}
func (s *settingsWindow) release() {
	s.grid.RGBA = nil
	s.grid.labels = nil
	s.buf.free()
	s.dirty = true
}
func (s *settingsWindow) sync(a *app) {
	m := &s.model
	m.o = a.prefs
	m.o.Paused = a.p.paused
	m.auto, m.native, m.active, m.group = a.autoPeek, a.native.wanted, a.native.routes.active(), a.scheme
	m.keyOK = a.hot
	for i, k := range schemes[a.scheme] {
		m.shortcut[i] = k.label
	}
	m.shots, m.clips = a.p.shotKey, a.p.historyKey
	m.board, m.recording, m.recHot, m.boardHot = a.board.w != 0, a.movie.active(), a.movie.hot, a.board.hot
	m.recent, m.pinned, m.packed, m.cost = len(a.p.hist.items), 0, 0, 0
	for _, e := range a.p.hist.items {
		if e.pinned {
			m.pinned++
		}
		if e.cold != nil {
			m.packed++
			m.cost += e.cold.cost + len(e.recognized)
		} else {
			m.cost += e.bytes()
		}
	}
	m.failed = a.saveFailed
}
func (s *settingsWindow) layout() {
	if s.w == 0 || s.search == 0 || s.repo == 0 {
		return
	}
	var r rect32
	u("GetClientRect", s.w, ptr(&r))
	if r.R <= 0 || r.B <= 0 {
		return
	}
	s.client = r.rect()
	s.grid.scale = float64(r.R) / centerW
	s.model.viewport = min(centerH, s.logical(s.client.Dy()))
	s.offset = clamp(s.offset, 0, s.scrollLimit())
	n := s.grid.n
	set := func(child handle, x, y, w, h int) {
		u("SetWindowPos", child, 0, n(x), n(y), n(w), n(h), 0x14)
		send(child, 0x30, fontHandle(n(14), false), 1)
	}
	set(s.search, 289, 82, 208, 24)
	send(s.repo, 0x30, fontHandle(n(14), false), 1)
	s.showFields()
	s.refresh()
}
func (s *settingsWindow) scrollLimit() int {
	return max(0, s.grid.n(centerH)-s.client.Dy())
}
func (s *settingsWindow) body() rect {
	return box(s.grid.n(railW), s.grid.n(centerHeader), s.client.Max.X, s.client.Max.Y)
}
func (s *settingsWindow) showFields() {
	r := s.grid.r(282, 359, 510, 24).Sub(point(0, s.offset))
	if s.model.editing() && r.In(s.body()) {
		u("SetWindowPos", s.repo, 0, r.Min.X, r.Min.Y, r.Dx(), r.Dy(), 0x14)
		u("ShowWindow", s.repo, 4)
	} else {
		if u("GetFocus") == s.repo {
			u("SetFocus", s.w)
		}
		u("ShowWindow", s.repo, 0)
	}
}
func (s *settingsWindow) scrollTo(offset int) {
	offset = clamp(offset, 0, s.scrollLimit())
	if s.offset != offset {
		s.offset = offset
		s.showFields()
		r := winrect(s.body())
		u("InvalidateRect", s.w, ptr(&r), 0)
	}
}
func (s *settingsWindow) reveal(y, bottom int) {
	top := s.grid.n(y) - s.grid.n(centerHeader) - 4
	end := s.grid.n(bottom) - s.client.Dy() + 4
	s.scrollTo(max(end, min(top, s.offset)))
}
func (s *settingsWindow) focusRepo() {
	s.reveal(353, 389)
	u("SetFocus", s.repo)
	send(s.repo, 0xb1, 0, -1)
}
func (s *settingsWindow) logical(px int) int {
	if s.grid.scale <= 0 {
		return 0
	}
	return int(math.Floor(float64(px) / s.grid.scale))
}
func (s *settingsWindow) input(m message) bool {
	if m.msg != 0x20a || s.w == 0 || root.modal || (m.hwnd != s.w && m.hwnd != s.search && m.hwnd != s.repo) || !s.visible() {
		return false
	}
	if !s.down && !s.scrollDrag {
		s.scrollTo(s.offset - s.wheel.steps(int(int16(m.wp>>16)))*s.grid.n(76))
	}
	return true
}
func (s *settingsWindow) scrollTrack() rect {
	return box(s.grid.n(979), s.grid.n(centerHeader+7), s.grid.n(992), s.client.Max.Y-s.grid.n(10))
}
func (s *settingsWindow) scrollbar() (int, int) {
	r := s.scrollTrack()
	shown := s.client.Dy() - s.grid.n(centerHeader)
	return scrollThumb(r.Min.Y, r.Dy(), shown, shown+s.scrollLimit(), s.offset, s.grid.n(26))
}
func (s *settingsWindow) fit(pos pt) {
	if s.w == 0 || s.placing {
		return
	}
	s.placing = true
	defer func() { s.placing = false }()
	r := workArea(pos)
	dpi := int(opt(user, "GetDpiForWindow", s.w))
	if dpi < 72 {
		dpi = 96
	}
	maxK := min(float64(r.Dx()-16)/centerW, float64(r.Dy()-16)/centerMinH)
	k := min(float64(dpi)/96, maxK)
	if s.model.zoom {
		k = maxK
	}
	k = max(.35, k)
	w := int(math.Round(centerW * k))
	h := min(max(1, r.Dy()-16), int(math.Round(centerH*k)))
	u("SetWindowPos", s.w, 0, r.Min.X+(r.Dx()-w)/2, r.Min.Y+(r.Dy()-h)/2, w, h, 0x14)
	s.layout()
}
func (s *settingsWindow) zoom() {
	var r rect32
	u("GetWindowRect", s.w, ptr(&r))
	s.model.zoom = !s.model.zoom
	s.fit(point(int(r.L+r.R)/2, int(r.T+r.B)/2))
}
func (a *app) openCenter() {
	if a.modal || a.shooting {
		return
	}
	a.cancelPaste()
	a.hide()
	s := &a.center
	if s.w != 0 {
		if u("IsIconic", s.w) != 0 {
			u("ShowWindow", s.w, 9)
		}
		u("SetForegroundWindow", s.w)
		s.refresh()
		return
	}
	pos := cursor()
	s.model = centerModel{focus: -1}
	s.dirty = true
	s.w = u("CreateWindowExW", 0x40000, centerClass, "轻贴 QuickClip · 工作面板", 0x820a0000, pos.X, pos.Y, 1, 1, 0, 0, a.instance, 0)
	if s.w == 0 {
		a.notify("设置中心未能打开")
		return
	}
	var round uint32 = 2
	opt(dwm, "DwmSetWindowAttribute", s.w, 33, ptr(&round), 4)
	s.search = u("CreateWindowExW", 0, "EDIT", "", 0x50010080, 1, 1, 1, 1, s.w, 101, a.instance, 0)
	s.repo = u("CreateWindowExW", 0, "EDIT", a.prefs.Repository, 0x40010080, 1, 1, 1, 1, s.w, 102, a.instance, 0)
	if s.search == 0 || s.repo == 0 {
		s.close()
		a.notify("无法初始化设置输入框")
		return
	}
	send(s.search, 0xc5, 96, 0)
	send(s.search, 0x1501, 1, "搜索设置")
	send(s.repo, 0xc5, 180, 0)
	send(s.repo, 0x1501, 1, "https://github.com/用户名/仓库名")
	s.fit(pos)
	u("ShowWindow", s.w, 5)
	u("SetForegroundWindow", s.w)
	u("SetFocus", s.w)
	s.refresh()
}
func (s *settingsWindow) paint(dc handle, r rect) {
	if s.w == 0 || s.grid.scale <= 0 || u("IsIconic", s.w) != 0 {
		return
	}
	bounds := s.grid.r(0, 0, centerW, centerH)
	if s.client.Empty() || bounds.Empty() {
		return
	}
	if s.grid.RGBA == nil || s.grid.Rect != bounds {
		if !s.buf.ensure(bounds.Dx(), bounds.Dy()) {
			return
		}
		s.grid.RGBA = &image.RGBA{Pix: s.buf.data, Stride: 4 * bounds.Dx(), Rect: bounds}
		s.dirty = true
	}
	if s.dirty {
		g("GdiFlush")
		s.sync(&root)
		s.model.view(&s.grid)
		s.buf.canvas(&s.grid, pt{})
		s.dirty = false
		s.delayDirty = false
	} else if s.delayDirty {
		g("GdiFlush")
		s.model.o.HoverMS = root.prefs.HoverMS
		q := s.model.redrawDelay(&s.grid)
		if !q.Empty() {
			s.buf.setImage(s.grid.RGBA, q, q.Min)
			for _, l := range s.grid.labels {
				drawLabel(s.buf.dc, l, pt{})
			}
		}
		s.delayDirty = false
	}
	r = r.Intersect(s.client)
	if r.Empty() {
		return
	}
	body := s.body()
	if s.offset == 0 {
		s.buf.blit(dc, r)
	} else {
		s.buf.blit(dc, r.Intersect(box(0, 0, body.Min.X, s.client.Max.Y)))
		s.buf.blit(dc, r.Intersect(box(body.Min.X, 0, s.client.Max.X, body.Min.Y)))
		q := r.Intersect(body)
		if !q.Empty() {
			g("BitBlt", dc, q.Min.X, q.Min.Y, q.Dx(), q.Dy(), s.buf.dc, q.Min.X, q.Min.Y+s.offset, 0xcc0020)
		}
	}
	if track := s.scrollTrack(); s.scrollLimit() > 0 && track.Overlaps(r) {
		top, h := s.scrollbar()
		brush := g("GetStockObject", 18)
		background := winrect(track.Intersect(r))
		g("SetDCBrushColor", dc, colorref(tone(0xe9eef4, 0x242d3c)))
		u("FillRect", dc, ptr(&background), brush)
		bar := winrect(box(track.Min.X+2, top, track.Max.X-2, top+h).Intersect(r))
		g("SetDCBrushColor", dc, colorref(tone(0x98afc9, 0x627f9c)))
		u("FillRect", dc, ptr(&bar), brush)
	}
}
func (s *settingsWindow) page(i int) {
	if i < 0 || i >= len(sections) {
		return
	}
	m := &s.model
	m.page, m.focus, m.query, m.notice, m.repoError = i, -1, "", "", ""
	s.offset, s.wheel = 0, 0
	u("SetWindowTextW", s.search, "")
	u("SetFocus", s.w)
	s.showFields()
	s.refresh()
}
func (s *settingsWindow) tell(message string) {
	s.model.notice = message
	u("SetTimer", s.w, 1, 2800, 0)
	s.refresh()
}
func (s *settingsWindow) launch(a *app, id int) {
	if id == toolTeach && a.movie.active() {
		s.tell("请先结束当前录屏")
		return
	}
	if a.long.w != 0 && id != toolLibrary {
		s.tell("请先结束滚动长截图")
		return
	}
	a.launchTool(id)
}
func (s *settingsWindow) activate(a *app, v choice) {
	if s.w == 0 || a.modal {
		return
	}
	m := &s.model
	p := &a.prefs
	m.notice = ""
	i := v.arg
	switch v.op {
	case doClose:
		s.close()
		return
	case doMin:
		s.minimize()
		return
	case doZoom:
		s.zoom()
		return
	case doPage:
		s.page(i)
		return
	case doResetSearch:
		s.page(m.page)
		return
	case doLaunch:
		s.launch(a, i)
		return
	case doMode:
		p.applyMode(i)
		a.compactSoon()
	case doTheme:
		p.Theme = i
		a.applyTheme()
	case doStartup:
		p.Startup = 2 * i
	case doFPS:
		p.FPS = 15 * (1 + i)
	case doGap:
		p.Gap = gaps[i]
	case doEffect:
		p.Effect = i
	case doOCR:
		p.English = i != 0
	case doGroup:
		a.bind(i)
	case doNative:
		a.setNative(!a.native.wanted)
	case doRebind:
		a.bind(a.scheme)
		a.setNative(true)
		if a.native.routes.active() == allKeys {
			s.tell("快捷键已重新绑定")
		} else {
			s.tell("部分按键有冲突，请检查备用键")
		}
	case doPeek:
		a.autoPeek = !a.autoPeek
		a.dismissPeek()
	case doHistory:
		a.pause()
	case doMemory:
		p.Lean = !p.Lean
		a.compactSoon()
	case doPointer:
		p.NoPointer = !p.NoPointer
	case doLast:
		p.ForgetSelection = !p.ForgetSelection
		if p.ForgetSelection {
			a.lastRegion = rect{}
		}
	case doClear:
		a.clear(i == 1)
		s.refresh()
		return
	case doClipboard:
		a.open()
		return
	case doRepo:
		url := p.repositoryURL()
		if url == "" {
			s.page(pageAbout)
			s.focusRepo()
			return
		}
		if call(shell, "ShellExecuteW", s.w, "open", url, 0, 0, 1) <= 32 {
			s.tell("浏览器未能打开仓库")
		}
		return
	case doRepoSave:
		repo, ok := validateRepo(readEditText(s.repo))
		if !ok {
			m.repoError = "请填写 github.com 上的 用户名/仓库名，不含分支、参数或其他路径。"
			s.refresh()
			u("SetFocus", s.repo)
			return
		}
		p.Repository = repo
		p.HideExample = false
		u("SetWindowTextW", s.repo, repo)
		m.repoError = ""
		m.repoDirty = false
		s.tell("已更新左下角仓库链接")
	case doRepoClear, doRepoReset:
		p.Repository = ""
		p.HideExample = v.op == doRepoClear
		m.repoError = ""
		m.repoDirty = false
		u("SetWindowTextW", s.repo, "")
	case doHelp, doCode:
		exe, err := os.Executable()
		file := "使用说明.txt"
		if v.op == doCode {
			file = "src"
		}
		path := filepath.Join(filepath.Dir(exe), file)
		if _, stat := os.Stat(path); err != nil || stat != nil || call(shell, "ShellExecuteW", s.w, "open", path, 0, 0, 1) <= 32 {
			s.tell("请先完整解压发布包")
		}
		return
	default:
		return
	}
	a.saveKeys()
	s.refresh()
}
func (s *settingsWindow) key(m message) bool {
	if s.w == 0 || m.msg != 0x100 || root.modal || m.hwnd != s.w && m.hwnd != s.search && m.hwnd != s.repo {
		return false
	}
	k := int(m.wp)
	model := &s.model
	edit := m.hwnd == s.search || m.hwnd == s.repo
	ctrl, shift := held(17), held(16)
	if m.lp&(1<<30) != 0 && (k == 13 || k == 27 || k == 32 && !edit || !edit && k >= '1' && k <= '9') {
		return true
	}
	switch {
	case k == 27:
		if model.query != "" {
			s.page(model.page)
		} else {
			s.close()
		}
	case ctrl && k == 'K':
		u("SetFocus", s.search)
		send(s.search, 0xb1, 0, -1)
	case ctrl && k == 'A' && edit:
		send(m.hwnd, 0xb1, 0, -1)
	case ctrl && k == 'L':
		s.page(pageAbout)
		s.focusRepo()
	case k == 13 && m.hwnd == s.repo:
		s.activate(&root, choice{doRepoSave, 0})
	case k == 13 && m.hwnd == s.search:
		if pages := matchingPages(model.query); len(pages) > 0 && model.searching() {
			s.page(pages[0])
		} else {
			u("SetFocus", s.w)
		}
	case k == 9:
		n := len(model.spots)
		if n == 0 {
			return true
		}
		if m.hwnd == s.search && model.editing() && !shift {
			s.focusRepo()
			return true
		}
		if m.hwnd == s.repo && shift {
			u("SetFocus", s.search)
			return true
		}
		if edit {
			if shift {
				model.focus = n - 1
			} else {
				model.focus = 0
			}
			u("SetFocus", s.w)
		} else if model.focus == -1 && shift {
			model.focus = n - 1
		} else {
			dir := 1
			if shift {
				dir = -1
			}
			model.focus += dir
			if model.focus >= n || model.focus < 0 {
				model.focus = -1
				u("SetFocus", s.search)
			}
		}
		if model.focus >= 0 && model.focus < n {
			q := model.spots[model.focus].r
			if q.Min.X >= railW && q.Min.Y >= centerHeader {
				s.reveal(q.Min.Y, q.Max.Y)
			}
		}
		s.refresh()
	case edit:
		return false
	case k == 33:
		s.scrollTo(s.offset - s.body().Dy() + s.grid.n(35))
	case k == 34:
		s.scrollTo(s.offset + s.body().Dy() - s.grid.n(35))
	case k == 36:
		s.scrollTo(0)
	case k == 35:
		s.scrollTo(s.scrollLimit())
	case ctrl && k >= '1' && k <= '8':
		s.page(k - '1')
	case k >= 49 && k <= 57 && model.page == pageTools && !model.searching():
		s.launch(&root, k-49)
	case k == 38 || k == 40:
		dir := 1
		if k == 38 {
			dir = -1
		}
		s.page((model.page + dir + len(sections)) % len(sections))
	case k == 37 || k == 39:
		if model.focus >= 0 && model.focus < len(model.spots) && model.spots[model.focus].action.op == doDelay {
			v := 60
			if k == 37 {
				v = -60
			}
			root.prefs.HoverMS = clamp(root.prefs.HoverMS+v, 180, 1020)
			root.saveKeys()
			s.refresh()
		}
	case k == 13 || k == 32:
		if model.focus >= 0 && model.focus < len(model.spots) {
			s.activate(&root, model.spots[model.focus].action)
		}
	default:
		return false
	}
	return true
}
func (s *settingsWindow) mousePoint(lp uintptr) pt {
	return centerPoint(clientPoint(lp), &s.grid, s.body(), s.offset)
}
func (s *settingsWindow) slide(x int) {
	v := delayAt(x)
	if v != root.prefs.HoverMS {
		root.prefs.HoverMS = v
		if !s.dirty && s.grid.RGBA != nil {
			if q := s.model.delayPatch(&s.grid); !q.Empty() {
				s.delayDirty = true
				r := winrect(q.Sub(point(0, s.offset)).Intersect(s.body()))
				u("InvalidateRect", s.w, ptr(&r), 0)
				return
			}
		}
		s.refresh()
	}
}
func centerProc(w handle, msg uint32, wp, lp uintptr) uintptr {
	s := &root.center
	if w != s.w || w == 0 {
		return u("DefWindowProcW", w, msg, wp, lp)
	}
	switch msg {
	case 0x14:
		return 1
	case 0xf:
		paint(w, s.paint)
		return 0
	case 0x5:
		if wp == 1 {
			s.release()
		} else {
			s.layout()
		}
		return 0
	case 0x2e0, 0x7e:
		if !s.placing && u("IsIconic", w) == 0 {
			s.fit(cursor())
		}
		return 0
	case 0x6:
		if wp&0xffff != 0 {
			s.refresh()
		}
	case 0x133:
		background := tone(0xffffff, 0x222b39)
		if lp == s.repo {
			background = tone(0xf1f4f8, 0x2b3546)
		}
		g("SetTextColor", wp, colorref(tone(0x172235, 0xeff4fe)))
		g("SetBkColor", wp, colorref(background))
		g("SetDCBrushColor", wp, colorref(background))
		return g("GetStockObject", 18)
	case 0x111:
		if wp>>16 == 0x300 {
			if lp == s.search {
				s.model.query = readEditText(s.search)
				s.offset, s.wheel = 0, 0
				s.model.focus = -1
				s.showFields()
			} else if lp == s.repo {
				s.model.repoError = ""
				s.model.repoDirty = readEditText(s.repo) != root.prefs.Repository
			}
			s.refresh()
		}
		return 0
	case 0x201, 0x203:
		if root.visible {
			root.hide()
		}
		if root.modal || s.grid.scale <= 0 {
			return 0
		}
		q := clientPoint(lp)
		if track := s.scrollTrack(); s.scrollLimit() > 0 && q.In(track) {
			top, h := s.scrollbar()
			s.scrollGrip = q.Y - top
			if q.Y < top || q.Y >= top+h {
				s.scrollGrip = h / 2
			}
			s.scrollDrag = true
			u("SetCapture", w)
			s.scrollTo(scrollOffset(q.Y-s.scrollGrip, track.Min.Y, track.Dy()-h, s.scrollLimit()))
			return 0
		}
		p := s.mousePoint(lp)
		h, _ := s.model.hit(p)
		if h.op == 0 && p.Y < 64 {
			if msg == 0x203 {
				s.zoom()
			} else {
				u("ReleaseCapture")
				send(w, 0xa1, 2, 0)
			}
			return 0
		}
		if s.model.focus >= 0 {
			s.model.focus = -1
			s.refresh()
		}
		if point(p.X, p.Y).In(box(250, 76, 571, 111)) && h.op == 0 {
			u("SetFocus", s.search)
			return 0
		}
		u("SetFocus", w)
		if h.op == 0 {
			return 0
		}
		s.down = true
		s.pressed = h
		u("SetCapture", w)
		if h.op == doDelay {
			s.dragStart = root.prefs.HoverMS
			s.slide(p.X)
		}
		return 0
	case 0x200:
		if s.scrollDrag {
			track := s.scrollTrack()
			_, h := s.scrollbar()
			s.scrollTo(scrollOffset(clientPoint(lp).Y-s.scrollGrip, track.Min.Y, track.Dy()-h, s.scrollLimit()))
			return 0
		}
		if s.grid.scale <= 0 {
			return 0
		}
		p := s.mousePoint(lp)
		if s.down && s.pressed.op == doDelay {
			s.slide(p.X)
		}
		if h, _ := s.model.hit(p); h.op != 0 {
			u("SetCursor", u("LoadCursorW", 0, 32649))
		}
		return 0
	case 0x202:
		if s.scrollDrag {
			s.scrollDrag = false
			u("ReleaseCapture")
			return 0
		}
		if !s.down || s.grid.scale <= 0 {
			return 0
		}
		s.down = false
		press := s.pressed
		u("ReleaseCapture")
		p := s.mousePoint(lp)
		if press.op == doDelay {
			s.slide(p.X)
			root.saveKeys()
			s.refresh()
			return 0
		}
		h, _ := s.model.hit(p)
		if press == h && clientPoint(lp).In(s.client) {
			s.activate(&root, h)
		}
		return 0
	case 0x215:
		s.scrollDrag = false
		if s.down && s.pressed.op == doDelay {
			root.prefs.HoverMS = s.dragStart
			s.refresh()
		}
		s.down = false
		return 0
	case 0x113:
		u("KillTimer", w, wp)
		s.model.notice = ""
		s.refresh()
		return 0
	case 0x10:
		s.close()
		return 0
	case 2:
		s.release()
		*s = settingsWindow{}
		return 0
	}
	return u("DefWindowProcW", w, msg, wp, lp)
}
