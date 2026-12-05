package evenhub

import (
	"fmt"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/IvanIkra/infomaster/go/internal/processing/todo"
)

var today = todo.Date(2026, 12, 7) // a Monday

func str(s string) *string { return &s }

func deadline(course, title string, days int) todo.Deadline {
	d := todo.Deadline{Title: title, Due: today.AddDate(0, 0, days), Category: "study", Source: "hseapp"}
	if course != "" {
		d.Course = str(course)
	}
	return d
}

func courseOf(d todo.Deadline) string {
	if d.Course != nil {
		return *d.Course
	}
	return ""
}

// check is what a container takes: its bytes, its lines and every line's pixels.
func check(t *testing.T, name, body string, width int) {
	t.Helper()
	if len(body) > MaxBytes {
		t.Errorf("%s: %d bytes of %d", name, len(body), MaxBytes)
	}
	lines := strings.Split(body, "\n")
	if len(lines) > BodyLines {
		t.Errorf("%s: %d lines of %d", name, len(lines), BodyLines)
	}
	for _, line := range lines {
		if w := Width(line); w > width-Margin {
			t.Errorf("%s: %q is %d px of %d", name, line, w, width-Margin)
		}
	}
	if !utf8.ValidString(body) {
		t.Errorf("%s: not UTF-8", name)
	}
}

func TestItemsOrder(t *testing.T) {
	// the list as the screen has it: ahead by date, then the overdue ones, the newest first
	shown := []todo.Deadline{deadline("Линал", "ДЗ 3", 0), deadline("Алгоритмы", "Контрольная", 1),
		deadline("Линал", "ДЗ 2", -1), deadline("Алгоритмы", "ДЗ 1", -3)}
	items := Items(shown, today, "ru", courseOf)
	var titles []string
	for _, item := range items {
		titles = append(titles, item.Title)
	}
	if got := strings.Join(titles, "|"); got != "ДЗ 1|ДЗ 2|ДЗ 3|Контрольная" {
		t.Errorf("order: %s", got)
	}
	if !items[0].Overdue || !items[1].Overdue || items[2].Overdue {
		t.Errorf("overdue: %+v", items)
	}
	for i, want := range []string{"пт 04.12", "вс 06.12", "сегодня", "завтра"} {
		if items[i].DueText != want {
			t.Errorf("due_text %d = %q, want %q", i, items[i].DueText, want)
		}
	}
	if items[2].Due != "2026-12-07" || items[2].ID == "" || items[2].Course != "Линал" || items[2].Link != "" {
		t.Errorf("fields: %+v", items[2])
	}
	if en := Items(shown[:1], today, "en", courseOf); en[0].DueText != "today" {
		t.Errorf("English: %q", en[0].DueText)
	}
}

func TestItemsLinkTitleAndCap(t *testing.T) {
	d := deadline("Линал", "ДЗ\n3\t(срочно)", 2)
	d.Submit = str("https://example.org/hand-in")
	item := Items([]todo.Deadline{d}, today, "ru", courseOf)[0]
	if item.Link != "https://example.org/hand-in" || item.Title != "ДЗ 3 (срочно)" {
		t.Errorf("%+v", item)
	}
	var many []todo.Deadline
	for i := 0; i < MaxItems+10; i++ {
		many = append(many, deadline("Линал", fmt.Sprintf("ДЗ %d", i), 1))
	}
	if got := len(Items(many, today, "ru", courseOf)); got != MaxItems {
		t.Errorf("%d items", got)
	}
}

func TestBuildShort(t *testing.T) {
	items := Items([]todo.Deadline{deadline("Линал", "ДЗ 3", 2), deadline("Алгоритмы", "Контрольная", -1)}, today, "ru",
		courseOf)
	w := Build(items, time.Date(2026, 12, 7, 11, 5, 0, 0, time.UTC), "ru") // 14:05 in Moscow
	if w.CardHead != "Сроки · 2 · ! 1" || w.ExpHead != "Сроки · 2 · ! 1 · 14:05" {
		t.Errorf("heads: %q %q", w.CardHead, w.ExpHead)
	}
	want := "! Алгоритмы · Контрольная — вс 06.12\nЛинал · ДЗ 3 — ср 09.12"
	// the card is 320 px: the title is cut, the date is not
	if w.CardBody != "! Алгоритмы · Контро… — вс 06.12\nЛинал · ДЗ 3 — ср 09.12" {
		t.Errorf("card body %q", w.CardBody)
	}
	if w.ExpBody != want {
		t.Errorf("expanded body %q", w.ExpBody)
	}
}

func TestBuildEmpty(t *testing.T) {
	w := Build(nil, time.Now(), "ru")
	if w != (Widget{"Сроки", "Сроков нет", "Сроки", "Сроков нет"}) {
		t.Errorf("%+v", w)
	}
	if en := Build(nil, time.Now(), "en"); en.CardBody != "No deadlines" {
		t.Errorf("%+v", en)
	}
}

func TestBuildCutsToPixelsAndBytes(t *testing.T) {
	var shown []todo.Deadline
	for i := 0; i < 12; i++ {
		shown = append(shown, deadline("Дискретная математика", fmt.Sprintf("Домашнее задание номер %d по комбинаторике", i), i+1))
	}
	items := Items(shown, today, "ru", courseOf)
	w := Build(items, time.Now(), "ru")
	check(t, "card", w.CardBody, CardWidth)
	check(t, "expanded", w.ExpBody, ExpandedWidth)
	for _, head := range []string{w.CardHead} {
		if Width(head) > CardWidth-Margin {
			t.Errorf("head %q", head)
		}
	}
	if Width(w.ExpHead) > ExpandedWidth-Margin {
		t.Errorf("head %q", w.ExpHead)
	}
	// Cyrillic is two bytes a letter: the 512 bytes run out before the 8 lines do, and the last line says what is left
	for name, body := range map[string]string{"card": w.CardBody, "expanded": w.ExpBody} {
		lines := strings.Split(body, "\n")
		last := lines[len(lines)-1]
		if !strings.HasPrefix(last, "… ещё ") {
			t.Errorf("%s: no tail: %q", name, last)
		}
		var more int
		fmt.Sscanf(strings.TrimPrefix(last, "… ещё "), "%d", &more)
		if more != 12-(len(lines)-1) {
			t.Errorf("%s: the tail says %d, %d lines of 12 are shown", name, more, len(lines)-1)
		}
	}
	if !strings.Contains(w.ExpBody, "— ") || !strings.Contains(w.CardBody, " — ") {
		t.Errorf("the date is cut away: %q", w.CardBody)
	}
}

func TestBuildKeepsTheDate(t *testing.T) {
	items := Items([]todo.Deadline{deadline("Дискретная математика", strings.Repeat("очень длинное название ", 5), 2)},
		today, "ru", courseOf)
	w := Build(items, time.Now(), "ru")
	if !strings.HasSuffix(w.CardBody, "… — ср 09.12") {
		t.Errorf("%q", w.CardBody)
	}
	check(t, "card", w.CardBody, CardWidth)
}

func TestBuildEnglishAndNoCourse(t *testing.T) {
	items := Items([]todo.Deadline{deadline("", "Essay", 1)}, today, "en", courseOf)
	w := Build(items, time.Now(), "en")
	if w.CardBody != "Essay — tomorrow" || !strings.HasPrefix(w.CardHead, "Deadlines · 1") {
		t.Errorf("%+v", w)
	}
}
