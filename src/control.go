package main

import (
	"fmt"
	"time"
)

const (
	recW      = 422
	recH      = 56
	countdown = 1 + iota
	preparing
	running
	onHold
	stopping
	editing
	saved
)

func controlPosition(region, work rect, w, h int) pt {
	x := clamp((region.Min.X+region.Max.X-w)/2, work.Min.X+6, work.Max.X-w-6)
	y := clamp((region.Min.Y+region.Max.Y-h)/2, work.Min.Y+6, work.Max.Y-h-6)
	for _, pos := range []pt{point(x, region.Max.Y+12), point(x, region.Min.Y-h-12), point(region.Max.X+12, y), point(region.Min.X-w-12, y)} {
		if (rect{Min: pos, Max: pos.Add(point(w, h))}).In(work) {
			return pos
		}
	}
	return point(x, work.Min.Y+14)
}

type lessonHUD struct {
	lessonOptions
	progress, level, notes int
	result                 lessonSummary
	canceled               bool
}

func recordControl(k float64, state int, elapsed time.Duration, count int, sound, avi bool, more ...lessonHUD) *canvas {
	var h lessonHUD
	if len(more) != 0 {
		h = more[0]
	}
	return renderControl(k, state, elapsed, count, sound, avi, h, nil)
}
func levelBars(peak int) int {
	bars := 0
	for _, v := range [...]int{100, 500, 1600, 4000, 9000} {
		if peak >= v {
			bars++
		}
	}
	return bars
}

func editTimeline(c *canvas, x, y, w, h int, s lessonSummary) {
	if s.total <= 0 || w <= 0 || h <= 0 {
		return
	}
	c.fill(x, y, w, h, h/2, stroke)
	for _, cut := range s.cutsAt {
		start := x + clamp(cut.start*w/s.totalSteps(), 0, w-1)
		end := x + clamp(cut.end*w/s.totalSteps(), start+1, w)
		c.fill(start, y, end-start, h, h/2, rose)
	}
	for _, note := range s.notesAt {
		at := x + clamp(note*w/s.totalSteps(), 0, w-1)
		c.fill(at, y-2, 2, h+4, 1, brand)
	}
}

func (s lessonSummary) totalSteps() int {
	return max(1, int(s.total/stepSize))
}

func (s lessonSummary) detail() string {
	if s.total <= 0 {
		return ""
	}
	if s.edited != "" {
		return fmt.Sprintf("%s → %s · %d段停顿", durationText(s.total), durationText(max(time.Duration(0), s.total-s.removed)), s.cuts)
	}
	if s.status == "已保留原片" {
		return durationText(s.total) + " · 已保留原片"
	}
	if s.marks > 0 {
		detail := fmt.Sprintf("%s · 标记 %d 个", durationText(s.total), s.marks)
		if s.status != "" {
			detail += " · " + s.status
		}
		return detail
	}
	if s.status != "" {
		return durationText(s.total) + " · " + s.status
	}
	return durationText(s.total)
}

func renderControl(k float64, state int, elapsed time.Duration, count int, sound, avi bool, h lessonHUD, c *canvas) *canvas {
	if c == nil || c.scale != k {
		c = newCanvas(recW, recH, k)
	} else {
		c.labels = c.labels[:0]
	}
	c.frame(recW, recH)
	for _, y := range []int{22, 28, 34} {
		for _, x := range []int{11, 16} {
			c.fill(x, y, 2, 2, 1, muted)
		}
	}
	action := func(x, w int, t string, col, b uint32) {
		c.fill(x, 10, w, 36, 10, b)
		c.text(x, 9, w, 37, t, 14, true, col, 1)
	}
	switch state {
	case countdown:
		c.fill(29, 10, 36, 36, 18, blush)
		c.text(29, 9, 36, 37, fmt.Sprint(count), 19, true, rose, 1)
		title := "即将开始录屏"
		if h.enabled {
			title = "即将开始教学录屏"
		}
		c.text(76, 6, 240, 24, title, 15, true, ink, 0)
		cfg := movieConfig{sound: sound, lesson: h.lessonOptions}
		c.text(76, 27, 242, 22, cfg.audioLabel()+"  ·  Esc 取消", 12, false, subtle, 0)
		action(339, 70, "取消", subtle, field)
	case preparing, stopping:
		label := "正在启动录屏"
		if state == stopping {
			label = "正在保存原片"
		} else {
			action(339, 70, "取消", rose, blush)
		}
		c.text(31, 0, 230, 56, label, 15, true, ink, 0)
	case editing:
		c.icon("cut", 29, 17, 22, brand)
		label := fmt.Sprintf("自动剪辑   %d%%", h.progress)
		if h.canceled {
			label = "正在取消剪辑"
		}
		c.text(63, 5, 155, 26, label, 14, true, ink, 0)
		c.text(202, 5, 95, 26, "原片已保存", 12, false, subtle, 2)
		c.fill(63, 36, 234, 5, 3, field)
		if h.progress > 0 {
			c.fill(63, 36, 234*h.progress/100, 5, 3, brand)
		}
		if !h.canceled {
			action(313, 96, "取消剪辑", subtle, field)
		}
	case saved:
		c.fill(28, 12, 32, 32, 16, light)
		c.icon("check", 35, 19, 18, brand)
		title, detail := "录屏已保存", ""
		if h.result.edited != "" {
			title = "精剪版已保存"
		} else if h.enabled {
			title = "原片已保存"
			detail = h.result.detail()
		}
		if detail == "" {
			c.text(70, 0, 155, 56, title, 15, true, ink, 0)
		} else {
			c.text(70, 5, 156, 25, title, 15, true, ink, 0)
			c.text(70, 27, 164, 22, detail, 12, false, subtle, 0)
		}
		if h.enabled {
			editTimeline(c, 70, 47, 156, 4, h.result)
		}
		action(236, 60, "播放", brand, light)
		action(303, 76, "目录", subtle, field)
		c.icon("close", 391, 19, 18, subtle)
	case running, onHold:
		color, ic, text := rose, "pause", "暂停"
		if state == onHold {
			color = tone(0xc68020, 0xf0ac4d)
			ic = "play"
			text = "继续"
		}
		c.fill(29, 23, 11, 11, 6, color)
		size := 18
		if elapsed >= time.Hour {
			size = 14
		}
		c.text(47, 0, 70, 55, durationText(elapsed), size, true, ink, 0)
		action(160, 48, "画板", brand, light)
		if h.mic {
			c.icon("mic", 117, 18, 19, subtle)
			bars := levelBars(h.level)
			for i := 0; i < 5; i++ {
				col := stroke
				if state == running && i < bars {
					col = tone(0x119978, 0x5adaad)
				}
				c.fill(137+i*4, 31-i*2, 3, 6+i*2, 1, col)
			}
		} else {
			vol := "silent"
			if sound {
				vol = "sound"
			}
			c.icon(vol, 126, 18, 20, subtle)
		}
		if h.enabled {
			col, fill := brand, light
			if state == onHold {
				col, fill = muted, field
			}
			c.fill(213, 10, 51, 36, 10, fill)
			label := "标记"
			if h.notes > 0 {
				label = fmt.Sprintf("标 %d", h.notes)
				if h.notes >= 100 {
					label = fmt.Sprintf("%d", h.notes)
				}
			}
			c.text(214, 9, 49, 37, label, 13, true, col, 1)
		} else {
			format := "MP4"
			if avi {
				format = "AVI"
			}
			c.text(211, 0, 55, 56, format, 13, true, subtle, 1)
		}
		c.fill(270, 10, 67, 36, 10, field)
		c.icon(ic, 277, 20, 16, subtle)
		c.text(295, 9, 39, 37, text, 14, true, subtle, 0)
		c.fill(344, 10, 67, 36, 10, blush)
		c.fill(354, 23, 10, 10, 2, rose)
		c.text(371, 9, 38, 37, "停止", 14, true, rose, 0)
	}
	return c
}
