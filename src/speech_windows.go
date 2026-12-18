//go:build windows && (amd64 || arm64)

package main

import (
	"bufio"
	"encoding/base64"
	"encoding/binary"
	"os"
	"os/exec"
	"strings"
	"sync"
	"syscall"
	"unicode/utf16"
)

const (
	speechClass = "QuickClip.Speech.1"
	speechData  = 0x800b
)

type speechWindow struct {
	jobs    sync.WaitGroup
	w, edit handle
	size    float64
	cmd     *exec.Cmd
	result  chan string
	seq     uintptr
	running bool
	status  string
}

func encodePowerShell(source string) string {
	words := utf16.Encode([]rune(source))
	data := make([]byte, len(words)*2)
	for i, word := range words {
		binary.LittleEndian.PutUint16(data[i*2:], word)
	}
	return base64.StdEncoding.EncodeToString(data)
}

const speechScript = `$ErrorActionPreference = 'Stop'
[Console]::OutputEncoding = [System.Text.UTF8Encoding]::new($false)
try {
  Add-Type -AssemblyName System.Speech
  $queue = [System.Collections.Concurrent.ConcurrentQueue[string]]::new()
  $recognizer = [System.Speech.Recognition.SpeechRecognitionEngine]::new()
  $recognizer.SetInputToDefaultAudioDevice()
  $recognizer.LoadGrammar([System.Speech.Recognition.DictationGrammar]::new())
  $handler = [System.EventHandler[System.Speech.Recognition.SpeechRecognizedEventArgs]]{
    param($sender, $event)
    if ($event.Result.Confidence -ge 0.25 -and $event.Result.Text) {
      $queue.Enqueue($event.Result.Text)
    }
  }
  $recognizer.add_SpeechRecognized($handler)
  $recognizer.RecognizeAsync([System.Speech.Recognition.RecognizeMode]::Multiple)
  while ($true) {
    $text = $null
    while ($queue.TryDequeue([ref]$text)) {
      [Console]::WriteLine("TEXT|" + $text)
      [Console]::Flush()
    }
    Start-Sleep -Milliseconds 70
  }
} catch {
  [Console]::WriteLine("ERROR|" + $_.Exception.Message)
  [Console]::Flush()
  exit 2
}`

func (s *speechWindow) stop() {
	s.seq++
	s.running = false
	if s.cmd != nil {
		_ = s.cmd.Process.Kill()
		s.jobs.Wait()
		s.cmd = nil
	}
}

func (s *speechWindow) close() {
	s.stop()
	s.result = nil
	if s.w != 0 {
		u("ShowWindow", s.w, 0)
		u("DestroyWindow", s.w)
		s.w = 0
		s.edit = 0
	}
}

func (s *speechWindow) start() {
	if s.w == 0 || s.running {
		return
	}
	s.stop()
	s.seq++
	seq, w := s.seq, s.w
	cmd := exec.Command("powershell.exe", "-NoLogo", "-NoProfile", "-NonInteractive", "-EncodedCommand", encodePowerShell(speechScript))
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: 0x08000000}
	out, err := cmd.StdoutPipe()
	if err != nil {
		s.status = "无法打开语音引擎输出"
		invalidate(w)
		return
	}
	if err = cmd.Start(); err != nil {
		s.status = "找不到 Windows 语音引擎"
		invalidate(w)
		return
	}
	s.cmd = cmd
	s.result = make(chan string, 64)
	s.running = true
	s.status = "正在聆听…  说完一句会自动插入文字"
	invalidate(w)
	s.jobs.Add(1)
	go func() {
		defer s.jobs.Done()
		scanner := bufio.NewScanner(out)
		for scanner.Scan() {
			line := scanner.Text()
			select {
			case s.result <- line:
			default:
			}
			u("PostMessageW", w, speechData, seq, 0)
		}
		_ = cmd.Wait()
		select {
		case s.result <- "DONE|":
		default:
		}
		u("PostMessageW", w, speechData, seq, 0)
	}()
}

func (s *speechWindow) appendText(text string) {
	text = strings.TrimSpace(text)
	if text == "" || s.edit == 0 {
		return
	}
	old := readEditText(s.edit)
	if old != "" && !strings.HasSuffix(old, "\r\n") {
		old += "\r\n"
	}
	u("SetWindowTextW", s.edit, old+text)
	send(s.edit, 0xb1, ^uintptr(0), 0)
}

func (s *speechWindow) drain() {
	if s.result == nil {
		return
	}
	for {
		select {
		case line := <-s.result:
			switch {
			case strings.HasPrefix(line, "TEXT|"):
				s.appendText(strings.TrimPrefix(line, "TEXT|"))
			case strings.HasPrefix(line, "ERROR|"):
				s.running = false
				s.status = "语音引擎不可用  ·  " + strings.TrimPrefix(line, "ERROR|")
			case strings.HasPrefix(line, "DONE|"):
				s.running = false
				if s.status == "正在聆听…  说完一句会自动插入文字" {
					s.status = "监听已停止"
				}
			}
		default:
			invalidate(s.w)
			return
		}
	}
}

func (a *app) openSpeech() {
	if a.modal || a.shooting || a.movie.active() {
		return
	}
	s := &a.speech
	if s.w != 0 {
		u("ShowWindow", s.w, 5)
		u("SetForegroundWindow", s.w)
		u("SetFocus", s.edit)
		if !s.running {
			s.start()
		}
		return
	}
	work := workArea(cursor())
	s.w = u("CreateWindowExW", 0x88, speechClass, "轻贴 · 实时语音转文字", 0x82000000, work.Min.X, work.Min.Y, 1, 1, 0, 0, a.instance, 0)
	if s.w == 0 {
		a.notify("无法打开语音转文字窗口")
		return
	}
	var round uint32 = 2
	opt(dwm, "DwmSetWindowAttribute", s.w, 33, ptr(&round), 4)
	dpi := int(opt(user, "GetDpiForWindow", s.w))
	if dpi < 72 {
		dpi = 96
	}
	s.size = min(float64(dpi)/96, float64(work.Dx()-8)/speechW, float64(work.Dy()-8)/speechH)
	grid := canvas{scale: s.size}
	n := grid.n
	s.edit = u("CreateWindowExW", 0, "EDIT", "", 0x50211044, n(28), n(74), n(speechW-56), n(278), s.w, 2, a.instance, 0)
	if s.edit == 0 {
		s.close()
		a.notify("无法创建语音文字编辑区")
		return
	}
	send(s.edit, 0xc5, 262144, 0)
	send(s.edit, 0x30, fontHandle(n(16), false), 0)
	s.status = "准备就绪"
	u("SetWindowPos", s.w, -1, work.Min.X+(work.Dx()-n(speechW))/2, work.Min.Y+(work.Dy()-n(speechH))/2, n(speechW), n(speechH), 0x40)
	u("ShowWindow", s.w, 5)
	u("SetForegroundWindow", s.w)
	u("SetFocus", s.edit)
	s.start()
}

func (s *speechWindow) action(id int) {
	if s.w == 0 {
		return
	}
	switch id {
	case 0:
		if s.running {
			s.stop()
			s.status = "监听已停止"
		} else {
			s.start()
		}
	case 1:
		u("SetWindowTextW", s.edit, "")
		s.status = "文字已清空"
	case 2:
		root.modal = true
		path, err := saveDialog(s.w, "txt", "UTF-8 文本")
		root.modal = false
		if err == nil && path != "" {
			text := readEditText(s.edit)
			err = writeAtomic(path, func(f *os.File) error { _, err := f.WriteString(text); return err })
			if err == nil {
				s.status = "文字已保存"
			}
		}
		if err != nil {
			s.status = "无法保存文字，请换一个位置再试"
		}
	case 3:
		if root.copyResult(&entry{kind: textKind, text: readEditText(s.edit)}) {
			s.status = "文字已复制"
		} else {
			s.status = "剪贴板正忙，请再试一次"
		}
	case 4:
		s.close()
		return
	}
	if s.w != 0 {
		invalidate(s.w)
		u("SetFocus", s.edit)
	}
}

func (s *speechWindow) key(k int) bool {
	switch {
	case k == 27:
		s.close()
	case k == 13 && held(17):
		s.action(3)
	case k == 'S' && held(17):
		s.action(2)
	case k == 'R' && held(17):
		s.action(0)
	default:
		return false
	}
	return true
}

func speechProc(w handle, m uint32, wp, lp uintptr) uintptr {
	s := &root.speech
	switch m {
	case 0x14:
		return 1
	case 0x133, 0x138:
		g("SetBkColor", wp, colorref(field))
		g("SetTextColor", wp, colorref(ink))
		return root.brush
	case 0x10:
		s.close()
		return 0
	case speechData:
		if wp == s.seq {
			s.drain()
		}
		return 0
	case 0xf:
		paint(w, func(dc handle, r rect) {
			if s.edit != 0 {
				drawHUD(dc, speechPanel(s.size, s.running, s.status), pt{})
			}
		})
		return 0
	case 0x201:
		if s.size <= 0 {
			return 0
		}
		p := clientPoint(lp)
		x, y := int(float64(p.X)/s.size), int(float64(p.Y)/s.size)
		for i, b := range speechButtons {
			if point(x, y).In(b) {
				s.action(i)
				return 0
			}
		}
		if y < 62 {
			u("ReleaseCapture")
			send(w, 0xa1, 2, 0)
		}
		return 0
	}
	return u("DefWindowProcW", w, m, wp, lp)
}
