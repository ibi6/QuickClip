//go:build windows && (amd64 || arm64)

package main

import "unsafe"

// Fail the build if a Win64 structure or INPUT union ever changes layout.
var (
	_ [24]byte  = [unsafe.Sizeof(lowKey{})]byte{}
	_ [32]byte  = [unsafe.Offsetof(regionData{}.rects)]byte{}
	_ [80]byte  = [unsafe.Sizeof(winClass{})]byte{}
	_ [48]byte  = [unsafe.Sizeof(message{})]byte{}
	_ [72]byte  = [unsafe.Sizeof(paintStruct{})]byte{}
	_ [40]byte  = [unsafe.Sizeof(bitmapInfo{})]byte{}
	_ [40]byte  = [unsafe.Sizeof(monitorInfo{})]byte{}
	_ [976]byte = [unsafe.Sizeof(notifyIcon{})]byte{}
	_ [40]byte  = [unsafe.Sizeof(keyInput{})]byte{}
	_ [152]byte = [unsafe.Sizeof(openFileName{})]byte{}
	_ [24]byte  = [unsafe.Offsetof(keyInput{}.extra)]byte{}
	_ [48]byte  = [unsafe.Offsetof(openFileName{}.file)]byte{}
)
