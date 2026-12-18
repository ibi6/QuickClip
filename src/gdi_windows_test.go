//go:build windows && (amd64 || arm64)

package main

import (
	"bytes"
	"runtime"
	"testing"
)

// Native-only tests. They use an offscreen DC and private HGLOBAL buffers,
// never the user's clipboard, keystrokes or desktop image.
func TestWindowsBuffers(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	var buf buffer
	if !buf.ensure(320, 200) {
		t.Fatal("could not create DIB section")
	}
	defer buf.free()
	img := pattern(320, 200)
	buf.setImage(img, img.Rect, pt{})
	b := make([]byte, len(img.Pix))
	swapRB(b, buf.data)
	if !bytes.Equal(b, img.Pix) {
		t.Fatal("BGRA conversion")
	}
	c := newCanvas(200, 80, 1)
	c.fill(0, 0, 200, 80, 0, white)
	c.text(10, 10, 160, 40, "快速测试", 14, true, ink, 0)
	buf.canvas(c, pt{})
	g("GdiFlush")
	for i := 0; i < 80; i++ {
		for j := 0; j < 200; j++ {
			if buf.data[(i*320+j)*4] != 255 {
				return
			}
		}
	}
	t.Fatal("GDI text not drawn")
}
func TestWindowsGlobalMemory(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	sample := wideBytes("Hello, 轻贴 👋")
	h := globalData(sample)
	if h == 0 {
		t.Fatal("GlobalAlloc")
	}
	defer kern("GlobalFree", h)
	addr := kern("GlobalLock", h)
	if addr == 0 {
		t.Fatal("GlobalLock")
	}
	defer kern("GlobalUnlock", h)
	got := make([]byte, len(sample))
	kern("RtlMoveMemory", ptr(&got[0]), addr, len(got))
	if !bytes.Equal(got, sample) {
		t.Fatal("data changed")
	}
}

func TestWindowsPackedGlobal(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	e := screenSample(1149, 611, 308)
	c := compactDIB(e.dib, e.size)
	if c == nil {
		t.Fatal("packing")
	}
	h := c.global()
	if h == 0 {
		t.Fatal("GlobalAlloc")
	}
	defer kern("GlobalFree", h)
	addr := kern("GlobalLock", h)
	if addr == 0 {
		t.Fatal("GlobalLock")
	}
	defer kern("GlobalUnlock", h)
	got := make([]byte, len(e.dib))
	kern("RtlMoveMemory", ptr(&got[0]), addr, len(got))
	if !bytes.Equal(got, e.dib) {
		t.Fatal("DIB changed")
	}
}
