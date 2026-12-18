package main

import (
	"bytes"
	"io"
	"os"

	"github.com/golang/snappy"
)

// Only the last viewport needs random access. Commit completed rows in
// independent blocks; raw fallback avoids expanding photos and noise.
const stripBudget = 192 << 10

type scrollStrip struct {
	data       []byte
	rows       int
	compressed bool
}

func (s *scrollPage) commit(start, end int) {
	rows := max(1, stripBudget/s.stride)
	for start < end {
		n := min(rows, end-start)
		size := n * s.stride
		if cap(s.work) < size {
			s.work = make([]byte, rows*s.stride)
		}
		raw := s.work[:size]
		for i := 0; i < n; i++ {
			at := (start + i) * 4 * s.width
			packRow(raw[i*s.stride:][:3*s.width], s.last[at:at+4*s.width], true)
		}
		part := scrollStrip{rows: n}
		if size >= 8192 {
			if len(s.encoded) < snappy.MaxEncodedLen(size) {
				s.encoded = make([]byte, snappy.MaxEncodedLen(rows*s.stride))
			}
			enc := snappy.Encode(s.encoded, raw)
			if len(enc) <= size*7/8 {
				part.data = bytes.Clone(enc)
				part.compressed = true
			}
		}
		if !part.compressed {
			part.data = bytes.Clone(raw)
		}
		s.strips = append(s.strips, part)
		start += n
	}
}

// The save worker takes ownership of immutable strips and the last frame
// when the window closes. Do not retain the matcher or packing buffers.
func (s *scrollPage) output() scrollPage {
	return scrollPage{width: s.width, height: s.height, total: s.total, skip: s.skip, stride: s.stride, last: s.last, strips: s.strips}
}
func (s *scrollPage) reader() func() []byte {
	var cache, block []byte
	index, y := 0, s.skip
	return func() []byte {
		if len(block) == 0 && index < len(s.strips) {
			strip := s.strips[index]
			index++
			if strip.rows <= 0 || strip.rows > stripBudget/s.stride {
				return nil
			}
			want := strip.rows * s.stride
			block = strip.data
			if strip.compressed {
				n, err := snappy.DecodedLen(block)
				if err != nil || n != want {
					return nil
				}
				if cap(cache) < n {
					cache = make([]byte, stripBudget)
				}
				block, err = snappy.Decode(cache[:n], block)
				if err != nil {
					return nil
				}
			}
			if len(block) != want {
				return nil
			}
		}
		if len(block) > 0 {
			row := block[:s.stride]
			block = block[s.stride:]
			return row
		}
		if y < 0 || y >= s.height || (y+1)*4*s.width > len(s.last) {
			return nil
		}
		if cap(cache) < s.stride {
			cache = make([]byte, s.stride)
		}
		row := cache[:s.stride]
		packRow(row[:3*s.width], s.last[y*4*s.width:(y+1)*4*s.width], true)
		clear(row[3*s.width:])
		y++
		return row
	}
}
func (s *scrollPage) entry() *entry {
	if !allowedPixels(s.width, s.total) {
		return nil
	}
	b, stride := packedDIB(s.width, s.total)
	next := s.reader()
	for i := s.total - 1; i >= 0; i-- {
		row := next()
		if len(row) != stride {
			return nil
		}
		copy(b[40+i*stride:], row)
	}
	var e entry
	e.installImage(b, s.width, s.total)
	return &e
}
func (s *scrollPage) encodePNG(out io.Writer) error {
	return encodeRowPNG(out, s.width, s.total, s.reader())
}
func (s *scrollPage) savePNG(path string) error {
	return writeAtomic(path, func(f *os.File) error { return s.encodePNG(f) })
}
