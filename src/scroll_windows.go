//go:build windows && (amd64 || arm64)

package main

import "time"

const scrollClass = "QuickClip.Long.1"

type scrollUI struct {
	quiet   int
	w       handle
	border  [4]handle
	k       float64
	area    rect
	page    scrollPage
	buf     buffer
	status  string
	paused  bool
	missing bool
	last    time.Time
}

func (l *scrollUI) close() {
	w, b := l.w, l.border
	l.buf.free()
	*l = scrollUI{}
	for _, edge := range b {
		if edge != 0 {
			u("DestroyWindow", edge)
		}
	}
	if w != 0 {
		u("KillTimer", w, 1)
		u("DestroyWindow", w)
	}
}
func (a *app) beginScroll() {
	s, l := &a.shot, &a.long
	r := s.selection.Add(s.corner)
	work := workArea(r.Min.Add(r.Max).Div(2))
	k := min(s.k, float64(work.Dx()-16)/scrollW)
	grid := canvas{scale: k}
	wh := grid.r(0, 0, scrollW, scrollH).Size()
	pos, ok := scrollPosition(r, work, wh)
	err := ""
	switch {
	case a.movie.active() || a.board.w != 0:
		err = "请先结束录屏或演示画布，再开始长截图。"
	case len(s.marks) != 0:
		err = "请先撤销截图标注，再开始滚动拼接。"
	case r.Dx() < 100 || r.Dy() < 120 || r.Dx()*r.Dy() > 8<<20:
		err = "请框选至少 100 × 120 像素、最多 8 百万像素的滚动区域。"
	case !ok:
		err = "请在选区上方或下方留出一行工具栏的位置，避免截到控件。"
	}
	if err != "" {
		a.modal = true
		popup(a.overlay, err, 64)
		a.modal = false
		return
	}
	origin := s.origin()
	l.k, l.area = k, r
	l.w = u("CreateWindowExW", 0x8000088, scrollClass, "轻贴 · 长截图", 0x80000000, pos.X, pos.Y, wh.X, wh.Y, 0, 0, a.instance, 0)
	if l.w == 0 {
		l.close()
		a.notify("无法创建长截图，请缩小选区")
		return
	}
	off := s.frame.PixOffset(s.selection.Min.X, s.selection.Min.Y)
	l.page.initRows(s.frame.Pix[off:], r.Dx(), r.Dy(), s.frame.Stride)
	a.stopShotWithRestore(false)
	// Individual 2px bars never obscure the content or consume pointer events.
	x, y, b, d := r.Min.X, r.Min.Y, r.Max.X, r.Max.Y
	for j, q := range []rect{box(x-2, y-2, b+2, y), box(x-2, d, b+2, d+2), box(x-2, y, x, d), box(b, y, b+2, d)} {
		e := u("CreateWindowExW", 0x80800a8, scrollClass, "", 0x80000000, q.Min.X, q.Min.Y, q.Dx(), q.Dy(), 0, 0, a.instance, 0)
		l.border[j] = e
		if e != 0 {
			u("SetLayeredWindowAttributes", e, 0, 244, 2)
			u("ShowWindow", e, 4)
		}
	}
	var round uint32 = 2
	opt(dwm, "DwmSetWindowAttribute", l.w, 33, ptr(&round), 4)
	u("ShowWindow", l.w, 4)
	l.last = time.Now()
	if u("SetTimer", l.w, 1, 210, 0) == 0 {
		l.close()
		a.restoreCaptureOrigin(origin)
		a.notify("无法启动长截图")
		return
	}
	invalidate(l.w)
}
func (l *scrollUI) pause(stop bool, label string) {
	if l.w == 0 {
		return
	}
	l.paused = stop
	l.quiet = 0
	l.status = label
	if stop {
		u("KillTimer", l.w, 1)
		l.buf.free()
	} else {
		l.last = time.Now()
		if u("SetTimer", l.w, 1, 210, 0) == 0 {
			l.status = "计时器不可用"
			l.paused = true
		}
	}
	invalidate(l.w)
}
func (l *scrollUI) read() {
	if l.w == 0 || l.paused || root.modal {
		return
	}
	if time.Since(l.last) >= scrollIdle {
		l.pause(true, "长时间未滚动，已暂停")
		return
	}
	if !l.buf.ensure(l.area.Dx(), l.area.Dy()) {
		l.pause(true, "内存不足，请保存已拼部分")
		l.missing = true
		return
	}
	dc := u("GetDC", 0)
	if dc == 0 {
		l.missing = true
		l.pause(true, "抓取中断")
		return
	}
	r := l.area
	ok := g("BitBlt", l.buf.dc, 0, 0, r.Dx(), r.Dy(), dc, r.Min.X, r.Min.Y, 0x40cc0020)
	g("GdiFlush")
	u("ReleaseDC", 0, dc)
	if ok == 0 {
		l.missing = true
		l.pause(true, "抓取中断")
		return
	}
	old := l.status
	state := l.page.feed(l.buf.data)
	l.missing = state == uncertain || state == scrollLimit
	if state == noMove {
		if l.quiet < 10 {
			l.quiet++
			if l.quiet == 10 && u("SetTimer", l.w, 1, 360, 0) == 0 {
				l.pause(true, "计时器不可用")
				return
			}
		}
	} else {
		if l.quiet >= 10 && u("SetTimer", l.w, 1, 210, 0) == 0 {
			l.pause(true, "计时器不可用")
			return
		}
		l.quiet = 0
	}
	switch state {
	case scrollLimit:
		l.pause(true, "到达容量上限，请保存")
		return
	case uncertain:
		l.status = "没对齐，请向上回滚一点"
	case noMove:
		l.status = ""
	case appendedPage:
		l.status = ""
		l.last = time.Now()
		invalidate(l.w)
	}
	if old != l.status {
		invalidate(l.w)
	}
}
func (l *scrollUI) finish(save bool) {
	if !l.paused {
		l.read()
	}
	if l.w == 0 {
		return
	}
	l.pause(true, "已暂停")
	if l.missing {
		root.modal = true
		yes := popup(l.w, "最后一屏未能拼入。只导出已经拼好的部分吗？\n选择「否」可以回滚页面，再点「继续」。", 4|0x30|0x100) == 6
		root.modal = false
		if !yes || l.w == 0 {
			return
		}
	}
	if save {
		path := root.choosePNG(l.w)
		if path != "" && l.w != 0 {
			page := l.page.output()
			l.close()
			root.startSave(path, func() error { return page.savePNG(path) })
		}
		return
	}
	e := l.page.entry()
	if e == nil {
		l.pause(true, "拼接数据不完整，请重试")
		return
	}
	if root.copyResult(e) {
		l.close()
		root.notify("长截图已复制")
	} else {
		l.pause(true, "剪贴板忙，请重试或保存")
	}
}
func scrollProc(w handle, m uint32, wp, lp uintptr) uintptr {
	l := &root.long
	if m == 0x14 {
		return 1
	}
	if m == 0xf {
		paint(w, func(dc handle, r rect) {
			if w == l.w && l.k > 0 {
				drawHUD(dc, scrollHUD(l.k, l.page.width, l.page.total, l.page.joins+1, l.status, l.paused), pt{})
			} else {
				brush := g("GetStockObject", 18)
				g("SetDCBrushColor", dc, colorref(0x7757fc))
				q := winrect(r)
				u("FillRect", dc, ptr(&q), brush)
			}
		})
		return 0
	}
	if w == l.w && !root.modal {
		switch m {
		case 0x113:
			if wp == 1 {
				l.read()
			}
			return 0
		case 0x10:
			l.close()
			return 0
		case 0x201:
			p := clientPoint(lp)
			x := int(float64(p.X) / l.k)
			switch {
			case x >= 417:
				l.close()
			case x >= 364:
				l.finish(false)
			case x >= 306:
				l.finish(true)
			case x >= 248:
				if l.paused {
					l.pause(false, "")
				} else {
					l.pause(true, "已暂停")
				}
			}
			return 0
		}
	}
	return u("DefWindowProcW", w, m, wp, lp)
}
