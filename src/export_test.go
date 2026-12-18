package main

import (
	"bytes"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"testing"
)

func TestSaveAndReplacePNG(t *testing.T) {
	root := t.TempDir()
	dest := filepath.Join(root, "截图 测试.png")
	if err := os.WriteFile(dest, []byte("old"), 0600); err != nil {
		t.Fatal(err)
	}
	img := pattern(95, 135)
	if err := writePNG(dest, img); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(dest)
	if err != nil {
		t.Fatal(err)
	}
	got, err := png.Decode(bytes.NewReader(raw))
	if err != nil {
		t.Fatal(err)
	}
	if got.Bounds() != img.Rect {
		t.Fatal("size")
	}
	for y := 0; y < 135; y++ {
		for x := 0; x < 95; x++ {
			if color.RGBAModel.Convert(got.At(x, y)) != img.RGBAAt(x, y) {
				t.Fatal(x, y)
			}
		}
	}
	if writePNG(dest, nil) == nil {
		t.Fatal("nil")
	}
	still, err := os.ReadFile(dest)
	if err != nil || !bytes.Equal(raw, still) {
		t.Fatal("lost prior PNG")
	}
	if writePNG(root, img) == nil {
		t.Fatal("directory as file")
	}
	if files, _ := os.ReadDir(root); len(files) != 1 {
		t.Fatal("temporary file leak")
	}
}
