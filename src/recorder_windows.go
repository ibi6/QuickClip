//go:build windows && (amd64 || arm64)

package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"syscall"
	"time"
	"unsafe"
)

type cursorInfo struct {
	size, flags uint32
	icon        handle
	pos         point32
}
type iconInfo struct {
	isIcon      int32
	x, y        uint32
	mask, color handle
}
type desktopGrab struct {
	pulse        lessonPointer
	pressed      int
	dst          buffer
	screen, icon handle
	hotspot      pt
}

func (d *desktopGrab) close() {
	if d.screen != 0 {
		u("ReleaseDC", 0, d.screen)
	}
	d.dst.free()
}
func (d *desktopGrab) init(c movieConfig) error {
	d.screen = u("GetDC", 0)
	if d.screen == 0 || !d.dst.ensure(c.size.X, c.size.Y) {
		return errors.New("无法读取桌面，请检查显示器状态")
	}
	if c.area.Size() != c.size {
		g("SetStretchBltMode", d.dst.dc, 4)
		g("SetBrushOrgEx", d.dst.dc, 0, 0, 0)
	}
	return nil
}
func (d *desktopGrab) pointer(c movieConfig, l *lessonScan, elapsed time.Duration) {
	var mouse cursorInfo
	mouse.size = uint32(unsafe.Sizeof(mouse))
	inside := u("GetCursorInfo", ptr(&mouse)) != 0 && mouse.pos.pt().In(c.area)
	visible := inside && mouse.flags&1 != 0
	pos := mouse.pos.pt().Sub(c.area.Min)
	target := point(pos.X*c.size.X/c.area.Dx(), pos.Y*c.size.Y/c.area.Dy())
	if c.lesson.enabled {
		buttons := 0
		if inside {
			if held(1) {
				buttons |= 1
			}
			if held(2) {
				buttons |= 2
			}
		}
		click := buttons &^ d.pressed
		d.pressed = buttons
		if c.lesson.gap != 0 {
			l.mouse(int(elapsed/stepSize), target, inside, buttons != 0)
		}
		if c.cursor {
			d.pulse.draw(d.dst.data, c.size, target, visible, click, c.lesson.effect, elapsed)
		}
	}
	if !visible || !c.cursor {
		return
	}
	if d.icon != mouse.icon {
		d.icon = mouse.icon
		var icon iconInfo
		if u("GetIconInfo", mouse.icon, ptr(&icon)) != 0 {
			d.hotspot = point(int(icon.x), int(icon.y))
			if icon.mask != 0 {
				g("DeleteObject", icon.mask)
			}
			if icon.color != 0 {
				g("DeleteObject", icon.color)
			}
		}
	}
	x := target.X - d.hotspot.X
	y := target.Y - d.hotspot.Y
	u("DrawIconEx", d.dst.dc, x, y, mouse.icon, 0, 0, 0, 0, 3)
}
func (d *desktopGrab) grab(c movieConfig, l *lessonScan, elapsed time.Duration) error {
	r := c.area
	var ok uintptr
	if r.Size() == c.size {
		ok = g("BitBlt", d.dst.dc, 0, 0, c.size.X, c.size.Y, d.screen, r.Min.X, r.Min.Y, 0x40cc0020)
	} else {
		ok = g("StretchBlt", d.dst.dc, 0, 0, c.size.X, c.size.Y, d.screen, r.Min.X, r.Min.Y, r.Dx(), r.Dy(), 0x40cc0020)
	}
	if ok == 0 {
		return errors.New("读取屏幕中断")
	}
	// Flush before a CPU read/write, or once after the last queued GDI
	// call. A sampling step lasts several frames, never sample it twice.
	i := int(elapsed / stepSize)
	analyze := c.lesson.enabled && c.lesson.gap != 0
	sample := analyze && l.sampled != i+1
	before := sample || c.lesson.enabled && c.cursor && c.lesson.effect != 0
	if before {
		g("GdiFlush")
	}
	if sample {
		l.screen(d.dst.data, c.size, i)
	}
	if c.cursor || analyze {
		d.pointer(c, l, elapsed)
	}
	if !before || c.cursor {
		g("GdiFlush")
	}
	return nil
}
func videoDirectory() (string, error) {
	var out *uint16
	var folder string
	if apiHR(shell, "SHGetKnownFolderPath", ptr(&FOLDERID_Videos), 0, 0, ptr(&out)) == nil && out != nil {
		defer call(ole, "CoTaskMemFree", ptr(out))
		n := 0
		for n < 32767 && *(*uint16)(unsafe.Add(unsafe.Pointer(out), n*2)) != 0 {
			n++
		}
		folder = syscall.UTF16ToString(unsafe.Slice(out, n))
	}
	if folder == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", err
		}
		folder = filepath.Join(home, "Videos")
	}
	folder = filepath.Join(folder, "QuickClip")
	return folder, os.MkdirAll(folder, 0700)
}
func outputWriter(c movieConfig, mediaReady bool) (movieWriter, string, error) {
	dir, err := videoDirectory()
	if err != nil {
		return nil, "", err
	}
	prefix := "QuickClip-" + time.Now().Format("20060102-150405") + "-"
	if mediaReady {
		for _, hw := range []bool{true, false} {
			f, err := os.CreateTemp(dir, prefix+"*.mp4")
			if err != nil {
				return nil, "", err
			}
			path := f.Name()
			f.Close()
			mp, err := startMP4(path, c, hw)
			if err == nil {
				return mp, path, nil
			}
			os.Remove(path)
		}
	}
	file, err := os.CreateTemp(dir, prefix+"*.avi")
	if err != nil {
		return nil, "", err
	}
	avi, err := startAVI(file, c)
	if err != nil {
		file.Close()
		os.Remove(file.Name())
		return nil, "", err
	}
	return avi, file.Name(), nil
}

func (s *movieSession) run(c movieConfig) (res movieResult) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	if _, _, _, stop := s.read(time.Now()); stop {
		return
	}
	if err := apiHR(ole, "CoInitializeEx", 0, 0); err != nil {
		return movieResult{err: err}
	}
	defer call(ole, "CoUninitialize")
	mfReady := apiHR(mfplat, "MFStartup", 0x20070, 0) == nil
	if mfReady {
		defer call(mfplat, "MFShutdown")
	}
	var scan lessonScan
	res = s.captureMovie(c, mfReady, &scan)
	if res.err != nil || res.path == "" || !c.lesson.enabled {
		return
	}
	elapsed, _, _, _ := s.read(time.Now())
	s.mu.Lock()
	for _, at := range s.notes {
		scan.note(at)
	}
	s.mu.Unlock()
	plan := scan.plan(elapsed, c.lesson.gap)
	if c.lesson.gap == 0 && len(plan.notes) == 0 {
		res.lesson = lessonSummary{total: time.Duration(plan.total) * stepSize, status: "自动剪辑已关闭"}
		return
	}
	res.lesson = plan.export(res.path, &s.edit, func(dst string) error {
		if filepath.Ext(res.path) == ".avi" {
			return cutAVI(res.path, dst, c, plan, &s.edit)
		}
		return cutMP4(res.path, dst, c, plan, &s.edit)
	})
	return
}
func (s *movieSession) captureMovie(c movieConfig, mfReady bool, scan *lessonScan) (res movieResult) {
	var d desktopGrab
	defer d.close()
	if err := d.init(c); err != nil {
		return movieResult{err: err}
	}
	var sound audioCapture
	if c.hasAudio() {
		defer sound.close()
		if err := sound.open(c, s, scan); err != nil {
			return movieResult{err: err}
		}
	}
	writer, path, err := outputWriter(c, mfReady)
	if err != nil {
		return movieResult{err: err}
	}
	res.path = path
	_, fallback := writer.(*aviWriter)
	s.avi.Store(fallback)
	last := int64(-1)
	defer func() {
		final := writer.finish()
		if last < 0 {
			os.Remove(path)
			res.path = ""
		} else if final != nil {
			res.err = fmt.Errorf("录屏文件未能完整保存，已保留现有文件。\n%w", final)
		}
	}()
	if c.hasAudio() {
		if err := sound.set(true); err != nil {
			res.err = err
			return
		}
	}
	if !s.begin(time.Now()) {
		return
	}

	var rev uint64
	fps := int64(c.fps)
	timer := time.NewTimer(0)
	defer timer.Stop()
	for {
		current := s.revision.Load()
		elapsed, _, paused, stop := s.read(time.Now())
		// A pause and resume can both arrive during a blocking encoder call.
		// Drop buffered packets spanning an unobserved pause, then restart fresh.
		if current > rev+1 && c.hasAudio() && sound.running {
			if res.err = sound.set(false); res.err != nil {
				return
			}
			sound.reset()
		}
		rev = current
		if stop || paused {
			if c.hasAudio() && sound.running {
				if res.err = sound.read(); res.err != nil {
					return
				}
				if res.err = sound.set(false); res.err != nil {
					return
				}
				if res.err = sound.mix.send(writer, pcmTime(elapsed), true); res.err != nil {
					return
				}
				sound.reset()
			}
			if stop {
				return
			}
			<-s.wake
			continue
		}
		if c.hasAudio() && !sound.running {
			if res.err = sound.set(true); res.err != nil {
				return
			}
		}
		next := (last + 1) * 1e9 / fps
		if wait := time.Duration(next) - elapsed; wait > 0 {
			timer.Reset(wait)
			select {
			case <-timer.C:
			case <-s.wake:
			}
			continue
		}
		// Skip missed deadlines. Never queue up a series of full-size frames.
		i := max(last+1, elapsed.Nanoseconds()*fps/1e9)
		if last < 0 {
			i = 0
		}
		if res.err = d.grab(c, scan, elapsed); res.err != nil {
			return
		}
		if _, _, pause, stop := s.read(time.Now()); stop || pause || rev != s.revision.Load() {
			continue
		}
		if res.err = writer.video(d.dst.data, i); res.err != nil {
			// Some drivers only reject the stream when the first frame arrives.
			if last >= 0 || s.avi.Load() {
				return
			}
			replacement, newPath, e := outputWriter(c, false)
			if e != nil {
				return
			}
			writer.finish()
			os.Remove(path)
			writer, path = replacement, newPath
			res.path = path
			s.avi.Store(true)
			if res.err = writer.video(d.dst.data, i); res.err != nil {
				return
			}
		}
		if rev != s.revision.Load() {
			last = i
			continue
		}
		last = i
		if c.hasAudio() {
			if res.err = sound.read(); res.err != nil {
				return
			}
			end := pcmTime(elapsed) - audioRate/25
			if res.err = sound.mix.send(writer, end, false); res.err != nil {
				return
			}
		}
	}
}
