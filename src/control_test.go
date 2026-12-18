package main

import (
	"testing"
	"time"
)

func TestLessonSummaryDetailAndTimeline(t *testing.T) {
	cut := lessonSummary{
		edited:  "lesson-精剪.mp4",
		total:   100 * stepSize,
		removed: 20 * stepSize,
		cuts:    2,
		cutsAt:  []gapSpan{{10, 30, 20}, {60, 70, 30}},
		notesAt: []int{5, 50},
	}
	if got, want := cut.detail(), "00:20 → 00:16 · 2段停顿"; got != want {
		t.Fatalf("edited detail %q, want %q", got, want)
	}
	plain := lessonSummary{total: 25 * stepSize, status: "没有长停顿", marks: 1, notesAt: []int{4}}
	if got, want := plain.detail(), "00:05 · 标记 1 个 · 没有长停顿"; got != want {
		t.Fatalf("plain detail %q, want %q", got, want)
	}
	kept := lessonSummary{total: time.Second, status: "已保留原片"}
	if got, want := kept.detail(), "00:01 · 已保留原片"; got != want {
		t.Fatalf("kept detail %q, want %q", got, want)
	}
	disabled := lessonSummary{total: 3 * time.Second, status: "自动剪辑已关闭"}
	if got, want := disabled.detail(), "00:03 · 自动剪辑已关闭"; got != want {
		t.Fatalf("disabled detail %q, want %q", got, want)
	}
	for _, scale := range []float64{.75, 1, 1.5, 2} {
		c := recordControl(scale, saved, 0, 0, true, false, lessonHUD{lessonOptions: lessonOptions{enabled: true}, result: cut})
		for _, label := range c.labels {
			if !label.r.In(c.Rect) {
				t.Fatalf("scale %.2f label outside canvas: %+v", scale, label)
			}
		}
		if c.Pix[0] == 0 {
			t.Fatal("saved control was not rendered")
		}
	}
}
