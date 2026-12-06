package evenhub

// The widget's pictures: the dashboard takes images as base64 files in the answer (at most 100 px a side) and shows
// them in 16 shades of green. Two are drawn here: the deadlines' calendar, in 1 px outlines with the corners cut by a
// pixel as the plugin's icons (evenhub/src/art.ts) and the Even app's own are, and the week ahead as bars, one a day.

import (
	"bytes"
	"encoding/base64"
	"image"
	"image/color"
	"image/png"
)

// The pictures' sizes in px; the layout's image containers must be exactly these (layout_test.go).
const (
	IconSize          = 28
	WeekW, WeekH      = 82, 28
	lit, dim, faint   = 15, 9, 4
	barW, barGap, top = 10, 2, 26
)

type canvas struct{ img *image.Gray }

func newCanvas(w, h int) canvas { return canvas{image.NewGray(image.Rect(0, 0, w, h))} }

// dot lights a pixel at the shade v of 16; a brighter shape over a dimmer one wins.
func (c canvas) dot(x, y int, v uint8) {
	if !(image.Point{x, y}).In(c.img.Rect) {
		return
	}
	if g := v * 17; g > c.img.GrayAt(x, y).Y {
		c.img.SetGray(x, y, color.Gray{Y: g})
	}
}

func (c canvas) fill(x, y, w, h int, v uint8) {
	for j := y; j < y+h; j++ {
		for i := x; i < x+w; i++ {
			c.dot(i, j, v)
		}
	}
}

// line is a line 1 px thick between two points, one pixel a step (Bresenham).
func (c canvas) line(x0, y0, x1, y1 int, v uint8) {
	dx, dy := abs(x1-x0), -abs(y1-y0)
	sx, sy := 1, 1
	if x0 > x1 {
		sx = -1
	}
	if y0 > y1 {
		sy = -1
	}
	err := dx + dy
	for {
		c.dot(x0, y0, v)
		if x0 == x1 && y0 == y1 {
			return
		}
		e2 := 2 * err
		if e2 >= dy {
			err += dy
			x0 += sx
		}
		if e2 <= dx {
			err += dx
			y0 += sy
		}
	}
}

func abs(n int) int {
	if n < 0 {
		return -n
	}
	return n
}

// rounded is the outline of a box, 1 px thick, its corners cut by a pixel.
func (c canvas) rounded(x, y, w, h int, v uint8) {
	c.fill(x+2, y, w-4, 1, v)
	c.fill(x+2, y+h-1, w-4, 1, v)
	c.fill(x, y+2, 1, h-4, v)
	c.fill(x+w-1, y+2, 1, h-4, v)
	for _, p := range [][2]int{{x + 1, y + 1}, {x + w - 2, y + 1}, {x + 1, y + h - 2}, {x + w - 2, y + h - 2}} {
		c.dot(p[0], p[1], v)
	}
}

func (c canvas) base64() string {
	var buf bytes.Buffer
	if err := png.Encode(&buf, c.img); err != nil {
		panic(err) // an in-memory greyscale image always encodes
	}
	return base64.StdEncoding.EncodeToString(buf.Bytes())
}

// CalendarIcon is the deadlines' icon: a calendar page, its two rings, a tick on it.
func CalendarIcon() string {
	c := newCanvas(IconSize, IconSize)
	c.rounded(3, 6, 22, 20, lit)
	c.fill(4, 11, 20, 1, lit)
	c.fill(8, 3, 1, 6, lit)
	c.fill(19, 3, 1, 6, lit)
	c.line(9, 17, 12, 20, lit)
	c.line(12, 20, 19, 13, lit)
	return c.base64()
}

// Week is the week ahead from today: a bar a day, as high as the deadlines due that day (1 to 3, more is 3), today's
// lit and the others dimmer; a day with none a faint stub, so the seven days always show.
func Week(counts [7]int) string {
	c := newCanvas(WeekW, WeekH)
	for day, n := range counts {
		x := day * (barW + barGap)
		v := uint8(dim)
		if day == 0 {
			v = lit
		}
		if n == 0 {
			c.fill(x, WeekH-2, barW, 2, faint)
			continue
		}
		h := min(top, 6+6*n)
		c.fill(x, WeekH-h, barW, h, v)
	}
	return c.base64()
}
