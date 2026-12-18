package main

import (
	"bytes"
	"context"
	"errors"
	"image"
	"image/draw"
	"image/png"
	"math/rand"
	"os"
	"os/exec"
	"testing"
	"time"
)

func TestOCRGrayscale(t *testing.T) {
	img := image.NewRGBA(box(0, 0, 9, 4))
	draw.Draw(img, img.Rect, image.Black, pt{}, draw.Src)
	img.SetRGBA(1, 0, rgb(white))
	img.SetRGBA(8, 3, rgb(0xfe1108))
	e := new(entry)
	e.prepareImage(img, img.Rect, false)
	ctx, cancel := context.WithCancel(context.Background())
	b, err := ocrInput(ctx, e)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := png.Decode(bytes.NewReader(b))
	if err != nil {
		t.Fatal(err)
	}
	g := raw.(*image.Gray)
	if g.Bounds() != box(0, 0, 46, 36) || g.GrayAt(16, 14).Y != 0 || g.GrayAt(14, 15).Y != 255 || g.GrayAt(30, 20).Y != 255-(254*77+17*150+8*29)/256 || g.GrayAt(13, 14).Y != 255 {
		t.Fatal("orientation, polarity, or padding changed")
	}
	cancel()
	if _, err := ocrInput(ctx, e); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	for _, bad := range []*entry{nil, {}, {kind: imageKind, size: point(99, 99), dib: []byte{1}}} {
		if _, err := ocrInput(context.Background(), bad); err == nil {
			t.Fatal("accepted bad input")
		}
	}
	if s := tidyOCR("  中 文\nQuickClip 2026\r\n 新 闻 ", false); s != "中文\r\nQuickClip 2026\r\n新闻" {
		t.Fatal(s)
	}
	if s := tidyOCR("第 一\r\n行\r\nline one\nline two", true); s != "第一行 line one line two" {
		t.Fatal(s)
	}
}
func TestOCRProcess(t *testing.T) {
	helper := os.Getenv("QUICKCLIP_OCR_HELPER")
	if helper == "" {
		t.Skip("optional full offline OCR test")
	}
	for _, tc := range []struct{ name, lang, want string }{{"zh", "chi_sim", "截图提取文字\r\n会议时间 10:30"}, {"en", "eng", "QuickClip 2026\r\nHello world"}} {
		data, err := os.ReadFile("testdata/check-" + tc.name + ".png")
		if err != nil {
			t.Fatal(err)
		}
		src, err := png.Decode(bytes.NewReader(data))
		if err != nil {
			t.Fatal(err)
		}
		pics := image.NewRGBA(src.Bounds())
		draw.Draw(pics, pics.Rect, src, pt{}, draw.Src)
		for _, dark := range []bool{false, true} {
			if dark {
				for j := range pics.Pix {
					if j%4 != 3 {
						pics.Pix[j] = 255 - pics.Pix[j]
					}
				}
			}
			e := &entry{kind: imageKind, pic: pics}
			e.stamp()
			ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
			raster, err := ocrInput(ctx, e)
			if err != nil {
				cancel()
				t.Fatal(err)
			}
			cmd := exec.CommandContext(ctx, helper, tc.lang)
			cmd.Stdin = bytes.NewReader(raster)
			b, err := cmd.Output()
			cancel()
			s := tidyOCR(string(b), false)
			t.Log(tc.name, dark, s)
			if err != nil || s != tc.want {
				t.Errorf("%v got %q", err, s)
			}
		}
	}
}
func TestToolbarAndOCRButtons(t *testing.T) {
	for _, k := range []float64{.75, 1, 1.25, 1.5, 2, 2.5, 3} {
		c := ocrPanel(k, true, false, "就绪")
		for _, l := range c.labels {
			if !l.r.In(c.Rect) {
				t.Fatal("OCR text out of bounds", k, l)
			}
		}
		origin := point(900, 220)
		for i, id := range append(append([]int{}, toolOrder[:]...), 10, 9) {
			x := 24 + 33*i
			if id == 10 {
				x = 422
			} else if id == 9 {
				x = 590
			}
			if got := barHit(k, origin, origin.Add(point(c.n(x), c.n(26)))); got != id {
				t.Fatal("toolbar", k, x, got, id)
			}
		}
		p := panel{}
		p.hist.add(&entry{kind: imageKind, pic: pattern(40, 30)})
		p.refresh(true)
		if name, _ := p.hit(343, listTop+33); name != "ocr" {
			t.Fatal(name)
		}
	}
}
func TestBandsAndPackedRows(t *testing.T) {
	r := rand.New(rand.NewSource(712))
	img := pattern(273, 93)
	work := make([]byte, len(img.Pix))
	for j := 0; j < 320; j++ {
		pick := func() rect { return box(r.Intn(274), r.Intn(94), r.Intn(274), r.Intn(94)) }
		area, sel := pick(), pick()
		if area.Empty() {
			continue
		}
		s := snip{selection: sel, nativeBGRA: true, frame: img}
		if !sel.Empty() {
			s.marks = []mark{{tool: boxTool, weight: 2, from: sel.Min, to: sel.Max.Sub(point(1, 1)), ink: brand}}
		}
		var layer annotations
		composeBand(img, area, sel, work, layer.update(&s))
		full := make([]byte, len(img.Pix))
		var patches patches
		patches.add(img.Rect)
		patches.restore(img, full, sel)
		drawNativeMarks(&s, &image.RGBA{Rect: img.Rect, Stride: img.Stride, Pix: full})
		for y := area.Min.Y; y < area.Max.Y; y++ {
			a, b := img.PixOffset(area.Min.X, y), 4*area.Dx()*(y-area.Min.Y)
			if !bytes.Equal(full[a:a+4*area.Dx()], work[b:b+4*area.Dx()]) {
				t.Fatal(j, area, sel, y)
			}
		}
	}
	for w := 1; w <= 137; w++ {
		src := make([]byte, 4*w)
		r.Read(src)
		dst := make([]byte, 3*w)
		packRow(dst, src, true)
		for x := 0; x < w; x++ {
			if !bytes.Equal(src[x*4:x*4+3], dst[x*3:x*3+3]) {
				t.Fatal("packed pixel", w, x)
			}
		}
		e := new(entry)
		e.prepareImage(img, box(0, 0, w, 4), true)
		other := entryFromDIB(e.dib)
		if &other.dib[0] != &e.dib[0] {
			t.Fatal("unexpected DIB copy")
		}
		if w%4 != 0 {
			e.dib[len(e.dib)-1] = 3
			other = entryFromDIB(e.dib)
			if other.dib[len(e.dib)-1] != 0 || e.dib[len(e.dib)-1] != 3 {
				t.Fatal("padding")
			}
		}
	}
}
