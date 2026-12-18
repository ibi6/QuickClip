//go:build windows && (amd64 || arm64)

package main

import (
	"encoding/binary"
	"runtime"
	"strings"
	"syscall"
	"unsafe"
)

const (
	cfDIB   = 8
	cfText  = 13
	cfFiles = 15
	cfDIBV5 = 17
)

var formats struct{ exclude, history, cloud, ignore, secret, png uint32 }

func initFormats() {
	reg := func(name string) uint32 { return uint32(u("RegisterClipboardFormatW", name)) }
	formats.exclude = reg("ExcludeClipboardContentFromMonitorProcessing")
	formats.history = reg("CanIncludeInClipboardHistory")
	formats.cloud = reg("CanUploadToCloudClipboard")
	formats.ignore = reg("Clipboard Viewer Ignore")
	formats.secret = reg("application/x-kde-passwordManagerHint")
	formats.png = reg("PNG")
}
func available(format uint32) bool {
	return format != 0 && u("IsClipboardFormatAvailable", format) != 0
}
func withData(format uint32, limit int, read func([]byte)) bool {
	if !available(format) {
		return false
	}
	h := u("GetClipboardData", format)
	if h == 0 {
		return false
	}
	size := kern("GlobalSize", h)
	if size == 0 || size > uintptr(limit) {
		return false
	}
	addr := kern("GlobalLock", h)
	if addr == 0 {
		return false
	}
	defer kern("GlobalUnlock", h)
	data := make([]byte, int(size))
	kern("RtlMoveMemory", ptr(&data[0]), addr, size)
	read(data)
	return true
}

func protected() bool {
	if available(formats.exclude) || available(formats.ignore) || available(formats.secret) {
		return true
	}
	if !available(formats.history) {
		return false
	}
	deny := true
	withData(formats.history, 256, func(b []byte) {
		if len(b) >= 4 {
			deny = binary.LittleEndian.Uint32(b) == 0
		}
	})
	return deny
}
func readFiles() string {
	h := u("GetClipboardData", cfFiles)
	if h == 0 {
		return ""
	}
	count := call(shell, "DragQueryFileW", h, 0xffffffff, 0, 0)
	if count == 0 || count > 512 {
		return ""
	}
	var paths []string
	total := 0
	for i := 0; i < int(count); i++ {
		n := call(shell, "DragQueryFileW", h, i, 0, 0)
		if n == 0 || n > 32767 {
			return ""
		}
		buf := make([]uint16, n+1)
		if call(shell, "DragQueryFileW", h, i, ptr(&buf[0]), len(buf)) != n {
			return ""
		}
		path := syscall.UTF16ToString(buf)
		total += len(path)
		if total > maxTextBytes || strings.ContainsAny(path, "\r\n") {
			return ""
		}
		paths = append(paths, path)
	}
	return strings.Join(paths, "\n")
}
func readText() string {
	var s string
	withData(cfText, maxTextBytes, func(b []byte) { s = readWide(b) })
	return s
}
func globalData(data []byte) handle {
	if len(data) == 0 {
		return 0
	}
	h := kern("GlobalAlloc", 0x42, len(data))
	if h == 0 {
		return 0
	}
	p := kern("GlobalLock", h)
	if p == 0 {
		kern("GlobalFree", h)
		return 0
	}
	kern("RtlMoveMemory", p, ptr(&data[0]), len(data))
	kern("GlobalUnlock", h)
	return h
}
func (a *app) put(e *entry) bool {
	a.cancelPaste()
	var f uint32
	var data []byte
	switch e.kind {
	case textKind:
		f = cfText
		data = wideBytes(e.text)
	case fileKind:
		f = cfFiles
		data = dropBytes(e.text)
	case imageKind:
		f = cfDIB
		data = e.dib
	default:
		return false
	}
	var h handle
	if e.cold != nil {
		h = e.cold.global()
	} else {
		h = globalData(data)
	}
	return a.writeClip(f, h)
}
func (a *app) writeClip(f uint32, h handle) bool {
	if h == 0 {
		return false
	}
	if u("OpenClipboard", a.hwnd) == 0 {
		kern("GlobalFree", h)
		return false
	}
	ok := u("EmptyClipboard") != 0 && u("SetClipboardData", f, h) != 0
	if !ok {
		kern("GlobalFree", h)
	} else {
		// Do not opt replays into Windows cloud sync or clipboard history.
		for _, fmt := range []uint32{formats.history, formats.cloud} {
			if fmt == 0 {
				continue
			}
			tag := globalData([]byte{0, 0, 0, 0})
			if tag != 0 && u("SetClipboardData", fmt, tag) == 0 {
				kern("GlobalFree", tag)
			}
		}
	}
	a.ownSeq = u("GetClipboardSequenceNumber")
	u("CloseClipboard")
	seq := u("GetClipboardSequenceNumber")
	if u("GetClipboardOwner") == a.hwnd {
		a.ownSeq = seq
	}
	return ok
}

type keyInput struct {
	kind, pad          uint32
	vk, scan           uint16
	flags, stamp, pad2 uint32
	extra              uint64
	tail               uint64
}

func (a *app) cancelPaste() {
	if a.pending.target != 0 {
		a.pending = pasteRequest{}
		u("KillTimer", a.hwnd, tPaste)
	}
}
func (a *app) pasteWhenReady() {
	if a.pending.target == 0 {
		return
	}
	down := held(0x11) || held(0x12) || held(0x10) || held(0x5b) || held(0x5c) || held(0x0d) || held('V') || held(schemes[a.scheme][2].key)
	decision := a.pending.next(u("GetClipboardSequenceNumber"), u("GetClipboardOwner"), u("GetForegroundWindow"), a.hwnd, down)
	if decision == pasteRetry && u("SetTimer", a.hwnd, tPaste, 12, 0) != 0 {
		return
	}
	a.pending = pasteRequest{}
	switch decision {
	case pasteRetry, pasteManual:
		a.notify("已复制，松开快捷键后请按 Ctrl + V 粘贴。")
		return
	case pasteCancel:
		a.notify("焦点或剪贴板已改变，已取消自动粘贴。")
		return
	}
	keys := [4]keyInput{{kind: 1, vk: 0x11}, {kind: 1, vk: 'V'}, {kind: 1, vk: 'V', flags: 2}, {kind: 1, vk: 0x11, flags: 2}}
	for i := range keys {
		keys[i].extra = ownEvent
	}
	if u("SendInput", len(keys), ptr(&keys[0]), int(unsafe.Sizeof(keys[0]))) != 4 {
		a.notify("内容已复制。请在目标窗口按 Ctrl + V。")
	}
	runtime.KeepAlive(keys)
}
func (a *app) pasteInto(w handle, seq uintptr) {
	// Hiding the panel can dispatch window messages. Do not reactivate an
	// old target if another clipboard update won that race.
	if seq == 0 || seq != a.ownSeq || seq != u("GetClipboardSequenceNumber") || u("GetClipboardOwner") != a.hwnd {
		a.notify("剪贴板已改变，已取消自动粘贴。")
		return
	}
	if w == 0 || w == a.hwnd || u("IsWindow", w) == 0 {
		a.notify("内容已复制，请按 Ctrl + V 粘贴。")
		return
	}
	a.pasteTicket++
	a.pending = pasteRequest{target: w, seq: seq}
	id := a.pasteTicket
	u("SetForegroundWindow", w)
	// Run after the current input message, with no fixed delay.
	if u("PostMessageW", a.hwnd, pasteMsg, id, 0) == 0 && id == a.pasteTicket {
		a.cancelPaste()
		a.notify("内容已复制，请按 Ctrl + V 粘贴。")
	}
}
func (a *app) plain() {
	dest := u("GetForegroundWindow")
	if a.visible && (!a.p.sticky || dest == a.hwnd) {
		dest = a.target
	}
	if u("OpenClipboard", a.hwnd) == 0 {
		a.notify("剪贴板正忙，请重试。")
		return
	}
	var s string
	if u("GetClipboardOwner") == a.hwnd || !protected() {
		s = readText()
	}
	u("CloseClipboard")
	if s == "" {
		a.notify("没有可转换的文本，受保护内容或超长文本将跳过。")
		return
	}
	if !a.put(&entry{kind: textKind, text: s}) {
		a.notify("无法更新剪贴板，请重试。")
		return
	}
	seq := a.ownSeq
	a.hide()
	a.pasteInto(dest, seq)
}
