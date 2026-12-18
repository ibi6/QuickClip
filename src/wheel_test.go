package main

import (
	"bytes"
	"testing"
)

func TestWheelResolutionAndLimits(t *testing.T) {
	var wheel wheelDelta
	for _, e := range []struct{ delta, want int }{
		{30, 0}, {30, 0}, {59, 0}, {1, 1}, {-360, -3}, {-50, 0}, {25, 0}, {-95, -1}, {480, 4},
	} {
		if got := wheel.steps(e.delta); got != e.want {
			t.Fatalf("wheel %d: %d, want %d", e.delta, got, e.want)
		}
	}
	for _, count := range []int{0, 1, 5, 6, 27, 100} {
		p := panel{rows: make([]int, count)}
		p.scrollTo(1)
		if p.offset != min(1, max(0, count-rowCount)) || p.sel != p.offset {
			t.Fatal(count, p.offset, p.sel)
		}
		p.scrollTo(500)
		p.choose(count - 1)
		if p.offset != max(0, count-rowCount) || p.sel != max(0, count-1) {
			t.Fatal("last page", p.offset, p.sel)
		}
		if count > rowCount {
			y, h := p.scrollbar()
			if y+h != listTop+rowH*rowCount || scrollOffset(y, listTop, rowH*rowCount-h, count-rowCount) != p.offset {
				t.Fatal("thumb", y, h)
			}
		}
		p.scrollTo(-50)
		if p.offset != 0 || p.sel > rowCount-1 {
			t.Fatal("top page", p.offset, p.sel)
		}
	}
}

func TestHistoryScrollRepaint(t *testing.T) {
	defer setTheme(false)
	for _, k := range []float64{.75, 1, 1.25, 1.5, 2} {
		for _, dark := range []bool{false, true} {
			setTheme(dark)
			var p panel
			for i := range 31 {
				p.hist.add(clip("剪贴板 " + string(rune('A'+i))))
			}
			p.refresh(true)
			p.togglePart(p.current())
			c := p.render(k)
			benchNative(c, c.Rect)
			for _, target := range []int{3, 10, 26, 25, 0} {
				sel, offset, hover := p.sel, p.offset, p.hover
				p.scrollTo(target)
				mask := p.navigation(sel, offset, hover)
				if mask != panelList {
					t.Fatal(mask)
				}
				p.repaint(k, mask)
				c.regions(mask, func(q rect) { benchNative(c, q) })
				q := p
				q.surface = nil
				want := q.render(k)
				benchNative(want, want.Rect)
				if !bytes.Equal(c.Pix, want.Pix) {
					t.Fatal("scroll pixels", target, k, dark)
				}
			}
		}
	}
}

func TestWorkspaceLaunchAndCompactSidebar(t *testing.T) {
	for _, tc := range []struct {
		data    string
		startup int
	}{
		{"", 0}, {"0100\n{\"Startup\":1,\"Theme\":2}", 0}, {"0100\n{\"Startup\":2}", 2}, {"0100\n{\"Startup\":999}", 0},
	} {
		got := decodeOptions([]byte(tc.data))
		if got.Startup != tc.startup {
			t.Fatalf("startup %q: %d", tc.data, got.Startup)
		}
	}
	for _, height := range []int{centerMinH, 550, 650, centerH} {
		m := centerModel{o: defaults(), viewport: height, focus: -1, clips: "Win + V", shots: "Win + Shift + S"}
		m.view(newCanvas(centerW, centerH, 1))
		want := map[choice]bool{{doClipboard, 0}: false, {doLaunch, toolShot}: false, {doLaunch, toolRecord}: false, {doPage, pageTools}: false}
		for i, b := range m.spots {
			if b.r.Min.X < railW && b.r.Max.Y > height {
				t.Fatal("sidebar clipped", b, height)
			}
			for _, other := range m.spots[:i] {
				if other.r.Overlaps(b.r) {
					t.Fatal("overlap", height, other, b)
				}
			}
			if _, ok := want[b.action]; ok && b.r.Min.X >= railW {
				want[b.action] = true
			}
			// The entire content extends to centerH and its final row can
			// be shown by scrolling to the bottom on a short screen.
			if b.r.Max.Y > centerH {
				t.Fatal(height, b)
			}
		}
		for action, found := range want {
			if !found {
				t.Fatal("missing action", action)
			}
		}
	}
}

func TestCenterScrollCoordinates(t *testing.T) {
	for _, scale := range []float64{.75, 1, 1.25, 1.5, 2} {
		c := newCanvas(centerW, centerH, scale)
		body := c.r(railW, centerHeader, centerW-railW, centerMinH-centerHeader)
		offset := c.Rect.Dy() - body.Max.Y
		m := centerModel{o: defaults(), viewport: centerMinH, focus: -1}
		m.view(c)
		for _, i := range []choice{{doDelay, 0}, {doRepo, 0}, {doZoom, 0}} {
			found := false
			for _, s := range m.spots {
				if s.action != i {
					continue
				}
				q := s.r.Min.Add(s.r.Max).Div(2)
				at := point(c.n(q.X), c.n(q.Y))
				if q.X >= railW && q.Y >= centerHeader {
					at.Y -= offset
				}
				if !at.In(box(0, 0, c.Rect.Dx(), body.Max.Y)) {
					t.Fatal("can't bring control into view", i, at)
				}
				got, _ := m.hit(centerPoint(at, c, body, offset))
				if got != i {
					t.Fatal("scroll hit", scale, got, i)
				}
				found = true
			}
			if !found {
				t.Fatal("missing", i)
			}
		}
	}
}
