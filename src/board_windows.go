//go:build windows && (amd64 || arm64)

package main

import (
	"image"
	"time"
)

const (
	boardClass   = "QuickClip.Board.1"
	paletteClass = "QuickClip.BoardTools.1"
	boardKeyID   = 43
	passKeyID    = 44
)

type boardUI struct {
	w, layer, tools, prior handle
	hot, passHot, during   bool
	area                   rect
	k                      float64
	scene                  boardScene
	scratch                []byte
	hover                  int
}

func (b *boardUI) close() {
	if b.passHot {
		u("UnregisterHotKey", root.hwnd, passKeyID)
	}
	w, l, t := b.w, b.layer, b.tools
	*b = boardUI{hot: b.hot}
	for _, v := range []handle{t, l, w} {
		if v != 0 {
			u("DestroyWindow", v)
		}
	}
}
func (b *boardUI) front() {
	for _, w := range []handle{b.layer, b.tools, root.movie.w} {
		if w != 0 {
			u("SetWindowPos", w, -1, 0, 0, 0, 0, 0x13)
		}
	}
}
func (a *app) toggleBoard() {
	b := &a.board
	if a.modal || a.shooting {
		return
	}
	if b.w != 0 {
		b.close()
		return
	}
	if a.long.w != 0 {
		a.notify("请先结束滚动截图")
		return
	}
	if a.movie.active() && a.movie.state != running && a.movie.state != onHold {
		a.notify("请等待录屏开始或剪辑完成")
		return
	}
	a.hide()
	a.center.minimize()
	b.prior = u("GetForegroundWindow")
	if b.prior == a.movie.w {
		b.prior = 0
	}
	b.hover = -1
	r := workArea(cursor())
	if a.movie.active() {
		r = a.movie.config.area
		b.during = true
	}
	work := workArea(r.Min.Add(r.Max).Div(2))
	b.area = r
	makeWindow := func(ex int, name string, q rect) handle {
		return u("CreateWindowExW", ex, name, "轻贴 · 演示画板", 0x80000000, q.Min.X, q.Min.Y, q.Dx(), q.Dy(), 0, 0, a.instance, 0)
	}
	// The low-alpha input shield can be hidden without touching the visible
	// click-through colour-keyed artwork or the separate palette.
	b.w = makeWindow(0x80088, boardClass, r)
	b.layer = makeWindow(0x80800a8, boardClass, r)
	if b.w == 0 || b.layer == 0 || u("SetLayeredWindowAttributes", b.w, 0, 1, 2) == 0 || u("SetLayeredWindowAttributes", b.layer, colorref(transparencyKey), 255, 1) == 0 {
		b.close()
		a.notify("无法启动画板，请检查桌面环境")
		return
	}
	dpi := int(opt(user, "GetDpiForWindow", b.w))
	if dpi < 72 {
		dpi = 96
	}
	b.k = min(float64(dpi)/96, float64(work.Dx()-12)/paletteW)
	grid := canvas{scale: b.k}
	wh := grid.r(0, 0, paletteW, paletteH).Size()
	x := clamp((r.Min.X+r.Max.X-wh.X)/2, work.Min.X+5, work.Max.X-wh.X-5)
	y := r.Min.Y - wh.Y - 10
	if y < work.Min.Y+4 {
		y = work.Min.Y + 12
	}
	if b.during {
		var rec rect32
		if u("GetWindowRect", a.movie.w, ptr(&rec)) != 0 && box(x, y, x+wh.X, y+wh.Y).Overlaps(rec.rect()) {
			y = work.Max.Y - wh.Y - 12
		}
	}
	b.tools = makeWindow(0x8000088, paletteClass, box(x, y, x+wh.X, y+wh.Y))
	if b.tools == 0 {
		b.close()
		a.notify("无法创建画板工具栏")
		return
	}
	var round uint32 = 2
	opt(dwm, "DwmSetWindowAttribute", b.tools, 33, ptr(&round), 4)
	opt(user, "SetWindowDisplayAffinity", b.tools, 0x11)
	b.passHot = u("RegisterHotKey", a.hwnd, passKeyID, 0x4003, 'X') != 0
	u("ShowWindow", b.w, 5)
	u("ShowWindow", b.layer, 4)
	u("ShowWindow", b.tools, 4)
	u("SetForegroundWindow", b.w)
	u("SetFocus", b.w)
	b.front()
	invalidate(b.w)
	invalidate(b.layer)
	invalidate(b.tools)
}
func (b *boardUI) redraw(r rect) {
	if b.layer != 0 && !r.Empty() {
		q := winrect(r)
		u("InvalidateRect", b.layer, ptr(&q), 0)
	}
}
func (b *boardUI) end() {
	if b.scene.drawing {
		b.scene.finish(time.Now())
		if b.scene.tool == brushTrace {
			if u("SetTimer", b.w, 1, 125, 0) == 0 {
				b.scene.choose(brushUndo)
				invalidate(b.layer)
			}
		}
		u("ReleaseCapture")
		invalidate(b.tools)
	}
}
func (b *boardUI) choose(id int) {
	if b.w == 0 || root.modal || root.shooting {
		return
	}
	if id == brushClose {
		b.close()
		return
	}
	b.end()
	prev := b.scene.through
	b.scene.choose(id)
	if b.scene.through != prev {
		if b.scene.through {
			u("ShowWindow", b.w, 0)
			if b.prior != 0 && u("IsWindowVisible", b.prior) != 0 {
				u("SetForegroundWindow", b.prior)
			}
		} else {
			b.prior = u("GetForegroundWindow")
			u("ShowWindow", b.w, 5)
			u("SetForegroundWindow", b.w)
			u("SetFocus", b.w)
			b.front()
		}
	}
	if id >= brushUndo {
		invalidate(b.layer)
	}
	invalidate(b.tools)
}
func (b *boardUI) render(dc handle, dirty rect) {
	if dirty.Empty() {
		return
	}
	w := dirty.Dx()
	for y := dirty.Min.Y; y < dirty.Max.Y; {
		h := min(bandHeight(w), dirty.Max.Y-y)
		n := w * h * 4
		if cap(b.scratch) < n {
			b.scratch = make([]byte, n, (n+65535)&^65535)
		}
		buf := b.scratch[:n]
		r := box(dirty.Min.X, y, dirty.Max.X, y+h)
		b.scene.paint(&image.RGBA{Pix: buf, Stride: w * 4, Rect: r})
		swapRB(buf, buf)
		info := bmi(w, h)
		g("StretchDIBits", dc, r.Min.X, y, w, h, 0, 0, w, h, ptr(&buf[0]), ptr(&info), 0, 0xcc0020)
		y += h
	}
}
func boardProc(w handle, m uint32, wp, lp uintptr) uintptr {
	b := &root.board
	if m == 0x14 {
		return 1
	}
	if m == 0xf {
		paint(w, func(dc handle, r rect) {
			if w == b.layer {
				b.render(dc, r)
			} else {
				q := winrect(r)
				u("FillRect", dc, ptr(&q), g("GetStockObject", 4))
			}
		})
		return 0
	}
	if w == b.w {
		s := &b.scene
		p := bound(clientPoint(lp), box(0, 0, b.area.Dx()-1, b.area.Dy()-1))
		switch m {
		case 0x10:
			b.close()
			return 0
		case 0x6:
			if wp&0xffff != 0 {
				b.front()
			}
			return 0
		case 0x100:
			if lp&(1<<30) != 0 {
				return 0
			}
			switch {
			case wp == 27:
				b.close()
			case wp == 'Z' && held(17):
				b.choose(brushUndo)
			case wp >= '1' && wp <= '5':
				b.choose(int(wp - '1'))
			case wp == 'C' && !held(17):
				b.choose(brushColor)
			case wp == 'B' && !held(17):
				b.choose(brushBoard)
			case wp == 32:
				b.choose(brushThrough)
			}
			return 0
		case 0x201, 0x203:
			if s.begin(p, b.k) {
				u("SetCapture", w)
				b.redraw(s.live.area)
			} else if s.limit() {
				root.notify("画板已满，请清空或撤销部分标注")
			}
			return 0
		case 0x200:
			if s.drawing {
				b.redraw(s.move(p))
			}
			return 0
		case 0x202:
			if s.drawing {
				b.redraw(s.move(p))
				b.end()
			}
			return 0
		case 0x215:
			b.end()
			return 0
		case 0x204:
			b.choose(brushUndo)
			return 0
		case 0x113:
			if wp == 1 {
				q, active := s.expire(time.Now())
				if !q.Empty() {
					b.redraw(q)
					invalidate(b.tools)
				}
				if !active {
					u("KillTimer", w, 1)
				}
			}
			return 0
		}
	}
	return u("DefWindowProcW", w, m, wp, lp)
}
func paletteProc(w handle, m uint32, wp, lp uintptr) uintptr {
	b := &root.board
	if w == b.tools && b.k > 0 {
		switch m {
		case 0x14:
			return 1
		case 0x10:
			b.close()
			return 0
		case 0xf:
			paint(w, func(dc handle, r rect) { drawHUD(dc, b.scene.palette(b.k, b.hover), pt{}) })
			return 0
		case 0x200, 0x201:
			p := clientPoint(lp)
			id := brushHit(point(int(float64(p.X)/b.k), int(float64(p.Y)/b.k)))
			if m == 0x201 {
				if id >= 0 {
					b.choose(id)
				} else {
					u("ReleaseCapture")
					send(w, 0xa1, 2, 0)
				}
			} else if id != b.hover {
				b.hover = id
				invalidate(w)
			}
			return 0
		}
	}
	return u("DefWindowProcW", w, m, wp, lp)
}
