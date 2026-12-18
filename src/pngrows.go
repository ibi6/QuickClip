package main

import (
	"bufio"
	"bytes"
	"compress/zlib"
	"encoding/binary"
	"errors"
	"hash/crc32"
	"io"
	"os"
)

// The encoder accepts only our own bottom-up 24-bit DIB and its compressed
// equivalent. Other images keep the standard-library PNG path.
func writeEntryPNG(path string, e *entry) error {
	if e != nil && e.kind == imageKind && allowedPixels(e.size.X, e.size.Y) {
		if e.cold != nil || e.isPackedDIB() {
			return writeAtomic(path, func(f *os.File) error { return encodePackedPNG(f, e) })
		}
	}
	return writePNG(path, e.exportImage())
}

func (e *entry) isPackedDIB() bool {
	l := inspectDIB(e.dib)
	return l != nil && l.bits == 24 && l.start == 40 && !l.up && e.size == point(l.w, l.h) && len(e.dib) == 40+l.stride*l.h
}

type pngChunks struct{ dst io.Writer }

func (w pngChunks) chunk(name string, p []byte) error {
	var hdr [8]byte
	binary.BigEndian.PutUint32(hdr[:], uint32(len(p)))
	copy(hdr[4:], name)
	sum := crc32.Update(crc32.ChecksumIEEE(hdr[4:]), crc32.IEEETable, p)
	if _, err := w.dst.Write(hdr[:]); err != nil {
		return err
	}
	if len(p) > 0 {
		if _, err := w.dst.Write(p); err != nil {
			return err
		}
	}
	var tail [4]byte
	binary.BigEndian.PutUint32(tail[:], sum)
	_, err := w.dst.Write(tail[:])
	return err
}
func (w pngChunks) Write(p []byte) (int, error) {
	if err := w.chunk("IDAT", p); err != nil {
		return 0, err
	}
	return len(p), nil
}

// Encode rows straight into one zlib stream, without a second full frame.
// Use the PNG Up filter on repeated desktop scanlines, Sub otherwise.
func encodePackedPNG(out io.Writer, e *entry) error {
	w, h := e.size.X, e.size.Y
	bad := errors.New("图片数据不完整")
	if !allowedPixels(w, h) {
		return bad
	}
	stride := (w*3 + 3) &^ 3
	var packed *packedRows
	if e.cold != nil {
		if e.cold.original != 40+stride*h {
			return bad
		}
		packed = newPackedRows(e.cold, stride)
	} else if !e.isPackedDIB() {
		return bad
	}
	y := h
	return encodeRowPNG(out, w, h, func() []byte {
		y--
		if packed != nil {
			return packed.row(y)
		}
		return e.dib[40+y*stride:][:stride]
	})
}
func encodeRowPNG(out io.Writer, w, h int, next func() []byte) error {
	bad := errors.New("图片数据不完整")
	if !allowedPixels(w, h) {
		return bad
	}
	if _, err := io.WriteString(out, "\x89PNG\r\n\x1a\n"); err != nil {
		return err
	}
	ch := pngChunks{out}
	var head [13]byte
	binary.BigEndian.PutUint32(head[:], uint32(w))
	binary.BigEndian.PutUint32(head[4:], uint32(h))
	head[8], head[9] = 8, 2
	if err := ch.chunk("IHDR", head[:]); err != nil {
		return err
	}
	buf := bufio.NewWriterSize(ch, 64<<10)
	z, err := zlib.NewWriterLevel(buf, zlib.BestSpeed)
	if err != nil {
		return err
	}
	prev := make([]byte, 3*w)
	line, repeat := make([]byte, 3*w+1), make([]byte, 3*w+1)
	line[0], repeat[0] = 1, 2
	for range h {
		src := next()
		if len(src) < 3*w {
			return bad
		}
		src = src[:w*3]
		data := repeat
		if !bytes.Equal(prev, src) {
			var b, g, r byte
			for i := 0; i < len(src); i += 3 {
				line[i+1], line[i+2], line[i+3] = src[i+2]-r, src[i+1]-g, src[i]-b
				b, g, r = src[i], src[i+1], src[i+2]
			}
			copy(prev, src)
			data = line
		}
		if _, err = z.Write(data); err != nil {
			return err
		}
	}
	if err = z.Close(); err != nil {
		return err
	}
	if err = buf.Flush(); err != nil {
		return err
	}
	return ch.chunk("IEND", nil)
}
