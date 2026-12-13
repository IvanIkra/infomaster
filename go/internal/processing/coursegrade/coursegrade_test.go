package coursegrade

import (
	"math"
	"path/filepath"
	"strconv"
	"testing"

	"github.com/IvanIkra/infomaster/go/internal/processing/calc"
	"github.com/IvanIkra/infomaster/go/internal/processing/grades"
	"github.com/IvanIkra/infomaster/go/internal/pyjson"
	"github.com/IvanIkra/infomaster/go/internal/settings"
	"github.com/IvanIkra/infomaster/go/internal/store"
)

const (
	seminars = "1AbCdEfGhIjKlMnOpQrStUvWxYz0000000001"
	tests    = "1AbCdEfGhIjKlMnOpQrStUvWxYz0000000002"
)

func noErr(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func work(column, header string, graded float64) calc.Work {
	g := pyjson.Float(graded)
	return calc.Work{Column: column, Label: header, Max: 10, Header: header, Graded: &g}
}

// The two made-up gradebooks of a course: weekly homework B..N with its total and grade (nine graded, four nobody has
// a grade in yet) and a problem set beside them; a test in the other.
func views() map[string]calc.View {
	hw := calc.ViewTab{Tab: "HW", OwnRow: 24, NameCol: "A", Formulas: map[string]string{
		"O": "=AVERAGE(B24:N24)", "P": "=ROUND(O24,0)"}}
	points := []float64{10, 10, 10, 10, 10, 2, 0, 0, 0, 0, 0, 0, 0} // 52 over 13: 4.0
	for i, column := range []string{"B", "C", "D", "E", "F", "G", "H", "I", "J", "K", "L", "M", "N"} {
		header, graded := "HW "+strconv.Itoa(i+1), 0.8
		if i >= 9 {
			graded = 0
		}
		hw.Columns = append(hw.Columns, calc.Column{Column: column, Header: header,
			Value: strconv.FormatFloat(points[i], 'f', -1, 64)})
		hw.Works = append(hw.Works, work(column, header, graded))
	}
	hw.Columns = append(hw.Columns, calc.Column{Column: "O", Header: "Points", Value: "4"},
		calc.Column{Column: "P", Header: "Grade", Value: "4"})
	set := calc.ViewTab{Tab: "Set 1", OwnRow: 22, NameCol: "B",
		Columns: []calc.Column{{Column: "S", Header: "Total / 10", Value: "7.428571429"}},
		Works:   []calc.Work{work("S", "Total / 10", 1)}}
	test := calc.ViewTab{Tab: "Test", OwnRow: 24, NameCol: "B",
		Columns: []calc.Column{{Column: "K", Header: "Sum", Value: "2.3"}, {Column: "L", Header: "Rounded", Value: "2"},
			{Column: "M", Header: "Next", Value: "0"}},
		Formulas: map[string]string{"L": "=MIN(ROUND(K24,0),10)"},
		Works:    []calc.Work{work("L", "Rounded", 0.9), work("M", "Next", 0)}}
	return map[string]calc.View{seminars: {Course: "Alg", Tabs: []calc.ViewTab{hw, set}},
		tests: {Course: "Alg", Tabs: []calc.ViewTab{test}}}
}

func source(t *testing.T) Source {
	s, err := store.Open(filepath.Join(t.TempDir(), "test.db"))
	noErr(t, err)
	t.Cleanup(func() { s.DB.Close() })
	set, err := settings.New(s)
	noErr(t, err)
	_, err = set.Set("grades_sheets", []any{
		map[string]any{"url": "https://docs.google.com/spreadsheets/d/" + seminars, "label": "Alg"},
		map[string]any{"url": "https://docs.google.com/spreadsheets/d/" + tests, "label": "Alg"}})
	noErr(t, err)
	for sid, view := range views() {
		noErr(t, s.PutJSON(grades.ViewKey+sid, view))
	}
	return Source{Grades: grades.New(s, set, nil)}
}

func cell(name, sheet, tab, column string) settings.FormulaPart {
	return settings.FormulaPart{Name: name, SheetID: sheet, Tab: tab, Column: column}
}

func algebra() settings.CourseFormula {
	return settings.CourseFormula{Components: []settings.FormulaComponent{
		{Name: "Test 1", Weight: 0.27, Parts: []settings.FormulaPart{cell("Test 1", tests, "Test", "L")}},
		{Name: "Sets", Weight: 0.12, Parts: []settings.FormulaPart{cell("Set 1", seminars, "Set 1", "S"),
			{Name: "Set 2"}}},
		{Name: "Seminars", Weight: 0.16, Parts: []settings.FormulaPart{cell("Seminars", seminars, "HW", "P")}},
		{Name: "Exam", Weight: 0.45, Parts: []settings.FormulaPart{{Name: "Exam"}}},
	}}
}

func number(t *testing.T, v any) float64 {
	t.Helper()
	x, ok := v.(pyjson.Float)
	if !ok {
		t.Fatalf("not a number: %#v", v)
	}
	return float64(x)
}

func near(a, b float64) bool { return math.Abs(a-b) < 0.005 }

func TestACourseFormulaOverTwoGradebooks(t *testing.T) {
	result, err := source(t).Evaluate(algebra(), "total")
	noErr(t, err)
	// 0.27·2 + 0.12·mean(7.43, 0) + 0.16·4 + 0.45·0
	if now := number(t, result.Value); !near(now, 1.63) {
		t.Fatalf("now %v", now)
	}
	// the rest at the maximum: the set, the exam and the four homeworks nobody has a grade in yet (P becomes 7)
	if best := number(t, result.Best); !near(best, 7.21) {
		t.Fatalf("best %v", best)
	}
	want := "0.27·Test 1 + 0.12·AVERAGE(Set 1; Set 2) + 0.16·Seminars + 0.45·Exam"
	if result.How != want {
		t.Fatalf("how %q", result.How)
	}
	sets := result.Components[1]
	if sets.Pending || !near(sets.Value, 3.71) || !near(sets.Brings, 0.45) || !sets.Parts[1].Pending {
		t.Fatalf("the sets: %+v", sets)
	}
	// the calculator: what the exam must be for a 4
	exam := calc.CellID("total", "E") // the fifth part
	need := result.Sheet.Solve(result.Target, exam, 4, nil).Need
	if need == nil || !near(float64(*need), 5.28) {
		t.Fatalf("need %v", need)
	}
}

func TestRounding(t *testing.T) {
	formula := algebra()
	digits := 0
	formula.Round = &digits
	result, err := source(t).Evaluate(formula, "total")
	noErr(t, err)
	if number(t, result.Value) != 2 || number(t, result.Best) != 7 {
		t.Fatalf("now %v, best %v", result.Value, result.Best)
	}
}

func TestWhatCountsAsNotGraded(t *testing.T) {
	s := source(t)
	twenty := 20.0
	for _, c := range []struct {
		name        string
		part        settings.FormulaPart
		value, best float64
		pending     bool
		broken      string
	}{
		{"a graded work", cell("x", tests, "Test", "L"), 2, 2, false, ""},
		{"out of more", settings.FormulaPart{Name: "x", SheetID: tests, Tab: "Test", Column: "L", Max: &twenty},
			1, 1, false, ""},
		{"a zero nobody has a grade behind", cell("x", tests, "Test", "M"), 0, 10, true, ""},
		{"a zero the group has grades behind", cell("x", seminars, "HW", "H"), 0, 0, false, ""},
		{"a zero in a column not graded yet", cell("x", seminars, "HW", "N"), 0, 10, true, ""},
		{"a total over works not graded yet", cell("x", seminars, "HW", "P"), 4, 7, false, ""},
		{"a placeholder", settings.FormulaPart{Name: "x"}, 0, 10, true, ""},
		{"a gone sheet", cell("x", "1AbCdEfGhIjKlMnOpQrStUvWxYz0000000009", "Test", "L"), 0, 10, true, BrokenSheet},
		{"a gone tab", cell("x", tests, "Exam", "L"), 0, 10, true, BrokenTab},
		{"a gone column", cell("x", tests, "Test", "Z"), 0, 10, true, BrokenColumn},
		{"a column that moved", settings.FormulaPart{Name: "x", SheetID: tests, Tab: "Test", Column: "J",
			Header: "Rounded"}, 2, 2, false, ""},
	} {
		formula := settings.CourseFormula{Components: []settings.FormulaComponent{{Name: "x", Weight: 1,
			Parts: []settings.FormulaPart{c.part}}}}
		result, err := s.Evaluate(formula, "total")
		noErr(t, err)
		got := result.Components[0].Parts[0]
		if !near(got.Value, c.value) || !near(got.Best, c.best) || got.Pending != c.pending || got.Broken != c.broken {
			t.Errorf("%s: %+v", c.name, got)
		}
	}
}

func TestACorrectedGradeCounts(t *testing.T) {
	s := source(t)
	title := "Tests"
	_, err := s.Grades.Record(tests, &title, []grades.Item{{Key: tests + "|Test|L|Rounded", Tab: "Test",
		Header: "Rounded", Label: "Test 1", Value: 2, Raw: 2, Max: 10}})
	noErr(t, err)
	_, err = s.Grades.ChangeGrade(tests+"|Test|L|Rounded", "Test 1", 6, "Alg")
	noErr(t, err)
	result, err := s.Evaluate(settings.CourseFormula{Components: []settings.FormulaComponent{{Name: "x", Weight: 1,
		Parts: []settings.FormulaPart{cell("x", tests, "Test", "L")}}}}, "total")
	noErr(t, err)
	if number(t, result.Value) != 6 || result.Best != nil {
		t.Fatalf("now %v, best %v", result.Value, result.Best)
	}
}
