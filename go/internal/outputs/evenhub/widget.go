package evenhub

// What the glasses' dashboard shows (D97): the strings of the widget, cut to the pixel, and the full list for the
// plugin's screen.
//
// The widget has no logic of its own: the Even app GETs a URL on a timer and binds fields of the answer to its text
// containers. So the server writes the very lines. A container takes 512 bytes at most, and in Cyrillic (two bytes a
// letter) that, not the width, is what runs out first; a line is cut to the pixel, whole lines are dropped to the
// bytes and the lines' number, and the end says how many more there are.

import (
	"strconv"
	"strings"
	"time"

	"github.com/IvanIkra/infomaster/go/internal/clock"
	"github.com/IvanIkra/infomaster/go/internal/processing/todo"
)

// The containers of the widget's two views, in px: the plugin's layout.json (stage 21.2) must use exactly these. A
// view has a head, one line, and a body under it.
const (
	LineHeight = 28 // the widget's line (font size 20)
	MaxBytes   = 512
	// Margin is what a line is cut short of its container's width: the table is the firmware's, a measure of a font
	// we have never seen drawn, and a line that runs over wraps into the next one.
	Margin = 6

	CardX, ExpandedX         = 16, 24
	HeadY, BodyY             = 16, 44
	CardWidth, ExpandedWidth = 320, 528
	HeadHeight               = LineHeight
	BodyHeight               = 8 * LineHeight // 8 lines: 44 + 224 = 268 of the 288
	BodyLines                = BodyHeight / LineHeight
)

// MaxItems is the most deadlines of the plugin's list.
const MaxItems = 50

// Item is a deadline of the plugin's list.
type Item struct {
	ID      string `json:"id"`
	Course  string `json:"course"`
	Title   string `json:"title"`
	Due     string `json:"due"` // YYYY-MM-DD
	DueText string `json:"due_text"`
	Overdue bool   `json:"overdue"`
	Source  string `json:"source"`
	Link    string `json:"link"` // where the work is handed in; "" for none
}

// Widget is the answer of /evenhub/widget: the views' heads and bodies, as the text they show.
type Widget struct {
	CardHead string `json:"card_head"`
	CardBody string `json:"card_body"`
	ExpHead  string `json:"exp_head"`
	ExpBody  string `json:"exp_body"`
}

type words struct {
	deadlines, none, today, tomorrow, more string
	weekdays                               [7]string
	// the plugin's sections (sections.go)
	yesterday, mail, noLogin, noAnswer, gone string
}

var dictionary = map[string]words{
	"ru": {deadlines: "Сроки", none: "Сроков нет", today: "сегодня", tomorrow: "завтра", more: "ещё",
		weekdays: [7]string{"пн", "вт", "ср", "чт", "пт", "сб", "вс"}, yesterday: "вчера", mail: "почта",
		noLogin: "Войдите в HSE App X в «Машине» веб-приложения", noAnswer: "HSE App X не отвечает: попробуйте ещё раз",
		gone: "Этого срока уже нет в списке"},
	"en": {deadlines: "Deadlines", none: "No deadlines", today: "today", tomorrow: "tomorrow", more: "more",
		weekdays: [7]string{"Mon", "Tue", "Wed", "Thu", "Fri", "Sat", "Sun"}, yesterday: "yesterday", mail: "mail",
		noLogin: "Log in to HSE App X in the web app's «Machine»", noAnswer: "HSE App X is not answering: try again",
		gone: "This deadline is off the list already"},
}

func wordsOf(lang string) words {
	if w, ok := dictionary[lang]; ok {
		return w
	}
	return dictionary["en"]
}

// dueText is a date as the glasses say it: today, tomorrow, else the weekday and "dd.mm".
func dueText(due, today time.Time, w words) string {
	switch due.Sub(today) {
	case 0:
		return w.today
	case 24 * time.Hour:
		return w.tomorrow
	}
	return w.weekdays[(int(due.Weekday())+6)%7] + " " + due.Format("02.01")
}

// squeeze is text on one line: a line break or a tab in a title would break the widget's lines.
func squeeze(text string) string { return strings.Join(strings.Fields(text), " ") }

// Items are the deadlines as the plugin's screen lists them, in the widget's order: the overdue ones first, the
// oldest first, then the others by their date (deadlines in screen order come in).
func Items(shown []todo.Deadline, today time.Time, lang string, course func(todo.Deadline) string) []Item {
	w := wordsOf(lang)
	var overdue, ahead []Item
	for _, d := range shown {
		item := Item{ID: todo.UID(d), Course: squeeze(course(d)), Title: squeeze(d.Title), Due: todo.DueText(d.Due),
			DueText: dueText(d.Due, today, w), Overdue: d.Due.Before(today), Source: d.Source}
		if d.Submit != nil {
			item.Link = *d.Submit
		}
		if item.Overdue {
			overdue = append(overdue, item)
		} else {
			ahead = append(ahead, item)
		}
	}
	// the list comes upcoming first, then overdue the newest first: the overdue ones are turned round
	for i, j := 0, len(overdue)-1; i < j; i, j = i+1, j-1 {
		overdue[i], overdue[j] = overdue[j], overdue[i]
	}
	items := append(overdue, ahead...)
	if len(items) > MaxItems {
		items = items[:MaxItems]
	}
	return items
}

// line is one deadline in a container of width px: "! Course · Title — Wed 09.12", the start of it cut with an
// ellipsis, never the date.
func line(item Item, width int) string {
	prefix := ""
	if item.Overdue {
		prefix = "! "
	}
	tail := " — " + item.DueText
	head := item.Title
	if item.Course != "" {
		head = item.Course + " · " + item.Title
	}
	room := width - Margin - Width(prefix) - Width(tail)
	if room < Width("…")+Width("M") { // a date alone is wider than the line: it is the line
		return Truncate(prefix+item.DueText, width-Margin, "…")
	}
	return prefix + Truncate(head, room, "…") + tail
}

// fit is the lines joined for a body: as many as the container's lines and bytes take; when some are left out, the
// last line says how many more there are.
func fit(lines []string, w words) string {
	for shown := min(len(lines), BodyLines); shown >= 0; shown-- {
		chosen := lines[:shown]
		if shown < len(lines) {
			chosen = append(append([]string{}, chosen...), "… "+w.more+" "+strconv.Itoa(len(lines)-shown))
			if len(chosen) > BodyLines {
				continue
			}
		}
		if text := strings.Join(chosen, "\n"); len(text) <= MaxBytes {
			return text
		}
	}
	return ""
}

// Build is the widget's answer for the deadlines: items in Items' order, now the moment of the update.
func Build(items []Item, now time.Time, lang string) Widget {
	w := wordsOf(lang)
	if len(items) == 0 {
		return Widget{CardHead: w.deadlines, CardBody: w.none, ExpHead: w.deadlines, ExpBody: w.none}
	}
	overdue := 0
	for _, item := range items {
		if item.Overdue {
			overdue++
		}
	}
	head := w.deadlines + " · " + strconv.Itoa(len(items))
	if overdue > 0 {
		head += " · ! " + strconv.Itoa(overdue)
	}
	stamp := now.In(clock.TZ).Format("15:04")
	body := func(width int) string {
		lines := make([]string, len(items))
		for i, item := range items {
			lines[i] = line(item, width)
		}
		return fit(lines, w)
	}
	return Widget{
		CardHead: Truncate(head, CardWidth-Margin, "…"), CardBody: body(CardWidth),
		ExpHead: Truncate(head+" · "+stamp, ExpandedWidth-Margin, "…"), ExpBody: body(ExpandedWidth),
	}
}
