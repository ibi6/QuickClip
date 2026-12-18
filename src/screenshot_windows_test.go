//go:build windows && (amd64 || arm64)

package main

import "testing"

func TestCaptureOriginPreservesEntryPoint(t *testing.T) {
	s := captureWindow{restorePanel: true, restorePanelTools: true, restoreCenter: false}
	if got := s.origin(); got != (captureOrigin{panel: true, tools: true}) {
		t.Fatalf("unexpected panel origin: %+v", got)
	}
	s = captureWindow{restoreCenter: true}
	if got := s.origin(); got != (captureOrigin{center: true}) {
		t.Fatalf("unexpected center origin: %+v", got)
	}
}
