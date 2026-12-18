//go:build windows && (amd64 || arm64)

package main

import (
	"fmt"
	"runtime"
	"strings"
	"syscall"
	"unsafe"
)

const (
	ownEvent      = 0x51434c50
	firstKeyID    = 0x4510
	nativeStopped = 0x8008
)

type shortcutService struct {
	thread     uint32
	done       chan struct{}
	generation uintptr
	wanted     bool
	routes     routes
}
type lowKey struct {
	vk, scan, flags, stamp uint32
	extra                  uintptr
}

var (
	nativeNext     = user.NewProc("CallNextHookEx")
	nativeKeyState = user.NewProc("GetAsyncKeyState")
	nativePost     = user.NewProc("PostMessageW")
	nativeSend     = user.NewProc("SendInput")
	nativeGet      = user.NewProc("GetMessageW")
	nativeCB       = syscall.NewCallback(handleShortcut)
	wts            = systemDLL("wtsapi32.dll")
)

type keyThread struct {
	target     handle
	generation uintptr
	state      chordState
	mask       [2]keyInput
}

// Accessed only on the one OS thread that installed WH_KEYBOARD_LL.
var hotThread keyThread

func (t *keyThread) dispatch(action int) bool {
	if action == 0 {
		return false
	}
	ok, _, _ := nativePost.Call(t.target, shortcutMsg, uintptr(action), t.generation)
	return ok != 0
}
func handleShortcut(code int32, wp uintptr, k *lowKey) uintptr {
	if code == 0 && k != nil {
		t := &hotThread
		action, consume := t.state.event(int(k.vk), k.flags&0x80 != 0, k.extra == ownEvent, k.flags&0x20 != 0)
		if action != 0 {
			// Mark a consumed Win chord so that releasing Win alone won't toggle
			// Start. The non-printing mask is private and never becomes a shortcut.
			if k.vk != keyPrintScreen {
				nativeSend.Call(2, uintptr(unsafe.Pointer(&t.mask[0])), unsafe.Sizeof(t.mask[0]))
			}
			t.dispatch(action)
		}
		if consume {
			return 1
		}
	}
	n, _, _ := nativeNext.Call(0, uintptr(code), wp, uintptr(unsafe.Pointer(k)))
	return n
}

type keyStart struct {
	tid    uint32
	routes routes
}

func keyLoop(hwnd, inst handle, gen uintptr, ready chan<- keyStart, done chan<- struct{}) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	defer close(done)
	var m message
	invoke(user.NewProc("PeekMessageW"), ptr(&m), 0, 0, 0, 0)
	result := keyStart{tid: uint32(invoke(kernel.NewProc("GetCurrentThreadId")))}
	for i, c := range bindings {
		if u("RegisterHotKey", 0, firstKeyID+i, c.mods|0x4000, c.key) != 0 {
			result.routes.registered |= 1 << i
		}
	}
	var hook handle
	defer func() {
		if hook != 0 {
			u("UnhookWindowsHookEx", hook)
		}
		for i := range bindings {
			if result.routes.registered&(1<<i) != 0 {
				u("UnregisterHotKey", 0, firstKeyID+i)
			}
		}
		hotThread = keyThread{}
	}()
	hotThread = keyThread{target: hwnd, generation: gen, mask: [2]keyInput{
		{kind: 1, vk: 0xe8, extra: ownEvent}, {kind: 1, vk: 0xe8, flags: 2, extra: ownEvent},
	}}
	if missing := allKeys &^ result.routes.registered; missing != 0 {
		// Pre-resolve all callback calls, then sample any modifiers already held.
		// Inside the hook, update flags from the actual event sequence instead.
		if nativeKeyState.Find() == nil && nativeNext.Find() == nil && nativePost.Find() == nil && nativeSend.Find() == nil {
			hotThread.state.allowed = missing
			for _, key := range []int{0x5b, 0x5c, 0xa0, 0xa1, 0xa2, 0xa3, 0xa4, 0xa5} {
				v, _, _ := nativeKeyState.Call(uintptr(key))
				if v&0x8000 != 0 {
					hotThread.state.sides |= modBit(key)
				}
			}
			hook = u("SetWindowsHookExW", 13, nativeCB, inst, 0)
			if hook != 0 {
				result.routes.matched = missing
			}
		}
	}
	if result.routes.active() == 0 {
		result.tid = 0
	}
	ready <- result
	if result.tid == 0 {
		return
	}
	for {
		rc := int32(invoke(nativeGet, ptr(&m), 0, 0, 0))
		if rc == 0 {
			return
		}
		if rc < 0 {
			nativePost.Call(hwnd, nativeStopped, 0, gen)
			return
		}
		if m.msg == 0x312 {
			i := int(m.wp) - firstKeyID
			if action := result.routes.registeredAction(i); action != 0 && int(m.lp>>16)&0xffff == bindings[i].key {
				hotThread.dispatch(action)
			}
		}
	}
}
func (s *shortcutService) start(hwnd, inst handle) {
	if s.thread != 0 {
		return
	}
	s.generation++
	ready := make(chan keyStart, 1)
	s.done = make(chan struct{})
	go keyLoop(hwnd, inst, s.generation, ready, s.done)
	status := <-ready
	s.thread, s.routes = status.tid, status.routes
	if s.thread == 0 {
		<-s.done
		s.done = nil
	}
}
func (s *shortcutService) stop() bool {
	if s.thread == 0 {
		return true
	}
	if u("PostThreadMessageW", s.thread, 0x12, 0, 0) != 0 {
		<-s.done
	} else {
		select {
		case <-s.done:
		default:
			return false
		}
	}
	s.generation++
	s.thread = 0
	s.done = nil
	s.routes = routes{}
	return true
}
func (a *app) setNative(on bool) {
	u("KillTimer", a.hwnd, tRebind)
	if !a.native.stop() {
		a.notify("快捷键线程未退出，请稍后再试。")
		return
	}
	a.native.wanted = on
	if on {
		a.native.start(a.hwnd, a.instance)
		if a.native.routes.active() != allKeys {
			var failed []string
			for i, b := range bindings {
				if a.native.routes.active()&(1<<i) == 0 {
					failed = append(failed, b.name)
				}
			}
			a.notify("未能接管 " + strings.Join(failed, "、") + "。可从托盘重新接管，或使用备用键。")
		}
	}
	a.refreshHelp()
	if a.visible {
		invalidate(a.hwnd)
	}
}
func (a *app) scheduleRebind() {
	if a.native.wanted {
		u("SetTimer", a.hwnd, tRebind, 350, 0)
	}
}
func (a *app) keyReport() {
	var rows []string
	for i, b := range bindings {
		rows = append(rows, fmt.Sprintf("%s     %s", b.name, a.native.routes.label(i)))
	}
	rows = append(rows, "", "每组按键只使用一种方式。若有冲突，请从托盘选择「重新接管快捷键」。", "", "备用键")
	for i, alt := range schemes[a.scheme] {
		flag := "可用"
		if !a.hot[i] {
			flag = "冲突"
		}
		rows = append(rows, fmt.Sprintf("%s     %s", alt.label, flag))
	}
	a.modal = true
	popup(a.hwnd, strings.Join(rows, "\n"), 64)
	a.modal = false
}
func (a *app) refreshHelp() {
	h, s := schemes[a.scheme][0].label, schemes[a.scheme][1].label
	if a.native.routes.active()&keyHistory != 0 {
		h = "Win + V"
	} else if !a.hot[0] {
		h = "未绑定"
	}
	if a.native.routes.active()&keySnip != 0 {
		s = "Win + Shift + S"
	} else if !a.hot[1] {
		s = "未绑定"
	}
	a.p.help = "历史  " + h + "      截图  " + s
	a.p.historyKey = h
	a.p.shotKey = s
	a.center.refresh()
	a.tooltip()
}
