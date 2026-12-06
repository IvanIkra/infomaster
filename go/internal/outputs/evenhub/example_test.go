package evenhub_test

import (
	"encoding/json"
	"fmt"
	"time"

	"github.com/IvanIkra/infomaster/go/internal/outputs/evenhub"
	"github.com/IvanIkra/infomaster/go/internal/processing/todo"
)

// The answer of /evenhub/widget on made-up deadlines, Monday 7 December, 14:05 in Moscow: the table's columns (the
// layout of plugins up to 0.2.0, card_head to exp_body, and the two pictures, icon and week, are left out here).
func ExampleBuild() {
	course := func(name string) *string { return &name }
	shown := []todo.Deadline{
		{Title: "Problem set 3", Due: todo.Date(2026, 12, 7), Course: course("Linear Algebra"), Source: "hseapp"},
		{Title: "Graph theory quiz", Due: todo.Date(2026, 12, 8), Course: course("Algorithms"), Source: "tg"},
		{Title: "Essay on probability theory, first part", Due: todo.Date(2026, 12, 11),
			Course: course("Probability"), Source: "mail"},
		{Title: "Problem set 2", Due: todo.Date(2026, 12, 5), Course: course("Linear Algebra"), Source: "hseapp"},
	}
	items := evenhub.Items(shown, todo.Date(2026, 12, 7), "en", func(d todo.Deadline) string { return *d.Course })
	w := evenhub.Build(items, time.Date(2026, 12, 7, 11, 5, 0, 0, time.UTC), "en")
	out, _ := json.MarshalIndent(map[string]string{"sum": w.Sum, "exp_sum": w.ExpSum, "when": w.When, "what": w.What,
		"course": w.Course, "titles": w.Titles}, "", "  ")
	fmt.Println(string(out))
	// Output:
	// {
	//   "course": "Linear Algebra\nLinear Algebra\nAlgorithms\nProbability",
	//   "exp_sum": "4 open · 1 overdue · 14:05",
	//   "sum": "4 open · 1 overdue",
	//   "titles": "Problem set 2\nProblem set 3\nGraph theory quiz\nEssay on probability theor…",
	//   "what": "Problem set 2 · Linear…\nProblem set 3 · Linear…\nGraph theory quiz · Al…\nEssay on probability t…",
	//   "when": "! Sat 05.12\ntoday\ntomorrow\nFri 11.12"
	// }
}
