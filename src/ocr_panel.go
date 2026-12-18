package main

const (
	ocrW = 528
	ocrH = 392
)

var ocrButtons = [...]rect{
	box(476, 12, 512, 48), box(285, 14, 373, 48), box(377, 14, 463, 48),
	box(18, 334, 118, 374), box(128, 334, 236, 374), box(370, 334, 510, 374),
}

func ocrPanel(k float64, english, busy bool, status string) *canvas {
	c := newCanvas(ocrW, ocrH, k)
	c.fill(0, 0, ocrW, ocrH, 0, stroke)
	c.fill(1, 1, ocrW-2, ocrH-2, 0, bg)
	c.icon("ocr", 20, 18, 24, brand)
	c.text(54, 10, 110, 42, "提取文字", 19, true, ink, 0)
	c.fill(150, 20, 52, 22, 6, light)
	c.text(150, 20, 52, 22, "离线", 12, true, brand, 1)
	c.fill(18, 62, 492, 230, 14, field)
	c.text(22, 293, 488, 35, status, 13, false, subtle, 0)
	c.icon("close", 485, 21, 18, subtle)
	for i, label := range []string{"", "简体中文", "English", "合并换行", "另存 TXT", "复制文字"} {
		if i == 0 {
			continue
		}
		q := ocrButtons[i]
		fill, col := field, ink
		if i == 1 || i == 2 {
			if english == (i == 2) {
				fill, col = light, brand
			} else {
				fill, col = bg, subtle
			}
		} else if busy {
			col = muted
		} else if i == 5 {
			fill, col = accent, white
		}
		c.fill(q.Min.X, q.Min.Y, q.Dx(), q.Dy(), 9, fill)
		c.text(q.Min.X, q.Min.Y, q.Dx(), q.Dy(), label, 14, i == 5, col, 1)
	}
	return c
}
