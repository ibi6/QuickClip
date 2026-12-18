package main

import (
	"encoding/binary"
	"sync/atomic"
)

// Streams can have unrelated packet sizes, rates, and silence behaviour.
// Each endpoint is normalized separately, then consumed on one 48 kHz clock.
type audioMix struct {
	system, voice *audioTimeline
	scan          *lessonScan
	level         *atomic.Int32
	written       int64
	mixed         [4096 * 4]byte
	duck          int
	hold          int
}

func (a *audioTimeline) trim(distance int64) {
	if a == nil {
		return
	}
	if n := len(a.pending)/4 - int(distance) - audioRate/10; n > 0 {
		copy(a.pending, a.pending[n*4:])
		a.pending = a.pending[:len(a.pending)-n*4]
	}
}
func (a *audioTimeline) take(n int) []byte {
	if a == nil {
		return nil
	}
	size := min(len(a.pending), 4*n)
	b := a.pending[:size]
	a.pending = a.pending[size:]
	if size == n*4 {
		return b
	}
	copy(a.silence[:], b)
	clear(a.silence[size : n*4])
	return a.silence[:n*4]
}
func (a *audioTimeline) restore(b []byte, flush bool) {
	if a == nil {
		return
	}
	keep := len(a.pending)
	if flush {
		keep = 0
	}
	copy(b, a.pending[:keep])
	a.pending = b[:keep]
}
func peakLevel(p []byte) int {
	peak := 0
	for i := 0; i+1 < len(p); i += 2 {
		x := int(int16(binary.LittleEndian.Uint16(p[i:])))
		peak = max(peak, abs(x))
	}
	return peak
}
func (m *audioMix) blend(sys, mic []byte) []byte {
	if mic == nil {
		return sys
	}
	if sys == nil {
		return mic
	}
	// Duck the computer sound under narration. Attack and release are ramped
	// to avoid a gain step on packet boundaries.
	if hasSignal(mic) {
		m.hold = audioRate / 4
	}
	out := m.mixed[:len(mic)]
	if m.duck == 0 {
		m.duck = 24576
	}
	for i := 0; i < len(out); i += 4 {
		if m.hold > 0 {
			m.duck = max(6600, m.duck-16)
			m.hold--
		} else {
			m.duck = min(24576, m.duck+2)
		}
		for k := i; k < i+4; k += 2 {
			voice := int(int16(binary.LittleEndian.Uint16(mic[k:])))
			speaker := int(int16(binary.LittleEndian.Uint16(sys[k:])))
			v := clamp((voice*29500+speaker*m.duck)>>15, -32768, 32767)
			binary.LittleEndian.PutUint16(out[k:], uint16(v))
		}
	}
	return out
}
func (m *audioMix) send(w movieWriter, end int64, flush bool) error {
	if m.system == nil && m.voice == nil {
		return nil
	}
	remaining := max(int64(0), end-m.written)
	if m.system != nil {
		m.system.trim(remaining)
		defer m.system.restore(m.system.pending, flush)
	}
	if m.voice != nil {
		m.voice.trim(remaining)
		defer m.voice.restore(m.voice.pending, flush)
	}
	peak := 0
	for m.written < end {
		n := int(min(4096, end-m.written))
		sys, voice := m.system.take(n), m.voice.take(n)
		if m.scan != nil {
			m.scan.audioChunk(sys, m.written)
			m.scan.audioChunk(voice, m.written)
		}
		if m.level != nil {
			peak = max(peak, peakLevel(voice))
		}
		buf := m.blend(sys, voice)
		if err := w.audio(buf, m.written); err != nil {
			return err
		}
		m.written += int64(n)
	}
	if m.level != nil {
		m.level.Store(int32(peak))
	}
	return nil
}
