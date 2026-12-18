package main

import (
	"bytes"
	"encoding/binary"
	"math"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestMovieGeometry(t *testing.T) {
	for _, r := range []rect{box(-3890, -50, -50, 2110), box(0, 0, 2561, 1441), box(100, 90, 1089, 789), box(0, 0, 2160, 3840), box(0, 0, 32, 32)} {
		c, e := configureMovie(r, 30, true, false)
		if e != nil || c.area != r || c.size.X%2 != 0 || c.size.Y%2 != 0 || min(c.size.X, c.size.Y) > 1080 || max(c.size.X, c.size.Y) > 1920 {
			t.Fatal(r, c, e)
		}
	}
	if _, e := configureMovie(box(0, 0, 16, 15), 30, false, true); e == nil {
		t.Fatal("tiny capture")
	}
}
func TestMoviePause(t *testing.T) {
	s := newMovieSession()
	at := time.Unix(0, 0)
	s.begin(at)
	s.change(at.Add(time.Second), false)
	d, r, p, done := s.read(at.Add(5 * time.Second))
	if d != time.Second || !r || !p || done {
		t.Fatal(d, r, p, done)
	}
	s.change(at.Add(6*time.Second), false)
	s.change(at.Add(9*time.Second), true)
	d, _, p, done = s.read(at.Add(50 * time.Second))
	if d != 4*time.Second || p || !done {
		t.Fatal("pause counted", d)
	}
	if durationText(3671*time.Second) != "1:01:11" {
		t.Fatal("timer")
	}
	s = newMovieSession()
	s.change(at, true)
	if s.begin(at) {
		t.Fatal("cancelled before start")
	}
}
func TestNV12(t *testing.T) {
	for _, p := range []struct{ r, g, b, y, u, v byte }{{0, 0, 0, 16, 128, 128}, {255, 255, 255, 235, 128, 128}, {255, 0, 0, 82, 90, 240}, {0, 0, 255, 41, 240, 110}} {
		dst := make([]byte, 6)
		toNV12(dst, bytes.Repeat([]byte{p.b, p.g, p.r, 0}, 4), 2, 2)
		if !bytes.Equal(dst, []byte{p.y, p.y, p.y, p.y, p.u, p.v}) {
			t.Fatal(dst, p)
		}
	}
}
func TestPCMConversion(t *testing.T) {
	f := pcmFormat{rate: 44100, bytes: 4, channels: 1, block: 4, floating: true}
	var v [4]byte
	binary.LittleEndian.PutUint32(v[:], math.Float32bits(-0.5))
	sample := bytes.Repeat(v[:], 441)
	var dst []byte
	for j := 0; j < 100; j++ {
		dst = f.appendPCM(dst, sample, 441)
	}
	if len(dst) != audioRate*4 || !bytes.Equal(dst[:4], []byte{0, 192, 0, 192}) {
		t.Fatal("float to PCM rate", len(dst))
	}
	if s := f.appendPCM(nil, nil, 441); len(s) != 1920 || !bytes.Equal(s, make([]byte, 1920)) {
		t.Fatal("silence")
	}
}
func TestMovieFile(t *testing.T) {
	for _, sound := range []bool{false, true} {
		dir := t.TempDir()
		if dst := os.Getenv("QC_TEST_VIDEO"); dst != "" {
			dir = dst
		}
		name := "silent.avi"
		if sound {
			name = "stereo.avi"
		}
		path := filepath.Join(dir, name)
		f, err := os.Create(path)
		if err != nil {
			t.Fatal(err)
		}
		c, _ := configureMovie(box(-500, -300, -180, -120), 15, sound, true)
		w, err := startAVI(f, c)
		if err != nil {
			t.Fatal(err)
		}
		raw := make([]byte, c.size.X*c.size.Y*4)
		var timeline audioTimeline
		for j := 0; j < 30; j++ {
			for i := 0; i < len(raw); i += 4 {
				x, y := i/4%320, i/1280
				raw[i], raw[i+1], raw[i+2] = 170, 90, 22
				if x >= j*8+12 && x < j*8+52 && y >= 44 && y < 136 {
					raw[i], raw[i+1], raw[i+2] = 42, 71, 248
				}
			}
			if j != 9 {
				if err = w.video(raw, int64(j)); err != nil {
					t.Fatal(err)
				}
			}
			if sound {
				for i := 0; i < 3200; i++ {
					n := int16(7000 * math.Sin(2*math.Pi*440*float64(i+j*3200)/48000))
					timeline.pending = append(timeline.pending, byte(n), byte(n>>8), byte(n), byte(n>>8))
				}
				if err = timeline.send(w, int64(j+1)*3200, false); err != nil {
					t.Fatal(err)
				}
			}
		}
		if err = w.finish(); err != nil {
			t.Fatal(err)
		}
		b, err := os.ReadFile(path)
		if err != nil || int(binary.LittleEndian.Uint32(b[4:])) != len(b)-8 || w.frames != 30 || sound && w.samples != 96000 {
			t.Fatal("invalid AVI", err)
		}
		idx := bytes.LastIndex(b, []byte("idx1"))
		mov := bytes.Index(b, []byte("movi"))
		if idx < 0 || mov < 0 {
			t.Fatal("missing AVI index")
		}
		for start := idx + 8; start < len(b); start += 16 {
			off := mov + int(binary.LittleEndian.Uint32(b[start+8:]))
			if !bytes.Equal(b[off:off+4], b[start:start+4]) || !bytes.Equal(b[off+4:off+8], b[start+12:start+16]) {
				t.Fatal("bad indexed chunk")
			}
		}
	}
}
func TestMovieControls(t *testing.T) {
	defer setTheme(false)
	for _, dark := range []bool{false, true} {
		setTheme(dark)
		for _, k := range []float64{.75, 1, 1.25, 1.5, 2, 2.5} {
			for _, cell := range recCells {
				p := point(int(float64(cell.x+cell.w/2)*k), int(float64(cell.y+18)*k))
				if hitToolbar(k, pt{}, p, true) != cell.id {
					t.Fatal("wrong action", cell)
				}
			}
			if hitToolbar(k, pt{}, point(int(505*k), int(26*k)), false) != 12 {
				t.Fatal("missing record action")
			}
			clips := []*canvas{toolbar(&snip{movie: true, sound: true, pointer: true, fps: 30}, k, -1)}
			for _, mode := range []int{countdown, preparing, running, onHold, stopping, editing, saved} {
				clips = append(clips, recordControl(k, mode, 15*time.Second, 3, false, false))
			}
			for _, c := range clips {
				for _, l := range c.labels {
					if !l.r.In(c.Rect) {
						t.Fatal("control outside bounds", l.text)
					}
				}
			}
		}
	}
	work := box(-1920, -300, 0, 780)
	for _, r := range []rect{box(-1500, 0, -300, 650), box(-1920, -300, 0, 700), box(-1350, -300, -100, 780), work} {
		p := controlPosition(r, work, 320, 56)
		hud := box(p.X, p.Y, p.X+320, p.Y+56)
		if !hud.In(work) || r != work && hud.Overlaps(r) {
			t.Fatal("control placement", r, hud)
		}
	}
	if pcmTime(100*time.Hour) != 360000*audioRate {
		t.Fatal("PCM clock overflow")
	}
}
func BenchmarkNV12_1080p(b *testing.B) {
	src := pattern(1920, 1080).Pix
	dst := make([]byte, 1920*1080*3/2)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		toNV12(dst, src, 1920, 1080)
	}
	benchSample = dst[0]
}
