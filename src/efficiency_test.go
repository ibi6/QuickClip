package main

import (
	"bytes"
	"encoding/binary"
	"image"
	"image/png"
	"math/rand"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"unicode/utf16"
	"unicode/utf8"
)

func verifyWide(t *testing.T, src []byte) {
	t.Helper()
	var u []uint16
	for i := 0; i+1 < len(src); i += 2 {
		r := binary.LittleEndian.Uint16(src[i:])
		if r == 0 {
			break
		}
		u = append(u, r)
	}
	want := string(utf16.Decode(u))
	buf := bytes.Clone(src)
	got := readWide(buf)
	clear(buf)
	if got != want {
		t.Fatalf("decode mismatch for %d bytes", len(src))
	}
	n, size := wideShape(src)
	if n != 2*len(u) || size != len(want) {
		t.Fatal("shape", n, size, len(u), len(want))
	}
	round := wideBytes(want)
	encoded := utf16.Encode([]rune(want))
	if len(round) != len(encoded)*2+2 || wideLen(want) != len(round) || binary.LittleEndian.Uint16(round[len(round)-2:]) != 0 {
		t.Fatal("wrong length")
	}
	for i, v := range encoded {
		if binary.LittleEndian.Uint16(round[2*i:]) != v {
			t.Fatal("encode", i)
		}
	}
}
func TestWideBlocks(t *testing.T) {
	for n := 0; n < 80; n++ {
		for _, word := range []string{"", "测试🙂😄", "Ωßé", "HELLO🌈", "🎬\x00xx", "𐐀x🧭a", "９1QxＸ"} {
			s := strings.Repeat("A", n) + word + strings.Repeat("z", 18)
			verifyWide(t, append(wideBytes(s), 32, 255, 0))
		}
	}
	r := rand.New(rand.NewSource(19))
	for i := 0; i < 500; i++ {
		raw := make([]byte, r.Intn(1200))
		r.Read(raw)
		verifyWide(t, raw)
	}
}
func FuzzClipboardUTF16(f *testing.F) {
	for _, b := range [][]byte{nil, {0, 0}, {0, 216, 0, 220, 1}, {1, 0, 2, 0, 3, 0, 0, 0, 88, 0}, wideBytes("合法内容🌈step 02")} {
		f.Add(b)
	}
	f.Fuzz(func(t *testing.T, b []byte) {
		if len(b) < 65536 {
			verifyWide(t, b)
		}
	})
}
func TestBatchOrderingPreview(t *testing.T) {
	defer setTheme(false)
	var p panel
	a, b, c := clip("按下录屏"), clip("讲解🌈"), clip("生成成片")
	for _, e := range []*entry{a, b, c} {
		p.hist.add(e)
		p.togglePart(e)
	}
	p.refresh(true)
	if p.shiftPart(1) || !p.shiftPart(-1) {
		t.Fatal("move")
	}
	p.query = "不存在"
	p.refresh(true)
	if p.shiftPart(1) {
		t.Fatal("empty view")
	}
	for i, sep := range separators {
		p.separator = i
		want := strings.Join([]string{a.text, c.text, b.text}, sep)
		if p.excerpt() != want || readWide(p.batchWide()) != want {
			t.Fatal(i)
		}
		for _, night := range []bool{false, true} {
			setTheme(night)
			for _, k := range []float64{.75, 1, 1.25, 1.5, 1.75, 2} {
				x := p.batchCard(k)
				for _, l := range x.labels {
					if !l.r.In(x.Rect) {
						t.Fatal(k, l)
					}
				}
			}
		}
	}
	p.togglePart(clip(strings.Repeat("😀中", 190000)))
	if s := p.excerpt(); !utf8.ValidString(s) || len(s) > 4099 || !strings.HasSuffix(s, "…") || p.batchWide() != nil {
		t.Fatal("limit")
	}
	p.clearBatch()
	p.togglePart(clip("copy\x00ignored"))
	if p.batchWide() != nil {
		t.Fatal("NUL")
	}
}
func TestStreamedScroll(t *testing.T) {
	for _, w := range []int{191, 512, 1001} {
		const h = 421
		const gap = 117
		const total = h + 8*gap
		content := scriptPage(w, total)
		var s scrollPage
		stride := 4*w + 20
		view := make([]byte, stride*h)
		for i := 0; i < h; i++ {
			copy(view[i*stride:], content[i*4*w:(i+1)*4*w])
		}
		s.initRows(view, w, h, stride)
		clear(view)
		for i := 1; i <= 8; i++ {
			offset := i * gap * 4 * w
			if s.feed(content[offset:offset+h*4*w]) != appendedPage {
				t.Fatal("feed", w, i)
			}
		}
		out := s.output()
		if len(out.matcher.last) != 0 || out.work != nil || out.encoded != nil || s.joins != 8 {
			t.Fatal("work data retained")
		}
		s = scrollPage{}
		var raw bytes.Buffer
		if err := out.encodePNG(&raw); err != nil {
			t.Fatal(err)
		}
		got, err := png.Decode(&raw)
		if err != nil {
			t.Fatal(err)
		}
		pic := got.(*image.RGBA)
		want := make([]byte, len(content))
		swapRB(want, content)
		if pic.Rect.Size() != point(w, total) || !bytes.Equal(pic.Pix, want) || !bytes.Equal(out.entry().exportImage().Pix, want) {
			t.Fatal("pixel mismatch", w)
		}
		if !out.strips[0].compressed {
			t.Fatal("expected compressed block")
		}
		p := filepath.Join(t.TempDir(), "existing.png")
		if err = os.WriteFile(p, []byte("prior"), 0600); err != nil {
			t.Fatal(err)
		}
		out.strips[0].data = []byte{0}
		if out.savePNG(p) == nil || out.entry() != nil {
			t.Fatal("corruption ignored")
		}
		if b, err := os.ReadFile(p); err != nil || string(b) != "prior" {
			t.Fatal("replaced user file")
		}
	}
}
func TestScrollNoiseAndPadding(t *testing.T) {
	const w, h = 303, 542
	b := make([]byte, w*h*4)
	rand.New(rand.NewSource(19)).Read(b)
	var s scrollPage
	s.init(b, w, h)
	s.commit(0, h-5)
	s.skip = h - 5
	if s.strips[0].compressed {
		t.Fatal("expanded noisy block")
	}
	raw := new(entry)
	img := &image.RGBA{Pix: b, Rect: box(0, 0, w, h), Stride: w * 4}
	raw.prepareImage(img, img.Rect, true)
	if !bytes.Equal(raw.dib, s.entry().dib) {
		t.Fatal("DIB layout")
	}
}
func TestLessonSampleParity(t *testing.T) {
	rng := rand.New(rand.NewSource(62))
	for _, size := range []pt{point(13, 37), point(321, 209), point(641, 360), point(1920, 1080)} {
		step := max(1, max(size.X, size.Y)/320)
		raw := make([]byte, 4*size.X*size.Y)
		var l lessonScan
		l.screen(raw, size, 0)
		for i := 1; i <= 16; i++ {
			prev := bytes.Clone(raw)
			switch i % 4 {
			case 0:
				rng.Read(raw)
			case 1:
				for j := 3; j < len(raw); j += 4 {
					raw[j] ^= 128
				}
			case 2:
				for j := 0; j < 2; j++ {
					raw[j*step*4] ^= 128
				}
			case 3:
				for j := 0; j < 3; j++ {
					raw[j*step*4+2] ^= 128
				}
			}
			changed := 0
			for y := 0; y < size.Y; y += step {
				for x := 0; x < size.X; x += step {
					j := (y*size.X + x) * 4
					if abs(int(prev[j])-int(raw[j]))+abs(int(prev[j+1])-int(raw[j+1]))+abs(int(prev[j+2])-int(raw[j+2])) >= 48 {
						changed++
					}
				}
			}
			l.screen(raw, size, i)
			if (l.bins[i]&motion != 0) != (changed >= 3) {
				t.Fatal(size, i, changed)
			}
		}
	}
	var audio lessonScan
	voice := make([]byte, stepSamples*4)
	binary.LittleEndian.PutUint16(voice[len(voice)-2:], 1000)
	audio.audioChunk(voice, 0)
	audio.audioChunk(voice, 0)
	if !slices.Equal(audio.bins, []byte{audible}) {
		t.Fatal("brief sound lost")
	}
}
func TestAVISeekCut(t *testing.T) {
	dir := t.TempDir()
	if d := os.Getenv("QC_TEST_VIDEO"); d != "" {
		dir = d
	}
	raw := filepath.Join(t.TempDir(), "original.avi")
	path := filepath.Join(dir, "seek.avi")
	f, err := os.Create(raw)
	if err != nil {
		t.Fatal(err)
	}
	c, err := configureMovie(box(0, 0, 640, 480), 15, true, false)
	if err != nil {
		t.Fatal(err)
	}
	w, err := startAVI(f, c)
	if err != nil {
		t.Fatal(err)
	}
	pixels := make([]byte, 640*480*4)
	r := rand.New(rand.NewSource(59))
	for i := 0; i < 9; i++ {
		if i >= 3 && i < 6 {
			r.Read(pixels)
		} else {
			clear(pixels)
			pixels[1] = byte(i)
		}
		if err = w.video(pixels, int64(i)); err != nil {
			t.Fatal(err)
		}
		if i == 3 && w.jpg.Len() <= 128<<10 {
			t.Fatal("expected large packet")
		}
		if err = w.audio(bytes.Repeat([]byte{byte(1 + i), 0, 1, 0}, 3200), int64(i*3200)); err != nil {
			t.Fatal(err)
		}
	}
	if err = w.finish(); err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(path, nil, 0600); err != nil {
		t.Fatal(err)
	}
	plan := editPlan{cuts: []gapSpan{{1, 2, 1}}, removed: 1, total: 3}
	if err = cutAVI(raw, path, c, plan, new(editState)); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(path)
	if err != nil || binary.LittleEndian.Uint32(data[48:]) != 6 || bytes.Contains(data, bytes.Repeat([]byte{4, 0, 1, 0}, 3200)) || !bytes.Contains(data, bytes.Repeat([]byte{7, 0, 1, 0}, 3200)) {
		t.Fatal("cut or PCM timing")
	}
}
