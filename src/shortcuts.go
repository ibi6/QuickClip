package main

const (
	actionHistory  = 1
	actionShot     = 2
	keyPrintScreen = 0x2c
	modAlt         = 1
	modCtrl        = 2
	modShift       = 4
	modWindows     = 8
)

// Only these three shortcuts participate in remapping. Never consume plain
// letters or extra modifiers (e.g. Ctrl+V, Alt+PrtSc or Win+PrtSc).
func shortcutAction(vk, mods int) int {
	switch {
	case vk == 'V' && mods == modWindows:
		return actionHistory
	case vk == 'S' && mods == modWindows|modShift:
		return actionShot
	case vk == keyPrintScreen && mods == 0:
		return actionShot
	}
	return 0
}

type shortcutLatch [3]bool

func (l *shortcutLatch) event(vk, mods int, up, injected bool) (action int, consume bool) {
	var i int
	switch vk {
	case 'V':
		i = 0
	case 'S':
		i = 1
	case keyPrintScreen:
		i = 2
	default:
		return
	}
	if injected {
		return
	}
	if l[i] {
		if up {
			l[i] = false
		}
		return 0, true
	}
	if up {
		return
	}
	action = shortcutAction(vk, mods)
	l[i] = action != 0
	return action, l[i]
}
func parseKeys(raw []byte) (int, bool) {
	n := 0
	if len(raw) > 0 && raw[0] >= '0' && raw[0] <= '2' {
		n = int(raw[0] - '0')
	}
	return n, len(raw) < 2 || raw[1] != '0'
}

// Each shortcut has exactly one owner. MOD_NOREPEAT governs registered
// chords. Only the remaining chords are eligible for the keyboard callback.
const (
	keyHistory uint8 = 1 << iota
	keySnip
	keyPrint
	allKeys = keyHistory | keySnip | keyPrint
)

var bindings = [3]struct {
	key, mods, action int
	name              string
}{
	{'V', modWindows, actionHistory, "Win + V"},
	{'S', modWindows | modShift, actionShot, "Win + Shift + S"},
	{keyPrintScreen, 0, actionShot, "PrtSc"},
}

type routes struct{ registered, matched uint8 }

func (r routes) active() uint8 { return r.registered | r.matched }
func (r routes) registeredAction(id int) int {
	if id < 0 || id >= len(bindings) || r.registered&(1<<id) == 0 {
		return 0
	}
	return bindings[id].action
}
func (r routes) label(i int) string {
	if r.registered&(1<<i) != 0 {
		return "系统注册"
	}
	if r.matched&(1<<i) != 0 {
		return "按键匹配"
	}
	return "未接管"
}

type chordState struct {
	// Track only modifier sides and the three shortcut release flags.
	sides   uint16
	latch   shortcutLatch
	allowed uint8
}

func modBit(vk int) uint16 {
	switch vk {
	case 0x5b:
		return 1
	case 0x5c:
		return 2
	case 0xa0, 0x10:
		return 4
	case 0xa1:
		return 8
	case 0xa2, 0x11:
		return 16
	case 0xa3:
		return 32
	case 0xa4, 0x12:
		return 64
	case 0xa5:
		return 128
	}
	return 0
}
func (s *chordState) mods() int {
	m := 0
	if s.sides&3 != 0 {
		m |= modWindows
	}
	if s.sides&12 != 0 {
		m |= modShift
	}
	if s.sides&48 != 0 {
		m |= modCtrl
	}
	if s.sides&192 != 0 {
		m |= modAlt
	}
	return m
}
func (s *chordState) event(vk int, up, own, altContext bool) (int, bool) {
	if own {
		return 0, false
	}
	if b := modBit(vk); b != 0 {
		if up {
			s.sides &^= b
		} else {
			s.sides |= b
		}
		return 0, false
	}
	var key uint8
	switch vk {
	case 'V':
		key = keyHistory
	case 'S':
		key = keySnip
	case keyPrintScreen:
		key = keyPrint
	default:
		return 0, false
	}
	if s.allowed&key == 0 {
		return 0, false
	}
	mods := s.mods()
	if altContext {
		mods |= modAlt
	}
	return s.latch.event(vk, mods, up, false)
}
