package main

import (
	"strings"
	"testing"
)

func TestShotLabelNamesSelectionType(t *testing.T) {
	s := snip{selection: box(10, 20, 210, 120)}
	for _, tc := range []struct {
		movie bool
		want  string
	}{
		{false, "选区  ·  200 × 100"},
		{true, "录屏区域  ·  200 × 100"},
	} {
		s.movie = tc.movie
		c := shotLabel(&s, 1, -1, nil)
		if c.Rect.Dx() != 210 || c.Rect.Dy() != 32 {
			t.Fatalf("unexpected label size: %v", c.Rect)
		}
		found := false
		for _, label := range c.labels {
			if strings.Contains(label.text, tc.want) {
				found = true
				break
			}
		}
		if !found {
			t.Fatalf("label %q not found", tc.want)
		}
	}
}

func TestShotLabelMakesCaptureModeObvious(t *testing.T) {
	for _, movie := range []bool{false, true} {
		s := snip{movie: movie}
		c := shotLabel(&s, 1, -1, nil)
		if c.Rect.Dx() != 560 || c.Rect.Dy() != 32 {
			t.Fatalf("mode=%v unexpected empty label size: %v", movie, c.Rect)
		}
		want := "截图模式"
		if movie {
			want = "录屏模式"
		}
		found := false
		for _, label := range c.labels {
			if strings.Contains(label.text, want) {
				found = true
				break
			}
		}
		if !found {
			t.Fatalf("mode=%v label %q not found", movie, want)
		}
	}
}
