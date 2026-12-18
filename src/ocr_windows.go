//go:build windows && (amd64 || arm64)

package main

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"time"
)

const (
	ocrClass = "QuickClip.Text.1"
	ocrDone  = 0x8009
)

var ocrSlot = make(chan struct{}, 1)

type ocrWindow struct {
	jobs    sync.WaitGroup
	w, edit handle
	size    float64
	e       *entry
	cancel  context.CancelFunc
	result  chan recognized
	seq     uintptr
	english bool
	status  string
	draft   string
	failed  bool
}
type recognized struct{ body, err string }

func ocrTextAfterResult(previous string, r recognized) string {
	if r.err != "" {
		return previous
	}
	return r.body
}

func readEditText(w handle) string {
	n := int(u("GetWindowTextLengthW", w)) + 1
	data := make([]uint16, n)
	u("GetWindowTextW", w, ptr(&data[0]), n)
	return syscall.UTF16ToString(data)
}

func runOCR(ctx context.Context, e *entry, lang string) recognized {
	path, err := os.Executable()
	if err != nil {
		return recognized{err: "找不到轻贴程序目录"}
	}
	path = filepath.Join(filepath.Dir(path), "QuickClipOCR.exe")
	if _, err = os.Stat(path); err != nil {
		return recognized{err: "请完整解压，确保 QuickClipOCR.exe 在同一目录"}
	}
	data, err := ocrInput(ctx, e)
	if err != nil {
		return recognized{err: "无法读取选区，请重新截图"}
	}
	cmd := exec.CommandContext(ctx, path, lang)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: 0x08000000}
	cmd.Stdin = bytes.NewReader(data)
	out, err := cmd.Output()
	if ctx.Err() != nil {
		return recognized{err: "识别超时，请缩小选区后重试"}
	}
	if err != nil {
		return recognized{err: "识别失败，请检查识别组件或重新框选"}
	}
	body := tidyOCR(string(out), false)
	if body == "" {
		return recognized{err: "未找到文字，试试切换语言或缩小选区"}
	}
	return recognized{body: body}
}
func (o *ocrWindow) close() {
	o.seq++
	if o.cancel != nil {
		o.cancel()
		o.cancel = nil
	}
	o.result = nil
	o.e = nil
	o.draft = ""
	o.failed = false
	if o.w != 0 {
		u("ShowWindow", o.w, 0)
		u("DestroyWindow", o.w)
		o.w = 0
		o.edit = 0
	}
}
func (o *ocrWindow) recognize(english bool) {
	if o.cancel != nil {
		o.cancel()
	}
	o.english = english
	lang := "chi_sim"
	if english {
		lang = "eng"
	}
	o.seq++
	seq, w, e := o.seq, o.w, o.e
	ch := make(chan recognized, 1)
	o.result = ch
	o.failed = false
	// Keep the user's current edit until the worker reports success. A failed
	// recognition or language switch should leave their text intact.
	o.draft = readEditText(o.edit)
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	o.cancel = cancel
	o.status = "正在本机识别…  Esc 取消"
	u("SetWindowTextW", o.edit, "")
	send(o.edit, 0xcf, 1, 0)
	invalidate(w)
	o.jobs.Add(1)
	go func() {
		defer o.jobs.Done()
		defer cancel()
		select {
		case ocrSlot <- struct{}{}:
			defer func() { <-ocrSlot }()
		case <-ctx.Done():
			return
		}
		if ctx.Err() != nil {
			return
		}
		ch <- runOCR(ctx, e, lang)
		u("PostMessageW", w, ocrDone, seq, 0)
	}()
}
func (o *ocrWindow) open(e *entry) {
	if o.w != 0 {
		if send(o.edit, 0xb8, 0, 0) != 0 {
			root.modal = true
			replace := popup(o.w, "用新图片替换当前识别结果？未复制的编辑会丢失。", 4|0x20|0x100) == 6
			root.modal = false
			if !replace {
				return
			}
		}
		o.close()
	}
	work := workArea(cursor())
	o.w = u("CreateWindowExW", 0x88, ocrClass, "轻贴 · 提取文字", 0x82000000, work.Min.X, work.Min.Y, 1, 1, 0, 0, root.instance, 0)
	if o.w == 0 {
		root.notify("无法打开文字识别窗口")
		return
	}
	var round uint32 = 2
	opt(dwm, "DwmSetWindowAttribute", o.w, 33, ptr(&round), 4)
	dpi := int(opt(user, "GetDpiForWindow", o.w))
	if dpi < 72 {
		dpi = 96
	}
	o.size = min(float64(dpi)/96, float64(work.Dx()-8)/ocrW, float64(work.Dy()-8)/ocrH)
	grid := canvas{scale: o.size}
	n := grid.n
	o.edit = u("CreateWindowExW", 0, "EDIT", "", 0x50211044, n(30), n(78), n(ocrW-60), n(199), o.w, 2, root.instance, 0)
	if o.edit == 0 {
		o.close()
		root.notify("无法创建文字编辑区")
		return
	}
	send(o.edit, 0xc5, 262144, 0)
	send(o.edit, 0x30, fontHandle(n(16), false), 0)
	o.e = e
	o.recognize(root.prefs.English)
	u("SetWindowPos", o.w, -1, work.Min.X+(work.Dx()-n(ocrW))/2, work.Min.Y+(work.Dy()-n(ocrH))/2, n(ocrW), n(ocrH), 0x40)
	u("ShowWindow", o.w, 5)
	u("SetForegroundWindow", o.w)
	u("SetFocus", o.edit)
}

func (o *ocrWindow) action(id int) {
	if root.modal || o.e == nil {
		return
	}
	switch id {
	case 0:
		o.close()
		return
	case 1, 2:
		sameLanguage := o.english == (id == 2)
		if sameLanguage && (o.result != nil || readEditText(o.edit) != "" && !o.failed) {
			return
		}
		if !sameLanguage && send(o.edit, 0xb8, 0, 0) != 0 {
			root.modal = true
			ok := popup(o.w, "切换语言会重新识别并覆盖编辑内容，继续吗？", 4|0x20|0x100) == 6
			root.modal = false
			if !ok {
				return
			}
		}
		o.recognize(id == 2)
		return
	}
	if o.result != nil {
		return
	}
	text := readEditText(o.edit)
	if strings.TrimSpace(text) == "" {
		o.status = "没有可处理的文字"
		invalidate(o.w)
		return
	}
	switch id {
	case 3:
		send(o.edit, 0xb1, 0, -1)
		send(o.edit, 0xc2, 1, tidyOCR(text, true))
		o.status = "已合并为一行，Ctrl + Z 可撤销"
	case 4:
		root.modal = true
		path, err := saveDialog(o.w, "txt", "UTF-8 文本")
		root.modal = false
		if err == nil && path != "" {
			err = writeAtomic(path, func(f *os.File) error { _, err := f.WriteString(text); return err })
			if err == nil {
				send(o.edit, 0xb9, 0, 0)
				o.status = "文字已保存"
			}
		}
		if err != nil {
			o.status = "无法保存文字，请换一个位置再试"
		}
	case 5:
		if root.copyResult(&entry{kind: textKind, text: text}) {
			o.close()
			return
		}
		o.status = "剪贴板正忙，请再试一次"
	}
	if o.w != 0 {
		invalidate(o.w)
		u("SetFocus", o.edit)
	}
}
func (a *app) copyResult(e *entry) bool {
	if !a.put(e) {
		return false
	}
	if !a.p.paused {
		if (e.kind != imageKind || allowedPixels(e.size.X, e.size.Y)) && a.p.hist.add(e) {
			if e.kind == imageKind {
				a.compactSoon()
			}
			a.p.refresh(true)
			a.center.refreshPage(pageHistory)
			if a.visible {
				invalidate(a.hwnd)
			}
		} else {
			a.notify("已复制，因容量限制未加入历史。")
		}
	}
	return true
}
func (o *ocrWindow) key(k int) bool {
	switch {
	case k == 27:
		o.action(0)
	case k == 13 && held(17):
		o.action(5)
	case k == 'S' && held(17):
		o.action(4)
	case k == 'A' && held(17):
		send(o.edit, 0xb1, 0, -1)
	default:
		return false
	}
	return true
}
func ocrProc(w handle, m uint32, wp, lp uintptr) uintptr {
	o := &root.ocr
	switch m {
	case 0x14:
		return 1
	case 0x133, 0x138:
		g("SetBkColor", wp, colorref(field))
		g("SetTextColor", wp, colorref(ink))
		return root.brush
	case 0x10:
		o.close()
		return 0
	case ocrDone:
		if wp == o.seq && o.result != nil {
			var r recognized
			select {
			case r = <-o.result:
			default:
				return 0
			}
			o.result = nil
			o.cancel = nil
			o.failed = r.err != ""
			send(o.edit, 0xcf, 0, 0)
			text := ocrTextAfterResult(o.draft, r)
			if r.err == "" {
				o.draft = ""
			}
			u("SetWindowTextW", o.edit, text)
			send(o.edit, 0xb9, 0, 0)
			send(o.edit, 0xb1, 0, 0)
			if r.err == "" && !root.p.paused && root.p.hist.indexText(o.e, r.body) {
				root.p.refresh(false)
				if root.visible {
					invalidate(root.hwnd)
				}
			}
			o.status = r.err
			if o.status == "" {
				o.status = "可直接编辑    ·    Ctrl + Enter 复制    ·    Ctrl + S 保存"
			}
			invalidate(w)
		}
		return 0
	case 0xf:
		paint(w, func(dc handle, r rect) {
			if o.e != nil {
				drawHUD(dc, ocrPanel(o.size, o.english, o.result != nil, o.status), pt{})
			}
		})
		return 0
	case 0x201:
		if o.size <= 0 {
			return 0
		}
		p := clientPoint(lp)
		x, y := int(float64(p.X)/o.size), int(float64(p.Y)/o.size)
		for i, b := range ocrButtons {
			if point(x, y).In(b) {
				o.action(i)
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
