package evenhub

import (
	"bytes"
	"encoding/base64"
	"image/png"
	"testing"
)

func decodePNG(t *testing.T, b64 string) (w, h int, lit int) {
	t.Helper()
	raw, err := base64.StdEncoding.DecodeString(b64)
	if err != nil {
		t.Fatal(err)
	}
	img, err := png.Decode(bytes.NewReader(raw))
	if err != nil {
		t.Fatal(err)
	}
	b := img.Bounds()
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			if r, _, _, _ := img.At(x, y).RGBA(); r > 0 {
				lit++
			}
		}
	}
	return b.Dx(), b.Dy(), lit
}

func TestPicturesAreTheLayoutsSize(t *testing.T) {
	if w, h, lit := decodePNG(t, CalendarIcon()); w != IconSize || h != IconSize || lit < 100 {
		t.Errorf("icon %dx%d, %d lit", w, h, lit)
	}
	_, _, empty := decodePNG(t, Week([7]int{}))
	w, h, busy := decodePNG(t, Week([7]int{1, 0, 4, 9, 0, 0, 2}))
	if w != WeekW || h != WeekH || busy <= empty || empty != 7*barW*2 {
		t.Errorf("week %dx%d, %d lit (empty week %d)", w, h, busy, empty)
	}
}
