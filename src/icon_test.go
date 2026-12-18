package main

import (
	"bytes"
	"encoding/binary"
	"image/png"
	"os"
	"testing"
)

func TestMakeIcon(t *testing.T) {
	if os.Getenv("QUICKCLIP_ICON") == "" {
		t.Skip("opt-in resource generation")
	}
	sizes := []int{16, 24, 32, 48, 64, 128, 256}
	ico := make([]byte, 6+16*len(sizes))
	ico[2] = 1
	ico[4] = byte(len(sizes))
	for i, n := range sizes {
		c := newCanvas(34, 34, float64(n)/34)
		c.logo(0, 0)
		var b bytes.Buffer
		if err := png.Encode(&b, c.RGBA); err != nil {
			t.Fatal(err)
		}
		d := ico[6+16*i:]
		d[0], d[1], d[4], d[6] = byte(n), byte(n), 1, 32
		binary.LittleEndian.PutUint32(d[8:], uint32(b.Len()))
		binary.LittleEndian.PutUint32(d[12:], uint32(len(ico)))
		ico = append(ico, b.Bytes()...)
	}
	if err := os.WriteFile("QuickClip.ico", ico, 0644); err != nil {
		t.Fatal(err)
	}
}
