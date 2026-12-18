//go:build windows && (amd64 || arm64)

package main

import (
	"bytes"
	"image"
	"image/draw"
	"image/png"
	"runtime"
)

const readReady = 0x8005
const pngKind = 5

// Mailbox with one producer and one slot. Further clipboard notifications
// collapse into a single pending read, never a queue of full-screen bitmaps.
type clipRequest struct {
	epoch uint64
	skip  uintptr
}
type clipReply struct {
	epoch uint64
	seq   uintptr
	busy  bool
	item  *entry
}
type clipReader struct {
	tasks         chan clipRequest
	result        chan clipReply
	epoch         uint64
	active, again bool
}

func (r *clipReader) start(hwnd handle) {
	r.tasks = make(chan clipRequest, 1)
	r.result = make(chan clipReply, 1)
	jobs, replies := r.tasks, r.result
	go func() {
		for job := range jobs {
			reply := snapshotClipboard(hwnd, job)
			if reply.item != nil {
				reply.item.stamp()
			}
			replies <- reply
			if u("PostMessageW", hwnd, readReady, 0, 0) == 0 {
				return
			}
		}
	}()
}
func (r *clipReader) cancel() { r.epoch++; r.again = false }
func (a *app) collect() {
	if a.p.paused || !a.listening {
		return
	}
	seq := u("GetClipboardSequenceNumber")
	if seq != 0 && (seq == a.lastSeq || seq == a.ownSeq) {
		return
	}
	r := &a.reader
	if r.active {
		r.again = true
		return
	}
	r.active = true
	r.tasks <- clipRequest{r.epoch, a.lastSeq}
}
func (a *app) receive() {
	r := &a.reader
	var reply clipReply
	select {
	case reply = <-r.result:
	default:
		return
	}
	r.active = false
	again := r.again
	r.again = false
	if !a.p.paused && reply.epoch == r.epoch {
		if reply.busy {
			if !again && a.retry < 12 {
				a.retry++
				u("SetTimer", a.hwnd, tRead, min(12+a.retry*3, 40), 0)
			}
		} else {
			a.lastSeq = reply.seq
			if e := reply.item; e != nil {
				var selected *entry
				slot := a.p.sel - a.p.offset
				if a.visible && (a.p.offset > 0 || a.p.sel > 0) {
					selected = a.p.current()
				}
				if !a.p.hist.add(e) {
					a.flash("置顶内容已占满历史容量")
				} else {
					a.center.refreshPage(pageHistory)
					if e.kind == imageKind {
						a.compactSoon()
					}
					if a.visible {
						a.p.refresh(selected == nil)
						if selected != nil {
							for i, j := range a.p.rows {
								if a.p.hist.items[j] == selected || a.p.hist.items[j].same(selected) {
									a.p.scrollTo(i - slot)
									a.p.choose(i)
									break
								}
							}
						}
						a.dismissPeek()
						invalidate(a.hwnd)
					}
				}
			}
		}
	}
	if again {
		a.collect()
	}
}

type clipSnapshot struct {
	kind int
	text string
	data []byte
}

func snapshotClipboard(hwnd handle, job clipRequest) (reply clipReply) {
	reply.epoch = job.epoch
	var snap clipSnapshot
	func() {
		// The OS requires OpenClipboard and CloseClipboard on the same thread.
		runtime.LockOSThread()
		defer runtime.UnlockOSThread()
		if u("OpenClipboard", 0) == 0 {
			reply.busy = true
			return
		}
		defer u("CloseClipboard")
		reply.seq = u("GetClipboardSequenceNumber")
		if (reply.seq != 0 && reply.seq == job.skip) || u("GetClipboardOwner") == hwnd || protected() {
			return
		}
		snap = takeSnapshot()
		reply.seq = u("GetClipboardSequenceNumber")
	}()
	// No clipboard lock is held during decoding, conversion or hashing.
	switch snap.kind {
	case textKind:
		if text := readWide(snap.data); text != "" {
			reply.item = &entry{kind: textKind, text: text}
		}
	case fileKind:
		if snap.text != "" {
			reply.item = &entry{kind: snap.kind, text: snap.text}
		}
	case imageKind:
		reply.item = entryFromDIB(snap.data)
	case pngKind:
		cfg, err := png.DecodeConfig(bytes.NewReader(snap.data))
		if err != nil || !allowedPixels(cfg.Width, cfg.Height) {
			return
		}
		raw, err := png.Decode(bytes.NewReader(snap.data))
		if err != nil {
			return
		}
		img, ok := raw.(*image.RGBA)
		if !ok || !img.Opaque() {
			img = image.NewRGBA(raw.Bounds())
			draw.Draw(img, img.Rect, image.White, image.Point{}, draw.Src)
			draw.Draw(img, img.Rect, raw, image.Point{}, draw.Over)
		}
		reply.item = &entry{kind: imageKind, pic: img}
	}
	return
}
func takeSnapshot() clipSnapshot {
	if available(cfFiles) {
		if names := readFiles(); names != "" {
			return clipSnapshot{kind: fileKind, text: names}
		}
	}
	var data []byte
	for _, format := range []uint32{cfDIB, cfDIBV5} {
		if withData(format, 72<<20, func(b []byte) {
			if inspectDIB(b) != nil {
				data = b
			}
		}) && data != nil {
			return clipSnapshot{kind: imageKind, data: data}
		}
	}
	if withData(formats.png, 32<<20, func(b []byte) { data = b }) {
		return clipSnapshot{kind: pngKind, data: data}
	}
	withData(cfText, maxTextBytes, func(b []byte) { data = b })
	return clipSnapshot{kind: textKind, data: data}
}
