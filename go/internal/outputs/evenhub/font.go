package evenhub

// Text widths on the glasses (D97). The widget's text is cut by the server to the pixel (the app does no
// calculating), so the server has to know how wide the firmware's font draws a line. The tables are those of
// @evenrealities/pretext 0.1.4 (MIT), which mirror LVGL's layout: every glyph's advance width in 1/16 px, rounded to
// whole pixels one glyph at a time together with its kerning, `(raw + kern + 8) >> 4`.
//
// The package's fallback chain is evenroster, evenroster_crylgrek (Cyrillic and Greek), cn, evenemoji; only the first
// two are kept here. A character they do not have (CJK, emoji, a rare sign) is measured as unknownWidth, which is
// what the CJK font's default advance is: wider than any letter, so a line never comes out longer than it was
// measured.

import (
	"strings"
	"unicode/utf8"
)

// unknownWidth is the width taken for a printable character none of the two fonts has, in px.
const unknownWidth = 20

type fontTable struct {
	glyphs     map[rune]int16 // advance, 1/16 px
	rightCount int
	left       map[rune]int16 // the glyph's class as the first of a pair (1-based)
	right      map[rune]int16 // and as the second
	values     []int8         // kerning, 1/16 px, by [left class - 1][right class - 1]
}

// advance is the raw width of a rune in 1/16 px and whether a font has it.
func advance(r rune) (int, bool) {
	for _, f := range fontTables {
		if w, ok := f.glyphs[r]; ok {
			return int(w), true
		}
	}
	return 0, false
}

// kerning is the adjustment of the pair, in 1/16 px; only the first font that has the first glyph counts.
func kerning(r, next rune) int {
	for _, f := range fontTables {
		l, lok := f.left[r]
		n, nok := f.right[next]
		if lok && nok {
			return int(f.values[(int(l)-1)*f.rightCount+int(n)-1])
		}
		if _, owns := f.glyphs[r]; owns {
			break
		}
	}
	return 0
}

// runeWidth is the width in px of r followed by next (0 for none).
func runeWidth(r, next rune) int {
	raw, ok := advance(r)
	if !ok {
		if r >= 32 {
			return unknownWidth
		}
		return 0
	}
	k := 0
	if next > 0 {
		k = kerning(r, next)
	}
	return (raw + k + 8) >> 4
}

// Width is the width of a one-line text in px, kerning included.
func Width(text string) int {
	total := 0
	for i, r := range text {
		next := rune(0)
		if i+utf8.RuneLen(r) < len(text) {
			next, _ = utf8.DecodeRuneInString(text[i+utf8.RuneLen(r):])
		}
		total += runeWidth(r, next)
	}
	return total
}

// Truncate is text as it is if it is at most maxPx wide, else its longest start that, with the ellipsis after it,
// is. A start does not end in a space.
func Truncate(text string, maxPx int, ellipsis string) string {
	if Width(text) <= maxPx {
		return text
	}
	runes := []rune(text)
	lo, hi := 0, len(runes)
	for lo < hi { // the width of start + ellipsis only grows with the start
		mid := (lo + hi + 1) / 2
		if Width(string(runes[:mid])+ellipsis) <= maxPx {
			lo = mid
		} else {
			hi = mid - 1
		}
	}
	return strings.TrimRight(string(runes[:lo]), " ") + ellipsis
}
