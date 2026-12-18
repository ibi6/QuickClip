//go:build windows && (amd64 || arm64)

package main

import "testing"

func TestOCRTextAfterResultKeepsDraftOnFailure(t *testing.T) {
	previous := "用户已经修改过的文字"
	if got := ocrTextAfterResult(previous, recognized{err: "识别失败"}); got != previous {
		t.Fatalf("failed recognition replaced draft with %q", got)
	}
}

func TestOCRTextAfterResultUsesRecognizedBodyOnSuccess(t *testing.T) {
	if got := ocrTextAfterResult("旧文字", recognized{body: "新文字"}); got != "新文字" {
		t.Fatalf("successful recognition returned %q", got)
	}
}
