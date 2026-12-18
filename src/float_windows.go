//go:build windows && (amd64 || arm64)

package main

import "math"

const floatClass = "QuickClip.Float.1"

// Keep only the DIB, not another rendered or rescaled bitmap. A single
// floating reference bounds memory, including when clipboard history is off.
type floatWindow struct {
	w     handle
	e     *entry
	scale float64
	alpha int
}

func (f *floatWindow) close() {
	if f.w != 0 {
		u("DestroyWindow", f.w)
	}
	*f = floatWindow{}
}
func (f *floatWindow) show(e *entry, pos pt) {
	e = e.unpacked()
	if e == nil {
		root.notify("无法读取贴图")
		return
	}
	f.close()
	f.e = e
	f.alpha = 255
	area := workArea(pos)
	f.scale = min(1., float64(area.Dx())*.8/float64(e.size.X), float64(area.Dy())*.8/float64(e.size.Y))
	f.w = u("CreateWindowExW", 0x88, floatClass, "轻贴 · 贴图", 0x80000000, pos.X, pos.Y, 1, 1, 0, 0, root.instance, 0)
	if f.w == 0 {
		f.e = nil
		root.notify("无法创建贴图窗口")
		return
	}
	var square uint32 = 1
	opt(dwm, "DwmSetWindowAttribute", f.w, 33, ptr(&square), 4)
	f.position(pos)
	u("ShowWindow", f.w, 5)
	u("SetForegroundWindow", f.w)
	u("SetFocus", f.w)
}
func (f *floatWindow) position(pos pt) {
	area := workArea(pos)
	w, h := max(1, int(math.Round(float64(f.e.size.X)*f.scale))), max(1, int(math.Round(float64(f.e.size.Y)*f.scale)))
	x, y := clamp(pos.X-w/2, area.Min.X, area.Max.X-w), clamp(pos.Y-h/2, area.Min.Y, area.Max.Y-h)
	u("SetWindowPos", f.w, -1, x, y, w, h, 0x40)
	invalidate(f.w)
}
func (f *floatWindow) opacity(alpha int) {
	alpha = clamp(alpha, 51, 255)
	if f.alpha == alpha {
		return
	}
	style := u("GetWindowLongPtrW", f.w, -20)
	if alpha == 255 {
		u("SetWindowLongPtrW", f.w, -20, style&^0x80000)
	} else {
		if f.alpha == 255 {
			u("SetWindowLongPtrW", f.w, -20, style|0x80000)
		}
		u("SetLayeredWindowAttributes", f.w, 0, alpha, 2)
	}
	f.alpha = alpha
	invalidate(f.w)
}
func floatProc(w handle, m uint32, wp, lp uintptr) uintptr {
	f := &root.floating
	if f.e != nil {
		switch m {
		case 0x14:
			return 1
		case 0xf:
			paint(w, func(dc handle, _ rect) {
				var client rect32
				u("GetClientRect", w, ptr(&client))
				g("SetStretchBltMode", dc, 4)
				g("SetBrushOrgEx", dc, 0, 0, 0)
				g("StretchDIBits", dc, 0, 0, client.R, client.B, 0, 0, f.e.size.X, f.e.size.Y, ptr(&f.e.dib[40]), ptr(&f.e.dib[0]), 0, 0xcc0020)
			})
			return 0
		case 0x201:
			u("ReleaseCapture")
			send(w, 0xa1, 2, 0)
			return 0
		case 0x20a:
			if wp&8 != 0 {
				step := 26
				if int16(wp>>16) < 0 {
					step = -step
				}
				f.opacity(f.alpha + step)
				return 0
			}
			var q rect32
			u("GetWindowRect", w, ptr(&q))
			center := point(int(q.L+q.R)/2, int(q.T+q.B)/2)
			area := workArea(center)
			k := 1.125
			if int16(wp>>16) < 0 {
				k = 1 / k
			}
			f.scale = min(8., float64(area.Dx())/float64(f.e.size.X), float64(area.Dy())/float64(f.e.size.Y), max(24./float64(max(f.e.size.X, f.e.size.Y)), f.scale*k))
			f.position(center)
			return 0
		case 0x10, 0x204:
			f.close()
			return 0
		case 0x100:
			switch {
			case wp == 27:
				f.close()
			case wp == 'C' && held(17):
				if !root.copyResult(f.e) {
					root.notify("剪贴板正忙，请再试一次")
				}
			case wp == '0':
				var q rect32
				u("GetWindowRect", w, ptr(&q))
				p := point(int(q.L+q.R)/2, int(q.T+q.B)/2)
				area := workArea(p)
				f.scale = min(1., float64(area.Dx())*.8/float64(f.e.size.X), float64(area.Dy())*.8/float64(f.e.size.Y))
				f.opacity(255)
				f.position(p)
			case wp == 'S' && held(17) && !root.modal:
				src := f.e
				if path := root.choosePNG(w); path != "" {
					root.saveLater(path, nil, src)
				}
			case wp == 'T':
				root.ocr.open(f.e)
			}
			return 0
		}
	}
	return u("DefWindowProcW", w, m, wp, lp)
}
