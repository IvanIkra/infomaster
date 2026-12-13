package web

// The course's grade over several gradebooks (D119): no one sheet's total without a course formula, the formula's
// with one, and the calculator over it.

import (
	"math"
	"testing"

	"github.com/IvanIkra/infomaster/go/internal/processing/calc"
	"github.com/IvanIkra/infomaster/go/internal/processing/grades"
	"github.com/IvanIkra/infomaster/go/internal/pyjson"
	"github.com/IvanIkra/infomaster/go/internal/settings"
)

func TestTheCourseGradeOverTwoGradebooks(t *testing.T) {
	h, _, s := gradesHarness(t)
	const first, second = "1AbCdEfGhIjKlMnOpQrStUvWxYz0000000001", "1AbCdEfGhIjKlMnOpQrStUvWxYz0000000002"
	must(s.Set("grades_sheets", []any{
		map[string]any{"url": "https://docs.google.com/spreadsheets/d/" + first, "label": "DM"},
		map[string]any{"url": "https://docs.google.com/spreadsheets/d/" + second, "label": "DM"}}))
	graded := pyjson.Float(1)
	view := func(value, formula string) calc.View {
		return calc.View{Course: "DM", Tabs: []calc.ViewTab{{Tab: "T", OwnRow: 3, NameCol: "A",
			Columns:  []calc.Column{{Column: "B", Header: "Test", Value: value}, {Column: "C", Header: "Total", Value: value}},
			Works:    []calc.Work{{Column: "B", Label: "Test", Max: 10, Header: "Test", Graded: &graded}},
			Formulas: map[string]string{"C": formula}}}}
	}
	noErr(t, h.store.PutJSON(grades.ViewKey+first, view("4", "=B3")))
	noErr(t, h.store.PutJSON(grades.ViewKey+second, view("8", "=B3")))

	// two sheets and no course formula: neither's total is the course's grade
	seen := obj(h.read("/course?key=DM")["grades"])
	if seen["now"] != nil || seen["no_formula"] != true {
		t.Fatalf("without a formula: now %v, no_formula %v", seen["now"], seen["no_formula"])
	}
	if obj(list(seen["books"])[0])["now"] == nil {
		t.Fatal("each sheet keeps its own")
	}
	h.ask("POST", "/course/calc", map[string]any{"key": "DM", "book": "course"}, 404)

	must(s.Set("course_formulas", map[string]settings.CourseFormula{"DM": {Components: []settings.FormulaComponent{
		{Name: "First", Weight: 0.3, Parts: []settings.FormulaPart{{Name: "First", SheetID: first, Tab: "T", Column: "C"}}},
		{Name: "Second", Weight: 0.3,
			Parts: []settings.FormulaPart{{Name: "Second", SheetID: second, Tab: "T", Column: "B"}}},
		{Name: "Exam", Weight: 0.4, Parts: []settings.FormulaPart{{Name: "Exam"}}}}}}))
	seen = obj(h.read("/course?key=DM")["grades"])
	now := obj(seen["now"])
	if now["value"] != 3.6 || now["best"] != 7.6 || now["book"] != "course" || seen["no_formula"] != nil {
		t.Fatalf("by the formula: %v", now)
	}
	exam := obj(list(now["components"])[2])
	if exam["pending"] != true || obj(list(exam["parts"])[0])["linked"] != false {
		t.Fatalf("the exam: %v", exam)
	}
	// the glasses show the same number
	if glasses := must(glassesCourse("DM", must(h.app.Data.courseGrades("DM", nil)))); glasses.Now == nil ||
		*glasses.Now != 3.6 {
		t.Fatalf("glasses: %v", glasses.Now)
	}

	answer := h.ask("POST", "/course/calc", map[string]any{"key": "DM", "book": "course"}, 200)
	if value, _ := answer["value"].(float64); math.Abs(value-3.6) > 1e-9 || len(list(answer["inputs"])) != 3 {
		t.Fatalf("calculator: %v", answer)
	}
	third := obj(list(answer["inputs"])[2])
	if third["name"] != "Exam" || third["pending"] != true {
		t.Fatalf("the exam's input: %v", third)
	}
	answer = h.ask("POST", "/course/calc", map[string]any{"key": "DM", "book": "course",
		"solve": map[string]any{"cell": third["cell"], "goal": 6}}, 200)
	if obj(answer["solve"])["need"] != 6.0 {
		t.Fatalf("how much on the exam: %v", answer["solve"])
	}
}
