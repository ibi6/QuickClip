package main

// Bind each paste to the exact write that triggered it. A second QuickClip
// write may have the same owner, but must never satisfy the first request.
type pasteRequest struct {
	target, seq      uintptr
	modifiers, focus int
}

type pasteDecision uint8

const (
	pasteCancel pasteDecision = iota
	pasteRetry
	pasteManual
	pasteSend
)

func (r *pasteRequest) next(seq, owner, foreground, self uintptr, held bool) pasteDecision {
	if r.target == 0 || r.target == self || r.seq == 0 || r.seq != seq || owner != self {
		return pasteCancel
	}
	if foreground != 0 && foreground != self && foreground != r.target {
		return pasteCancel
	}
	if held {
		if r.modifiers >= 75 {
			return pasteManual
		}
		r.modifiers++
		return pasteRetry
	}
	if foreground != r.target {
		if r.focus >= 5 {
			return pasteCancel
		}
		r.focus++
		return pasteRetry
	}
	return pasteSend
}
