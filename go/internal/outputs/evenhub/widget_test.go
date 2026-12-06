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
	if w.CardHead != "Сроки" || w.CardBody != "Сроков нет" || w.ExpHead != "Сроки" || w.ExpBody != "Сроков нет" ||
		w.Sum != "Сроков нет" || w.When != "" || w.What != "" || w.Icon == "" || w.Week == "" || w.T1 != "" || w.M1 != "" {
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

// The table: every column as many lines as the others (the dates column is shared by the two views), each line within
// its column, each column within the bytes, the last line saying how many more.
func TestBuildTable(t *testing.T) {
	var shown []todo.Deadline
	for i := 0; i < 12; i++ {
		shown = append(shown, deadline("Дискретная математика", fmt.Sprintf("Домашнее задание номер %d по комбинаторике", i), i-1))
	}
	items := Items(shown, today, "ru", courseOf)
	w := Build(items, time.Date(2026, 12, 7, 11, 5, 0, 0, time.UTC), "ru")
	cols := map[string]struct {
		text  string
		width int
	}{"when": {w.When, WhenW}, "what": {w.What, CardWhatW}, "course": {w.Course, ExpCourseW}, "titles": {w.Titles, ExpTitleW}}
	lines := -1
	for name, col := range cols {
		check(t, name, col.text, col.width)
		n := len(strings.Split(col.text, "\n"))
		if lines >= 0 && n != lines {
			t.Errorf("%s: %d lines, another column %d", name, n, lines)
		}
		lines = n
	}
	when := strings.Split(w.When, "\n")
	if when[0] != "! вс 06.12" || when[1] != "сегодня" || when[2] != "завтра" {
		t.Errorf("dates %q", when[:3])
	}
	what := strings.Split(w.What, "\n")
	if last := what[len(what)-1]; last != fmt.Sprintf("… ещё %d", 12-(len(what)-1)) || when[len(when)-1] != "" {
		t.Errorf("tail %q, date beside it %q", last, when[len(when)-1])
	}
	if w.Sum != "12 открыто · 1 просро…" && Width(w.Sum) > CardSumW-Margin {
		t.Errorf("sum %q", w.Sum)
	}
	if !strings.HasSuffix(w.ExpSum, " · 14:05") {
		t.Errorf("expanded sum %q", w.ExpSum)
	}
}

func TestBuildEnglishTable(t *testing.T) {
	items := Items([]todo.Deadline{deadline("Linear Algebra", "Problem set 3", 0), deadline("", "Essay", 1),
		deadline("Calculus", "Worksheet 6", -2)}, today, "en", courseOf)
	w := Build(items, time.Date(2026, 12, 7, 11, 5, 0, 0, time.UTC), "en")
	if w.Sum != "3 open · 1 overdue" || w.ExpSum != "3 open · 1 overdue · 14:05" {
		t.Errorf("sums %q %q", w.Sum, w.ExpSum)
	}
	// the card's column is 208 px: the title first, the course cut; the expanded view has room for both
	if w.When != "! Sat 05.12\ntoday\ntomorrow" || w.What != "Worksheet 6 · Calculus\nProblem set 3 · Linear…\nEssay" ||
		w.Course != "Calculus\nLinear Algebra\n" || w.Titles != "Worksheet 6\nProblem set 3\nEssay" {
		t.Errorf("when %q what %q course %q titles %q", w.When, w.What, w.Course, w.Titles)
	}
}

// The card of 0.4.0: three deadlines at most, the title bright over when and the course, each within the card.
func TestBuildCard(t *testing.T) {
	items := Items([]todo.Deadline{deadline("Linear Algebra", "Problem set 3", 0), deadline("", "Essay", 1),
		deadline("Calculus", "Worksheet 6", -2), deadline("Physics", "Lab report", 3)}, today, "en", courseOf)
	w := Build(items, time.Date(2026, 12, 7, 11, 5, 0, 0, time.UTC), "en")
	got := [][2]string{{w.T1, w.M1}, {w.T2, w.M2}, {w.T3, w.M3}}
	want := [][2]string{{"Worksheet 6", "overdue · Sat 05.12 · Calculus"}, {"Problem set 3", "today · Linear Algebra"},
		{"Essay", "tomorrow"}}
	if fmt.Sprint(got) != fmt.Sprint(want) {
		t.Errorf("card %q", got)
	}
	if w.Sum != "4 open · 1 overdue" {
		t.Errorf("sum %q", w.Sum)
	}
	var long []todo.Deadline
	for i := 0; i < 5; i++ {
		long = append(long, deadline("Дискретная математика и математическая логика",
			fmt.Sprintf("Домашнее задание номер %d по комбинаторике и теории графов", i), i))
	}
	w = Build(Items(long, today, "ru", courseOf), time.Now(), "ru")
	for _, text := range []string{w.T1, w.M1, w.T2, w.M2, w.T3, w.M3} {
		check(t, "card row", text, CardWidth)
		if text == "" || strings.Contains(text, "\n") || !strings.HasSuffix(text, "…") {
			t.Errorf("row %q", text)
		}
	}
}

func TestWeek(t *testing.T) {
	items := Items([]todo.Deadline{deadline("", "a", 0), deadline("", "b", 0), deadline("", "c", 3), deadline("", "d", 7),
		deadline("", "e", -1)}, today, "en", courseOf)
	if got := week(items, time.Date(2026, 12, 7, 11, 5, 0, 0, time.UTC)); got != [7]int{2, 0, 0, 1, 0, 0, 0} {
		t.Errorf("%v", got)
	}
	// late at night in UTC is already the next day in Moscow
	if got := week(items, time.Date(2026, 12, 6, 22, 0, 0, 0, time.UTC)); got != [7]int{2, 0, 0, 1, 0, 0, 0} {
		t.Errorf("Moscow's day: %v", got)
	}
}
