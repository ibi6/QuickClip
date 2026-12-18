package main

import (
	"encoding/binary"
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync/atomic"
	"time"
)

// One byte per 200 ms. Frame and audio boundaries coincide for 15/30 fps
// and 48 kHz. Raw sound and screen data are never retained by the detector.
const stepsPerSecond = 5
const stepSize = time.Second / stepsPerSecond
const stepSamples = audioRate / stepsPerSecond
const (
	seen byte = 1 << iota
	motion
	audible
	pointing
	bookmark
)

type lessonOptions struct {
	enabled, mic bool
	effect       int // 0 normal, 1 click pulse, 2 pulse and magnifier
	gap          int // minimum stillness, seconds. Zero disables automatic trimming.
}

func (o *lessonOptions) toggle() {
	if o.enabled {
		*o = lessonOptions{mic: o.mic}
		return
	}
	*o = lessonOptions{mic: o.mic, enabled: true, effect: 1, gap: 5}
}
func (o *lessonOptions) nextGap() {
	switch o.gap {
	case 5:
		o.gap = 8
	case 8:
		o.gap = 0
	case 0:
		o.gap = 3
	default:
		o.gap = 5
	}
}
func (c movieConfig) hasAudio() bool { return c.sound || c.lesson.mic }
func (c movieConfig) audioLabel() string {
	if c.lesson.mic {
		if c.sound {
			return "麦克风 + 系统"
		}
		return "麦克风"
	}
	if c.sound {
		return "系统声音"
	}
	return "静音"
}

type lessonScan struct {
	bins      []byte
	previous  []byte
	sampled   int
	oldCursor pt
	wasInside bool
	markers   []int
}

func (l *lessonScan) mark(i int, b byte) {
	if i < 0 {
		return
	}
	for len(l.bins) <= i {
		l.bins = append(l.bins, 0)
	}
	l.bins[i] |= b
}
func (l *lessonScan) note(d time.Duration) {
	i := int(d / stepSize)
	if i < 0 || len(l.markers) > 0 && l.markers[len(l.markers)-1] >= i {
		return
	}
	l.mark(i, bookmark)
	l.markers = append(l.markers, i)
}
func (l *lessonScan) screen(p []byte, size pt, i int) {
	if l.sampled == i+1 {
		return
	}
	l.sampled = i + 1
	l.mark(i, seen)
	// Sample a fixed grid, including small edits while ignoring most caret
	// flicker. Compare colour channels before drawing teaching overlays.
	step := max(1, max(size.X, size.Y)/320)
	n := ((size.X + step - 1) / step) * ((size.Y + step - 1) / step) * 3
	// One guard byte permits an unaligned four-byte load for the last BGR triple.
	first := len(l.previous) != n+1
	if first {
		l.previous = make([]byte, n+1)
	}
	k, changed := 0, 0
	for y := 0; y < size.Y; y += step {
		at := y * size.X * 4
		for x := 0; x < size.X; x += step {
			j := at + x*4
			// Ignore the undefined X byte. Equal samples need neither a
			// colour-distance calculation nor a write to the previous frame.
			now := binary.LittleEndian.Uint32(p[j:])
			old := binary.LittleEndian.Uint32(l.previous[k:])
			if (old^now)&0xffffff != 0 {
				b, g, r := byte(now), byte(now>>8), byte(now>>16)
				if changed < 3 && abs(int(b)-int(byte(old)))+abs(int(g)-int(byte(old>>8)))+abs(int(r)-int(byte(old>>16))) >= 48 {
					changed++
				}
				l.previous[k], l.previous[k+1], l.previous[k+2] = b, g, r
			}
			k += 3
		}
	}
	if first || changed >= 3 {
		l.mark(i, motion)
	}
}
func (l *lessonScan) mouse(i int, pos pt, inside, down bool) {
	if inside && (!l.wasInside || down || abs(pos.X-l.oldCursor.X)+abs(pos.Y-l.oldCursor.Y) >= 3) {
		l.mark(i, pointing)
		l.oldCursor = pos
	}
	l.wasInside = inside
}

// Small 10 ms windows avoid diluting a short syllable in a long quiet bin.
func hasSignal(p []byte) bool {
	for len(p) >= 4 {
		n := min(480, len(p)/4)
		var power int64
		for i := 0; i < n*4; i += 2 {
			x := int64(int16(binary.LittleEndian.Uint16(p[i:])))
			if x >= 560 || x <= -560 {
				return true
			}
			power += x * x
		}
		if power >= int64(2*n)*96*96 {
			return true
		}
		p = p[n*4:]
	}
	return false
}
func (l *lessonScan) audioChunk(p []byte, first int64) {
	for len(p) >= 4 {
		i := int(first / stepSamples)
		n := min(len(p)/4, stepSamples-int(first%stepSamples))
		if (i >= len(l.bins) || l.bins[i]&audible == 0) && hasSignal(p[:n*4]) {
			l.mark(i, audible)
		}
		first += int64(n)
		p = p[n*4:]
	}
}

type gapSpan struct{ start, end, removed int } // half-open input steps, cumulative removed through end
type editPlan struct {
	cuts           []gapSpan
	total, removed int
	notes          []int
}

func (l *lessonScan) plan(d time.Duration, gap int) editPlan {
	total := max(0, int(d/stepSize))
	p := editPlan{total: total, notes: append([]int(nil), l.markers...)}
	if gap == 0 {
		return p
	}
	// An inactive cell must have been observed. Lost capture time is not
	// permission to remove an unobserved demonstration.
	quiet := func(i int) bool { return i < len(l.bins) && l.bins[i] == seen }
	for i := 0; i < total; {
		if !quiet(i) {
			i++
			continue
		}
		j := i + 1
		for j < total && quiet(j) {
			j++
		}
		if j-i >= gap*stepsPerSecond {
			a, b := i+4, j-4 // leave 0.8s of breathing room at both ends
			if b > a {
				p.removed += b - a
				p.cuts = append(p.cuts, gapSpan{a, b, p.removed})
			}
		}
		i = j
	}
	return p
}
func (p editPlan) at(pos, unit int64) (int64, bool) {
	i := sort.Search(len(p.cuts), func(i int) bool { return int64(p.cuts[i].end)*unit > pos })
	removed := 0
	if i > 0 {
		removed = p.cuts[i-1].removed
	}
	if i < len(p.cuts) && int64(p.cuts[i].start)*unit <= pos {
		return 0, false
	}
	return pos - int64(removed)*unit, true
}

// Reuse the same cut boundaries for both decoded AAC and interleaved AVI PCM.
// A packet can overlap a boundary, so trimming whole packets would cause drift.
func (p editPlan) audioParts(data []byte, first int64, write func([]byte, int64) error) error {
	end := first + int64(len(data)/4)
	i := sort.Search(len(p.cuts), func(i int) bool { return int64(p.cuts[i].end)*stepSamples > first })
	for pos := first; pos < end; {
		keepTo := end
		if i < len(p.cuts) {
			c := p.cuts[i]
			if pos >= int64(c.start)*stepSamples {
				pos = int64(c.end) * stepSamples
				i++
				continue
			}
			keepTo = min(end, int64(c.start)*stepSamples)
		}
		shift := 0
		if i > 0 {
			shift = p.cuts[i-1].removed
		}
		if err := write(data[4*(pos-first):4*(keepTo-first)], pos-int64(shift)*stepSamples); err != nil {
			return err
		}
		pos = keepTo
	}
	return nil
}
func (p editPlan) removedTime() time.Duration { return time.Duration(p.removed) * stepSize }
func clockStep(n int) string {
	sec := n / stepsPerSecond
	return fmt.Sprintf("%02d:%02d:%02d.%d", sec/3600, sec/60%60, sec%60, n%stepsPerSecond*2)
}
func (p editPlan) log(raw, edited string) string {
	var b strings.Builder
	fmt.Fprintf(&b, "轻贴  ·  教学录屏\r\n原片    %s\r\n", filepath.Base(raw))
	if edited != "" {
		fmt.Fprintf(&b, "成片    %s\r\n剪掉 %d 段停顿，共 %.1f 秒。\r\n", filepath.Base(edited), len(p.cuts), p.removedTime().Seconds())
	} else {
		b.WriteString("本次保留完整原片。\r\n")
	}
	if len(p.notes) > 0 {
		b.WriteString("\r\n课堂标记    原片时间")
		if edited != "" {
			b.WriteString("       成片时间")
		}
		b.WriteString("\r\n")
		for j, n := range p.notes {
			fmt.Fprintf(&b, "重点 %02d     %s", j+1, clockStep(n))
			if edited != "" {
				v, _ := p.at(int64(n), 1)
				fmt.Fprintf(&b, "   %s", clockStep(int(v)))
			}
			b.WriteString("\r\n")
		}
	}
	if edited != "" {
		b.WriteString("\r\n已移除的停顿    原片起止时间\r\n")
		for i, cut := range p.cuts {
			fmt.Fprintf(&b, "%03d    %s  —  %s\r\n", i+1, clockStep(cut.start), clockStep(cut.end))
		}
	}
	return b.String()
}

type editState struct {
	cancel   atomic.Bool
	progress atomic.Int32 // zero before editing, 1..101 during export
}

var errEditCanceled = errors.New("已取消自动剪辑")

func (e *editState) advance(pos, total int64) error {
	if e.cancel.Load() {
		return errEditCanceled
	}
	pct := int32(min(int64(100), max(int64(0), pos*100/max(int64(1), total)))) + 1
	if pct > e.progress.Load() {
		e.progress.Store(pct)
	}
	return nil
}

type lessonSummary struct {
	edited      string
	removed     time.Duration
	cuts, marks int
	status      string
	total       time.Duration
	cutsAt      []gapSpan
	notesAt     []int
}

func (p editPlan) export(raw string, state *editState, render func(string) error) (out lessonSummary) {
	out.marks = len(p.notes)
	out.total = time.Duration(p.total) * stepSize
	out.cutsAt = append([]gapSpan(nil), p.cuts...)
	out.notesAt = append([]int(nil), p.notes...)
	base := strings.TrimSuffix(raw, filepath.Ext(raw))
	switch {
	case state.cancel.Load():
		out.status = "已保留原片"
	case len(p.cuts) == 0:
		out.status = "没有长停顿"
	default:
		state.progress.Store(1)
		err := func() error {
			ext := filepath.Ext(raw)
			dst := base + "-精剪" + ext
			f, err := os.CreateTemp(filepath.Dir(raw), ".quickclip-剪辑-*"+ext)
			if err != nil {
				return err
			}
			tmp := f.Name()
			defer os.Remove(tmp)
			if err = f.Close(); err != nil {
				return err
			}
			if err = render(tmp); err != nil {
				return err
			}
			if state.cancel.Load() {
				return errEditCanceled
			}
			st, err := os.Stat(tmp)
			if err != nil {
				return err
			}
			if st.Size() < 256 {
				return errors.New("剪辑文件不完整")
			}
			// Reserve the new output without replacing any previously saved file.
			reserve, err := os.OpenFile(dst, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
			if err != nil {
				return err
			}
			reserve.Close()
			if err = os.Rename(tmp, dst); err != nil {
				os.Remove(dst)
				return err
			}
			out.edited = dst
			out.removed = p.removedTime()
			out.cuts = len(p.cuts)
			return nil
		}()
		if errors.Is(err, errEditCanceled) {
			out.status = "剪辑已取消"
		} else if err != nil {
			out.status = "剪辑失败，原片已保存。\n" + err.Error()
		}
	}
	if out.edited != "" || len(p.notes) > 0 {
		file, err := os.OpenFile(base+"-课堂笔记.txt", os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
		if err == nil {
			_, err = file.WriteString("\ufeff" + p.log(raw, out.edited))
			if closeErr := file.Close(); err == nil {
				err = closeErr
			}
		}
		if err != nil {
			out.status += "\n课堂笔记未能保存。"
		}
	}
	return
}

// Keep the cursor readable without covering the text underneath it.
// The magnifier samples only the captured pixels, never adjacent windows.
type lessonPointer struct {
	click               pt
	start               time.Duration
	hadClick, secondary bool
	zoom                []byte
}

func blendBGRA(dst []byte, col uint32, opacity float64) {
	a := int(min(1., max(0., opacity)) * 256)
	for i := 0; i < 3; i++ {
		dst[i] = byte((int(dst[i])*(256-a) + int(byte(col>>uint(i*8)))*a) >> 8)
	}
}
func ring(frame []byte, size, center pt, r, width int, col uint32, fill, alpha float64) {
	for y := max(0, center.Y-r-1); y < min(size.Y, center.Y+r+2); y++ {
		for x := max(0, center.X-r-1); x < min(size.X, center.X+r+2); x++ {
			dx, dy := x-center.X, y-center.Y
			dist := dx*dx + dy*dy
			if dist > (r+1)*(r+1) {
				continue
			}
			a := fill
			if dist > (r-width-1)*(r-width-1) {
				d := math.Sqrt(float64(dist))
				a = alpha * min(1., float64(r+1)-d, d-float64(r-width-1))
			}
			if a > 0 {
				blendBGRA(frame[(y*size.X+x)*4:], col, a)
			}
		}
	}
}
func (h *lessonPointer) draw(frame []byte, size, pos pt, visible bool, button, effect int, now time.Duration) {
	if effect == 0 {
		return
	}
	if visible && button != 0 {
		h.hadClick = true
		h.secondary = button == 2
		h.click = pos
		h.start = now
	}
	radius := clamp(size.Y/44, 12, 28)
	t := (now - h.start).Seconds()
	h.hadClick = h.hadClick && t >= 0 && t < 1.35
	col := uint32(0xff4c65)
	if h.secondary {
		col = 0x3d86ff
	}
	if h.hadClick && t > 0 && effect == 2 && min(size.X, size.Y) >= 180 {
		h.magnify(frame, size, col, min(1., t*10, (1.35-t)*6))
	}
	if visible {
		ring(frame, size, pos, radius, 2, 0xffc538, .21, .90)
	}
	if h.hadClick && t < .56 {
		ring(frame, size, h.click, radius/2+int(float64(radius)*t*3.5), 3, col, .08*(1-t/.56), 1-t/.56)
	}
}
func (h *lessonPointer) magnify(frame []byte, size pt, col uint32, a float64) {
	r := min(104, min(size.X, size.Y)/6)
	// Prefer the area below the click so menus and headings above remain
	// readable. Sample before drawing the halo or the cursor.
	x, y := h.click.X+r+18, h.click.Y+r+18
	if x+r >= size.X {
		x = h.click.X - r - 18
	}
	if y+r >= size.Y {
		y = h.click.Y - r - 18
	}
	x = clamp(x, r, size.X-r)
	y = clamp(y, r, size.Y-r)
	n := 4 * 4 * r * r
	if cap(h.zoom) < n {
		h.zoom = make([]byte, n)
	}
	z := h.zoom[:n]
	// Copy to a small reusable scratch before writing, even when the lens is
	// clipped near a corner and could overlap its source.
	for j := -r; j < r; j++ {
		sy := clamp(h.click.Y+j/2, 0, size.Y-1)
		for i := -r; i < r; i++ {
			sx := clamp(h.click.X+i/2, 0, size.X-1)
			k := ((j+r)*2*r + i + r) * 4
			copy(z[k:k+4], frame[(sy*size.X+sx)*4:])
		}
	}
	for j := -r; j < r; j++ {
		for i := -r; i < r; i++ {
			if i*i+j*j > r*r {
				continue
			}
			k := ((j+r)*2*r + i + r) * 4
			v := uint32(z[k]) | uint32(z[k+1])<<8 | uint32(z[k+2])<<16
			blendBGRA(frame[((j+y)*size.X+i+x)*4:], v, a)
		}
	}
	ring(frame, size, point(x, y), r, 4, white, 0, a)
	ring(frame, size, point(x, y), r-4, 2, col, 0, a)
}
