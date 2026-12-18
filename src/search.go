package main

import (
	"bytes"
	"strings"
	"unicode"
	"unicode/utf8"
)

// For long clips, retain only 1 KiB of hints instead of a second text copy.
// A missing byte triple proves a miss. Hits always get an exact comparison.
type textHints [128]uint64

func triple(p []byte) (int, uint64) {
	v := uint32(p[0])<<16 | uint32(p[1])<<8 | uint32(p[2])
	h := (v * 0x9e3779b1) >> 19
	return int(h >> 6), uint64(1) << (h & 63)
}
func (h *textHints) possible(q string) bool {
	if h == nil {
		return true
	}
	for i := 0; i+3 <= len(q); i++ {
		j, mask := triple([]byte(q[i : i+3]))
		if h[j]&mask == 0 {
			return false
		}
	}
	return true
}

// Fold whole runes. Retain the last two normalized bytes across blocks when
// indexing, or len(q)-1 when matching, even if case conversion changes width.
func foldBlock(dst []byte, s string) (int, string) {
	n := 0
	for len(s) > 0 && n <= len(dst)-utf8.UTFMax {
		c := s[0]
		if c < utf8.RuneSelf {
			if c >= 'A' && c <= 'Z' {
				c += 'a' - 'A'
			}
			dst[n] = c
			n++
			s = s[1:]
		} else {
			r, w := utf8.DecodeRuneInString(s)
			if r >= 0x4e00 && r <= 0x9fff {
				dst[n], dst[n+1], dst[n+2] = s[0], s[1], s[2]
				n += 3
			} else {
				n += utf8.EncodeRune(dst[n:], unicode.ToLower(r))
			}
			s = s[w:]
		}
	}
	return n, s
}

// Build hints only as a side effect of a complete search. Common operations
// (copy, preview, paste, exact matches) never pay to index a document.
// This cache belongs to the UI thread, as do filtering and OCR replacement.
func (e *entry) matchesText(s, q string) bool {
	if !e.hints.possible(q) {
		return false
	}
	if e.hints != nil || len(s) <= 8192 || len(q) > 4096 {
		return containsLower(s, q)
	}
	if strings.Contains(s, q) {
		return true
	}
	var bits textHints
	if foldedMatch(s, q, &bits) {
		return true
	}
	e.hints = new(textHints)
	*e.hints = bits
	return false
}
func containsLower(s, q string) bool {
	if strings.Contains(s, q) {
		return true
	}
	if len(q) > 4096 {
		return strings.Contains(strings.ToLower(s), q)
	}
	return foldedMatch(s, q, nil)
}
func foldedMatch(s, q string, h *textHints) bool {
	var buf [8192]byte
	overlap := max(2, len(q)-1)
	kept := 0
	for len(s) > 0 {
		n, rest := foldBlock(buf[kept:], s)
		n += kept
		if bytes.Contains(buf[:n], []byte(q)) {
			return true
		}
		if h != nil {
			for i := max(0, kept-2); i+3 <= n; i++ {
				j, mask := triple(buf[i:])
				h[j] |= mask
			}
		}
		kept = copy(buf[:], buf[max(0, n-overlap):n])
		s = rest
	}
	return false
}
