//go:build !qcscalar

#include "textflag.h"

TEXT ·hasShuffle(SB), NOSPLIT, $0-1
	MOVL $1, AX
	CPUID
	SHRL $9, CX
	ANDL $1, CX
	MOVB CX, ret+0(FP)
	RET

// Repeated little-endian pairs of signed 16-bit coefficients for PMADDWD.
// RB luma = 25*B + 66*R. G luma = 129*G. Alpha always multiplies by zero.
DATA mat<>+0(SB)/8, $0x00ff00ff00ff00ff
DATA mat<>+8(SB)/8, $0x00ff00ff00ff00ff
DATA mat<>+16(SB)/8, $0x0042001900420019
DATA mat<>+24(SB)/8, $0x0042001900420019
DATA mat<>+32(SB)/8, $0x0000008100000081
DATA mat<>+40(SB)/8, $0x0000008100000081
DATA mat<>+48(SB)/8, $0x0000108000001080
DATA mat<>+56(SB)/8, $0x0000108000001080
// U: 112*B -38*R -74*G. V: -18*B +112*R -94*G.
DATA mat<>+64(SB)/8, $0x0070ffeeffda0070
DATA mat<>+72(SB)/8, $0x0070ffeeffda0070
DATA mat<>+80(SB)/8, $0x0000ffa20000ffb6
DATA mat<>+88(SB)/8, $0x0000ffa20000ffb6
DATA mat<>+96(SB)/8, $0x0002020000020200
DATA mat<>+104(SB)/8, $0x0002020000020200
GLOBL mat<>(SB), RODATA|NOPTR, $112

// Four pixels on each of two adjacent rows per iteration. The Go wrapper
// handles narrower tails, odd multiples of two and slice length validation.
TEXT ·nvBlocks(SB), NOSPLIT, $0-48
	MOVQ top+0(FP), AX
	MOVQ bottom+8(FP), BX
	MOVQ uv+16(FP), CX
	MOVQ a+24(FP), SI
	MOVQ b+32(FP), DI
	MOVQ groups+40(FP), DX
	MOVOU mat<>+0(SB), X8
	MOVOU mat<>+16(SB), X9
	MOVOU mat<>+32(SB), X10
	MOVOU mat<>+48(SB), X11
	MOVOU mat<>+64(SB), X12
	MOVOU mat<>+80(SB), X13
	MOVOU mat<>+96(SB), X14
nvloop:
	MOVOU (SI), X0
	MOVOU (DI), X2
	MOVO X0, X1
	MOVO X2, X3
	PAND X8, X0
	PAND X8, X2
	PSRLW $8, X1
	PSRLW $8, X3
	MOVO X0, X4
	MOVO X1, X5
	PADDW X2, X4
	PADDW X3, X5
	PMADDWL X9, X0
	PMADDWL X10, X1
	PMADDWL X9, X2
	PMADDWL X10, X3
	PSHUFL $0xb1, X4, X6
	PSHUFL $0xb1, X5, X7
	PADDW X6, X4
	PADDW X7, X5
	PADDL X1, X0
	PADDL X3, X2
	PADDL X11, X0
	PADDL X11, X2
	PSRLL $8, X0
	PSRLL $8, X2
	// Within each pair both lanes now contain the same 2x2 sum.
	PMADDWL X12, X4
	PMADDWL X13, X5
	PACKSSLW X2, X0
	PACKUSWB X0, X0
	PADDL X5, X4
	PADDL X14, X4
	PSRLL $10, X4
	MOVL X0, (AX)
	PSRLO $4, X0
	PACKSSLW X4, X4
	PACKUSWB X4, X4
	MOVL X0, (BX)
	MOVL X4, (CX)
	ADDQ $4, AX
	ADDQ $4, BX
	ADDQ $4, CX
	ADDQ $16, SI
	ADDQ $16, DI
	DECQ DX
	JNZ nvloop
	RET

DATA shuffle<>+0(SB)/8, $0x0908060504020100
DATA shuffle<>+8(SB)/8, $0x808080800e0d0c0a
DATA shuffle<>+16(SB)/8, $0x8004050680000102
DATA shuffle<>+24(SB)/8, $0x800c0d0e8008090a
DATA shuffle<>+32(SB)/8, $0xff000000ff000000
DATA shuffle<>+40(SB)/8, $0xff000000ff000000
GLOBL shuffle<>(SB), RODATA|NOPTR, $48

// Four BGRA vectors become exactly three packed BGR vectors. No overstore
// into the next row, including when the source ends at a page boundary.
TEXT ·packBlocks(SB), NOSPLIT, $0-24
	MOVQ dst+0(FP), DI
	MOVQ src+8(FP), SI
	MOVQ groups+16(FP), CX
	MOVOU shuffle<>+0(SB), X4
packloop:
	MOVOU (SI), X0
	MOVOU 16(SI), X1
	MOVOU 32(SI), X2
	MOVOU 48(SI), X3
	PSHUFB X4, X0
	PSHUFB X4, X1
	PSHUFB X4, X2
	PSHUFB X4, X3
	MOVO X1, X5
	MOVO X2, X6
	PSLLO $12, X5
	PSRLO $4, X1
	PSLLO $8, X6
	PSRLO $8, X2
	PSLLO $4, X3
	POR X5, X0
	POR X6, X1
	POR X3, X2
	MOVOU X0, (DI)
	MOVOU X1, 16(DI)
	MOVOU X2, 32(DI)
	ADDQ $64, SI
	ADDQ $48, DI
	DECQ CX
	JNZ packloop
	RET

TEXT ·swapBlocks(SB), NOSPLIT, $0-24
	MOVQ dst+0(FP), DI
	MOVQ src+8(FP), SI
	MOVQ groups+16(FP), CX
	MOVOU shuffle<>+16(SB), X4
	MOVOU shuffle<>+32(SB), X5
swaploop:
	MOVOU (SI), X0
	MOVOU 16(SI), X1
	MOVOU 32(SI), X2
	MOVOU 48(SI), X3
	PSHUFB X4, X0
	PSHUFB X4, X1
	PSHUFB X4, X2
	PSHUFB X4, X3
	POR X5, X0
	POR X5, X1
	POR X5, X2
	POR X5, X3
	MOVOU X0, (DI)
	MOVOU X1, 16(DI)
	MOVOU X2, 32(DI)
	MOVOU X3, 48(DI)
	ADDQ $64, SI
	ADDQ $64, DI
	DECQ CX
	JNZ swaploop
	RET
