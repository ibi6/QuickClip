package main

// Windows sends signed wheel deltas. Trackpads and high-resolution mice may
// send several messages for one notch or combine several notches at once.
type wheelDelta int

func (w *wheelDelta) steps(delta int) int {
	const notch = 120
	total := int(*w) + delta
	*w = wheelDelta(total % notch)
	return total / notch
}

func scrollThumb(top, length, visible, total, offset, minimum int) (y, height int) {
	if total <= visible || length <= 0 {
		return top, max(0, length)
	}
	height = clamp(length*visible/total, minimum, length)
	return top + (length-height)*offset/(total-visible), height
}

func scrollOffset(y, top, travel, limit int) int {
	if travel <= 0 || limit <= 0 {
		return 0
	}
	return (clamp(y-top, 0, travel)*limit + travel/2) / travel
}
