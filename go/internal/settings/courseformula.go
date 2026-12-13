package settings

// The course formulas (D119): how a course counts its grade over all of its gradebooks, set by the owner through the
// connector. Kept by course key in one setting.

import (
	"bytes"
	"encoding/json"
	"strings"

	"github.com/IvanIkra/infomaster/go/internal/pytext"
)

// The limits of a course formula. MaxParts stays within the calculator's inputs (calc.MaxInputs).
const (
	MaxComponents = 20
	MaxParts      = 40
	MaxWeight     = 10
	formulaName   = 60
)

// CourseFormula is one course's formula: the weighted sum of its components, rounded to Round decimals when given.
type CourseFormula struct {
	Components []FormulaComponent `json:"components"`
	Round      *int               `json:"round"`
}

// FormulaComponent is a term: the weight times the mean of its parts.
type FormulaComponent struct {
	Name   string        `json:"name"`
	Weight float64       `json:"weight"`
	Parts  []FormulaPart `json:"parts"`
}

// FormulaPart is a cell of the own row of one of the course's gradebooks, or, with no sheet, a work no sheet has yet
// (pending until linked). Header is the column's header when the part was linked, to follow a column that moved. Max
// is what the cell is out of; nil: the work's own maximum, else 10.
type FormulaPart struct {
	Name    string   `json:"name"`
	SheetID string   `json:"sheet_id,omitempty"`
	Tab     string   `json:"tab,omitempty"`
	Column  string   `json:"column,omitempty"`
	Header  string   `json:"header,omitempty"`
	Max     *float64 `json:"max,omitempty"`
}

// Linked reports a part that reads a cell.
func (p FormulaPart) Linked() bool { return p.SheetID != "" }

// CourseFormulas is course_formulas: by course key.
func (s *Settings) CourseFormulas() (map[string]CourseFormula, error) {
	return typed[map[string]CourseFormula](s, "course_formulas")
}

func courseFormulas(value any) (map[string]CourseFormula, error) {
	text, err := json.Marshal(value)
	if err != nil {
		return nil, NewError("expected {course: {components, round}}")
	}
	decoder := json.NewDecoder(bytes.NewReader(text))
	decoder.DisallowUnknownFields()
	all := map[string]CourseFormula{}
	if err := decoder.Decode(&all); err != nil {
		return nil, NewError("expected {course: {components: [{name, weight, parts}], round}}")
	}
	for key, formula := range all {
		if strings.TrimSpace(key) == "" || pytext.Len(key) > 200 {
			return nil, NewError("a course formula needs its course")
		}
		checked, err := CheckCourseFormula(formula)
		if err != nil {
			return nil, err
		}
		all[key] = checked
	}
	return all, nil
}

// CheckCourseFormula is a formula with its names tidied, or what is wrong with it.
func CheckCourseFormula(f CourseFormula) (CourseFormula, error) {
	if len(f.Components) == 0 || len(f.Components) > MaxComponents {
		return f, errorf("a course formula has 1 to %d components", MaxComponents)
	}
	if f.Round != nil && (*f.Round < 0 || *f.Round > 2) {
		return f, NewError("round is 0, 1 or 2 decimals")
	}
	components, parts := map[string]bool{}, map[string]bool{}
	for i := range f.Components {
		c := &f.Components[i]
		c.Name = tidy(c.Name)
		if c.Name == "" || pytext.Len(c.Name) > formulaName || components[c.Name] {
			return f, errorf("every component needs its own name of at most %d characters", formulaName)
		}
		components[c.Name] = true
		if !(c.Weight > 0 && c.Weight <= MaxWeight) {
			return f, errorf("the weight of %s must be above 0 and at most %d", c.Name, MaxWeight)
		}
		if len(c.Parts) == 0 {
			return f, errorf("%s needs at least one part", c.Name)
		}
		for j := range c.Parts {
			p := &c.Parts[j]
			p.Name = tidy(p.Name)
			if p.Name == "" || pytext.Len(p.Name) > formulaName || parts[p.Name] {
				return f, errorf("every part needs a name of its own, of at most %d characters", formulaName)
			}
			parts[p.Name] = true
			p.Column = strings.ToUpper(strings.TrimSpace(p.Column))
			given := 0
			for _, field := range []string{p.SheetID, p.Tab, p.Column} {
				if field != "" {
					given++
				}
			}
			if given != 0 && given != 3 {
				return f, errorf("%s: give sheet_id, tab and column together, or none of them", p.Name)
			}
			if p.Max != nil && !(*p.Max > 0 && *p.Max <= 1000) {
				return f, errorf("%s: max must be above 0 and at most 1000", p.Name)
			}
		}
	}
	if len(parts) > MaxParts {
		return f, errorf("a course formula has at most %d parts", MaxParts)
	}
	return f, nil
}

func tidy(text string) string { return strings.Join(pytext.Split(text), " ") }
