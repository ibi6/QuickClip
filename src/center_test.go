package main

import (
	"bytes"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestGitHubAddress(t *testing.T) {
	valid := map[string]string{
		" personal-9/QuickClip ":                     "personal-9/QuickClip",
		"https://github.com/octocat/Hello-World/":    "octocat/Hello-World",
		"GitHub.com/org/.github":                     "org/.github",
		"https://GitHub.COM/demo-user/project_2.git": "demo-user/project_2",
	}
	for raw, want := range valid {
		got, ok := validateRepo(raw)
		if !ok || got != want {
			t.Fatal(raw, got)
		}
		again, ok := validateRepo(got)
		if !ok || got != again {
			t.Fatal("unstable normalization", raw)
		}
	}
	for _, bad := range []string{"", "/", "owner", "org//app", "https://notgithub.com/org/app", "https://github.com@evil.example/org/q", "https://github.com/org/q/issues", "https://github.com/org/q?token=123", "github.com/foo/bar#abc", "file:///tmp/a", "http://github.com/org/q", "user/../x", "user/.", "user/..", "user/\x00repo", "org/a b", "-bad/u", "bot-/test", "a--b/c", "a/b%2fc", "user/a.exe&start", "https://github.com/a/..", "org/a\\b", "org/a\nb", "owner/@foo", "a/" + strings.Repeat("a", 101)} {
		if got, ok := validateRepo(bad); ok {
			t.Fatalf("unexpectedly accepted %q as %q", bad, got)
		}
	}
	o := defaults()
	if r, ref := o.repo(); r != sampleRepo || !ref {
		t.Fatal("unlabeled sample")
	}
	o.HideExample = true
	if r, _ := o.repo(); r != "" {
		t.Fatal("removed link returned")
	}
	o.Repository = "local-user/QuickClip"
	if r, ref := o.repo(); r != o.Repository || ref {
		t.Fatal(r)
	}
	o.Repository = "https://evil.example/x/y"
	if r, _ := o.repo(); r != "" {
		t.Fatal("external destination")
	}
}
func TestSettingMigrationAndSave(t *testing.T) {
	base := defaults()
	if decodeOptions(nil) != base {
		t.Fatal("first launch")
	}
	for _, raw := range []string{"0", "10", "201", "1111", "0101"} {
		o := decodeOptions([]byte(raw))
		if len(raw) >= 3 && (o.Theme == themeDark) != (raw[2] == '1') {
			t.Fatal(raw)
		}
		scheme, on := parseKeys([]byte(raw))
		encoded := o.marshal(scheme, on, o.Theme == themeDark, len(raw) >= 4 && raw[3] == '1')
		if string(encoded[:len(raw)]) != raw {
			t.Fatal("legacy migration", raw, string(encoded[:4]))
		}
	}
	o := options{Repository: "a-user/test_1", English: true, Lean: true, Paused: true, NoPointer: true, FPS: 15, Gap: 8, Effect: 2, HoverMS: 600, Theme: themeDark, Startup: 2, ForgetSelection: true}
	data := o.marshal(2, false, true, true)
	if string(data[:4]) != "2011" || decodeOptions(data) != o {
		t.Fatal(string(data))
	}
	if q := decodeOptions(append([]byte("1111\n"), []byte("{malformed")...)); q.Theme != themeDark || q.Repository != "" {
		t.Fatal(q)
	}
	weird := decodeOptions([]byte("0000\n{\"Theme\":-22,\"HoverMS\":98765,\"FPS\":122,\"Gap\":2,\"Repository\":\"https://local.invalid/evil\"}"))
	if weird.Theme != 0 || weird.HoverMS != 1020 || weird.FPS != 30 || weird.Gap != 5 || weird.Repository != "" {
		t.Fatal(weird)
	}
	dir := t.TempDir()
	path := filepath.Join(dir, "prefs", "hotkeys.ini")
	for _, v := range [][]byte{base.marshal(0, true, false, false), data} {
		if err := saveConfig(path, v); err != nil {
			t.Fatal(err)
		}
		in, err := os.ReadFile(path)
		if err != nil || !bytes.Equal(in, v) {
			t.Fatal(err, string(in))
		}
	}
	if err := saveConfig(filepath.Join(path, "child"), data); err == nil {
		t.Fatal("accepted a file as directory")
	}
	items, _ := os.ReadDir(filepath.Dir(path))
	if len(items) != 1 {
		t.Fatal("temp leak", len(items))
	}
}
func TestCenterLayoutAndSearch(t *testing.T) {
	defer setTheme(false)
	for _, scale := range []float64{.75, 1, 1.25, 1.5, 1.75, 2} {
		c := newCanvas(centerW, centerH, scale)
		for _, dark := range []bool{false, true} {
			setTheme(dark)
			for i := range sections {
				m := centerModel{o: defaults(), page: i, focus: -1, native: true, active: 7, shots: "Win + Shift + S", clips: "Win + V"}
				m.view(c)
				for _, l := range c.labels {
					if !l.r.In(c.Rect) {
						t.Fatal("label outside panel", i, l.text, l.r)
					}
				}
				found := map[int]int{}
				for j, s := range m.spots {
					if !s.r.In(box(0, 0, centerW, centerH)) || s.r.Empty() {
						t.Fatal("bad hit area", s)
					}
					for k := 0; k < j; k++ {
						if s.r.Overlaps(m.spots[k].r) {
							t.Fatal("overlap", i, j, s, m.spots[k])
						}
					}
					mid := s.r.Min.Add(s.r.Max).Div(2)
					if got, _ := m.hit(mid); got != s.action {
						t.Fatal("wrong hit", got, s)
					}
					found[s.action.op]++
				}
				if found[doPage] < len(sections) || found[doRepo] < 1 || found[doClose] != 2 || i == pageTools && found[doLaunch] != 9 || i == pageHome && found[doMode] != 4 {
					t.Fatal(i, found)
				}
				copied := bytes.Clone(c.Pix)
				swapRB(c.Pix, c.Pix)
				m.view(c)
				if !bytes.Equal(copied, c.Pix) {
					t.Fatal("stale native pixels", scale, i)
				}
			}
		}
	}
	for q, i := range map[string]int{"Github": pageAbout, "帧率": pageVideo, "OCR": pageImage, "轻量运行": pageHome, "主题": pageStyle, "暂停": pageHistory, "PrtSc": pageShortcuts} {
		res := matchingPages(q)
		found := false
		for _, j := range res {
			if i == j {
				found = true
			}
		}
		if !found {
			t.Fatal(q, res)
		}
	}
	m := centerModel{page: pageAbout, o: defaults(), query: "  github "}
	if !m.searching() || m.editing() {
		t.Fatal("repository input covers search")
	}
	m.query = ""
	if m.searching() || !m.editing() {
		t.Fatal("repo not editable")
	}
	if pages := matchingPages("没有这样的设置名!"); len(pages) != 0 {
		t.Fatal(pages)
	}
	if delayAt(594) != 180 || delayAt(930) != 1020 || delayAt(690) != 420 || delayAt(-900) != 180 || delayAt(1200) != 1020 {
		t.Fatal("delay")
	}
}
func TestSettingsPresets(t *testing.T) {
	o := defaults()
	o.Paused = true
	o.Repository = "someone/clip"
	if o.mode() != 0 {
		t.Fatal("daily")
	}
	for i, p := range modes {
		o.applyMode(i)
		if o.mode() != i || o.FPS != p.fps || o.Lean != p.lean || !o.Paused || o.Repository != "someone/clip" {
			t.Fatal("preset", i)
		}
		s := snip{}
		o.toggleLesson(&s)
		if !s.lesson.enabled || s.lesson.effect != o.Effect || s.lesson.gap != o.Gap || s.sound || s.lesson.mic || !s.pointer {
			t.Fatal("lesson", i)
		}
		o.toggleLesson(&s)
		if s.lesson.enabled || s.pointer == o.NoPointer {
			t.Fatal("normal", i)
		}
		if gaps[gapIdx(o.Gap)] != o.Gap {
			t.Fatal("gap", i)
		}
		before := o
		o.applyMode(-1)
		o.applyMode(len(modes))
		if !reflect.DeepEqual(before, o) {
			t.Fatal("invalid preset")
		}
	}
}
func TestLeanStorage(t *testing.T) {
	e := screenSample(425, 243, 99)
	if compactDIB(e.dib, e.size) != nil {
		t.Fatal("small raw image")
	}
	var h history
	h.add(e)
	h.add(screenSample(440, 244, 3))
	if h.nextPack(false) != nil || h.nextPack(true) != e {
		t.Fatal("lean admission")
	}
	c := compactFor(e.dib, e.size, true)
	if c == nil || c.thumb.size.X > 180 || c.thumb.size.Y > 130 || !c.matches(e.dib) {
		t.Fatal("lean thumbnail")
	}
	if !h.finishPack(e, c) || !bytes.Equal(h.items[1].unpacked().dib, e.dib) {
		t.Fatal("lean decompression")
	}
}

func TestSampleProjectLinksToOfficialRepo(t *testing.T) {
	o := defaults()
	if author != "ibi6" || sampleRepo != "ibi6/QuickClip" {
		t.Fatal("author or placeholder changed")
	}
	if o.repositoryURL() != "https://github.com/ibi6/QuickClip" {
		t.Fatal("missing official project URL")
	}
	for _, p := range []int{pageHome, pageAbout, pageTools, pageVideo} {
		m := centerModel{page: p, o: o, focus: -1}
		c := newCanvas(centerW, centerH, 1)
		m.view(c)
		var fields []string
		for _, l := range c.labels {
			if l.r.Max.X <= railW {
				fields = append(fields, l.text)
			}
		}
		for _, s := range []string{"作者   ibi6", "v" + version, "GitHub", "官方", "ibi6/QuickClip"} {
			if !strings.Contains(strings.Join(fields, "\n"), s) {
				t.Fatal(p, s)
			}
		}
		if hit, _ := m.hit(point(88, 660)); hit.op != doRepo {
			t.Fatal("missing card hit", hit)
		}
	}
	o.Repository = "example-owner/real-project"
	if got := o.repositoryURL(); got != "https://github.com/example-owner/real-project" {
		t.Fatal(got)
	}
	o.Repository = "https://wrong.invalid/foo/bar"
	if o.repositoryURL() != "" {
		t.Fatal("untrusted input")
	}
	o.HideExample = true
	o.Repository = ""
	o = decodeOptions(o.marshal(0, true, false, false))
	if repo, _ := o.repo(); repo != "" || o.repositoryURL() != "" {
		t.Fatal("removed repository")
	}
}
