package calc

import (
	"testing"

	fx "github.com/IvanIkra/infomaster/go/internal/processing/formulas"
)

func TestUnrounded(t *testing.T) {
	tree, err := fx.Parse("=ROUND(0.35*D5+ROUNDDOWN(0.65*E5,1),0)")
	if err != nil {
		t.Fatal(err)
	}
	cells := map[string]float64{"D": 4.6, "E": 7.7}
	lookup := func(_, col string, _ int) (fx.Value, error) { return cells[col], nil }
	rounded, _ := fx.Evaluate(tree, lookup)
	exact, _ := fx.Evaluate(unrounded(tree), lookup)
	if rounded != 7.0 || exact.(float64) < 6.6149 || exact.(float64) > 6.6151 {
		t.Fatal(rounded, exact)
	}
	if again, _ := fx.Evaluate(tree, lookup); again != rounded { // the tree itself is left as it was
		t.Fatal(again)
	}
}
