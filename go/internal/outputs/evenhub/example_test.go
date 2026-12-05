package evenhub_test

import (
	"encoding/json"
	"fmt"
	"time"

	"github.com/IvanIkra/infomaster/go/internal/outputs/evenhub"
	"github.com/IvanIkra/infomaster/go/internal/processing/todo"
)

// The answer of /evenhub/widget on made-up deadlines: Monday 7 December, 14:05 in Moscow.
func ExampleBuild() {
	course := func(name string) *string { return &name }
	shown := []todo.Deadline{
		{Title: "ДЗ 3", Due: todo.Date(2026, 12, 7), Course: course("Линал"), Source: "hseapp"},
		{Title: "Контрольная", Due: todo.Date(2026, 12, 8), Course: course("Алгоритмы"), Source: "tg"},
		{Title: "Эссе по теории вероятностей, первая часть", Due: todo.Date(2026, 12, 11),
			Course: course("Теорвер"), Source: "mail"},
		{Title: "ДЗ 2", Due: todo.Date(2026, 12, 5), Course: course("Линал"), Source: "hseapp"},
	}
	items := evenhub.Items(shown, todo.Date(2026, 12, 7), "ru", func(d todo.Deadline) string { return *d.Course })
	widget := evenhub.Build(items, time.Date(2026, 12, 7, 11, 5, 0, 0, time.UTC), "ru")
	out, _ := json.MarshalIndent(widget, "", "  ")
	fmt.Println(string(out))
	// Output:
	// {
	//   "card_head": "Сроки · 4 · ! 1",
	//   "card_body": "! Линал · ДЗ 2 — сб 05.12\nЛинал · ДЗ 3 — сегодня\nАлгоритмы · Контрол… — завтра\nТеорвер · Эссе по тео… — пт 11.12",
	//   "exp_head": "Сроки · 4 · ! 1 · 14:05",
	//   "exp_body": "! Линал · ДЗ 2 — сб 05.12\nЛинал · ДЗ 3 — сегодня\nАлгоритмы · Контрольная — завтра\nТеорвер · Эссе по теории вероятностей, пе… — пт 11.12"
	// }
}
