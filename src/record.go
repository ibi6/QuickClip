package main

import (
	"encoding/binary"
	"errors"
	"fmt"
	"math"
	"sync"
	"sync/atomic"
	"time"
)

const audioRate = 48000

type movieConfig struct {
	lesson        lessonOptions
	area          rect
	size          pt
	fps           int
	sound, cursor bool
}

func configureMovie(area rect, fps int, sound, cursor bool) (movieConfig, error) {
	w, h := area.Dx(), area.Dy()
	if w < 32 || h < 32 || w > 65536 || h > 65536 || w*h > 36<<20 {
		return movieConfig{}, errors.New("请框选至少 32 × 32 像素的区域")
	}
	if fps != 15 && fps != 30 {
		return movieConfig{}, errors.New("不支持的帧率")
	}
	k := min(1., 1920./float64(max(w, h)), 1080./float64(min(w, h)))
	// Scale the entire source rectangle, never read outside the user's selection.
	size := point(int(float64(w)*k+.5)&^1, int(float64(h)*k+.5)&^1)
	if size.X < 16 || size.Y < 16 {
		return movieConfig{}, errors.New("选区过窄，请调整比例")
	}
	return movieConfig{area: area, size: size, fps: fps, sound: sound, cursor: cursor}, nil
}

func durationText(d time.Duration) string {
	t := int64(d / time.Second)
	if t >= 3600 {
		return fmt.Sprintf("%d:%02d:%02d", t/3600, t/60%60, t%60)
	}
	return fmt.Sprintf("%02d:%02d", t/60, t%60)
}

type movieWriter interface {
	video(bgra []byte, index int64) error
	audio(pcm []byte, first int64) error
	finish() error
}
type movieResult struct {
	lesson lessonSummary
	path   string
	err    error
}
type movieSession struct {
	edit                    editState
	notes                   []time.Duration
	level                   atomic.Int32
	avi                     atomic.Bool
	revision                atomic.Uint64
	mu                      sync.Mutex
	origin, pausedAt, ended time.Time
	suspended               time.Duration
	wake                    chan struct{}
	result                  chan movieResult
}

func newMovieSession() *movieSession {
	return &movieSession{wake: make(chan struct{}, 1), result: make(chan movieResult, 1)}
}
func (s *movieSession) begin(t time.Time) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.ended.IsZero() {
		return false
	}
	s.origin = t
	return true
}
func (s *movieSession) addNote(now time.Time) int {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.ended.IsZero() && s.pausedAt.IsZero() && !s.origin.IsZero() {
		t := max(time.Duration(0), now.Sub(s.origin)-s.suspended)
		if len(s.notes) == 0 || s.notes[len(s.notes)-1]/stepSize < t/stepSize {
			s.notes = append(s.notes, t)
		}
	}
	return len(s.notes)
}
func (s *movieSession) change(t time.Time, stop bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.ended.IsZero() {
		return
	}
	if stop {
		s.ended = t
	} else if !s.origin.IsZero() {
		s.revision.Add(1)
		if s.pausedAt.IsZero() {
			s.pausedAt = t
		} else {
			s.suspended += t.Sub(s.pausedAt)
			s.pausedAt = time.Time{}
		}
	}
	select {
	case s.wake <- struct{}{}:
	default:
	}
}
func (s *movieSession) read(t time.Time) (elapsed time.Duration, ready, paused, done bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	ready = !s.origin.IsZero()
	paused = !s.pausedAt.IsZero()
	done = !s.ended.IsZero()
	if done {
		t = s.ended
	}
	if paused {
		t = s.pausedAt
	}
	if ready {
		elapsed = max(time.Duration(0), t.Sub(s.origin)-s.suspended)
	}
	return
}

// Convert two rows at a time into top-down NV12, writing directly to the
// encoder's input buffer. BT.601 limited range with averaged 2x2 chroma.
// Process two BGRA pixels per register. Lanes cannot overflow because
// 255*(66+129+25)+128 < 65536 and each product fits inside 32 bits.
func twoLuma(v uint64) uint16 {
	const mask = uint64(0xff000000ff)
	y := 25*(v&mask) + 129*((v>>8)&mask) + 66*((v>>16)&mask) + 0x108000001080
	return uint16((y>>8)&255 | (y>>32)&0xff00)
}
func toNV12(dst, src []byte, w, h int) {
	uv := dst[w*h:]
	for y := 0; y < h; y += 2 {
		a, b := src[:w*4], src[w*4:w*8]
		top, bottom := dst[:w], dst[w:w*2]
		n := vectorYUV(top, bottom, uv, a, b)
		top, bottom, uv = top[n:], bottom[n:], uv[n:]
		a, b = a[4*n:], b[4*n:]
		for len(top) >= 2 {
			i, j := binary.LittleEndian.Uint64(a), binary.LittleEndian.Uint64(b)
			binary.LittleEndian.PutUint16(top, twoLuma(i))
			binary.LittleEndian.PutUint16(bottom, twoLuma(j))
			const mask = uint64(0x00ff00ff00ff00ff)
			rb := (i & mask) + (j & mask)
			rb += rb >> 32
			green := ((i >> 8) & 0xff000000ff) + ((j >> 8) & 0xff000000ff)
			blue, red, g := int(rb&1023), int((rb>>16)&1023), int((green+green>>32)&1023)
			uv[1] = byte(128 + ((112*red - 94*g - 18*blue + 512) >> 10))
			uv[0] = byte(128 + ((-38*red - 74*g + 112*blue + 512) >> 10))
			top = top[2:]
			bottom = bottom[2:]
			a = a[8:]
			b = b[8:]
			uv = uv[2:]
		}
		src = src[8*w:]
		dst = dst[2*w:]
	}
}

// WASAPI shared-mode mix formats. Fold front left/right into stereo and
// duplicate mono. Rate conversion retains its phase across packet boundaries.
type pcmFormat struct {
	rate, channels, bytes, block int
	floating                     bool
	phase                        int
}

func (f pcmFormat) sample(b []byte) int {
	if f.floating {
		v := math.Float32frombits(binary.LittleEndian.Uint32(b))
		if math.IsNaN(float64(v)) {
			return 0
		}
		return int(max(float32(-32768), min(float32(32767), v*32768)))
	}
	return int(int16(binary.LittleEndian.Uint16(b[f.bytes-2:])))
}
func (f *pcmFormat) appendPCM(out, raw []byte, n int) []byte {
	for i := 0; i < n; i++ {
		f.phase += audioRate
		if f.phase < f.rate {
			continue
		}
		l, r := 0, 0
		if raw != nil {
			b := raw[i*f.block:]
			l = f.sample(b)
			r = l
			if f.channels > 1 {
				r = f.sample(b[f.bytes:])
			}
		}
		for f.phase >= f.rate {
			out = append(out, byte(l), byte(l>>8), byte(r), byte(r>>8))
			f.phase -= f.rate
		}
	}
	return out
}

type audioTimeline struct {
	pending []byte
	written int64
	silence [4096 * 4]byte
}

func (t *audioTimeline) send(w movieWriter, end int64, flush bool) error {
	m := audioMix{system: t, written: t.written}
	err := m.send(w, end, flush)
	t.written = m.written
	return err
}

func pcmTime(d time.Duration) int64 {
	return int64(d/time.Second)*audioRate + int64(d%time.Second)*audioRate/1e9
}
