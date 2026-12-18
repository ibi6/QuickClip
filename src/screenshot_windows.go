//go:build windows && (amd64 || arm64)

package main

import (
	"errors"
	"fmt"
	"image"
	"path/filepath"
	"syscall"
	"time"
	"unsafe"
)

type captureWindow struct {
	band      []byte
	staging   buffer
	layer     annotations
	region    handle
	updates   regionData
	barCanvas *canvas
	snip
	raw                                 buffer
	k                                   float64
	corner, bar                         pt
	work                                rect
	previous, oldHint, oldBar, oldMarks rect
	labelCanvas                         *canvas
	painted                             bool
	hover                               int
	restorePanel                        bool
	restorePanelTools                   bool
	restoreCenter                       bool
}

type captureOrigin struct {
	panel, tools, center bool
}

func (s *captureWindow) origin() captureOrigin {
	return captureOrigin{panel: s.restorePanel, tools: s.restorePanelTools, center: s.restoreCenter}
}

func (s *captureWindow) release() {
	s.staging.free()
	s.raw.free()
	if s.region != 0 {
		g("DeleteObject", s.region)
	}
	*s = captureWindow{}
}
func (a *app) beginShot() {
	if a.long.w != 0 {
		a.notify("请先复制、保存或关闭当前长截图")
		return
	}
	if a.shooting || a.modal {
		return
	}
	if a.movie.state == saved {
		a.movie.close()
	}
	a.cancelPaste()
	a.shooting = true
	// Keep the entry point so a cancelled or completed capture can return the
	// user to the same workspace without stealing focus from the app they were
	// capturing. The panel is hidden below, while the settings center is
	// minimized because it owns a separate top-level window.
	a.shot.restorePanel = a.visible
	a.shot.restorePanelTools = a.p.tools
	a.shot.restoreCenter = a.center.visible()
	visible := a.shot.restorePanel || a.shot.restoreCenter
	a.center.minimize()
	a.hide()
	// Leave the input dispatch before capturing. Wait for the desktop compositor
	// only when our own panel was on-screen.
	u("PostMessageW", a.hwnd, grabMsg, 0, boolInt(visible))
}
func (a *app) stopShot() {
	a.stopShotWithRestore(true)
}

// stopShotWithRestore tears down the capture overlay. Transitions into the
// recorder and long-screenshot windows pass restore=false because those tools
// are the continuation of the current capture and should stay unobstructed.
func (a *app) stopShotWithRestore(restore bool) {
	if !a.shooting {
		return
	}
	origin := a.shot.origin()
	if !a.prefs.ForgetSelection && !a.shot.selection.Empty() && a.shot.mode == idle {
		a.lastRegion = a.shot.selection.Add(a.shot.corner)
	}
	a.shooting = false
	if a.overlay != 0 {
		u("ShowWindow", a.overlay, 0)
		a.overlayHidden = true
		u("ReleaseCapture")
	}
	a.shot.release()
	if restore {
		a.restoreCaptureOrigin(origin)
	}
}

// restoreCaptureOrigin brings back whichever QuickClip window launched the
// capture. SW_SHOWNOACTIVATE keeps the external application as the foreground
// window, which is important when a screenshot is copied and the user wants
// to continue working immediately.
func (a *app) restoreCaptureOrigin(origin captureOrigin) {
	if origin.center && a.center.w != 0 {
		u("ShowWindow", a.center.w, 4)
		a.center.refresh()
	}
	if origin.panel && a.hwnd != 0 {
		a.p.tools = origin.tools
		a.p.tileSel = 0
		a.p.hover = ""
		if origin.tools {
			u("ShowWindow", a.edit, 0)
		} else {
			u("ShowWindow", a.edit, 4)
		}
		a.visible = true
		u("ShowWindow", a.hwnd, 4)
		invalidate(a.hwnd)
	}
}
func (a *app) grab(flush bool) {
	if !a.shooting {
		return
	}
	s := &a.shot
	w, h := screenMetric(78), screenMetric(79)
	s.corner = point(screenMetric(76), screenMetric(77))
	if w < 1 || h < 1 || w*h > 36<<20 || !s.raw.ensure(w, h) {
		a.stopShot()
		popup(0, "虚拟桌面过大或可用内存不足。", 16)
		return
	}
	// A hotkey can reopen capture before the compositor has removed the
	// previous overlay. Never use that dimmed surface as the new source.
	if flush || a.overlayHidden {
		opt(dwm, "DwmFlush")
		a.overlayHidden = false
	}
	desktop := u("GetDC", 0)
	ok := g("BitBlt", s.raw.dc, 0, 0, w, h, desktop, s.corner.X, s.corner.Y, 0x40cc0020)
	u("ReleaseDC", 0, desktop)
	if ok == 0 {
		a.stopShot()
		popup(0, "无法读取当前桌面。", 16)
		return
	}
	g("GdiFlush")
	s.nativeBGRA = true
	s.frame = &image.RGBA{Pix: s.raw.data, Stride: w * 4, Rect: box(0, 0, w, h)}
	s.ink = swatches[0]
	s.hover = -1
	if a.overlay == 0 {
		// Keep the frozen desktop in its own redirected surface. Only composeBand
		// dims pixels, so the selection retains the original colors.
		a.overlay = u("CreateWindowExW", 0x80088, overlayClass, "轻贴截图", 0x80000000, s.corner.X, s.corner.Y, w, h, 0, 0, a.instance, 0)
		if a.overlay != 0 && u("SetLayeredWindowAttributes", a.overlay, 0, 255, 2) == 0 {
			u("SetWindowLongW", a.overlay, -20, 0x88)
		}
	}
	if a.overlay == 0 {
		a.stopShot()
		popup(0, "创建截图窗口失败。", 16)
		return
	}
	var square uint32 = 1
	opt(dwm, "DwmSetWindowAttribute", a.overlay, 33, ptr(&square), 4)
	// DWMWA_TRANSITIONS_FORCEDISABLED avoids a fade through the live desktop.
	opt(dwm, "DwmSetWindowAttribute", a.overlay, 3, ptr(&square), 4)
	u("SetWindowPos", a.overlay, -1, s.corner.X, s.corner.Y, w, h, 0x10)
	dpi := int(opt(user, "GetDpiForWindow", a.overlay))
	if dpi < 72 {
		dpi = 96
	}
	s.work = workArea(cursor()).Sub(s.corner).Intersect(s.frame.Rect)
	s.k = min(float64(dpi)/96, float64(s.work.Dx()-12)/barW)
	s.k = max(.5, s.k)
	u("ShowWindow", a.overlay, 5)
	u("SetForegroundWindow", a.overlay)
	u("SetFocus", a.overlay)
	// Paint the dimmed desktop synchronously so the capture state is visible on the first frame.
	invalidate(a.overlay)
	u("UpdateWindow", a.overlay)
	g("GdiFlush")
}
func (s *captureWindow) barHit(p pt) int {
	if s.selection.Empty() || s.mode != idle {
		return -1
	}
	return hitToolbar(s.k, s.bar, p, s.movie)
}
func (s *captureWindow) bracketLength() int { return max(10, int(18*s.k)) }

func (s *captureWindow) outline(dc handle, r rect) {
	brush := g("GetStockObject", 18)
	fill := func(q rect, c uint32) {
		q = q.Intersect(s.frame.Rect)
		if q.Empty() {
			return
		}
		area := winrect(q)
		g("SetDCBrushColor", dc, colorref(c))
		u("FillRect", dc, ptr(&area), brush)
	}
	d := max(1, int(1.5*s.k))
	shadow := tone(0x18233b, 0x05080b)
	glow := tone(0x477d92, 0x1a3446)
	col := brand
	if s.movie {
		col = tone(0xd13352, 0xff8597)
	}
	l, t, rr, bb := r.Min.X, r.Min.Y, r.Max.X, r.Max.Y
	outer := d + max(1, int(s.k))
	// A cool outer halo separates the selected content from the dimmed
	// desktop. It is deliberately restrained so the frame stays readable
	// over bright photos and dark applications alike.
	halo := outer + max(1, int(2*s.k))
	fill(box(l-halo, t-halo, rr+halo, t-outer), glow)
	fill(box(l-halo, bb+outer, rr+halo, bb+halo), glow)
	fill(box(l-halo, t-outer, l-outer, bb+outer), glow)
	fill(box(rr+outer, t-outer, rr+halo, bb+outer), glow)
	fill(box(l-outer, t-outer, rr+outer, t-d), shadow)
	fill(box(l-outer, bb+d, rr+outer, bb+outer), shadow)
	fill(box(l-outer, t-d, l-d, bb+d), shadow)
	fill(box(rr+d, t-d, rr+outer, bb+d), shadow)
	fill(box(l-d, t-d, rr+d, t), col)
	fill(box(l-d, bb, rr+d, bb+d), col)
	fill(box(l-d, t, l, bb), col)
	fill(box(rr, t, rr+d, bb), col)
	// Bright corner brackets make the frame legible while dragging and give
	// the finished selection a polished, intentional edge.
	cx, cy := min(s.bracketLength(), r.Dx()/2), min(s.bracketLength(), r.Dy()/2)
	line := max(1, int(s.k))
	bright := tone(0xf4ffff, 0xffdce4)
	for _, x := range []int{l - d, rr + d - line} {
		fill(box(x, t-d, x+line, t+cy), bright)
		fill(box(x, bb-cy, x+line, bb+d), bright)
	}
	for _, y := range []int{t - d, bb + d - line} {
		fill(box(l-d, y, l+cx, y+line), bright)
		fill(box(rr-cx, y, rr+d, y+line), bright)
	}
	if s.mode != idle {
		return
	}
	for _, x := range []int{l, (l + rr) / 2, rr} {
		for _, y := range []int{t, (t + bb) / 2, bb} {
			if x != l && x != rr && y != t && y != bb {
				continue
			}
			a := max(3, int(4*s.k))
			q := box(x-a, y-a, x+a, y+a)
			fill(q.Inset(-max(1, int(s.k))), shadow)
			fill(q, col)
			fill(q.Inset(1), white)
		}
	}
}
func (s *captureWindow) plan() patches {
	if !s.painted {
		var all patches
		all.add(s.frame.Rect)
		return all
	}
	// A moving edge also moves the brackets along both adjacent edges.
	pad := s.bracketLength()
	p := selectionPatches(s.previous, s.selection, pad)
	// Include the handles exactly when switching between drag and rest. The
	// desktop itself need not be invalidated on every button down or release.
	wasIdle, nowIdle := !s.oldBar.Empty(), s.mode == idle && !s.selection.Empty()
	if wasIdle != nowIdle {
		q := s.previous
		if nowIdle {
			q = s.selection
		}
		p.except(q.Inset(-pad), q.Inset(pad))
	}
	p.add(s.oldHint)
	p.add(s.oldBar)
	p.add(s.oldMarks)
	p.add(s.decoration())
	return p
}
func (s *captureWindow) hintPosition(w, h int) pt {
	r := s.selection
	if r.Empty() {
		x := s.work.Min.X + (s.work.Dx()-w)/2
		maxX := max(0, s.frame.Rect.Dx()-w)
		maxY := max(0, s.frame.Rect.Dy()-h)
		return point(clamp(x, 0, maxX), clamp(s.work.Min.Y+32, 0, maxY))
	}
	x, y := r.Min.X, r.Min.Y-h-8
	if y < 0 {
		y = r.Min.Y + 8
	}
	// A narrow work area can be smaller than the instruction pill. Keep the
	// pill anchored to the frame instead of allowing a negative clamp range
	// to move it partly off-screen.
	maxX := max(0, s.frame.Rect.Dx()-w)
	maxY := max(0, s.frame.Rect.Dy()-h)
	return point(clamp(x, 0, maxX), clamp(y, 0, maxY))
}
func (s *captureWindow) invalidateDrag(w handle) {
	if !s.painted {
		invalidate(w)
		return
	}
	ps := s.plan()
	g := canvas{scale: s.k}
	hw := 210
	if s.selection.Empty() {
		hw = 560
	} else if s.mode == idle {
		ps.add(g.r(0, 0, barW, barHeight(s.movie)).Add(barPosition(&s.snip, s.k, s.work)))
	}
	hr := g.r(0, 0, hw, 32)
	ps.add(hr.Add(s.hintPosition(hr.Dx(), hr.Dy())))
	var area rect32
	for _, q := range ps.areas[:ps.n] {
		area = winrect(q)
		u("InvalidateRect", w, ptr(&area), 0)
	}
}
func (s *captureWindow) draw(dc handle, dirty rect) {
	if s.frame == nil || s.k == 0 {
		return
	}
	r := s.selection
	layer := s.layer.update(&s.snip)
	if s.updates.count == 0 {
		s.drawArea(dc, dirty, layer)
	} else {
		for _, q := range s.updates.rects[:s.updates.count] {
			s.drawArea(dc, q.rect(), layer)
		}
	}
	s.previous = r
	s.painted = true
	s.oldMarks = rect{}
	if layer != nil {
		s.oldMarks = layer.Rect
	}
	if !r.Empty() {
		s.outline(dc, r)
	}
	hint := shotLabel(&s.snip, s.k, s.hover, s.labelCanvas)
	s.labelCanvas = hint
	w, h := hint.Rect.Dx(), hint.Rect.Dy()
	pos := s.hintPosition(w, h)
	drawHUD(dc, hint, pos)
	s.oldHint = hint.Rect.Add(pos)
	s.oldBar = rect{}
	if !r.Empty() && s.mode == idle {
		s.bar = barPosition(&s.snip, s.k, s.work)
		c := renderToolbar(&s.snip, s.k, s.hover, s.barCanvas)
		s.barCanvas = c
		drawHUD(dc, c, s.bar)
		s.oldBar = c.Rect.Add(s.bar)
	}

}
func (a *app) shotAction(i int) {
	s := &a.shot
	if i == 8 {
		a.stopShot()
		return
	}
	if i == 12 && s.frame != nil && s.mode == idle {
		if !s.movie && a.movie.active() {
			a.notify("录屏正在进行中")
			return
		}
		if !s.movie && len(s.marks) > 0 {
			a.modal = true
			ok := popup(a.overlay, "录屏捕获实时画面，截图标注不会录入。切换到录屏并清除标注？", 4|0x20|0x100) == 6
			a.modal = false
			if !ok || s.frame == nil {
				return
			}
			s.marks = nil
			s.layer = annotations{}
		}
		s.quick = 0
		s.movie = !s.movie
		if s.fps == 0 {
			s.fps = a.prefs.fps()
			s.pointer = !a.prefs.NoPointer
		}
		s.tool = moveTool
		s.hover = -1
		invalidate(a.overlay)
		return
	}
	if s.frame == nil || s.selection.Empty() || s.mode != idle {
		return
	}
	switch i {
	case 22:
		a.beginScroll()
		return
	case 13:
		s.sound = !s.sound
	case 14:
		if !s.lesson.enabled {
			s.pointer = !s.pointer
		} else if !s.pointer {
			s.pointer = true
			s.lesson.effect = 0
		} else if s.lesson.effect == 2 {
			s.pointer = false
			s.lesson.effect = 0
		} else {
			s.lesson.effect++
		}
	case 18, 19:
		if s.lesson.enabled != (i == 19) {
			a.prefs.toggleLesson(&s.snip)
		}
	case 20:
		s.lesson.mic = !s.lesson.mic
	case 21:
		if !s.lesson.enabled {
			a.prefs.toggleLesson(&s.snip)
		} else {
			s.lesson.nextGap()
		}
	case 15:
		if s.fps == 30 {
			s.fps = 15
		} else {
			s.fps = 30
		}
	case 16:
		s.selection = s.frame.Rect
		s.hover = -1
	case 17:
		if !s.movie || a.movie.active() {
			return
		}
		config, err := configureMovie(s.selection.Add(s.corner), s.fps, s.sound, s.pointer)
		if err != nil {
			a.modal = true
			popup(a.overlay, err.Error(), 48)
			a.modal = false
			return
		}
		config.lesson = s.lesson
		origin := s.origin()
		a.stopShotWithRestore(false)
		a.movie.launch(config)
		if a.movie.w == 0 {
			a.restoreCaptureOrigin(origin)
		}
		return
	case 0, 1, 2, 3, 4:
		s.tool = i
	case 5:
		for j, v := range swatches {
			if v == s.ink {
				s.ink = swatches[(j+1)%len(swatches)]
				break
			}
		}
	case 6:
		s.undo()
		s.layer.count = -1
	case 7:
		if path := a.choosePNG(a.overlay); path != "" && s.frame != nil {
			g("GdiFlush")
			var img *image.RGBA
			var e *entry
			if allowedPixels(s.selection.Dx(), s.selection.Dy()) {
				e = s.clipWithLayer(&s.layer)
			} else {
				img = s.result()
			}
			a.stopShot()
			a.saveLater(path, img, e)
			return
		}
	case 10, 11:
		g("GdiFlush")
		e := s.clipWithLayer(&s.layer)
		center := s.corner.Add(s.selection.Min.Add(s.selection.Max).Div(2))
		a.stopShot()
		if i == 10 {
			a.ocr.open(e)
		} else {
			a.floating.show(e, center)
		}
		return
	case 9:
		g("GdiFlush")
		e := s.clipWithLayer(&s.layer)
		if !a.copyResult(e) {
			a.modal = true
			popup(a.overlay, "剪贴板正忙，请稍后重试或按 Ctrl + S 保存。", 48)
			a.modal = false
			return
		}
		a.stopShot()
		return
	}
	if i <= 5 || i >= 13 && i <= 15 || i >= 18 {
		s.refreshHUD(a.overlay)
	} else {
		s.invalidateDrag(a.overlay)
	}
}
func shotProc(w handle, m uint32, wp, lp uintptr) uintptr {
	a := &root
	s := &a.shot
	switch m {
	case 0x14:
		return 1
	case 0xf:
		s.paintWindow(w)
		return 0
	case 0x10:
		a.stopShot()
		return 0
	case 0x1c:
		if wp == 0 && a.shooting && !a.modal && s.frame != nil && w == a.overlay && u("IsWindowVisible", w) != 0 {
			a.stopShot()
		}
		return 0
	}
	if !a.shooting || s.frame == nil || a.modal {
		return u("DefWindowProcW", w, m, wp, lp)
	}
	p := clientPoint(lp)
	switch m {
	case 0x100:
		ctrl := held(0x11)
		switch {
		case wp == 27:
			a.stopShot()
		case wp == 32 && !ctrl && s.mode == idle && len(s.marks) == 0:
			if r := a.lastRegion.Sub(s.corner); !a.prefs.ForgetSelection && !r.Empty() && r.In(s.frame.Rect) {
				s.selection = r
				s.hover = -1
				s.invalidateDrag(w)
			} else {
				a.notify("没有适用于当前桌面的选区")
			}
		case wp == 'R' && !ctrl && lp&(1<<30) == 0:
			a.shotAction(12)
		case s.movie && wp == 'J' && !ctrl && lp&(1<<30) == 0 && s.mode == idle:
			a.prefs.toggleLesson(&s.snip)
			invalidate(a.overlay)
		case s.movie && wp == 13:
			if lp&(1<<30) == 0 {
				a.shotAction(17)
			}
		case s.movie && !(ctrl && wp == 'A'):
			return 0
		case wp == 'L' && !ctrl && lp&(1<<30) == 0:
			a.shotAction(22)
		case wp == 'T':
			a.shotAction(10)
		case wp == 'F':
			a.shotAction(11)
		case wp == 'K' && s.mode == idle:
			a.pickAt(cursor().Sub(s.corner))
		case wp == 13 || ctrl && wp == 'C':
			if id := s.takeQuick(); id != 0 {
				a.shotAction(id)
			} else {
				a.shotAction(9)
			}
		case ctrl && wp == 'S':
			a.shotAction(7)
		case ctrl && wp == 'Z':
			a.shotAction(6)
		case ctrl && wp == 'A':
			s.selection = s.frame.Rect
			s.mode = idle
			u("ReleaseCapture")
			s.invalidateDrag(w)
		case wp >= '1' && wp <= '5':
			a.shotAction(int(wp - '1'))
		}
		return 0
	case 0x204:
		a.stopShot()
		return 0
	case 0x203:
		if !s.movie && s.barHit(p) == -1 && p.In(s.selection) && s.tool == moveTool {
			a.shotAction(9)
		}
		return 0
	case 0x201:
		if s.quick == toolColor && !s.movie {
			a.pickAt(p)
			return 0
		}
		if hit := s.barHit(p); hit != -1 {
			if hit >= 0 {
				a.shotAction(hit)
			}
			return 0
		}
		s.down(p, max(2, int(2*s.k+.5)))
		s.hover = -1
		u("SetCapture", w)
		s.invalidateDrag(w)
		return 0
	case 0x200:
		if s.mode != idle {
			last := s.selection
			s.drag(p)
			if s.mode == marking || s.selection != last {
				s.invalidateDrag(w)
			}
		} else {
			hit := s.barHit(p)
			if hit != s.hover {
				s.hover = hit
				s.refreshHUD(w)
			}
			cur := 32515
			if hit >= 0 {
				cur = 32649
			} else if s.tool == moveTool {
				switch s.hit(p, max(2, int(2*s.k+.5))*3) {
				case 1, 2:
					cur = 32644
				case 4, 8:
					cur = 32645
				case 5, 10:
					cur = 32642
				case 6, 9:
					cur = 32643
				default:
					if p.In(s.selection) {
						cur = 32646
					}
				}
			}
			u("SetCursor", u("LoadCursorW", 0, cur))
		}
		return 0
	case 0x202:
		if s.mode != idle {
			s.up(p)
			u("ReleaseCapture")
			if id := s.takeQuick(); id != 0 {
				a.shotAction(id)
				if !a.shooting {
					return 0
				}
			}
			s.work = workArea(cursor()).Sub(s.corner).Intersect(s.frame.Rect)
			s.k = max(.5, min(s.k, float64(s.work.Dx()-12)/barW))
			s.bar = barPosition(&s.snip, s.k, s.work)
			s.invalidateDrag(w)
		}
		return 0
	case 0x215:
		if s.mode != idle {
			s.mode = idle
			s.selection = s.initial
			s.invalidateDrag(w)
		}
		return 0
	case 0x7e:
		a.stopShot()
		return 0
	}
	return u("DefWindowProcW", w, m, wp, lp)
}

type openFileName struct {
	size               uint32
	owner, instance    handle
	filter, custom     *uint16
	maxCustom, index   uint32
	file               *uint16
	maxFile            uint32
	fileTitle          *uint16
	maxTitle           uint32
	initial, title     *uint16
	flags              uint32
	offset, ext        uint16
	defaultExt         *uint16
	data, hook         handle
	template           *uint16
	reserved           handle
	reserved2, flagsEx uint32
}

func saveDialog(owner handle, ext, desc string) (string, error) {
	var buf [32768]uint16
	putWide(buf[:], "QuickClip-"+time.Now().Format("20060102-150405")+"."+ext)
	filter := append(syscall.StringToUTF16(desc+" (*."+ext+")"), syscall.StringToUTF16("*."+ext)...)
	filter = append(filter, 0)
	ofn := openFileName{owner: owner, file: &buf[0], maxFile: uint32(len(buf)), filter: &filter[0], index: 1, title: utf("另存为" + desc), defaultExt: utf(ext), flags: 0x80000 | 0x800 | 0x2 | 0x8 | 0x4}
	ofn.size = uint32(unsafe.Sizeof(ofn))
	if call(common, "GetSaveFileNameW", ptr(&ofn)) == 0 {
		if code := call(common, "CommDlgExtendedError"); code != 0 {
			return "", fmt.Errorf("文件对话框错误 0x%x", code)
		}
		return "", nil
	}
	path := syscall.UTF16ToString(buf[:])
	if path == "" {
		return "", errors.New("文件名为空")
	}
	return path, nil
}

const saveReady = 0x8007

func (a *app) choosePNG(owner handle) string {
	a.modal = true
	defer func() { a.modal = false }()
	if a.saving != nil {
		popup(owner, "上一张图片正在保存，请稍后再试。", 64)
		return ""
	}
	path, err := saveDialog(owner, "png", "PNG 图片")
	if err != nil {
		popup(owner, "无法选择保存位置\n"+err.Error(), 16)
		return ""
	}
	return path
}
func (a *app) saveLater(path string, img *image.RGBA, e *entry) {
	a.startSave(path, func() error {
		if e != nil {
			return writeEntryPNG(path, e)
		}
		return writePNG(path, img)
	})
}
func (a *app) startSave(path string, write func() error) {
	ch := make(chan saveResult, 1)
	a.saving = ch
	hwnd := a.hwnd
	go func() {
		ch <- saveResult{path, write()}
		u("PostMessageW", hwnd, saveReady, 0, 0)
	}()
}
func (a *app) finishSave(wait bool) {
	if a.saving == nil {
		return
	}
	var result saveResult
	if wait {
		result = <-a.saving
	} else {
		select {
		case result = <-a.saving:
		default:
			return
		}
	}
	a.saving = nil
	if result.err != nil {
		if wait {
			popup(0, "保存失败\n"+result.err.Error(), 16)
		} else {
			a.notify("保存失败 " + result.err.Error())
		}
	} else if !wait {
		if a.visible {
			a.flash("已保存 PNG 图片")
		} else {
			a.notify("已保存 " + filepath.Base(result.path))
		}
	}
}

func (s *captureWindow) refreshHUD(w handle) {
	for _, q := range []rect{s.oldHint, s.oldBar} {
		if !q.Empty() {
			r := winrect(q)
			u("InvalidateRect", w, ptr(&r), 0)
		}
	}
}
