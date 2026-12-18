//go:build windows && (amd64 || arm64)

package main

import (
	"image"
	"runtime"
	"sync"
	"syscall"
	"unsafe"
)

type handle = uintptr
type proc = *syscall.LazyProc

var (
	kernel = syscall.NewLazyDLL("kernel32.dll")
	user   = systemDLL("user32.dll")
	gdi    = systemDLL("gdi32.dll")
	shell  = systemDLL("shell32.dll")
	common = systemDLL("comdlg32.dll")
	dwm    = systemDLL("dwmapi.dll")
	procs  sync.Map
)

func systemDLL(name string) *syscall.LazyDLL {
	var b [1024]uint16
	n, _, _ := kernel.NewProc("GetSystemDirectoryW").Call(uintptr(unsafe.Pointer(&b[0])), uintptr(len(b)))
	if n == 0 || n >= uintptr(len(b)) {
		panic("System32")
	}
	return syscall.NewLazyDLL(syscall.UTF16ToString(b[:]) + "\\" + name)
}
func utf(s string) *uint16           { p, _ := syscall.UTF16PtrFromString(s); return p }
func ptr[T any](p *T) unsafe.Pointer { return unsafe.Pointer(p) }
func invoke(f proc, args ...any) uintptr {
	var argv [18]uintptr
	var strings []*uint16
	var pins runtime.Pinner
	defer pins.Unpin()
	for i, a := range args {
		switch v := a.(type) {
		case uintptr:
			argv[i] = v
		case int:
			argv[i] = uintptr(v)
		case uint32:
			argv[i] = uintptr(v)
		case int32:
			argv[i] = uintptr(v)
		case uint16:
			argv[i] = uintptr(v)
		case string:
			p := utf(v)
			strings = append(strings, p)
			argv[i] = uintptr(unsafe.Pointer(p))
		case unsafe.Pointer:
			if v != nil {
				pins.Pin(v)
			}
			argv[i] = uintptr(v)
		default:
			panic("unsupported Windows argument")
		}
	}
	r, _, _ := f.Call(argv[:len(args)]...)
	runtime.KeepAlive(strings)
	runtime.KeepAlive(args)
	return r
}

// Read-mostly cache shared by the UI and clipboard snapshot worker.
func call(d *syscall.LazyDLL, name string, a ...any) uintptr {
	v, ok := procs.Load(name)
	if !ok {
		v, _ = procs.LoadOrStore(name, d.NewProc(name))
	}
	return invoke(v.(proc), a...)
}
func u(name string, a ...any) uintptr    { return call(user, name, a...) }
func g(name string, a ...any) uintptr    { return call(gdi, name, a...) }
func kern(name string, a ...any) uintptr { return call(kernel, name, a...) }
func opt(d *syscall.LazyDLL, name string, args ...any) uintptr {
	f := d.NewProc(name)
	if f.Find() != nil {
		return 0
	}
	return invoke(f, args...)
}

type point32 struct{ X, Y int32 }

func (p point32) pt() pt { return point(int(p.X), int(p.Y)) }

type rect32 struct{ L, T, R, B int32 }

func (r rect32) rect() rect { return box(int(r.L), int(r.T), int(r.R), int(r.B)) }
func winrect(r rect) rect32 {
	return rect32{int32(r.Min.X), int32(r.Min.Y), int32(r.Max.X), int32(r.Max.Y)}
}

type message struct {
	hwnd    handle
	msg     uint32
	wp, lp  uintptr
	time    uint32
	pos     point32
	private uint32
}
type winClass struct {
	size, style                   uint32
	cb                            uintptr
	clsExtra, wndExtra            int32
	instance, icon, cursor, brush handle
	menu, name                    *uint16
	smallIcon                     handle
}
type paintStruct struct {
	dc              handle
	erase           int32
	dirty           rect32
	restore, update int32
	reserved        [32]byte
}
type monitorInfo struct {
	size       uint32
	area, work rect32
	flags      uint32
}
type notifyIcon struct {
	size                uint32
	hwnd                handle
	id, flags, callback uint32
	icon                handle
	tip                 [128]uint16
	state, mask         uint32
	info                [256]uint16
	timeout             uint32
	title               [64]uint16
	infoFlags           uint32
	guid                [16]byte
	balloonIcon         handle
}
type bitmapInfo struct {
	size               uint32
	w, h               int32
	planes, bits       uint16
	compression, bytes uint32
	xppm, yppm         int32
	used, important    uint32
}

func bmi(w, h int) bitmapInfo {
	return bitmapInfo{size: 40, w: int32(w), h: -int32(h), planes: 1, bits: 32}
}
func screenMetric(id int) int   { return int(int32(u("GetSystemMetrics", id))) }
func cursor() pt                { var p point32; u("GetCursorPos", ptr(&p)); return p.pt() }
func clientPoint(lp uintptr) pt { return point(int(int16(lp)), int(int16(lp>>16))) }
func workArea(p pt) rect {
	r := winrect(box(p.X, p.Y, p.X+1, p.Y+1))
	m := u("MonitorFromRect", ptr(&r), 2)
	var mi monitorInfo
	mi.size = uint32(unsafe.Sizeof(mi))
	if u("GetMonitorInfoW", m, ptr(&mi)) == 0 {
		return box(0, 0, screenMetric(0), screenMetric(1))
	}
	return mi.work.rect()
}
func invalidate(w handle) {
	if w == root.hwnd {
		root.partial = 0
		root.toolDirty = 0
		if root.peek.e != nil && !root.peek.batch && root.peek.e != root.p.current() {
			root.dismissPeek()
		}
	}
	u("InvalidateRect", w, 0, 0)
}
func popup(owner handle, s string, flags int) int {
	return int(u("MessageBoxW", owner, s, "轻贴  ·  QuickClip", flags|0x40000))
}
func held(vk int) bool                         { return u("GetAsyncKeyState", vk)&0x8000 != 0 }
func send(w handle, m int, wp, lp any) uintptr { return u("SendMessageW", w, m, wp, lp) }

type buffer struct {
	dc, bmp, old handle
	w, h         int
	data         []byte
}

func (b *buffer) free() {
	if b.dc != 0 {
		g("SelectObject", b.dc, b.old)
		g("DeleteObject", b.bmp)
		g("DeleteDC", b.dc)
	}
	*b = buffer{}
}

// A DIB section exposes memory owned by GDI. It stays valid until DeleteObject.
func (b *buffer) ensure(w, h int) bool {
	if b.w == w && b.h == h && b.dc != 0 {
		return true
	}
	b.free()
	if w < 1 || h < 1 || w*h > 64<<20 {
		return false
	}
	b.w, b.h = w, h
	b.dc = g("CreateCompatibleDC", 0)
	info := bmi(w, h)
	var mem unsafe.Pointer
	b.bmp = g("CreateDIBSection", b.dc, ptr(&info), 0, ptr(&mem), 0, 0)
	if b.dc == 0 || b.bmp == 0 || mem == nil {
		b.free()
		return false
	}
	b.old = g("SelectObject", b.dc, b.bmp)
	b.data = unsafe.Slice((*byte)(mem), w*h*4)
	return true
}
func (b *buffer) setImage(img *image.RGBA, r rect, dest pt) {
	r = r.Intersect(img.Rect)
	if r.Empty() {
		return
	}
	for y := 0; y < r.Dy(); y++ {
		off := img.PixOffset(r.Min.X, r.Min.Y+y)
		n := ((dest.Y+y)*b.w + dest.X) * 4
		swapRB(b.data[n:n+4*r.Dx()], img.Pix[off:off+r.Dx()*4])
	}
}
func (b *buffer) blit(dc handle, r rect) {
	if r.Empty() {
		return
	}
	g("BitBlt", dc, r.Min.X, r.Min.Y, r.Dx(), r.Dy(), b.dc, r.Min.X, r.Min.Y, 0x00cc0020)
}

var fonts = map[int]handle{}

func fontHandle(size int, bold bool) handle {
	weight := 400
	if bold {
		weight = 600
	}
	key := size*1000 + weight
	if f := fonts[key]; f != 0 {
		return f
	}
	f := g("CreateFontW", -size, 0, 0, 0, weight, 0, 0, 0, 1, 0, 0, 5, 0, "Microsoft YaHei UI")
	fonts[key] = f
	return f
}
func drawLabel(dc handle, l label, off pt) {
	r := winrect(l.r.Add(off))
	prev := g("SelectObject", dc, fontHandle(l.size, l.bold))
	g("SetBkMode", dc, 1)
	g("SetTextColor", dc, colorref(l.ink))
	u("DrawTextW", dc, l.text, -1, ptr(&r), 0x20|4|0x800|0x8000|l.align)
	g("SelectObject", dc, prev)
}
func (b *buffer) canvas(c *canvas, p pt) {
	if p.X < 0 || p.Y < 0 || p.X+c.Rect.Dx() > b.w || p.Y+c.Rect.Dy() > b.h {
		return
	}
	b.setImage(c.RGBA, c.Rect, p)
	for _, l := range c.labels {
		drawLabel(b.dc, l, p)
	}
}
func paint(w handle, fn func(handle, rect)) {
	var ps paintStruct
	dc := u("BeginPaint", w, ptr(&ps))
	defer u("EndPaint", w, ptr(&ps))
	if dc != 0 {
		fn(dc, ps.dirty.rect())
	}
}
