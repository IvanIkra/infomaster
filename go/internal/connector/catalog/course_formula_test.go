package catalog_test

// The course formula tools (D119): set, read, link, remove, each undone from the journal.

import (
	"strings"
	"testing"

	"github.com/IvanIkra/infomaster/go/internal/processing/calc"
	"github.com/IvanIkra/infomaster/go/internal/processing/grades"
	"github.com/IvanIkra/infomaster/go/internal/pyjson"
)

func TestCourseFormulaTools(t *testing.T) {
	f := setup(t)
	f.services.Grades = grades.New(f.store, f.settings, nil)
	f.register()
	const sid = "1AbCdEfGhIjKlMnOpQrStUvWxYz0000000001"
	must(f.settings.Set("grades_sheets", []any{
		map[string]any{"url": "https://docs.google.com/spreadsheets/d/" + sid, "label": "Alg"}}))
	graded := pyjson.Float(1)
	noErr(t, f.store.PutJSON(grades.ViewKey+sid, calc.View{Course: "Alg", Tabs: []calc.ViewTab{{Tab: "T", OwnRow: 3,
		NameCol: "A", Columns: []calc.Column{{Column: "B", Header: "Test", Value: "4"}, {Column: "C", Header: "Exam",
			Value: "9"}},
		Works: []calc.Work{{Column: "B", Label: "Test", Max: 10, Header: "Test", Graded: &graded}}}}}))

	formulas := func() int { return len(must(f.settings.CourseFormulas())) }
	equal(t, f.data("get_course_formula", map[string]any{"course": "Alg"})["formula"], nil)

	part := func(name string, cell ...string) map[string]any {
		p := map[string]any{"name": name}
		if len(cell) > 0 {
			p["sheet_id"], p["tab"], p["column"] = sid, "T", cell[0]
		}
		return p
	}
	component := func(name string, weight float64, parts ...any) map[string]any {
		return map[string]any{"name": name, "weight": weight, "parts": parts}
	}
	args := map[string]any{"course": "Alg", "components": []any{
		component("Test", 0.5, part("Test", "b")), component("Exam", 0.5, part("Exam"))}}
	set := f.data("set_course_formula", args)
	equal(t, set["now"], 2.0)
	equal(t, set["best"], 7.0)
	equal(t, set["weights_sum"], 1.0)
	equal(t, formulas(), 1)

	linked := f.data("link_course_formula", map[string]any{"course": "Alg", "part": "Exam", "sheet_id": sid,
		"tab": "T", "column": "C"})
	equal(t, linked["now"], 6.5)
	equal(t, must(f.settings.CourseFormulas())["Alg"].Components[1].Parts[0].Header, "Exam")
	f.undoLast()
	equal(t, must(f.settings.CourseFormulas())["Alg"].Components[1].Parts[0].Linked(), false)

	// refusals change nothing
	for _, c := range []struct {
		parts []any
		want  string
	}{
		{[]any{part("x", "Z")}, "no column Z"},
		{[]any{map[string]any{"name": "x", "sheet_id": "other", "tab": "T", "column": "B"}}, "not a gradebook"},
		{[]any{map[string]any{"name": "x", "tab": "T"}}, "together"},
		{[]any{part("x"), part("x")}, "name of its own"},
	} {
		got := f.refused("set_course_formula", map[string]any{"course": "Alg",
			"components": []any{component("x", 1, c.parts...)}})
		check(t, strings.Contains(got, c.want), "refusal %q lacks %q", got, c.want)
	}
	check(t, strings.Contains(f.refused("link_course_formula", map[string]any{"course": "Alg", "part": "No"}),
		"no part"), "unknown part")
	equal(t, len(must(f.settings.CourseFormulas())["Alg"].Components), 2)

	f.data("set_course_formula", map[string]any{"course": "Alg", "components": []any{}})
	equal(t, formulas(), 0)
	f.undoLast() // the formula is back
	equal(t, formulas(), 1)

	digits := f.data("set_course_formula", map[string]any{"course": "Alg", "round": 0, "components": []any{
		component("Test", 1, part("Test", "B"))}})
	equal(t, digits["now"], 4.0)
	f.undoLast() // the one before it
	equal(t, len(must(f.settings.CourseFormulas())["Alg"].Components), 2)
	equal(t, must(f.settings.CourseFormulas())["Alg"].Round == nil, true)
}
