package main

import (
	"bytes"
	"compress/gzip"
	"encoding/binary"
	"io"
	"os"
	"testing"
)

func TestEmbeddedModelStream(t *testing.T) {
	for _, lang := range []string{"chi_sim", "eng"} {
		input, err := models.ReadFile(lang + ".traineddata.gz")
		if err != nil {
			t.Fatal(err)
		}
		z, err := gzip.NewReader(bytes.NewReader(input))
		if err != nil {
			t.Fatal(err)
		}
		size := int(binary.LittleEndian.Uint32(input[len(input)-4:]))
		stream := modelReader{z, size}
		n, err := stream.WriteTo(io.Discard)
		if err != nil || int(n) != stream.Len() {
			t.Fatal(n, err)
		}
		z.Close()
	}
}
func TestRejectNonImages(t *testing.T) {
	if _, err := recognize([]byte("invalid"), "eng"); err == nil {
		t.Fatal("accepted non image")
	}
	b, err := os.ReadFile("../testdata/check-en.png")
	if err != nil {
		t.Skip("no sample")
	}
	if _, err := recognize(b, "invalid"); err == nil {
		t.Fatal("language validation")
	}
}
