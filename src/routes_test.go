package main

import "testing"

func TestChordOrdersAndRoutes(t *testing.T) {
	for mask := uint8(0); mask <= allKeys; mask++ {
		r := routes{registered: mask, matched: allKeys &^ mask}
		for _, win := range []int{0x5b, 0x5c} {
			for _, shift := range []int{0xa0, 0xa1} {
				for _, reverse := range []bool{true, false} {
					for _, keyFirst := range []bool{true, false} {
						for i, b := range bindings {
							s := chordState{allowed: r.matched}
							var mods []int
							switch i {
							case 0:
								mods = []int{win}
							case 1:
								mods = []int{win, shift}
								if reverse {
									mods[0], mods[1] = mods[1], mods[0]
								}
							}
							for repeat := 0; repeat < 4; repeat++ {
								for _, m := range mods {
									if a, c := s.event(m, false, false, false); a != 0 || c {
										t.Fatal("modifier swallowed")
									}
								}
								dispatch, swallow := s.event(b.key, false, false, false)
								if dispatch+r.registeredAction(i) != b.action || swallow != (mask&(1<<i) == 0) {
									t.Fatal(mask, i, s)
								}
								for n := 0; n < 18; n++ {
									if a, c := s.event(b.key, false, false, false); a != 0 || c != swallow {
										t.Fatal("repeat", a, c)
									}
								}
								release := func() {
									if a, c := s.event(b.key, true, false, false); a != 0 || c != swallow {
										t.Fatal("up", a, c)
									}
								}
								if keyFirst {
									release()
								}
								for _, m := range mods {
									s.event(m, true, false, false)
								}
								if !keyFirst {
									release()
								}
								if s.sides != 0 || s.latch != (shortcutLatch{}) {
									t.Fatal("stale", s)
								}
							}
						}
					}
				}
			}
		}
	}
}
func TestChordExclusions(t *testing.T) {
	s := chordState{allowed: allKeys}
	for _, m := range []int{0xa2, 0xa3, 0xa4, 0xa5} {
		s.event(m, false, false, false)
		s.event(0x5c, false, false, false)
		if a, c := s.event('V', false, false, false); a != 0 || c {
			t.Fatal("extra modifier")
		}
		s.event(m, true, false, false)
		s.event(0x5c, true, false, false)
	}
	s.event(0x5b, false, false, false)
	s.event(0x5c, false, false, false)
	s.event(0x5b, true, false, false)
	if a, c := s.event('V', false, true, false); a != 0 || c {
		t.Fatal("own paste")
	}
	if a, c := s.event('V', false, false, true); a != 0 || c {
		t.Fatal("alt")
	}
	if a, c := s.event('V', false, false, false); a != 1 || !c {
		t.Fatal("other Win still held")
	}
	s.event('V', true, false, false)
	for _, vk := range []int{'A', 'C', 'L', 9, 0x1b, 'X', 0x20} {
		if a, c := s.event(vk, false, false, false); a != 0 || c {
			t.Fatal(vk)
		}
	}
}
