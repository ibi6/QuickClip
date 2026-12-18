//go:build windows && (amd64 || arm64)

package main

import "github.com/golang/snappy"

const packedMsg = 0x800b

type coldResult struct {
	src  *entry
	data *coldImage
}

func (a *app) compactSoon() {
	if a.packing == nil && a.p.hist.nextPack(a.prefs.Lean) != nil {
		delay := 1700
		if a.prefs.Lean {
			delay = 850
		}
		u("SetTimer", a.hwnd, tPack, delay, 0)
	}
}
func (a *app) compactNext() {
	if a.packing != nil || a.p.paused {
		return
	}
	e := a.p.hist.nextPack(a.prefs.Lean)
	if e == nil {
		return
	}
	if a.movie.active() || a.shooting || a.long.w != 0 || a.ocr.result != nil {
		a.compactSoon()
		return
	}
	ch := make(chan coldResult, 1)
	a.packing = ch
	w, raw, size := a.hwnd, e.dib, e.size
	lean := a.prefs.Lean
	go func() {
		data := compactFor(raw, size, lean)
		ch <- coldResult{e, data}
		u("PostMessageW", w, packedMsg, 0, 0)
	}()
}
func (a *app) applyPacked() {
	if a.packing == nil {
		return
	}
	select {
	case r := <-a.packing:
		a.packing = nil
		a.center.refreshPage(pageHistory)
		if a.p.hist.finishPack(r.src, r.data) && a.visible {
			a.p.syncBatch()
			a.dismissPeek()
			invalidate(a.hwnd)
		}
		a.compactSoon()
	default:
	}
}
func (c *coldImage) global() handle {
	h := kern("GlobalAlloc", 0x42, c.original)
	if h == 0 {
		return 0
	}
	p := kern("GlobalLock", h)
	if p == 0 {
		kern("GlobalFree", h)
		return 0
	}
	scratch := make([]byte, coldBlock)
	written := 0
	for _, block := range c.blocks {
		n := min(coldBlock, c.original-written)
		if size, err := snappy.DecodedLen(block); err != nil || n <= 0 || size != n {
			break
		}
		part, err := snappy.Decode(scratch[:n], block)
		if err != nil {
			break
		}
		kern("RtlMoveMemory", p+uintptr(written), ptr(&part[0]), n)
		written += n
	}
	kern("GlobalUnlock", h)
	if written != c.original {
		kern("GlobalFree", h)
		return 0
	}
	return h
}
