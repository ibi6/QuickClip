package main

// Portable fallback for editions without Media Foundation. Emit an indexed
// RIFF AVI with standalone motion-JPEG frames and optional stereo PCM.
import (
	"bytes"
	"encoding/binary"
	"errors"
	"image"
	"image/jpeg"
	"os"
)

var aviLimit = errors.New("兼容格式已到容量上限，请另开一段录制")

type aviWriter struct {
	file                     *os.File
	config                   movieConfig
	rgba                     *image.RGBA
	jpg                      bytes.Buffer
	index                    []byte
	frames, samples, largest int
	start, pos               int64
}

func put16(dst []byte, off, n int) { binary.LittleEndian.PutUint16(dst[off:], uint16(n)) }
func put32(dst []byte, off, n int) { binary.LittleEndian.PutUint32(dst[off:], uint32(n)) }
func (a *aviWriter) header() []byte {
	c := a.config
	w, h := c.size.X, c.size.Y
	var b []byte
	add := func(n int) []byte { b = append(b, make([]byte, n)...); return b[len(b)-n:] }
	group := func(tag, name string) int { pos := len(b); q := add(12); copy(q, tag); copy(q[8:], name); return pos }
	chunk := func(tag string, n int) []byte { q := add(8 + n); copy(q, tag); put32(q, 4, n); return q[8:] }
	end := func(pos int) { put32(b, pos+4, len(b)-pos-8) }
	group("RIFF", "AVI ")
	hdrl := group("LIST", "hdrl")
	avih := chunk("avih", 56)
	put32(avih, 0, 1000000/c.fps)
	put32(avih, 4, a.largest*c.fps+audioRate*4)
	put32(avih, 12, 0x10)
	put32(avih, 16, a.frames)
	streams := 1
	if c.hasAudio() {
		streams++
	}
	put32(avih, 24, streams)
	put32(avih, 28, a.largest)
	put32(avih, 32, w)
	put32(avih, 36, h)
	strl := group("LIST", "strl")
	v := chunk("strh", 56)
	copy(v, "vidsMJPG")
	put32(v, 20, 1)
	put32(v, 24, c.fps)
	put32(v, 32, a.frames)
	put32(v, 36, a.largest)
	put32(v, 40, -1)
	put16(v, 52, w)
	put16(v, 54, h)
	fmt := chunk("strf", 40)
	put32(fmt, 0, 40)
	put32(fmt, 4, w)
	put32(fmt, 8, h)
	put16(fmt, 12, 1)
	put16(fmt, 14, 24)
	copy(fmt[16:], "MJPG")
	put32(fmt, 20, w*h*3)
	end(strl)
	if c.hasAudio() {
		sl := group("LIST", "strl")
		au := chunk("strh", 56)
		copy(au, "auds")
		put32(au, 20, 4)
		put32(au, 24, audioRate*4)
		put32(au, 32, a.samples)
		put32(au, 36, 16384)
		put32(au, 40, -1)
		put32(au, 44, 4)
		wav := chunk("strf", 16)
		put16(wav, 0, 1)
		put16(wav, 2, 2)
		put32(wav, 4, audioRate)
		put32(wav, 8, audioRate*4)
		put16(wav, 12, 4)
		put16(wav, 14, 16)
		end(sl)
	}
	end(hdrl)
	movi := group("LIST", "movi")
	put32(b, movi+4, int(a.pos)-movi-8)
	put32(b, 4, int(a.pos)+len(a.index))
	return b
}
func startAVI(f *os.File, c movieConfig) (*aviWriter, error) {
	a := &aviWriter{file: f, config: c, rgba: image.NewRGBA(box(0, 0, c.size.X, c.size.Y))}
	head := a.header()
	a.start = int64(len(head)) - 4
	a.pos = int64(len(head))
	if _, err := f.Write(head); err != nil {
		return nil, err
	}
	return a, nil
}
func (a *aviWriter) write(id string, data []byte) error {
	n := len(data)
	if a.pos+int64(n+len(a.index)+64) > 1900000000 || len(a.index) >= 16*1000000 {
		return aviLimit
	}
	var h [8]byte
	copy(h[:], id)
	put32(h[:], 4, n)
	if _, err := a.file.Write(h[:]); err != nil {
		return err
	}
	if _, err := a.file.Write(data); err != nil {
		return err
	}
	if n&1 != 0 {
		if _, err := a.file.Write([]byte{0}); err != nil {
			return err
		}
	}
	var entry [16]byte
	copy(entry[:], id)
	put32(entry[:], 4, 16)
	put32(entry[:], 8, int(a.pos-a.start))
	put32(entry[:], 12, n)
	a.index = append(a.index, entry[:]...)
	a.pos += int64(8 + n + (n & 1))
	return nil
}
func (a *aviWriter) frame() error {
	if err := a.write("00dc", a.jpg.Bytes()); err != nil {
		return err
	}
	a.frames++
	a.largest = max(a.largest, a.jpg.Len())
	return nil
}

// Compare to the RGBA pixels retained for JPEG. The high byte of each
// captured BGRX pixel is undefined. Compare every visible channel, not a
// sample or a hash, so even a one-pixel change invalidates the old frame.
func sameFrame(rgba, src []byte) bool {
	if len(rgba) != len(src) || len(src)%4 != 0 {
		return false
	}
	for len(src) >= 8 {
		v := binary.LittleEndian.Uint64(src)
		v = (v & 0x0000ff000000ff00) | ((v & 0x00ff000000ff0000) >> 16) | ((v & 0x000000ff000000ff) << 16)
		if binary.LittleEndian.Uint64(rgba)&0x00ffffff00ffffff != v {
			return false
		}
		src, rgba = src[8:], rgba[8:]
	}
	return len(src) == 0 || (rgba[0] == src[2] && rgba[1] == src[1] && rgba[2] == src[0])
}
func (a *aviWriter) video(src []byte, i int64) error {
	for a.frames > 0 && int64(a.frames) < i {
		if err := a.frame(); err != nil {
			return err
		}
	}
	if a.frames > 0 && sameFrame(a.rgba.Pix, src) {
		return a.frame()
	}
	swapRB(a.rgba.Pix, src)
	a.jpg.Reset()
	if err := jpeg.Encode(&a.jpg, a.rgba, &jpeg.Options{Quality: 83}); err != nil {
		return err
	}
	return a.frame()
}
func (a *aviWriter) audio(p []byte, _ int64) error {
	if err := a.write("01wb", p); err != nil {
		return err
	}
	a.samples += len(p) / 4
	return nil
}
func (a *aviWriter) finish() (err error) {
	defer func() {
		if closeErr := a.file.Close(); err == nil {
			err = closeErr
		}
	}()
	var h [8]byte
	copy(h[:], "idx1")
	put32(h[:], 4, len(a.index))
	if _, err = a.file.Seek(a.pos, 0); err != nil {
		return err
	}
	if _, err = a.file.Write(h[:]); err != nil {
		return err
	}
	if _, err = a.file.Write(a.index); err != nil {
		return err
	}
	if _, err = a.file.WriteAt(a.header(), 0); err != nil {
		return err
	}
	return a.file.Sync()
}
