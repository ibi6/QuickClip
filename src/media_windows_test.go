//go:build windows && (amd64 || arm64)

package main

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"unsafe"
)

// Optional native smoke test. Uses generated pixels and PCM, no desktop,
// input devices or actual system audio.
func TestWindowsMP4(t *testing.T) {
	if os.Getenv("QC_TEST_MP4") != "1" {
		t.Skip("opt in to Media Foundation encoder test")
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	if err := apiHR(ole, "CoInitializeEx", 0, 0); err != nil {
		t.Fatal(err)
	}
	defer call(ole, "CoUninitialize")
	if err := apiHR(mfplat, "MFStartup", 0x20070, 0); err != nil {
		t.Fatal(err)
	}
	defer call(mfplat, "MFShutdown")
	for _, sound := range []bool{false, true} {
		path := filepath.Join(t.TempDir(), "sample.mp4")
		c, err := configureMovie(box(0, 0, 640, 360), 30, sound, false)
		if err != nil {
			t.Fatal(err)
		}
		w, err := startMP4(path, c, false)
		if err != nil {
			t.Fatal(err)
		}
		img := pattern(640, 360)
		pcm := make([]byte, 4*1600)
		for i := int64(0); i < 30; i++ {
			if err = w.video(img.Pix, i); err != nil {
				break
			}
			if sound {
				if err = w.audio(pcm, i*1600); err != nil {
					break
				}
			}
		}
		final := w.finish()
		if err != nil || final != nil {
			t.Fatal(err, final)
		}
		if info, err := os.Stat(path); err != nil || info.Size() < 1024 {
			t.Fatal("empty output", err)
		}
		dst := filepath.Join(filepath.Dir(path), "精剪.mp4")
		if err = os.WriteFile(dst, nil, 0600); err != nil {
			t.Fatal(err)
		}
		plan := editPlan{total: 5, removed: 2, cuts: []gapSpan{{1, 3, 2}}}
		if err = cutMP4(path, dst, c, plan, &editState{}); err != nil {
			t.Fatal(err)
		}
		if info, err := os.Stat(dst); err != nil || info.Size() < 1024 {
			t.Fatal("empty edit", err)
		}
	}
}

var (
	_ [24]byte = [unsafe.Sizeof(cursorInfo{})]byte{}
	_ [32]byte = [unsafe.Sizeof(iconInfo{})]byte{}
)
