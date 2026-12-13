package catalog

// The course formulas (D119): how a course counts its grade over all of its gradebooks. Read, set whole, or one part
// linked to a cell; each change is undone by writing the formula there was before.

import (
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/IvanIkra/infomaster/go/internal/connector/tools"
	"github.com/IvanIkra/infomaster/go/internal/httpx"
	"github.com/IvanIkra/infomaster/go/internal/processing/calc"
	"github.com/IvanIkra/infomaster/go/internal/processing/coursegrade"
	"github.com/IvanIkra/infomaster/go/internal/pyjson"
	"github.com/IvanIkra/infomaster/go/internal/settings"
)

// course is the key of a course as given, with its formulas and gradebooks.
type course struct {
	source   coursegrade.Source
	key      string
	formulas map[string]settings.CourseFormula
	books    []coursegrade.Book
}

func (c *Catalog) course(args map[string]any) (*course, error) {
	if c.A.Grades == nil || c.A.Schedule == nil {
		return nil, notRunning
	}
	out := &course{source: coursegrade.Source{Grades: c.A.Grades, Schedule: c.A.Schedule}}
	var err error
	if out.key, err = out.source.Key(strings.TrimSpace(str(args, "course"))); err != nil {
		return nil, err
	}
	if out.key == "" {
		return nil, refuse("give the course: its abbreviation from list_courses")
	}
	if out.formulas, err = c.A.Grades.Settings.CourseFormulas(); err != nil {
		return nil, err
	}
	names, err := out.source.Names(out.key)
	if err != nil {
		return nil, err
	}
	out.books, err = out.source.Books(out.key, names)
	return out, err
}

// link checks that a part's cell is one of the course's gradebooks' and keeps its header.
func (c *Catalog) link(of *course, part *settings.FormulaPart) error {
	part.Header = ""
	if !part.Linked() {
		return nil
	}
	if !slices.ContainsFunc(of.books, func(b coursegrade.Book) bool { return b.ID == part.SheetID }) {
		return refuse("%s: %s is not a gradebook of %s", part.Name, part.SheetID, of.key)
	}
	view, err := c.A.Grades.View(part.SheetID)
	if err != nil {
		return err
	}
	i := slices.IndexFunc(view.Tabs, func(t calc.ViewTab) bool { return t.Tab == part.Tab })
	if i < 0 {
		return refuse("%s: no tab «%s» in that gradebook (get_gradebook lists them)", part.Name, part.Tab)
	}
	part.Column = strings.ToUpper(strings.TrimSpace(part.Column))
	if coursegrade.Column(view.Tabs[i], part.Column, "") == "" {
		return refuse("%s: no column %s in the tab «%s» (get_gradebook lists them)", part.Name, part.Column, part.Tab)
	}
	for _, column := range view.Tabs[i].Columns {
		if column.Column == part.Column {
			part.Header = column.Header
		}
	}
	return nil
}

// jsonValue is a value as its JSON decodes: what a journal step and a result carry.
func jsonValue(v any) (any, error) {
	text, err := json.Marshal(v)
	if err != nil {
		return nil, err
	}
	return httpx.Decode(text)
}

// saveFormula writes a course's formula, or drops it (nil).
func (c *Catalog) saveFormula(key string, formula *settings.CourseFormula) error {
	all, err := c.A.Grades.Settings.CourseFormulas()
	if err != nil {
		return err
	}
	all = maps.Clone(all)
	if formula == nil {
		delete(all, key)
	} else {
		all[key] = *formula
	}
	_, err = c.A.Grades.Settings.Set("course_formulas", all)
	return err
}

// state is a course's formula with how it counts now, and the gradebooks it may read.
func (c *Catalog) state(of *course, formula *settings.CourseFormula) (httpx.Object, error) {
	books := []httpx.Object{}
	for _, b := range of.books {
		name := b.Name
		if name == "" {
			name = b.Label
		}
		books = append(books, httpx.Object{{Key: "sheet_id", Value: b.ID}, {Key: "name", Value: name}})
	}
	out := httpx.Object{{Key: "course", Value: of.key}, {Key: "gradebooks", Value: books}}
	if formula == nil {
		return append(out, httpx.Field{Key: "formula", Value: nil}), nil
	}
	written, err := jsonValue(formula)
	if err != nil {
		return nil, err
	}
	result, err := of.source.Evaluate(*formula, "total")
	if err != nil {
		return nil, err
	}
	components := []httpx.Object{}
	for _, component := range result.Components {
		parts := []httpx.Object{}
		for _, p := range component.Parts {
			part := httpx.Object{{Key: "name", Value: p.Name}, {Key: "value", Value: pyjson.Float(p.Value)},
				{Key: "best", Value: pyjson.Float(p.Best)}, {Key: "pending", Value: p.Pending}}
			if p.Broken != "" {
				part = append(part, httpx.Field{Key: "broken", Value: p.Broken})
			}
			parts = append(parts, part)
		}
		components = append(components, httpx.Object{{Key: "name", Value: component.Name},
			{Key: "brings", Value: pyjson.Float(component.Brings)}, {Key: "parts", Value: parts}})
	}
	sum := 0.0
	for _, component := range formula.Components {
		sum += component.Weight
	}
	out = append(out, httpx.Field{Key: "formula", Value: written}, httpx.Field{Key: "now", Value: result.Value},
		httpx.Field{Key: "best", Value: result.Best}, httpx.Field{Key: "components", Value: components},
		httpx.Field{Key: "weights_sum", Value: pyjson.Float(float64(int(sum*1e6+0.5)) / 1e6)})
	return out, nil
}

func (c *Catalog) getCourseFormula(_ *tools.Context, args map[string]any) (tools.Output, error) {
	of, err := c.course(args)
	if err != nil {
		return tools.Output{}, err
	}
	var formula *settings.CourseFormula
	if f, ok := of.formulas[of.key]; ok {
		formula = &f
	}
	state, err := c.state(of, formula)
	if err != nil {
		return tools.Output{}, err
	}
	return tools.Result(append(httpx.Object{{Key: "untrusted", Value: UntrustedGrades}}, state...)), nil
}

// changeFormula saves a formula over the course's, with the step that brings the old one back.
func (c *Catalog) changeFormula(of *course, formula *settings.CourseFormula, summary string) (tools.Output, error) {
	var before any
	if old, ok := of.formulas[of.key]; ok {
		value, err := jsonValue(old)
		if err != nil {
			return tools.Output{}, err
		}
		before = value
	}
	if err := c.saveFormula(of.key, formula); err != nil {
		return tools.Output{}, &tools.ToolError{Msg: err.Error()}
	}
	state, err := c.state(of, formula)
	if err != nil {
		return tools.Output{}, err
	}
	return tools.Output{Data: state, Summary: summary,
		Undo: steps(step("_restore_course_formula", "course", of.key, "formula", before))}, nil
}

func (c *Catalog) setCourseFormula(_ *tools.Context, args map[string]any) (tools.Output, error) {
	of, err := c.course(args)
	if err != nil {
		return tools.Output{}, err
	}
	list, _ := args["components"].([]any)
	if len(list) == 0 {
		if _, ok := of.formulas[of.key]; !ok {
			return tools.Output{}, refuse("%s has no course formula", of.key)
		}
		return c.changeFormula(of, nil, "Course formula of "+of.key+" removed")
	}
	if len(of.books) == 0 {
		return tools.Output{}, refuse("%s has no gradebooks: add them with add_gradebook", of.key)
	}
	var formula settings.CourseFormula
	text, err := json.Marshal(map[string]any{"components": list, "round": args["round"]})
	if err == nil {
		err = json.Unmarshal(text, &formula)
	}
	if err != nil {
		return tools.Output{}, refuse("components: [{name, weight, parts: [{name, sheet_id?, tab?, column?, max?}]}]")
	}
	formula, err = settings.CheckCourseFormula(formula)
	if err != nil {
		return tools.Output{}, &tools.ToolError{Msg: err.Error()}
	}
	for i := range formula.Components {
		for j := range formula.Components[i].Parts {
			if err := c.link(of, &formula.Components[i].Parts[j]); err != nil {
				return tools.Output{}, err
			}
		}
	}
	return c.changeFormula(of, &formula, fmt.Sprintf("Course formula of %s: %d component(s)", of.key,
		len(formula.Components)))
}

func (c *Catalog) linkCourseFormula(_ *tools.Context, args map[string]any) (tools.Output, error) {
	of, err := c.course(args)
	if err != nil {
		return tools.Output{}, err
	}
	formula, ok := of.formulas[of.key]
	if !ok {
		return tools.Output{}, refuse("%s has no course formula: set it with set_course_formula", of.key)
	}
	name := strings.Join(strings.Fields(str(args, "part")), " ")
	// a copy: the step that undoes this keeps the formula as it was
	formula.Components = slices.Clone(formula.Components)
	for i := range formula.Components {
		formula.Components[i].Parts = slices.Clone(formula.Components[i].Parts)
		for j := range formula.Components[i].Parts {
			part := &formula.Components[i].Parts[j]
			if part.Name != name {
				continue
			}
			*part = settings.FormulaPart{Name: name, SheetID: str(args, "sheet_id"), Tab: str(args, "tab"),
				Column: str(args, "column")}
			switch x := args["max"].(type) {
			case float64:
				part.Max = &x
			case int64:
				f := float64(x)
				part.Max = &f
			}
			// the rest of the formula was checked when it was set: check only that the new one is whole
			if _, err := settings.CheckCourseFormula(formula); err != nil {
				return tools.Output{}, &tools.ToolError{Msg: err.Error()}
			}
			if err := c.link(of, part); err != nil {
				return tools.Output{}, err
			}
			what := "linked to " + part.Tab + "!" + part.Column
			if !part.Linked() {
				what = "not linked"
			}
			return c.changeFormula(of, &formula, "Course formula of "+of.key+": "+name+" "+what)
		}
	}
	return tools.Output{}, refuse("no part «%s» in the formula of %s (get_course_formula lists them)", name, of.key)
}

// restoreCourseFormula is the undo of a change: the formula there was before, or none.
func (c *Catalog) restoreCourseFormula(_ *tools.Context, args map[string]any) (tools.Output, error) {
	if c.A.Grades == nil {
		return tools.Output{}, notRunning
	}
	key := str(args, "course")
	if args["formula"] == nil {
		return tools.Output{}, c.saveFormula(key, nil)
	}
	text, err := json.Marshal(args["formula"])
	if err != nil {
		return tools.Output{}, err
	}
	var formula settings.CourseFormula
	if err := json.Unmarshal(text, &formula); err != nil {
		return tools.Output{}, err
	}
	return tools.Output{}, c.saveFormula(key, &formula)
}
