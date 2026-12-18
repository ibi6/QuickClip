package main

import (
	"bytes"
	"context"
	"errors"
	"image"
	"image/png"
	"math"
	"strings"
	"unicode"
)

// Convert the existing bottom-up 24-bit DIB straight to a bounded, bordered
// grayscale image. No full-resolution RGBA copy or temporary file is needed.
func ocrInput(ctx context.Context, e *entry) ([]byte, error) {

	if e == nil || e.kind != imageKind {
		return nil, errors.New("请先选择图片")
	}
	w, h := e.size.X, e.size.Y
	if w < 1 || h < 1 || w > 36<<20 || h > 36<<20 || w*h > 36<<20 {
		return nil, errors.New("图片尺寸无效")
	}
	stride := (3*w + 3) &^ 3
	var packed *packedRows
	if e.cold != nil {
		packed = newPackedRows(e.cold, stride)
	} else if len(e.dib) < 40+h*stride {
		return nil, errors.New("图片数据不完整")
	}
	k := min(2., 2600./float64(max(w, h)), math.Sqrt(4500000./float64(w*h)))
	dx, dy := max(1, int(float64(w)*k)), max(1, int(float64(h)*k))
	const margin = 14
	g := image.NewGray(image.Rect(0, 0, dx+2*margin, dy+2*margin))
	xmap := make([]int, dx)
	for x := range xmap {
		xmap[x] = 3 * ((2*x + 1) * w / (2 * dx))
	}
	dark := 0
	for y := dy - 1; y >= 0; y-- {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		sy := h - 1 - (2*y+1)*h/(2*dy)
		var row []byte
		if packed != nil {
			row = packed.row(sy)
			if row == nil {
				return nil, errors.New("图片数据不完整")
			}
		} else {
			row = e.dib[40+sy*stride:]
		}
		dst := g.Pix[(y+margin)*g.Stride+margin:]
		for x, j := range xmap {
			b := byte((int(row[j])*29 + int(row[j+1])*150 + int(row[j+2])*77) >> 8)
			dst[x] = b
			dark += int(1 - (b >> 7))
		}
	}
	for y := 0; y < dy+margin*2; y++ {
		row := g.Pix[y*g.Stride:][:g.Stride]
		for i := range row {
			if y < margin || y >= dy+margin || i < margin || i >= dx+margin {
				row[i] = 255
			} else if dark > dx*dy/2 {
				row[i] = 255 - row[i]
			}
		}
	}
	var b bytes.Buffer
	enc := png.Encoder{CompressionLevel: png.BestSpeed}
	err := enc.Encode(&b, g)
	return b.Bytes(), err
}

func tidyOCR(s string, merge bool) string {
	s = strings.TrimSpace(strings.ReplaceAll(s, "\r\n", "\n"))
	var b strings.Builder
	space := false
	var prev rune
	for _, r := range s {
		if r == ' ' || r == '\t' || r == '\r' || merge && r == '\n' {
			space = true
			continue
		}
		if space && r != '\n' && prev != '\n' && !(unicode.Is(unicode.Han, prev) && unicode.Is(unicode.Han, r)) {
			b.WriteByte(' ')
		}
		space = false
		if r == '\n' {
			b.WriteByte('\r')
		}
		b.WriteRune(r)
		prev = r
	}
	return b.String()
}
