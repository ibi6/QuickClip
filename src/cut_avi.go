package main

import (
	"bufio"
	"encoding/binary"
	"errors"
	"io"
	"os"
)

// Only the AVI layout written by this program is accepted. Copy JPEGs
// unchanged and split PCM at exact sample offsets, then rebuild the index.
func cutAVI(raw, dst string, c movieConfig, p editPlan, e *editState) (err error) {
	in, err := os.Open(raw)
	if err != nil {
		return err
	}
	defer in.Close()
	stat, err := in.Stat()
	if err != nil {
		return err
	}
	out, err := os.OpenFile(dst, os.O_WRONLY|os.O_TRUNC, 0600)
	if err != nil {
		return err
	}
	a := &aviWriter{file: out, config: c}
	defer func() {
		if out != nil {
			out.Close()
		}
	}()
	header := a.header()
	original := make([]byte, len(header))
	if _, err = io.ReadFull(in, original); err != nil {
		return err
	}
	if string(original[:4]) != "RIFF" || string(original[8:12]) != "AVI " || string(original[len(header)-4:]) != "movi" {
		return errors.New("AVI 文件结构不匹配")
	}
	if _, err = out.Write(header); err != nil {
		return err
	}
	a.pos = int64(len(header))
	a.start = a.pos - 4
	r := bufio.NewReaderSize(in, 128<<10)
	var head [8]byte
	var scratch []byte
	var frame, first int64
	for pos := int64(len(header)); ; {
		if err = e.advance(pos, stat.Size()); err != nil {
			return err
		}
		if _, err = io.ReadFull(r, head[:]); err != nil {
			return err
		}
		tag := string(head[:4])
		if tag == "idx1" {
			break
		}
		n := int(binary.LittleEndian.Uint32(head[4:]))
		if n < 1 || n > 16<<20 || int64(n)+8+pos > stat.Size() {
			return errors.New("AVI 数据不完整")
		}
		size := n + (n & 1)
		if pos+8+int64(size) > stat.Size() {
			return errors.New("AVI 数据不完整")
		}
		if tag == "00dc" {
			_, keep := p.at(frame, int64(c.fps/stepsPerSecond))
			frame++
			if !keep {
				// Skip large, independent JPEG packets before allocating a
				// copy buffer. Reset the reader after an absolute file seek.
				pos += int64(size + 8)
				if size <= r.Buffered() || size <= r.Size() {
					if _, err = r.Discard(size); err != nil {
						return err
					}
				} else {
					if _, err = in.Seek(pos, io.SeekStart); err != nil {
						return err
					}
					r.Reset(in)
				}
				continue
			}
		}
		if cap(scratch) < size {
			scratch = make([]byte, max(size+65536, 2*cap(scratch)))
		}
		if _, err = io.ReadFull(r, scratch[:size]); err != nil {
			return err
		}
		b := scratch[:n]
		switch tag {
		case "00dc":
			if err = a.write(tag, b); err != nil {
				return err
			}
			a.frames++
			a.largest = max(a.largest, n)
		case "01wb":
			if n%4 != 0 {
				return errors.New("音频采样不完整")
			}
			if err = p.audioParts(b, first, a.audio); err != nil {
				return err
			}
			first += int64(n / 4)
		default:
			return errors.New("不支持的 AVI 数据块")
		}
		pos += int64(size + 8)
	}
	if a.frames == 0 || c.hasAudio() && a.samples == 0 {
		return errors.New("没有可导出的画面或音频")
	}
	// finish writes the updated header and closes the file.
	err = a.finish()
	out = nil
	return err
}
