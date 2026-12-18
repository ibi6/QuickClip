//go:build windows && (amd64 || arm64)

package main

import (
	"image"
	"image/png"
	"os"
	"runtime"
	"testing"
)

// Generate README screenshots with native Windows text and sample settings.
// Run from src with QC_PREVIEW=1. Never read the user's clipboard or desktop.
func TestPreviewGallery(t *testing.T) {
	if os.Getenv("QC_PREVIEW") != "1" {
		t.Skip("manual gallery export")
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	defer setTheme(false)
	const k = 1.5
	save := func(name string, b *buffer) {
		t.Helper()
		g("GdiFlush")
		img := image.NewRGBA(box(0, 0, b.w, b.h))
		swapRB(img.Pix, b.data)
		f, err := os.Create("../preview/" + name + ".png")
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()
		if err = png.Encode(f, img); err != nil {
			t.Fatal(err)
		}
	}
	render := func(c *canvas, b *buffer) {
		if !b.ensure(c.Rect.Dx(), c.Rect.Dy()) {
			t.Fatal("DIB allocation")
		}
		b.canvas(c, pt{})
		g("GdiFlush")
	}
	var ui, screen buffer
	defer ui.free()
	defer screen.free()
	for _, theme := range []string{"light", "dark"} {
		setTheme(theme == "dark")
		m := centerModel{o: defaults(), native: true, active: allKeys, clips: "Win + V", shots: "Win + Shift + S", recHot: true, boardHot: true, auto: true, focus: -1}
		for _, page := range []struct {
			id   int
			name string
		}{{pageHome, "home"}, {pageVideo, "video"}, {pageTools, "tools"}} {
			m.page = page.id
			c := newCanvas(centerW, centerH, k)
			m.view(c)
			// The live search cue belongs to a separate native edit control.
			c.text(287, 76, 180, 35, "搜索设置", 14, false, m.painter(c).sub, 0)
			render(c, &ui)
			if page.id != pageTools {
				save(page.name+"-"+theme, &ui)
				continue
			}
			s := captureWindow{k: k, work: c.Rect, hover: -1}
			s.nativeBGRA = true
			s.frame = &image.RGBA{Pix: ui.data, Stride: 4 * ui.w, Rect: c.Rect}
			s.selection = c.r(243, 213, 736, 316)
			s.ink = swatches[0]
			s.tool = 1
			if !screen.ensure(ui.w, ui.h) {
				t.Fatal("overlay allocation")
			}
			s.draw(screen.dc, c.Rect)
			save("capture-"+theme, &screen)
			s.release()
		}
		rec := snip{movie: true, fps: 30, pointer: true, lesson: lessonOptions{enabled: true, mic: true, gap: 5, effect: 1}}
		render(toolbar(&rec, k, -1), &ui)
		save("lesson-"+theme, &ui)
	}
}
