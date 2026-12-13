// Package coursegrade is a course's grade over all of its gradebooks (D119), by the formula the owner gave it: a
// weighted sum of components, each the mean of cells of the own row (of any of the course's sheets) or of works no
// sheet has yet.
//
// The cells are read with their own gradebooks (the sheet's shown value, the owner's correction over it, the best
// that the works not graded yet allow), put on 0-10, and laid into a one-tab gradebook of their own whose one formula
// is the course's. So the calculator of a sheet (processing/calc) also works over the course: its targets, inputs and
// «how much is needed».
package coursegrade

import (
	"slices"
	"sort"
	"strconv"
	"strings"

	collector "github.com/IvanIkra/infomaster/go/internal/collectors/grades"
	"github.com/IvanIkra/infomaster/go/internal/processing/calc"
	fx "github.com/IvanIkra/infomaster/go/internal/processing/formulas"
	"github.com/IvanIkra/infomaster/go/internal/processing/grades"
	"github.com/IvanIkra/infomaster/go/internal/processing/schedule"
	"github.com/IvanIkra/infomaster/go/internal/processing/subjects"
	"github.com/IvanIkra/infomaster/go/internal/pyjson"
	"github.com/IvanIkra/infomaster/go/internal/pytext"
	"github.com/IvanIkra/infomaster/go/internal/settings"
)

// Why a linked part cannot be read; it counts as not graded then.
const (
	BrokenSheet  = "sheet"  // the gradebook is not configured, or not read yet
	BrokenTab    = "tab"    // it has no such tab
	BrokenColumn = "column" // the tab has no such column
	BrokenValue  = "value"  // the cell holds no number
)

// Source is where a course's formula reads.
type Source struct {
	Grades   *grades.Grades
	Schedule *schedule.Schedule
}

// Book is a gradebook of a course.
type Book struct {
	settings.GradeSheet
	ID string
}

// Key is the course key of a name: its abbreviation, or the name until the dictionary has one; "" for none.
func (s Source) Key(name string) (string, error) {
	if name == "" || subjects.Clean(name) == "" {
		return "", nil
	}
	abbr, err := s.Schedule.Subjects.Abbr(name)
	if err != nil || abbr != "" {
		return abbr, err
	}
	return subjects.Clean(name), nil
}

// Names are the names the timetable calls a course by.
func (s Source) Names(key string) ([]string, error) {
	classes, err := s.Schedule.Ruz.Classes("", "9999")
	if err != nil {
		return nil, err
	}
	set := map[string]bool{}
	for _, item := range classes {
		found, err := s.Key(item.Subject)
		if err != nil {
			return nil, err
		}
		if found == key {
			set[item.Subject] = true
		}
	}
	out := make([]string, 0, len(set))
	for name := range set {
		out = append(out, name)
	}
	sort.Strings(out)
	return out, nil
}

// Books are the gradebooks of a course: by the course their view names, their label, or a name of the course.
func (s Source) Books(key string, names []string) ([]Book, error) {
	found := []Book{}
	if s.Grades == nil {
		return found, nil
	}
	sheets, err := s.Grades.Settings.GradeSheets()
	if err != nil {
		return nil, err
	}
	for _, sheet := range sheets {
		sid, err := collector.SheetID(sheet.URL)
		if err != nil {
			continue
		}
		view, err := s.Grades.View(sid)
		if err != nil {
			return nil, err
		}
		course := view.Course
		if course == "" {
			course = sheet.Label
		}
		key2, err := s.Key(course)
		if err != nil {
			return nil, err
		}
		match := key2 == key && key2 != ""
		for _, name := range names {
			if match {
				break
			}
			if match, err = s.Schedule.SameCourse(course, name); err != nil {
				return nil, err
			}
		}
		if !match && pytext.Casefold(subjects.Clean(sheet.Label)) == pytext.Casefold(key) {
			match = true
		}
		if match {
			found = append(found, Book{sheet, sid})
		}
	}
	return found, nil
}

// Part is a part of a component as counted now, on 0-10.
type Part struct {
	Name    string
	SheetID string // "" for a part not linked yet
	Tab     string
	Column  string
	Book    string // the gradebook's name
	Value   float64
	Best    float64 // with everything not graded yet at its maximum
	Pending bool    // counts 0 now
	Broken  string  // why a linked part cannot be read (Broken*)
}

// Component is a term of the formula as counted now.
type Component struct {
	Name    string
	Weight  float64
	Value   float64 // the mean of its parts
	Best    float64
	Brings  float64 // Weight times Value
	Pending bool    // every part is
	Parts   []Part
}

// Result is a course's grade by its formula.
type Result struct {
	Value      any // nil or a pyjson.Float, rounded as the formula says
	Best       any // nil when nothing waits
	How        string
	Components []Component
	// Sheet is the formula as a gradebook of its own, for the calculator; Target is its formula cell.
	Sheet  *calc.Book
	Target string
}

// Evaluate counts a course's formula. tab names the synthetic gradebook's one tab and its total, in the app's
// language.
func (s Source) Evaluate(f settings.CourseFormula, tab string) (*Result, error) {
	out := &Result{}
	read := &reader{source: s, books: map[string]*sheet{}}
	view := calc.ViewTab{Tab: tab, OwnRow: 1}
	var terms []string
	best := map[string]*float64{}
	at := 0
	for _, c := range f.Components {
		component := Component{Name: c.Name, Weight: c.Weight, Pending: true}
		var cells []string
		for _, p := range c.Parts {
			part, err := read.part(p)
			if err != nil {
				return nil, err
			}
			component.Parts = append(component.Parts, part)
			component.Value += part.Value / float64(len(c.Parts))
			component.Best += part.Best / float64(len(c.Parts))
			component.Pending = component.Pending && part.Pending

			col := fx.ColName(at)
			at++
			graded := pyjson.Float(1)
			if part.Pending {
				graded = 0
			}
			view.Columns = append(view.Columns, calc.Column{Column: col, Header: p.Name,
				Value: strconv.FormatFloat(part.Value, 'f', -1, 64)})
			view.Works = append(view.Works, calc.Work{Column: col, Label: p.Name, Max: 10, Header: p.Name,
				Graded: &graded})
			cells = append(cells, col+"1")
			if part.Best > part.Value {
				top := part.Best
				best[calc.CellID(tab, col)] = &top
			}
		}
		component.Brings = c.Weight * component.Value
		out.Components = append(out.Components, component)
		term := cells[0]
		if len(cells) > 1 {
			term = "AVERAGE(" + strings.Join(cells, ",") + ")"
		}
		terms = append(terms, strconv.FormatFloat(c.Weight, 'f', -1, 64)+"*"+term)
	}
	formula := strings.Join(terms, "+")
	if f.Round != nil {
		formula = "ROUND(" + formula + "," + strconv.Itoa(*f.Round) + ")"
	}
	total := fx.ColName(at)
	view.Columns = append(view.Columns, calc.Column{Column: total, Header: tab})
	view.Formulas = map[string]string{total: "=" + formula}
	out.Sheet = calc.NewBook(calc.View{Tabs: []calc.ViewTab{view}})
	out.Target = calc.CellID(tab, total)
	out.How = out.Sheet.Written(tab, total)
	out.Value = shown(out.Sheet.Value(tab, total, nil))
	if len(best) > 0 {
		out.Best = shown(out.Sheet.Value(tab, total, best))
	}
	return out, nil
}

// shown is a course's grade without the noise of adding shares up: 3.6, not 3.5999999999999996.
func shown(v fx.Value) any {
	if x, ok := v.(float64); ok {
		return pyjson.Float(fx.Round(x, 6))
	}
	return nil
}

// sheet is a gradebook read once for all the parts in it.
type sheet struct {
	name  string
	view  calc.View
	book  *calc.Book
	items map[string]grades.SheetItem
}

type reader struct {
	source Source
	books  map[string]*sheet // nil: not configured or not read
}

func (r *reader) sheet(sid string) (*sheet, error) {
	if found, ok := r.books[sid]; ok {
		return found, nil
	}
	configured, err := r.source.Grades.Settings.GradeSheets()
	if err != nil {
		return nil, err
	}
	var found *sheet
	for _, g := range configured {
		if id, err := collector.SheetID(g.URL); err != nil || id != sid {
			continue
		}
		view, err := r.source.Grades.View(sid)
		if err != nil {
			return nil, err
		}
		if len(view.Tabs) == 0 {
			break
		}
		items, err := r.source.Grades.Items(sid)
		if err != nil {
			return nil, err
		}
		name := g.Name
		if name == "" {
			name = g.Label
		}
		found = &sheet{name: name, view: view, book: calc.NewBook(view), items: map[string]grades.SheetItem{}}
		for _, item := range items {
			found.items[item.ID] = item
		}
		break
	}
	r.books[sid] = found
	return found, nil
}

// Column is the column a part reads now: its own, or, when the header there has changed and exactly one other column
// has the part's header, that one (the teacher added a column before it). "" when the tab has neither.
func Column(tab calc.ViewTab, column, header string) string {
	var at, same []string
	for _, c := range tab.Columns {
		if c.Column == column {
			at = append(at, c.Header)
		}
		if header != "" && c.Header == header {
			same = append(same, c.Column)
		}
	}
	if len(same) == 1 && !slices.Contains(at, header) {
		return same[0]
	}
	if len(at) > 0 {
		return column
	}
	if _, ok := tab.Formulas[column]; ok {
		return column
	}
	return ""
}

// part reads one part: what it counts now and at best.
func (r *reader) part(p settings.FormulaPart) (Part, error) {
	out := Part{Name: p.Name, SheetID: p.SheetID, Tab: p.Tab, Column: p.Column, Pending: true, Best: 10}
	if !p.Linked() {
		return out, nil
	}
	found, err := r.sheet(p.SheetID)
	if err != nil {
		return out, err
	}
	if found == nil {
		out.Broken = BrokenSheet
		return out, nil
	}
	out.Book = found.name
	i := slices.IndexFunc(found.view.Tabs, func(t calc.ViewTab) bool { return t.Tab == p.Tab })
	if i < 0 {
		out.Broken = BrokenTab
		return out, nil
	}
	tab := found.view.Tabs[i]
	col := Column(tab, p.Column, p.Header)
	if col == "" {
		out.Broken = BrokenColumn
		return out, nil
	}
	out.Column = col

	var work *calc.Work
	for j := range tab.Works {
		if tab.Works[j].Column == col {
			work = &tab.Works[j]
			break
		}
	}
	top := 10.0
	switch {
	case p.Max != nil:
		top = *p.Max
	case work != nil && work.Max > 0:
		top = float64(work.Max)
	}
	out.Best = 10

	if work != nil { // the owner's correction of a grade counts, as in the list of works
		if item, ok := found.items[p.SheetID+"|"+p.Tab+"|"+col+"|"+work.Header]; ok && item.Edited {
			out.Value, out.Best, out.Pending = float64(item.Value), float64(item.Value), false
			return out, nil
		}
	}
	raw := found.book.Tabs[p.Tab].Values[col]
	_, formula := tab.Formulas[col]
	if raw == nil && formula {
		raw = found.book.Value(p.Tab, col, nil)
	}
	value, isNumber := raw.(float64)
	if !isNumber {
		if text, isText := raw.(string); isText && strings.TrimSpace(text) != "" {
			out.Broken = BrokenValue
		}
		return out, nil
	}
	if value == 0 && notGraded(found.book, p.Tab, col, work, formula) {
		return out, nil
	}
	out.Value, out.Pending = value*10/top, false
	out.Best = out.Value
	// a formula over works not graded yet can still grow: the sheet's own best
	if formula {
		if bd := found.book.Breakdown(calc.CellID(p.Tab, col)); bd != nil {
			if x, ok := bd.Best.(pyjson.Float); ok {
				out.Best = max(out.Best, float64(x)*10/top)
			}
		}
	}
	return out, nil
}

// notGraded reports a zero no grade stands behind: a work most of the group has no points in yet, or a formula whose
// every input is one or is empty.
func notGraded(book *calc.Book, tab, col string, work *calc.Work, formula bool) bool {
	if work != nil {
		return work.Graded == nil || float64(*work.Graded) < calc.PendingShare
	}
	if !formula {
		return false
	}
	inputs := book.Inputs(calc.CellID(tab, col), nil)
	for _, in := range inputs {
		if !in.Pending && in.Value != nil {
			return false
		}
	}
	return len(inputs) > 0
}
