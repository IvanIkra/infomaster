package evenhub

// The widget's pictures: the dashboard takes images as base64 files in the answer (at most 100 px a side) and shows
// them in 16 shades of green. Two are drawn here, in thin lines like the plugin's own icons (evenhub/src/art.ts): the
// deadlines' calendar, and the week ahead as bars, one a day.

import (
	"bytes"
	"encoding/base64"
	"image"
	"image/color"
	"image/png"
	"math"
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

// line is a line 2 px thick between two points.
func (c canvas) line(x0, y0, x1, y1 float64, v uint8) {
	steps := int(math.Ceil(math.Max(math.Abs(x1-x0), math.Abs(y1-y0)) * 2))
	for s := 0; s <= steps; s++ {
		x := x0 + (x1-x0)*float64(s)/float64(steps)
		y := y0 + (y1-y0)*float64(s)/float64(steps)
		c.fill(int(math.Round(x-0.5)), int(math.Round(y-0.5)), 2, 2, v)
	}
}

func (c canvas) base64() string {
	var buf bytes.Buffer
	if err := png.Encode(&buf, c.img); err != nil {
		panic(err) // an in-memory greyscale image always encodes
	}
	return base64.StdEncoding.EncodeToString(buf.Bytes())
}

// CalendarIcon is the deadlines' icon: a calendar page with a tick.
func CalendarIcon() string {
	c := newCanvas(IconSize, IconSize)
	c.fill(3, 6, 22, 2, lit)
	c.fill(3, 24, 22, 2, lit)
	c.fill(3, 6, 2, 20, lit)
	c.fill(23, 6, 2, 20, lit)
	c.fill(3, 10, 22, 2, lit)
	c.fill(8, 2, 2, 6, lit)
	c.fill(18, 2, 2, 6, lit)
	c.line(8.5, 17.5, 12, 21, lit)
	c.line(12, 21, 19.5, 13.5, lit)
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
