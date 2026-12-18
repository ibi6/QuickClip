package main

import (
	"encoding/binary"
	"math/bits"
	"unicode/utf16"
	"unicode/utf8"
	"unsafe"
)

func wideLen(s string) int {
	// Count lead bytes, plus one extra unit for every four-byte rune.
	// The allocation is only a capacity hint for malformed input.
	units := len(s)
	const high = uint64(0x8080808080808080)
	for len(s) >= 8 {
		x := binary.LittleEndian.Uint64([]byte(s[:8]))
		if x&high != 0 {
			units -= bits.OnesCount64(x &^ (x << 1) & high)
			units += bits.OnesCount64(x & (x << 1) & (x << 2) & (x << 3) & high)
		}
		s = s[8:]
	}
	for i := 0; i < len(s); i++ {
		if s[i]&0xc0 == 0x80 {
			units--
		}
		if s[i] >= 0xf0 {
			units++
		}
	}
	return 2 + 2*units
}

func wideBytes(s string) []byte              { return appendWide(make([]byte, 0, wideLen(s)), s) }
func appendWide(dst []byte, s string) []byte { return append(appendWidePart(dst, s), 0, 0) }
func appendWidePart(dst []byte, s string) []byte {
	for len(s) > 0 {
		if s[0] < 128 {
			if len(s) >= 4 {
				v := uint64(binary.LittleEndian.Uint32([]byte(s[:4])))
				if v&0x80808080 == 0 {
					v = (v | v<<16) & 0x0000ffff0000ffff
					dst = binary.LittleEndian.AppendUint64(dst, (v|v<<8)&0x00ff00ff00ff00ff)
					s = s[4:]
					continue
				}
			}
			dst = append(dst, s[0], 0)
			s = s[1:]
			continue
		}
		r, n := utf8.DecodeRuneInString(s)
		s = s[n:]
		if r <= 0xffff {
			dst = append(dst, byte(r), byte(r>>8))
		} else {
			hi, lo := utf16.EncodeRune(r)
			dst = append(dst, byte(hi), byte(hi>>8), byte(lo), byte(lo>>8))
		}
	}
	return dst
}

// Measure only through the first aligned NUL. A clipboard allocation can
// contain padding or unpaired surrogate code units. Ignore an odd last byte.
func wideShape(buf []byte) (int, int) {
	i, n := 0, 0
	for i+1 < len(buf) {
		if i+8 <= len(buf) {
			v := binary.LittleEndian.Uint64(buf[i:])
			if v&0xff80ff80ff80ff80 == 0 && (v-0x0001000100010001)&^v&0x8000800080008000 == 0 {
				i += 8
				n += 4
				continue
			}
		}
		r := binary.LittleEndian.Uint16(buf[i:])
		if r == 0 {
			break
		}
		i += 2
		switch {
		case r < 128:
			n++
		case r < 2048:
			n += 2
		case r&0xfc00 == 0xd800 && i+1 < len(buf) && binary.LittleEndian.Uint16(buf[i:])&0xfc00 == 0xdc00:
			i += 2
			n += 4
		default:
			n += 3
		}
	}
	return i, n
}
func readWide(buf []byte) string {
	end, n := wideShape(buf)
	if n == 0 {
		return ""
	}
	buf = buf[:end]
	dst := make([]byte, 0, n)
	for len(buf) > 0 {
		r := rune(binary.LittleEndian.Uint16(buf))
		if r < 128 {
			if len(buf) >= 8 {
				v := binary.LittleEndian.Uint64(buf)
				if v&0xff80ff80ff80ff80 == 0 {
					v = (v | v>>8) & 0x0000ffff0000ffff
					dst = binary.LittleEndian.AppendUint32(dst, uint32(v|v>>16))
					buf = buf[8:]
					continue
				}
			}
			dst = append(dst, byte(r))
			buf = buf[2:]
			continue
		}
		buf = buf[2:]
		if r&0xfc00 == 0xd800 && len(buf) >= 2 {
			low := rune(binary.LittleEndian.Uint16(buf))
			if low&0xfc00 == 0xdc00 {
				r = utf16.DecodeRune(r, low)
				buf = buf[2:]
			}
		}
		dst = utf8.AppendRune(dst, r)
	}
	// dst is fresh Go memory and never aliased with the OS buffer. Transfer
	// its sole reference to the immutable string, as strings.Builder does.
	return unsafe.String(unsafe.SliceData(dst), len(dst))
}
