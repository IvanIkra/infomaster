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

// The widget's table (plugin 0.3.0, D107): in the head row an icon, a summary and the week ahead as bars; under a thin
// rule, a column of dates beside what is due (the card: title · course; expanded: the course and the title apart).
// The pictures' sizes are in art.go.
const (
	RowY                   = 56 // the table's first line: 56 + 8 lines of 28 = 280 of the 288
	WhenW                  = 108
	CardSumX, CardSumW     = 52, 196
	CardWhatX, CardWhatW   = 128, 208
	CardWeekX, ExpWeekX    = 254, 470 // the bars end where the table does: 336 and 552
	ExpSumX, ExpSumW       = 60, 380
	ExpCourseX, ExpCourseW = 140, 160
	ExpTitleX, ExpTitleW   = 308, 244
)

// The card with room (plugin 0.4.0, D109): under the head row, the next three deadlines, each a bright title over a dim
// line of when and the course, with a gap between them, as sparse as the Even app's own dashboard widgets. The
// expanded view keeps the table.
const (
	CardItems   = 3
	CardItemY   = 66 // the first title; 66 + 2×72 + 56 = 266 of the 288
	CardItemGap = 72 // from a title to the next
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

// Widget is the answer of /evenhub/widget: what every container of the two views shows. The first four are the layout
// of plugins up to 0.2.0 (a head and a body of lines), kept while such a build may be installed; the rest are the table.
type Widget struct {
	CardHead string `json:"card_head"`
	CardBody string `json:"card_body"`
	ExpHead  string `json:"exp_head"`
	ExpBody  string `json:"exp_body"`

	Sum    string `json:"sum"`     // the card's head: "12 open · 1 overdue"
	ExpSum string `json:"exp_sum"` // the same and the time of the update
	When   string `json:"when"`    // the dates column, both views
	What   string `json:"what"`    // the card's "title · course" column
	Course string `json:"course"`  // the expanded view's courses
	Titles string `json:"titles"`  // and titles
	Icon   string `json:"icon"`    // a PNG, base64
	Week   string `json:"week"`    // a PNG, base64

	// The card of 0.4.0: three deadlines, a title (t) over a line of when and the course (m) each.
	T1 string `json:"t1"`
	M1 string `json:"m1"`
	T2 string `json:"t2"`
	M2 string `json:"m2"`
	T3 string `json:"t3"`
	M3 string `json:"m3"`
}

// card fills the card's three deadlines: the title, and under it when ("overdue · " first for one past its date) and
// the course.
func (wd *Widget) card(items []Item, w words) {
	cut := func(text string) string { return Truncate(text, CardWidth-Margin, "…") }
	titles := []*string{&wd.T1, &wd.T2, &wd.T3}
	metas := []*string{&wd.M1, &wd.M2, &wd.M3}
	for i, item := range items[:min(len(items), CardItems)] {
		meta := item.DueText
		if item.Overdue {
			meta = w.overdue + " · " + meta
		}
		if item.Course != "" {
			meta += " · " + item.Course
		}
		*titles[i], *metas[i] = cut(item.Title), cut(meta)
	}
}

type words struct {
	deadlines, none, today, tomorrow, more string
	open, overdue                          string
	weekdays                               [7]string
	// the plugin's sections (sections.go)
	yesterday, mail, noLogin, noAnswer, gone string
}

var dictionary = map[string]words{
	"ru": {deadlines: "Сроки", none: "Сроков нет", today: "сегодня", tomorrow: "завтра", more: "ещё",
		open: "открыто", overdue: "просрочено",
		weekdays: [7]string{"пн", "вт", "ср", "чт", "пт", "сб", "вс"}, yesterday: "вчера", mail: "почта",
		noLogin: "Войдите в HSE App X в «Машине» веб-приложения", noAnswer: "HSE App X не отвечает: попробуйте ещё раз",
		gone: "Этого срока уже нет в списке"},
	"en": {deadlines: "Deadlines", none: "No deadlines", today: "today", tomorrow: "tomorrow", more: "more",
		open: "open", overdue: "overdue",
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

// table is the widget's columns, row by row: as many rows as the lines take and every column's bytes, and when some
// are left out a last row that says how many more, in the columns of moreIn. The views share the dates column, so all
// the columns are cut together.
func table(items []Item, w words, moreIn []bool, cols ...func(Item) string) []string {
	for shown := min(len(items), BodyLines); shown >= 0; shown-- {
		left := len(items) - shown
		if shown+min(left, 1) > BodyLines {
			continue
		}
		out := make([]string, len(cols))
		fits := true
		for c, col := range cols {
			rows := make([]string, 0, shown+1)
			for _, item := range items[:shown] {
				rows = append(rows, col(item))
			}
			if left > 0 {
				more := ""
				if moreIn[c] {
					more = "… " + w.more + " " + strconv.Itoa(left)
				}
				rows = append(rows, more)
			}
			out[c] = strings.Join(rows, "\n")
			fits = fits && len(out[c]) <= MaxBytes
		}
		if fits {
			return out
		}
	}
	return make([]string, len(cols))
}

// week counts the deadlines due on each of the 7 days from today (the overdue ones are not in it).
func week(items []Item, now time.Time) [7]int {
	var counts [7]int
	local := now.In(clock.TZ)
	today := time.Date(local.Year(), local.Month(), local.Day(), 0, 0, 0, 0, clock.TZ)
	for _, item := range items {
		due, err := time.ParseInLocation("2006-01-02", item.Due, clock.TZ)
		if err != nil || item.Overdue {
			continue
		}
		if day := int(due.Sub(today).Hours() / 24); day >= 0 && day < 7 {
			counts[day]++
		}
	}
	return counts
}

// Build is the widget's answer for the deadlines: items in Items' order, now the moment of the update.
func Build(items []Item, now time.Time, lang string) Widget {
	w := wordsOf(lang)
	icon, bars := CalendarIcon(), Week(week(items, now))
	stamp := now.In(clock.TZ).Format("15:04")
	if len(items) == 0 {
		// the card's head says there are none; its rows stay empty
		return Widget{CardHead: w.deadlines, CardBody: w.none, ExpHead: w.deadlines, ExpBody: w.none,
			Sum: w.none, ExpSum: Truncate(w.none+" · "+stamp, ExpSumW-Margin, "…"), Icon: icon, Week: bars}
	}
	overdue := 0
	for _, item := range items {
		if item.Overdue {
			overdue++
		}
	}
	head := w.deadlines + " · " + strconv.Itoa(len(items))
	sum := strconv.Itoa(len(items)) + " " + w.open
	if overdue > 0 {
		head += " · ! " + strconv.Itoa(overdue)
		sum += " · " + strconv.Itoa(overdue) + " " + w.overdue
	}
	body := func(width int) string {
		lines := make([]string, len(items))
		for i, item := range items {
			lines[i] = line(item, width)
		}
		return fit(lines, w)
	}
	cut := func(text string, width int) string { return Truncate(text, width-Margin, "…") }
	cols := table(items, w, []bool{false, true, true, false},
		func(it Item) string {
			if it.Overdue {
				return cut("! "+it.DueText, WhenW)
			}
			return cut(it.DueText, WhenW)
		},
		// the card's column is narrow: the title first, so what is cut is the course
		func(it Item) string {
			if it.Course == "" {
				return cut(it.Title, CardWhatW)
			}
			return cut(it.Title+" · "+it.Course, CardWhatW)
		},
		func(it Item) string { return cut(it.Course, ExpCourseW) },
		func(it Item) string { return cut(it.Title, ExpTitleW) },
	)
	out := Widget{
		CardHead: Truncate(head, CardWidth-Margin, "…"), CardBody: body(CardWidth),
		ExpHead: Truncate(head+" · "+stamp, ExpandedWidth-Margin, "…"), ExpBody: body(ExpandedWidth),
		Sum: cut(sum, CardSumW), ExpSum: cut(sum+" · "+stamp, ExpSumW),
		When: cols[0], What: cols[1], Course: cols[2], Titles: cols[3], Icon: icon, Week: bars,
	}
	out.card(items, w)
	return out
}
