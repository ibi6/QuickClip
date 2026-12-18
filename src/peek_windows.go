//go:build windows && (amd64 || arm64)

package main

import "unsafe"

const peekClass = "QuickClip.Preview.1"

type peekUI struct {
	w      handle
	e      *entry
	k      float64
	manual bool
	batch  bool
	frame  *canvas
}

func (a *app) dismissPeek() {
	if a.peek.e == nil {
		return
	}
	u("KillTimer", a.hwnd, tPeek)
	w := a.peek.w
	a.peek = peekUI{}
	if w != 0 {
		u("DestroyWindow", w)
	}
}

func (a *app) queuePeek() {
	e := a.p.current()
	if len(a.p.batch) > 0 || !a.autoPeek || e == nil || a.p.hover != "use" || a.modal || a.p.paused || a.movie.active() || !(e.kind == imageKind || e.isSwatch()) {
		return
	}
	a.peek.e = e
	u("SetTimer", a.hwnd, tPeek, a.prefs.HoverMS, 0)
}
func (a *app) showPeek(manual bool) {
	e := a.p.current()
	batch := manual && len(a.p.batch) > 0
	if batch && e == nil {
		e = a.p.batch[0]
	}
	if e == nil || !a.visible || a.modal || a.shooting {
		a.dismissPeek()
		return
	}
	if manual {
		open := a.peek.w != 0
		a.dismissPeek()
		if open {
			return
		}
	} else {
		if a.peek.manual || a.peek.w != 0 || a.peek.e == nil {
			return
		}
		var p point32
		if a.peek.e != e || a.movie.active() || a.p.paused || u("GetCursorPos", ptr(&p)) == 0 || u("ScreenToClient", a.hwnd, ptr(&p)) == 0 {
			a.dismissPeek()
			return
		}
		name, index := a.p.hit(int(float64(p.X)/a.k), int(float64(p.Y)/a.k))
		if name != "use" || index != a.p.sel {
			a.dismissPeek()
			return
		}
	}
	var pos rect32
	if u("GetWindowRect", a.hwnd, ptr(&pos)) == 0 {
		a.dismissPeek()
		return
	}
	b := pos.rect()
	r, k := placePeek(workArea(b.Min.Add(b.Max).Div(2)), b, a.k, a.p.sel-a.p.offset, manual)
	if r.Empty() {
		a.dismissPeek()
		return
	}
	w := u("CreateWindowExW", 0x80800a8, peekClass, "轻贴 · 预览", 0x80000000, r.Min.X, r.Min.Y, r.Dx(), r.Dy(), a.hwnd, 0, a.instance, 0)
	if w == 0 {
		a.dismissPeek()
		return
	}
	a.peek = peekUI{w: w, e: e, k: k, manual: manual, batch: batch}
	var round uint32 = 2
	opt(dwm, "DwmSetWindowAttribute", w, 33, ptr(&round), 4)
	opt(user, "SetWindowDisplayAffinity", w, 0x11)
	u("SetLayeredWindowAttributes", w, 0, 255, 2)
	u("ShowWindow", w, 4)
}
func peekProc(w handle, m uint32, wp, lp uintptr) uintptr {
	switch m {
	case 0x14:
		return 1
	case 0xf:
		paint(w, func(dc handle, _ rect) {
			if root.peek.w == w && root.peek.e != nil {
				p := &root.peek
				if p.frame == nil {
					if p.batch {
						p.frame = root.p.batchCard(p.k)
					} else {
						p.frame = previewCard(p.e, p.k)
					}
					swapRB(p.frame.Pix, p.frame.Pix)
				}
				drawNativeHUD(dc, p.frame, pt{})
			}
		})
		return 0
	}
	return u("DefWindowProcW", w, m, wp, lp)
}
func watchExit(w handle) {
	ev := struct {
		size, flags uint32
		window      handle
		ms          uint32
	}{flags: 2, window: w}
	ev.size = uint32(unsafe.Sizeof(ev))
	u("TrackMouseEvent", ptr(&ev))
}
func (a *app) navigate(old, offset int, hover string) {
	mask := a.p.navigation(old, offset, hover)
	if mask == 0 {
		return
	}
	if !a.peek.batch {
		a.dismissPeek()
	}
	if !a.visible || a.p.surface == nil || mask == panelAll || (a.partial == 0 && u("GetUpdateRect", a.hwnd, 0, 0) != 0) {
		invalidate(a.hwnd)
		return
	}
	a.partial |= mask
	a.p.surface.regions(mask, func(r rect) { q := winrect(r); u("InvalidateRect", a.hwnd, ptr(&q), 0) })
}
