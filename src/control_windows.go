//go:build windows && (amd64 || arm64)

package main

import (
	"fmt"
	"path/filepath"
	"strings"
	"time"
)

const (
	recClass    = "QuickClip.Recorder.1"
	recordKeyID = 40
	pauseKeyID  = 41
	markerKeyID = 42
	recordDone  = 0x800a
)

type movieUI struct {
	surface            *canvas
	hud                lessonHUD
	markerHot          bool
	file               string
	w                  handle
	k                  float64
	config             movieConfig
	job                *movieSession
	deadline           time.Time
	state, count       int
	elapsed            time.Duration
	folder             string
	avi, hot, pauseHot bool
}

func (m *movieUI) active() bool { return m.state != 0 && m.state != saved }
func (m *movieUI) mark() {
	if m.job != nil && m.config.lesson.enabled && m.state == running {
		m.hud.notes = m.job.addNote(time.Now())
		invalidate(m.w)
	}
}
func (m *movieUI) freeKeys() {
	if m.markerHot {
		u("UnregisterHotKey", root.hwnd, markerKeyID)
		m.markerHot = false
	}
	if m.pauseHot {
		u("UnregisterHotKey", root.hwnd, pauseKeyID)
		m.pauseHot = false
	}
}
func (m *movieUI) close() {
	if m.w != 0 {
		u("KillTimer", m.w, 1)
		u("DestroyWindow", m.w)
	}
	m.freeKeys()
	*m = movieUI{folder: m.folder, hot: m.hot}
	root.p.recording = false
	root.center.refresh()
	if root.visible {
		invalidate(root.hwnd)
	}
	root.tooltip()
}
func (a *app) recordCommand() {
	if a.movie.state == editing {
		a.notify("正在自动剪辑，请在控制条查看进度或取消剪辑。")
		return
	}
	if a.movie.active() {
		a.movie.stop()
		return
	}
	if a.modal {
		return
	}
	if a.shooting {
		if !a.shot.movie {
			a.shotAction(12)
		}
		return
	}
	if a.movie.state == saved {
		a.movie.close()
	}
	a.beginShot()
	if !a.shooting {
		return
	}
	a.shot.movie = true
	a.shot.fps = a.prefs.fps()
	a.shot.pointer = !a.prefs.NoPointer
}
func (m *movieUI) launch(c movieConfig) {
	if m.active() {
		return
	}
	if m.w != 0 {
		m.close()
	}
	work := workArea(c.area.Min.Add(c.area.Max).Div(2))
	m.w = u("CreateWindowExW", 0x88, recClass, "轻贴 · 录屏控制", 0x80000000, work.Min.X, work.Min.Y, 1, 1, 0, 0, root.instance, 0)
	if m.w == 0 {
		popup(0, "无法显示录屏控制条，已取消。", 48)
		return
	}
	var round uint32 = 2
	opt(dwm, "DwmSetWindowAttribute", m.w, 33, ptr(&round), 4)
	dpi := int(opt(user, "GetDpiForWindow", m.w))
	if dpi < 72 {
		dpi = 96
	}
	m.k = min(float64(dpi)/96, float64(work.Dx()-12)/recW)
	grid := canvas{scale: m.k}
	wh := grid.r(0, 0, recW, recH).Size()
	pos := controlPosition(c.area, work, wh.X, wh.Y)
	m.config = c
	m.hud = lessonHUD{lessonOptions: c.lesson}
	if c.lesson.enabled {
		m.markerHot = u("RegisterHotKey", root.hwnd, markerKeyID, 0x4003, 'M') != 0
	}
	m.state = countdown
	m.count = 3
	m.deadline = time.Now().Add(time.Second * 3)
	root.p.recording = true
	root.center.refresh()
	m.pauseHot = u("RegisterHotKey", root.hwnd, pauseKeyID, 0x4003, 'P') != 0
	u("SetWindowPos", m.w, -1, pos.X, pos.Y, wh.X, wh.Y, 0x40)
	u("ShowWindow", m.w, 5)
	u("SetForegroundWindow", m.w)
	u("SetFocus", m.w)
	// Keep the visible floating controls out of compatible desktop captures.
	opt(user, "SetWindowDisplayAffinity", m.w, 0x11)
	if u("SetTimer", m.w, 1, 200, 0) == 0 {
		m.close()
		popup(0, "录屏计时器不可用。", 48)
		return
	}
	invalidate(m.w)
	root.tooltip()
}
func (m *movieUI) pause() {
	if m.state == running || m.state == onHold {
		m.job.change(time.Now(), false)
		m.tick()
	}
}
func (m *movieUI) stop() {
	if m.state == countdown || m.state == saved {
		m.close()
		return
	}
	if m.job == nil || m.state == stopping || m.state == editing {
		return
	}
	if root.board.during {
		root.board.close()
	}
	m.state = stopping
	m.job.change(time.Now(), true)
	invalidate(m.w)
}
func (m *movieUI) tick() {
	now := time.Now()
	if m.state == countdown {
		left := int((m.deadline.Sub(now) + time.Second - 1) / time.Second)
		if left != m.count {
			m.count = left
			invalidate(m.w)
		}
		if left <= 0 {
			m.state = preparing
			job := newMovieSession()
			m.job = job
			hwnd, c := root.hwnd, m.config
			go func() { job.result <- job.run(c); u("PostMessageW", hwnd, recordDone, 0, 0) }()
		}
		return
	}
	if m.job == nil {
		return
	}
	select {
	case result := <-m.job.result:
		m.job = nil
		if root.board.during {
			root.board.close()
		}
		m.complete(result, false)
		return
	default:
	}
	if current := m.job.edit.progress.Load(); current > 0 {
		if m.state != editing || m.hud.progress != int(current)-1 {
			if m.state != editing {
				m.state = editing
				m.freeKeys()
				root.p.recording = false
				root.center.refresh()
				if root.visible {
					invalidate(root.hwnd)
				}
				root.tooltip()
			}
			m.hud.progress = int(current) - 1
			invalidate(m.w)
		}
		return
	}
	elapsed, ready, paused, done := m.job.read(now)
	if !ready || done {
		return
	}
	status := running
	if paused {
		status = onHold
	}
	level := int(m.job.level.Load())
	if m.state != status || elapsed/time.Second != m.elapsed/time.Second || levelBars(level) != levelBars(m.hud.level) {
		m.hud.level = level
		changed := m.state != status
		m.elapsed = elapsed
		m.state = status
		m.avi = m.job.avi.Load()
		invalidate(m.w)
		if changed {
			root.tooltip()
		}
	}
}
func (m *movieUI) complete(result movieResult, leaving bool) {
	if m.w != 0 {
		u("KillTimer", m.w, 1)
	}
	root.p.recording = false
	root.center.refresh()
	if root.visible {
		invalidate(root.hwnd)
	}
	m.freeKeys()
	if result.path != "" {
		m.folder = filepath.Dir(result.path)
	}
	if result.path != "" && !leaving && result.err == nil {
		m.state = saved
		m.file = result.path
		m.hud.result = result.lesson
		if result.lesson.edited != "" {
			m.file = result.lesson.edited
		}
		if strings.Contains(result.lesson.status, "\n") {
			root.modal = true
			popup(m.w, strings.TrimSpace(result.lesson.status)+"\n"+m.folder, 48)
			root.modal = false
		}
		invalidate(m.w)
		root.tooltip()
		if !root.visible {
			root.notify("录屏已保存到 " + m.file)
		}
	} else if m.w != 0 {
		m.close()
	}
	if result.err != nil {
		text := "录屏已停止。\n" + result.err.Error()
		if result.path != "" {
			text += "\n文件位置\n" + result.path
		}
		root.modal = true
		popup(m.w, text, 48)
		root.modal = false
	}
}
func (m *movieUI) shutdown() {
	if m.job != nil {
		m.job.edit.cancel.Store(true)
		m.job.change(time.Now(), true)
		res := <-m.job.result
		m.job = nil
		m.complete(res, true)
	} else if m.w != 0 {
		m.close()
	}
	if m.hot {
		u("UnregisterHotKey", root.hwnd, recordKeyID)
	}
}
func (m *movieUI) openFolder() {
	dir := m.folder
	if dir == "" {
		var err error
		dir, err = videoDirectory()
		if err != nil {
			popup(0, err.Error(), 48)
			return
		}
	}
	if rc := call(shell, "ShellExecuteW", 0, "open", dir, 0, 0, 1); rc <= 32 {
		popup(0, fmt.Sprintf("请打开文件夹\n%s", dir), 64)
		return
	}
	if m.state == saved {
		m.close()
	}
}
func recProc(w handle, msg uint32, wp, lp uintptr) uintptr {
	m := &root.movie
	switch msg {
	case 0x14:
		return 1
	case 0x10:
		m.stop()
		return 0
	case 0x113:
		if w == m.w && wp == 1 {
			m.tick()
		}
		return 0
	case 0xf:
		paint(w, func(dc handle, _ rect) {
			if m.k > 0 {
				m.surface = renderControl(m.k, m.state, m.elapsed, m.count, m.config.sound, m.avi, m.hud, m.surface)
				drawHUD(dc, m.surface, pt{})
			}
		})
		return 0
	case 0x100:
		switch wp {
		case 27:
			if m.state == countdown || m.state == saved || m.state == preparing {
				m.stop()
			}
		case 32:
			if lp&(1<<30) == 0 {
				m.pause()
			}
		case 13:
			if m.state == saved {
				m.openFolder()
			}
		}
		return 0
	case 0x201:
		if m.k <= 0 {
			return 0
		}
		p := clientPoint(lp)
		x, y := int(float64(p.X)/m.k), int(float64(p.Y)/m.k)
		if y >= 7 && y <= 49 {
			switch m.state {
			case saved:
				if x >= 384 {
					m.close()
					return 0
				}
				if x >= 301 {
					m.openFolder()
					return 0
				}
				if x >= 234 {
					if call(shell, "ShellExecuteW", 0, "open", m.file, 0, 0, 1) <= 32 {
						m.openFolder()
					} else {
						m.close()
					}
					return 0
				}
			case editing:
				if x >= 311 && m.job != nil {
					m.job.edit.cancel.Store(true)
					m.hud.canceled = true
					invalidate(w)
					return 0
				}
			case countdown, preparing:
				if x >= 337 {
					m.stop()
					return 0
				}
			case running, onHold:
				if x >= 342 {
					m.stop()
					return 0
				}
				if x >= 268 {
					m.pause()
					return 0
				}
				if x >= 159 && x < 211 {
					root.toggleBoard()
					return 0
				}
				if x >= 211 && m.config.lesson.enabled {
					m.mark()
					return 0
				}
			}
		}
		u("ReleaseCapture")
		send(w, 0xa1, 2, 0)
		return 0
	}
	return u("DefWindowProcW", w, msg, wp, lp)
}
