package evenhub

import (
	"strings"
	"testing"
	"unicode/utf8"
)

// The widths are those of an independent port of the package's tables (a Python script that reads fontData as data),
// worked out for these very strings; the package's README gives 79 for "Hello, world!", but it is of an older font:
// its 0.1.4 tables, which this is made from, give 103.
func TestWidth(t *testing.T) {
	for text, want := range map[string]int{
		"":              0,
		"Hello, world!": 103,
		"Алгебра":       82,
		"Дискретная математика":   238,
		"ёжик Щука":               101,
		"Линал · ДЗ 3 — ср 09.12": 226,
		"…":                       10,
		"Hell...":                 46,
	} {
		if got := Width(text); got != want {
			t.Errorf("Width(%q) = %d, want %d", text, got, want)
		}
	}
}

func TestWidthOfWhatTheFontsLack(t *testing.T) {
	if got := Width("日本"); got != 2*unknownWidth {
		t.Errorf("a CJK text is %d px, want %d", got, 2*unknownWidth)
	}
	if got := Width("a\tb"); got != Width("a")+Width("b") {
		t.Errorf("a control character has a width: %d", got)
	}
}

func TestTruncate(t *testing.T) {
	if got := Truncate("Hello, world!", 103, "..."); got != "Hello, world!" {
		t.Errorf("a line that fits is cut: %q", got)
	}
	got := Truncate("Hello, world!", 50, "...")
	if got != "Hell..." {
		t.Errorf("Truncate = %q, want Hell...", got)
	}
	// the longest start that fits
	if Width("Hello...") <= 50 {
		t.Errorf("Hello... fits, Truncate should have kept the o")
	}
	cyrillic := Truncate("Дискретная математика", 120, "…")
	if Width(cyrillic) > 120 || !strings.HasSuffix(cyrillic, "…") || !utf8.ValidString(cyrillic) {
		t.Errorf("a Cyrillic line cut to %q (%d px)", cyrillic, Width(cyrillic))
	}
	if got := Truncate("Дискретная математика", 5, "…"); got != "…" {
		t.Errorf("no room: %q", got)
	}
}
