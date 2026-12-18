package main

import (
	"errors"
	"image"
	"image/png"
	"os"
	"path/filepath"
)

type saveResult struct {
	path string
	err  error
}

// Write alongside the target. A partial PNG must never replace the user's file.
func writePNG(path string, img *image.RGBA) error {
	if img == nil || img.Rect.Empty() {
		return errors.New("没有可保存的图片")
	}
	enc := png.Encoder{CompressionLevel: png.BestSpeed}
	return writeAtomic(path, func(f *os.File) error { return enc.Encode(f, img) })
}
func writeAtomic(path string, write func(*os.File) error) error {
	tmp, err := os.CreateTemp(filepath.Dir(path), ".quickclip-*.tmp")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	err = write(tmp)
	if cerr := tmp.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return err
	}
	return os.Rename(tmp.Name(), path)
}
