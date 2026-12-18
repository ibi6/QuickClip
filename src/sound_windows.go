//go:build windows && (amd64 || arm64)

package main

import (
	"encoding/binary"
	"errors"
	"unsafe"
)

// Only open the capture endpoint following an explicit microphone toggle.
type loopAudio struct {
	client, source *comObject
	format         pcmFormat
	running        bool
}

func (a *loopAudio) open(microphone bool) error {
	flow, flags := 0, 0x20000
	if microphone {
		flow, flags = 1, 0
	}
	var enumerator, dev *comObject
	err := apiHR(ole, "CoCreateInstance", ptr(&MMDeviceEnumerator), 0, 23, ptr(&IMMDeviceEnumerator), ptr(&enumerator))
	if err != nil {
		return err
	}
	defer enumerator.release()
	if err = enumerator.method(4, flow, 0, ptr(&dev)); err != nil {
		return err
	}
	defer dev.release()
	if err = dev.method(3, ptr(&IAudioClient), 23, 0, ptr(&a.client)); err != nil {
		return err
	}
	var fmt *byte
	if err = a.client.method(8, ptr(&fmt)); err != nil {
		return err
	}
	defer call(ole, "CoTaskMemFree", ptr(fmt))
	b := unsafe.Slice(fmt, 18)
	tag := binary.LittleEndian.Uint16(b)
	if tag == 0xfffe && binary.LittleEndian.Uint16(b[16:]) >= 22 {
		tag = binary.LittleEndian.Uint16(unsafe.Slice(fmt, 40)[24:])
	}
	f := pcmFormat{rate: int(binary.LittleEndian.Uint32(b[4:])), channels: int(binary.LittleEndian.Uint16(b[2:])), bytes: int(binary.LittleEndian.Uint16(b[14:])) / 8, block: int(binary.LittleEndian.Uint16(b[12:])), floating: tag == 3}
	if (tag != 1 && tag != 3) || f.rate < 8000 || f.rate > 384000 || f.channels < 1 || f.channels > 32 || f.bytes < 2 || f.bytes > 4 || f.floating && f.bytes != 4 || f.block != f.bytes*f.channels {
		return errors.New("音频设备的格式不受支持")
	}
	a.format = f
	// Shared mode with a 0.5 second endpoint buffer.
	if err = a.client.method(3, 0, flags, int64(5000000), int64(0), ptr(fmt), 0); err != nil {
		return err
	}
	return a.client.method(14, ptr(&IAudioCaptureClient), ptr(&a.source))
}
func (a *loopAudio) set(on bool) error {
	if on == a.running {
		return nil
	}
	if on {
		if err := a.client.method(10); err != nil {
			return err
		}
		a.running = true
		return nil
	}
	if err := a.client.method(11); err != nil {
		return err
	}
	a.running = false
	return a.client.method(12)
}
func (a *loopAudio) close() {
	if a.running {
		a.client.method(11)
	}
	a.source.release()
	a.client.release()
}
func (a *loopAudio) read(t *audioTimeline) error {
	for i := 0; i < 128; i++ {
		var n, flags uint32
		if err := a.source.method(5, ptr(&n)); err != nil {
			return err
		}
		if n == 0 {
			return nil
		}
		var data *byte
		if err := a.source.method(3, ptr(&data), ptr(&n), ptr(&flags), 0, 0); err != nil {
			return err
		}
		if n == 0 {
			return nil
		}
		var raw []byte
		if data != nil && flags&2 == 0 {
			raw = unsafe.Slice(data, int(n)*a.format.block)
		}
		t.pending = a.format.appendPCM(t.pending, raw, int(n))
		if err := a.source.method(4, n); err != nil {
			return err
		}
	}
	return nil
}

type audioCapture struct {
	speakers, microphone loopAudio
	mix                  audioMix
	running              bool
}

func (a *audioCapture) open(c movieConfig, s *movieSession, scan *lessonScan) error {
	newTrack := func() *audioTimeline { return &audioTimeline{pending: make([]byte, 0, audioRate*2)} }
	if c.sound {
		if err := a.speakers.open(false); err != nil {
			return errors.New("系统声音不可用，请检查播放设备或关闭系统声音。\n" + err.Error())
		}
		a.mix.system = newTrack()
	}
	if c.lesson.mic {
		if err := a.microphone.open(true); err != nil {
			return errors.New("麦克风不可用。请检查默认输入设备和 Windows 麦克风权限，或关闭麦克风后重试。\n" + err.Error())
		}
		a.mix.voice = newTrack()
		a.mix.level = &s.level
	}
	if c.lesson.enabled && c.lesson.gap != 0 {
		a.mix.scan = scan
	}
	return nil
}
func (a *audioCapture) set(on bool) error {
	if a.mix.system != nil {
		if err := a.speakers.set(on); err != nil {
			return err
		}
	}
	if a.mix.voice != nil {
		if err := a.microphone.set(on); err != nil {
			return err
		}
	}
	a.running = on
	return nil
}
func (a *audioCapture) read() error {
	if a.mix.system != nil {
		if err := a.speakers.read(a.mix.system); err != nil {
			return err
		}
	}
	if a.mix.voice != nil {
		if err := a.microphone.read(a.mix.voice); err != nil {
			return err
		}
	}
	return nil
}
func (a *audioCapture) reset() {
	if a.mix.system != nil {
		a.mix.system.pending = a.mix.system.pending[:0]
	}
	if a.mix.voice != nil {
		a.mix.voice.pending = a.mix.voice.pending[:0]
	}
	if a.mix.level != nil {
		a.mix.level.Store(0)
	}
}
func (a *audioCapture) close() { a.microphone.close(); a.speakers.close() }
