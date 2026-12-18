//go:build !amd64 || qcscalar

package main

func vectorYUV(top, bottom, uv, a, b []byte) int { return 0 }
func vectorPack(dst, src []byte) int             { return 0 }
func vectorSwap(dst, src []byte) int             { return 0 }
