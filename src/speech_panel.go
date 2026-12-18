package main

const (
	speechW = 620
	speechH = 452
)

var speechButtons = [...]rect{
	box(22, 392, 156, 430),
	box(170, 392, 270, 430),
	box(282, 392, 386, 430),
	box(398, 392, 516, 430),
	box(570, 18, 602, 50),
}

func speechPanel(k float64, running bool, status string) *canvas {
	c := newCanvas(speechW, speechH, k)
	c.fill(0, 0, speechW, speechH, 0, stroke)
	c.fill(1, 1, speechW-2, speechH-2, 0, bg)
	c.icon("mic", 22, 18, 26, brand)
	c.text(60, 10, 210, 42, "实时语音转文字", 19, true, ink, 0)
	c.fill(254, 20, 56, 22, 6, light)
	c.text(254, 20, 56, 22, "离线", 12, true, brand, 1)
	c.icon("close", 576, 25, 18, subtle)

	fill := field
	if running {
		fill = tone(0xffedf0, 0x402732)
	}
	c.fill(18, 62, 584, 292, 14, fill)
	c.text(24, 358, 572, 24, status, 13, false, subtle, 0)

	startFill, startCol, startLabel := accent, white, "开始监听"
	if running {
		startFill, startCol, startLabel = rose, white, "停止监听"
	}
	c.fill(speechButtons[0].Min.X, speechButtons[0].Min.Y, speechButtons[0].Dx(), speechButtons[0].Dy(), 9, startFill)
	c.icon("mic", speechButtons[0].Min.X+12, speechButtons[0].Min.Y+9, 19, startCol)
	c.text(speechButtons[0].Min.X+38, speechButtons[0].Min.Y, speechButtons[0].Dx()-44, speechButtons[0].Dy(), startLabel, 14, true, startCol, 1)

	for i, label := range []string{"清空", "另存 TXT", "复制文字"} {
		q := speechButtons[i+1]
		col, buttonFill := ink, field
		if i == 2 {
			col, buttonFill = white, accent
		}
		c.fill(q.Min.X, q.Min.Y, q.Dx(), q.Dy(), 9, buttonFill)
		c.text(q.Min.X, q.Min.Y, q.Dx(), q.Dy(), label, 14, i == 2, col, 1)
	}
	return c
}
