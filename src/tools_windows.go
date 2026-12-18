//go:build windows && (amd64 || arm64)

package main

func (a *app) panelFocus() {
	if a.p.tools {
		u("SetFocus", a.hwnd)
	} else {
		u("SetFocus", a.edit)
	}
}
func (a *app) switchTools(on bool) {
	a.dismissPeek()
	a.p.tools = on
	a.p.tileSel = 0
	a.p.hover = ""
	if on {
		a.cancelPaste()
		a.p.clearBatch()
		a.p.sticky = false
		u("ShowWindow", a.edit, 0)
	} else {
		u("ShowWindow", a.edit, 4)
	}
	a.panelFocus()
	invalidate(a.hwnd)
}
func (a *app) selectTile(i int) {
	old := a.p.tileSel
	if old == i {
		return
	}
	a.p.tileSel = i
	if a.p.surface == nil || a.toolDirty == 0 && u("GetUpdateRect", a.hwnd, 0, 0) != 0 {
		invalidate(a.hwnd)
		return
	}
	mask := uint16((1 << old) | (1 << i))
	a.toolDirty |= mask
	a.p.surface.toolRegions(mask, func(r rect) { q := winrect(r); u("InvalidateRect", a.hwnd, ptr(&q), 0) })
}
func (a *app) toolsKey(k int) bool {
	switch {
	case k == 27:
		a.switchTools(false)
	case k == 13 || k == 32:
		a.launchTool(a.p.tileSel)
	case k >= '1' && k <= '9':
		a.launchTool(k - '1')
	case k >= 0x61 && k <= 0x69:
		a.launchTool(k - 0x61)
	case k == 9 || k >= 37 && k <= 40:
		a.selectTile(nextTile(a.p.tileSel, k, held(16)))
	case k == 0x71:
		a.openCenter()
	}
	return true
}
func (a *app) launchTool(id int) {
	switch id {
	case toolRecord:
		a.recordCommand()
	case toolTeach:
		if a.movie.active() {
			a.flash("请先结束当前录制")
			return
		}
		a.recordCommand()
		if a.shooting && a.shot.movie && !a.shot.lesson.enabled {
			a.prefs.toggleLesson(&a.shot.snip)
		}
	case toolBoard:
		a.toggleBoard()
	case toolLibrary:
		a.hide()
		a.movie.openFolder()
	case toolSpeech:
		a.hide()
		a.openSpeech()
	case toolShot, toolText, toolLong, toolPin, toolColor:
		if a.shooting {
			return
		}
		a.beginShot()
		if a.shooting {
			a.shot.quick = id
		}
	}
	if a.visible {
		invalidate(a.hwnd)
	}
}
func (a *app) pickAt(pos pt) {
	s := &a.shot
	if s.frame == nil || !pos.In(s.frame.Rect) {
		return
	}
	hex := s.hexAt(pos)
	if a.copyResult(&entry{kind: textKind, text: hex}) {
		a.stopShot()
		a.notify("已复制色值 " + hex)
	} else {
		a.notify("剪贴板正忙，请再试一次")
	}
}
