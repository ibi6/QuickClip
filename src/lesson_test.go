package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestLessonControls(t *testing.T) {
	var op lessonOptions
	op.toggle()
	if op.mic || !op.enabled || op.effect != 1 || op.gap != 5 {
		t.Fatal("defaults")
	}
	for _, want := range []int{8, 0, 3, 5} {
		op.nextGap()
		if op.gap != want {
			t.Fatal(op)
		}
	}
	op.mic = true
	op.toggle()
	if !op.mic || op.enabled || op.gap != 0 || op.effect != 0 {
		t.Fatal("explicit microphone selection", op)
	}
	var s snip
	c := toolbar(&s, 1.5, -1)
	s.movie = true
	s.lesson.toggle()
	c = renderToolbar(&s, 1.5, -1, c)
	if c.Rect.Dy() != 162 {
		t.Fatal("toolbar height")
	}
	s.movie = false
	if renderToolbar(&s, 1.5, -1, c).Rect.Dy() != 84 {
		t.Fatal("old toolbar not released")
	}
	s1 := newMovieSession()
	a := time.Unix(0, 0)
	if s1.addNote(a) != 0 || !s1.begin(a) {
		t.Fatal()
	}
	s1.addNote(a.Add(2 * time.Second))
	s1.addNote(a.Add(2100 * time.Millisecond))
	s1.change(a.Add(3*time.Second), false)
	s1.addNote(a.Add(5 * time.Second))
	s1.change(a.Add(7*time.Second), false)
	s1.addNote(a.Add(9 * time.Second))
	s1.change(a.Add(10*time.Second), true)
	if s1.addNote(a.Add(11*time.Second)) != 2 || s1.notes[1] != 5*time.Second {
		t.Fatal(s1.notes)
	}
}
func TestLessonDetection(t *testing.T) {
	for _, activity := range []string{"speech", "slide", "move", "click", "note", "missing", "still", "off"} {
		var scan lessonScan
		img := make([]byte, 4*320*180)
		for i := 0; i < 40; i++ {
			if activity == "missing" && i == 20 {
				continue
			}
			if activity == "slide" && i == 20 {
				for j := 0; j < 64; j += 4 {
					img[j] = 255
				}
			}
			scan.screen(img, point(320, 180), i)
			scan.mouse(i, point(50, 12), true, false)
			if i == 20 {
				switch activity {
				case "speech":
					scan.audioChunk(bytes.Repeat([]byte{180, 0, 180, 0}, 960), int64(i*stepSamples-24))
				case "move":
					scan.mouse(i, point(51, 33), true, false)
				case "click":
					scan.mouse(i, point(50, 12), true, true)
				case "note":
					scan.note(4 * time.Second)
				}
			}
		}
		gap := 5
		if activity == "off" {
			gap = 0
		}
		p := scan.plan(8*time.Second, gap)
		if activity == "still" {
			if p.removed != 31 || len(p.cuts) != 1 || p.cuts[0].start != 5 || p.cuts[0].end != 36 {
				t.Fatal(p)
			}
		} else if len(p.cuts) != 0 {
			t.Fatal("cut protected activity", activity, p)
		}
	}
}
func TestLessonPointer(t *testing.T) {
	var h lessonPointer
	for _, size := range []pt{point(32, 32), point(320, 180), point(1920, 1080)} {
		b := make([]byte, 4*size.X*size.Y)
		for _, pos := range []pt{point(0, 0), size.Sub(point(1, 1)), size.Div(2)} {
			h.draw(b, size, pos, true, 2, 2, 0)
			h.draw(b, size, pos, true, 0, 2, time.Second/4)
			if !h.secondary || !h.hadClick || bytes.Count(b, []byte{0}) == len(b) {
				t.Fatal("missing overlay")
			}
			h.draw(b, size, pos, false, 0, 2, time.Second*2)
			if h.hadClick {
				t.Fatal("stale overlay")
			}
		}
	}
}

type lessonPCM struct{ data []byte }

func (w *lessonPCM) video([]byte, int64) error { return nil }
func (w *lessonPCM) finish() error             { return nil }
func (w *lessonPCM) audio(b []byte, at int64) error {
	if int64(len(w.data)/4) != at {
		return errors.New("sample gap")
	}
	w.data = append(w.data, b...)
	return nil
}
func TestLessonMix(t *testing.T) {
	m := audioMix{system: &audioTimeline{}, voice: &audioTimeline{}, scan: &lessonScan{}, level: &atomic.Int32{}}
	m.system.pending = bytes.Repeat([]byte{0x10, 0x27, 0x10, 0x27}, 20000)
	m.voice.pending = bytes.Repeat([]byte{0x88, 0x13, 0x88, 0x13}, 4096)
	w := new(lessonPCM)
	if err := m.send(w, 4096, false); err != nil {
		t.Fatal(err)
	}
	if m.level.Load() != 5000 || m.scan.bins[0]&audible == 0 || binary.LittleEndian.Uint16(w.data[4095*4:]) >= 7000 {
		t.Fatal("voice activity or ducking")
	}
	if len(m.system.pending)/4 != 4800 || len(m.voice.pending) > 0 {
		t.Fatal("bounded queue")
	}
	if err := m.send(w, 10000, true); err != nil || len(w.data) != 40000 || m.level.Load() != 0 || len(m.system.pending) != 0 {
		t.Fatal("flush", err)
	}
	if !bytes.Equal(w.data[9999*4:], make([]byte, 4)) {
		t.Fatal("nonzero padding")
	}
}
func TestLessonBoundaries(t *testing.T) {
	p := editPlan{total: 10, removed: 4, cuts: []gapSpan{{1, 3, 2}, {5, 7, 4}}}
	data := make([]byte, 10*stepSamples*4)
	for j := 0; j < len(data); j += 4 {
		binary.LittleEndian.PutUint32(data[j:], uint32(j/4))
	}
	for _, stride := range []int{1024, 3200, 48000, 96000} {
		w := new(lessonPCM)
		for i := 0; i < len(data); i += 4 * stride {
			if err := p.audioParts(data[i:min(i+4*stride, len(data))], int64(i/4), w.audio); err != nil {
				t.Fatal(err)
			}
		}
		if len(w.data) != 6*stepSamples*4 {
			t.Fatal(len(w.data))
		}
		for j := 0; j < len(w.data); j += 4 {
			n := int64(binary.LittleEndian.Uint32(w.data[j:]))
			if at, ok := p.at(n, stepSamples); !ok || at != int64(j/4) {
				t.Fatal("drift", at, j)
			}
		}
	}
}
func TestLessonFile(t *testing.T) {
	dir := t.TempDir()
	if dst := os.Getenv("QC_TEST_VIDEO"); dst != "" {
		var err error
		dir, err = os.MkdirTemp(dst, "lesson-")
		if err != nil {
			t.Fatal(err)
		}
	}
	path := filepath.Join(dir, "demo.avi")
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	c, _ := configureMovie(box(0, 0, 160, 90), 15, false, true)
	c.lesson = lessonOptions{enabled: true, mic: true, gap: 5}
	w, err := startAVI(f, c)
	if err != nil {
		t.Fatal(err)
	}
	var scan lessonScan
	raw := make([]byte, 4*160*90)
	var mix = audioMix{voice: &audioTimeline{}, scan: &scan}
	for i := 0; i < 300; i++ {
		j := i / 3
		active := j < 10 || j >= 40 && j < 50 || j >= 80
		if active {
			for k := 0; k < len(raw); k += 4 {
				raw[k] = byte(i % 255)
				raw[k+2] = byte(255 - i%255)
			}
		}
		scan.screen(raw, c.size, j)
		if err = w.video(raw, int64(i)); err != nil {
			t.Fatal(err)
		}
		if active {
			mix.voice.pending = bytes.Repeat([]byte{byte(i), 7, byte(i), 9}, 3200)
		}
		if err = mix.send(w, int64((i+1)*3200), false); err != nil {
			t.Fatal(err)
		}
	}
	if err = w.finish(); err != nil {
		t.Fatal(err)
	}
	scan.note(9 * time.Second)
	scan.note(17200 * time.Millisecond)
	p := scan.plan(20*time.Second, 5)
	if len(p.cuts) != 2 || p.removed != 44 {
		t.Fatal(p)
	}
	state := new(editState)
	before, _ := os.ReadFile(path)
	out := p.export(path, state, func(dst string) error { return cutAVI(path, dst, c, p, state) })
	after, _ := os.ReadFile(path)
	if sha256.Sum256(before) != sha256.Sum256(after) || out.edited == "" || out.cuts != 2 || out.marks != 2 || out.removed != 8800*time.Millisecond {
		t.Fatal(out)
	}
	b, err := os.ReadFile(out.edited)
	if err != nil || len(b) >= len(before) || int(binary.LittleEndian.Uint32(b[4:])) != len(b)-8 || binary.LittleEndian.Uint32(b[48:]) != 168 {
		t.Fatal("bad AVI", err)
	}
	notes, err := os.ReadFile(filepath.Join(dir, "demo-课堂笔记.txt"))
	if err != nil || !bytes.Contains(notes, []byte("00:00:04.6")) || !bytes.Contains(notes, []byte("00:00:08.4")) {
		t.Fatal(err, string(notes))
	}
	t.Log("20.0s to 11.2s, two cuts, 168 frames, markers at 4.6s / 8.4s")
}
func TestLessonSafeExport(t *testing.T) {
	for _, mode := range []string{"cancel", "failure", "collision", "none"} {
		dir := t.TempDir()
		path := filepath.Join(dir, "raw.mp4")
		if err := os.WriteFile(path, []byte("raw"), 0600); err != nil {
			t.Fatal(err)
		}
		p := editPlan{total: 10, removed: 4, cuts: []gapSpan{{3, 7, 4}}}
		var state editState
		target := filepath.Join(dir, "raw-精剪.mp4")
		if mode == "none" {
			p.cuts = nil
		}
		if mode == "collision" {
			if err := os.WriteFile(target, []byte("previous"), 0600); err != nil {
				t.Fatal(err)
			}
		}
		out := p.export(path, &state, func(dst string) error {
			switch mode {
			case "cancel":
				state.cancel.Store(true)
			case "failure":
				return errors.New("out of space")
			case "none":
				t.Fatal("wrote duplicate")
			}
			return os.WriteFile(dst, make([]byte, 4096), 0600)
		})
		if out.edited != "" || out.status == "" {
			t.Fatal(out)
		}
		if raw, _ := os.ReadFile(path); string(raw) != "raw" {
			t.Fatal("source overwritten")
		}
		files, _ := os.ReadDir(dir)
		for _, f := range files {
			if strings.HasPrefix(f.Name(), ".quickclip") {
				t.Fatal("temp leaked")
			}
		}
		if b, _ := os.ReadFile(target); mode == "collision" && string(b) != "previous" || mode != "collision" && len(b) != 0 {
			t.Fatal(mode)
		}
	}
}
func BenchmarkLessonScan1080p(b *testing.B) {
	img := make([]byte, 1920*1080*4)
	var l lessonScan
	l.screen(img, point(1920, 1080), 0)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		l.screen(img, point(1920, 1080), 1+i%2)
	}
}
