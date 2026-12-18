// QuickClip's on-demand, local OCR worker. Only the selected pixels are sent
// across stdin. It never opens any input files or network connections.
package main

import (
	"bytes"
	"compress/gzip"
	"context"
	"embed"
	"encoding/binary"
	"fmt"
	"image/png"
	"io"
	"os"
	"runtime"
	"runtime/debug"
	"strings"

	"github.com/danlock/gogosseract"
)

//go:embed *.traineddata.gz
var models embed.FS

// Embedded assets are single gzip members. Expose their decoded length
// so the WebAssembly adapter can decompress directly into model memory.
type modelReader struct {
	io.Reader
	size int
}

func (m modelReader) Len() int { return m.size }
func (m modelReader) WriteTo(dst io.Writer) (int64, error) {
	return io.Copy(struct{ io.Writer }{dst}, m.Reader)
}
func recognize(data []byte, lang string) (string, error) {
	cfg, err := png.DecodeConfig(bytes.NewReader(data))
	if err != nil || cfg.Width > 4096 || cfg.Height > 4096 || cfg.Width*cfg.Height > 5000000 {
		return "", fmt.Errorf("invalid raster")
	}
	if lang != "chi_sim" && lang != "eng" {
		return "", fmt.Errorf("unsupported language")
	}
	// Give the temporary worker an adaptive GC target. This is a soft
	// limit for Go allocations, not a limit on process working set.
	target := int64(72<<20) + int64(cfg.Width*cfg.Height)*8
	if debug.SetMemoryLimit(-1) > target {
		debug.SetMemoryLimit(target)
	}
	model, err := models.Open(lang + ".traineddata.gz")
	if err != nil {
		return "", err
	}
	defer model.Close()
	fi, err := model.Stat()
	if err != nil {
		return "", err
	}
	var footer [4]byte
	if _, err = model.(io.ReaderAt).ReadAt(footer[:], fi.Size()-4); err != nil {
		return "", err
	}
	size := int(binary.LittleEndian.Uint32(footer[:]))
	if size < 1 || size > 16<<20 {
		return "", fmt.Errorf("bad model length")
	}
	training, err := gzip.NewReader(model)
	if err != nil {
		return "", err
	}
	defer training.Close()
	c := gogosseract.Config{Language: lang, TrainingData: modelReader{training, size}, Variables: map[string]string{"tessedit_pageseg_mode": "6", "user_defined_dpi": "180"}}
	c.Stdout = io.Discard
	c.Stderr = io.Discard
	ctx := context.Background()
	worker, err := gogosseract.New(ctx, c)
	if err != nil {
		return "", err
	}
	defer worker.Close(ctx)
	if err := worker.LoadImage(ctx, bytes.NewReader(data), gogosseract.LoadImageOptions{}); err != nil {
		return "", err
	}
	text, err := worker.GetText(ctx, nil)
	return strings.TrimSpace(text), err
}
func main() {
	runtime.GOMAXPROCS(2)
	if len(os.Args) != 2 {
		os.Exit(2)
	}
	data, err := io.ReadAll(io.LimitReader(os.Stdin, 8<<20))
	if err != nil {
		os.Exit(2)
	}
	s, err := recognize(data, os.Args[1])
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(3)
	}
	fmt.Fprint(os.Stdout, s)
}
