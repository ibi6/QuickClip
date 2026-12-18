package main

import (
	"encoding/json"
	"strings"
)

const (
	version    = "2.1.0"
	author     = "ibi6"
	sampleRepo = author + "/QuickClip"
)
const (
	themeSystem = iota
	themeLight
	themeDark
)

// Keep the original four bytes readable by the v1.6 tray and append only
// preferences. Clipboard contents, searches and recording paths never belong here.
type options struct {
	Theme           int
	Startup         int
	FPS             int
	Gap             int
	Effect          int
	HoverMS         int
	Paused          bool
	English         bool
	ForgetSelection bool
	NoPointer       bool
	Repository      string
	HideExample     bool
	Lean            bool
}

func defaults() options { return options{Theme: themeSystem, FPS: 30, Gap: 5, Effect: 1, HoverMS: 420} }
func validateRepo(raw string) (string, bool) {
	// Only allow a canonical GitHub owner and repository. Neither the OS
	// handler nor any command line receives the original free-form string.
	s := strings.TrimSpace(raw)
	if len(s) > 180 {
		return "", false
	}
	for _, p := range []string{"https://github.com/", "github.com/"} {
		if len(s) >= len(p) && strings.EqualFold(s[:len(p)], p) {
			s = s[len(p):]
			break
		}
	}
	s = strings.TrimSuffix(s, "/")
	s = strings.TrimSuffix(s, ".git")
	owner, name, ok := strings.Cut(s, "/")
	if !ok || len(owner) < 1 || len(owner) > 39 || len(name) < 1 || len(name) > 100 || name == "." || name == ".." || strings.HasSuffix(name, ".git") ||
		owner[0] == '-' || owner[len(owner)-1] == '-' || strings.Contains(owner, "--") {
		return "", false
	}
	for i, p := range []string{owner, name} {
		for _, ch := range p {
			if ch >= 'a' && ch <= 'z' || ch >= 'A' && ch <= 'Z' || ch >= '0' && ch <= '9' || ch == '-' || i == 1 && (ch == '.' || ch == '_') {
				continue
			}
			return "", false
		}
	}
	return owner + "/" + name, true
}
func (o options) repo() (string, bool) {
	if r, ok := validateRepo(o.Repository); ok {
		return r, false
	}
	if o.HideExample {
		return "", false
	}
	return sampleRepo, true
}

func (o options) repositoryURL() string {
	if o.Repository == "" && !o.HideExample {
		return "https://github.com/" + sampleRepo
	}
	if name, ok := validateRepo(o.Repository); ok {
		return "https://github.com/" + name
	}
	return ""
}
func (o options) fps() int {
	if o.FPS == 15 {
		return 15
	}
	return 30
}
func (o *options) sanitize() {
	o.Theme = clamp(o.Theme, 0, 2)
	// The retired "open history at launch" value was 1. Keep the
	// separately selected tray mode and migrate the history value.
	if o.Startup != 2 {
		o.Startup = 0
	}
	o.FPS = o.fps()
	switch o.Gap {
	case 0, 3, 5, 8:
	default:
		o.Gap = 5
	}
	o.Effect = clamp(o.Effect, 0, 2)
	o.HoverMS = clamp(o.HoverMS, 180, 1020)
	o.Repository, _ = validateRepo(o.Repository)
}
func decodeOptions(data []byte) options {
	o := defaults()
	if len(data) >= 3 {
		o.Theme = themeLight
		if data[2] == '1' {
			o.Theme = themeDark
		}
	}
	if len(data) > 5 && data[4] == '\n' && len(data) <= 4096 {
		v := o
		if json.Unmarshal(data[5:], &v) == nil {
			o = v
		}
	}
	o.sanitize()
	return o
}
func (o options) marshal(group int, native, dark, auto bool) []byte {
	o.sanitize()
	key := func(v bool) byte {
		if v {
			return '1'
		}
		return '0'
	}
	header := []byte{byte('0' + clamp(group, 0, 2)), key(native), key(dark), key(auto), '\n'}
	raw, _ := json.Marshal(o)
	return append(header, raw...)
}
func (o *options) toggleLesson(s *snip) {
	s.lesson.toggle()
	if s.lesson.enabled {
		s.lesson.effect = o.Effect
		s.lesson.gap = o.Gap
		s.pointer = true
	} else {
		s.pointer = !o.NoPointer
	}
}

type modePreset struct {
	title, desc, glyph string
	fps, gap, effect   int
	noPointer, lean    bool
}

var modes = []modePreset{
	{"日常使用", "30 帧录屏，保留鼠标指针", "grid", 30, 5, 1, false, false},
	{"教学演示", "点击放大，剪去 3 秒以上的停顿", "lesson", 30, 3, 2, false, false},
	{"轻量运行", "15 帧录屏，优先节省内存", "leaf", 15, 8, 0, false, true},
	{"原片保留", "隐藏普通录屏指针，关闭自动剪辑", "video", 30, 0, 0, true, false},
}

func (o *options) applyMode(idx int) {
	if idx < 0 || idx >= len(modes) {
		return
	}
	m := modes[idx]
	o.FPS, o.Gap, o.Effect, o.NoPointer, o.Lean = m.fps, m.gap, m.effect, m.noPointer, m.lean
}
func (o options) mode() int {
	for i, m := range modes {
		if o.FPS == m.fps && o.Gap == m.gap && o.Effect == m.effect && o.NoPointer == m.noPointer && o.Lean == m.lean {
			return i
		}
	}
	return -1
}

const (
	pageHome = iota
	pageShortcuts
	pageStyle
	pageHistory
	pageImage
	pageVideo
	pageTools
	pageAbout
)

type settingSection struct{ title, hint, icon, keys string }

var sections = []settingSection{
	{"工作面板", "打开常用工具，管理剪贴板、截图和录屏", "grid", "首页 场景 日常使用 教学演示 轻量运行 原片保留 一键"},
	{"快捷键", "检查组合键状态，解决按键冲突", "keyboard", "热键 win v shift s prtsc 备用键 键盘 接管 重绑"},
	{"外观与启动", "设置界面主题和启动后显示的页面", "sun", "跟随系统 浅色 深色 启动 托盘 主题"},
	{"剪贴板", "管理复制历史、预览和内存使用", "copy", "复制 粘贴 记忆 图片 预览 悬停 压缩 延迟 记录 暂停 清理 隐私 内存 连贴 多选 合并粘贴 批量"},
	{"截图与识别", "选取画面，用本机 OCR 识别文字", "camera", "图片 OCR 提取文字 截图 贴图 长截图 颜色 取色 中文 英文 选区"},
	{"录屏与剪辑", "设置录制帧率、鼠标效果和自动剪辑", "video", "视频 录制 fps 教学 自动剪辑 停顿 点击 鼠标 指针 标记"},
	{"工具箱", "选择工具，直接开始操作", "grid", "工具页 画板 屏幕取色 桌面 贴图 录像 目录 长图"},
	{"项目与关于", "查看版本、源代码和 GitHub 仓库", "info", "github 仓库 地址 链接 源码 项目 关于 开源 版本 帮助 作者 ibi6 quickclip 示例"},
}

func matchingPages(query string) []int {
	q := strings.ToLower(strings.TrimSpace(query))
	var ids []int
	for i, s := range sections {
		if strings.Contains(strings.ToLower(s.title+" "+s.hint+" "+s.keys), q) {
			ids = append(ids, i)
		}
	}
	return ids
}

const (
	doPage = 1 + iota
	doLaunch
	doMode
	doTheme
	doStartup
	doFPS
	doEffect
	doGap
	doOCR
	doGroup
	doHistory
	doPeek
	doNative
	doPointer
	doMemory
	doLast
	doRebind
	doClear
	doClipboard
	doDelay
	doRepo
	doRepoSave
	doRepoReset
	doRepoClear
	doCode
	doHelp
	doMin
	doClose
	doZoom
	doResetSearch
)

type choice struct{ op, arg int }
type spot struct {
	action choice
	r      rect
}
type centerModel struct {
	o                                  options
	page                               int
	query                              string
	native, auto                       bool
	active                             uint8
	group                              int
	keyOK                              [3]bool
	shortcut                           [3]string
	shots, clips                       string
	board, recording, recHot, boardHot bool
	recent, pinned, packed             int
	cost                               int
	failed                             bool
	repoDirty                          bool
	repoError, notice                  string
	focus                              int
	zoom                               bool
	spots                              []spot
	viewport                           int
}

func (m *centerModel) add(op, arg, x, y, w, h int) {
	m.spots = append(m.spots, spot{choice{op, arg}, box(x, y, x+w, y+h)})
}
func (m *centerModel) hit(p pt) (choice, int) {
	for i := len(m.spots) - 1; i >= 0; i-- {
		s := m.spots[i]
		if p.In(s.r) {
			return s.action, i
		}
	}
	return choice{}, -1
}
func (m *centerModel) searching() bool { return strings.TrimSpace(m.query) != "" }
func (m *centerModel) editing() bool   { return m.page == pageAbout && !m.searching() }
func delayAt(x int) int {
	return 180 + clamp((x-594+12)/24, 0, 14)*60
}
