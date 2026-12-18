//go:build windows && (amd64 || arm64)

package main

import (
	"encoding/base64"
	"testing"
	"unicode/utf16"
)

func TestEncodePowerShellUsesUTF16LE(t *testing.T) {
	encoded := encodePowerShell("语音 test")
	data, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil {
		t.Fatal(err)
	}
	words := make([]uint16, len(data)/2)
	for i := range words {
		words[i] = uint16(data[i*2]) | uint16(data[i*2+1])<<8
	}
	if got := string(utf16.Decode(words)); got != "语音 test" {
		t.Fatalf("decoded PowerShell source = %q", got)
	}
}
