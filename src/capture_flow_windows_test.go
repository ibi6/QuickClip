//go:build windows && (amd64 || arm64)

package main

import (
	"bytes"
	"os"
	"runtime"
	"syscall"
	"testing"
	"unsafe"
)

func TestNeutralDimOddWidth(t *testing.T) {
	src := []byte{0, 0, 0, 0, 1, 4, 7, 255, 255, 254, 253, 0}
	out := make([]byte, len(src))
	dimRow(out, src)
	if !bytes.Equal(out, []byte{0, 0, 0, 255, 0, 2, 3, 255, 127, 127, 126, 255}) {
		t.Fatal(out)
	}
}

// Opt in on an interactive desktop. No screenshots are written to disk or the clipboard.
func TestCaptureOverlayFlow(t *testing.T) {
	if os.Getenv("QC_TEST_CAPTURE") != "1" {
		t.Skip("requires interactive desktop")
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	opt(user, "SetProcessDpiAwarenessContext", -4)
	a := &root
	a.instance = kern("GetModuleHandleW", 0)
	// Use a controlled surface to detect both missed and double dimming.
	fixed := os.Getenv("QC_TEST_LIVE") != "1"
	if fixed {
		back := u("CreateWindowExW", 0x88, "STATIC", "", 0x80000006, screenMetric(76), screenMetric(77), screenMetric(78), screenMetric(79), 0, 0, a.instance, 0)
		if back == 0 {
			t.Fatal("backdrop")
		}
		defer u("DestroyWindow", back)
		var one uint32 = 1
		opt(dwm, "DwmSetWindowAttribute", back, 33, ptr(&one), 4)
		opt(dwm, "DwmSetWindowAttribute", back, 3, ptr(&one), 4)
		u("ShowWindow", back, 5)
		u("SetForegroundWindow", back)
		u("UpdateWindow", back)
		dc := u("GetDC", back)

		for y := 0; y < screenMetric(79); y++ {
			r := winrect(box(0, y, screenMetric(78), y+1))
			g("SetDCBrushColor", dc, (y%256)*0x010101)
			u("FillRect", dc, ptr(&r), g("GetStockObject", 18))
		}
		u("ReleaseDC", back, dc)
		opt(dwm, "DwmFlush")
	}
	wc := winClass{cb: syscall.NewCallback(shotProc), instance: a.instance, name: utf(overlayClass), style: 8}
	wc.size = uint32(unsafe.Sizeof(wc))
	if u("RegisterClassExW", ptr(&wc)) == 0 {
		t.Fatal("register overlay")
	}
	defer func() {
		a.stopShot()
		u("DestroyWindow", a.overlay)
		u("UnregisterClassW", overlayClass, a.instance)
		a.overlay = 0
	}()
	for i := 0; i < 10; i++ {
		a.shooting = true
		a.grab(i%2 == 0)
		s, w := &a.shot, a.overlay
		opt(dwm, "DwmFlush")
		if !s.painted || !s.selection.Empty() || s.oldHint.Empty() {
			t.Fatal("missing initial mask")
		}
		checkDesktop := func(p pt) {
			t.Helper()
			q := p.Add(s.corner)
			dc := u("GetDC", 0)
			defer u("ReleaseDC", 0, dc)
			window := u("GetDC", w)
			defer u("ReleaseDC", w, window)
			want := g("GetPixel", window, p.X, p.Y)
			for frame := 0; frame < 3; frame++ {
				if g("GetPixel", dc, q.X, q.Y) == want {
					return
				}
				opt(dwm, "DwmFlush")
			}
			t.Fatalf("desktop differs from overlay at %v", p)
		}
		check := func(p pt, dim bool) {
			t.Helper()
			if p.In(s.oldHint) || p.In(s.oldBar) {
				t.Fatal("HUD covers sample", p)
			}
			dc := u("GetDC", w)
			got := g("GetPixel", dc, p.X, p.Y)
			u("ReleaseDC", w, dc)
			c := s.frame.RGBAAt(p.X, p.Y)
			want := uintptr(c.R)<<16 | uintptr(c.G)<<8 | uintptr(c.B)
			if dim {
				want = (want >> 1) & 0x7f7f7f
			}

			if got != want || fixed && p == s.frame.Rect.Max.Div(2) && want != uintptr((p.Y%256)/2)*0x010101 {
				t.Fatalf("cycle %d at %v dim=%v: got=%x want=%x", i, p, dim, got, want)
			}
		}
		r := s.frame.Rect
		for _, x := range []int{0, r.Dx() / 2, r.Dx() - 1} {
			for _, y := range []int{0, r.Dy() / 2, r.Dy() - 1} {
				if p := point(x, y); !p.In(s.oldHint) {
					check(p, true)
				}
			}
		}
		mouse := func(msg int, p pt) {
			send(w, msg, boolInt(msg != 0x202), p.X|(p.Y<<16))
			u("UpdateWindow", w)
			opt(dwm, "DwmFlush")
		}
		start, end := r.Max.Div(4), r.Max.Div(2)
		checkDesktop(end)
		mouse(0x201, start)
		mouse(0x200, start.Add(point(6, 6)))
		check(start.Add(point(3, 3)), false)
		checkDesktop(start.Add(point(3, 3)))
		mouse(0x200, end)
		check(point(start.X+7, end.Y-7), false)
		check(end.Add(point(60, 60)), true)
		next := end.Sub(point(90, 0))
		mouse(0x200, next)
		check(end.Sub(point(40, 40)), true)
		mouse(0x202, next)
		if s.oldBar.Empty() || s.selection != (rect{Min: start, Max: next}) {
			t.Fatal("selection not committed")
		}
		check(start.Add(next).Div(2), false)
		checkDesktop(start.Add(next).Div(2))
		send(w, 0x100, 27, 0)
		if a.shooting || u("IsWindowVisible", w) != 0 || s.frame != nil {
			t.Fatal("overlay not released")
		}
	}
}
