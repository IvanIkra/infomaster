package web

// D91: an archived course leaves the feed, the week, the course lists, «Check» and «+»'s classes, and stays in its
// own lens and the archive's list; the undo brings it back.

import (
	"fmt"
	"slices"
	"testing"

	"github.com/IvanIkra/infomaster/go/internal/connector/tools"
)

func archiver(t *testing.T, h *harness) {
	stub(t, h.connector, "archive_course", []string{"course", "archived"},
		func(_ *tools.Context, args map[string]any) (tools.Output, error) {
			key, archived := args["course"].(string), args["archived"].(bool)
			changed, err := h.sch.Subjects.SetArchived(key, archived)
			out := tools.Output{Summary: "archive " + key}
			if changed {
				out.Undo = []tools.Step{{Tool: "archive_course", Arguments: map[string]any{"course": key,
					"archived": !archived}}}
			}
			return out, err
		})
}

func keysOf(value any) []string {
	out := []string{}
	for _, c := range list(value) {
		out = append(out, obj(c)["key"].(string))
	}
	return out
}

func courseItems(feed map[string]any, course string) int {
	n := 0
	for _, day := range list(feed["days"]) {
		for _, item := range list(obj(day)["items"]) {
			if obj(item)["course"] == course {
				n++
			}
		}
	}
	for _, item := range list(feed["overdue"]) {
		if obj(item)["course"] == course {
			n++
		}
	}
	return n
}

func TestArchivedCourse(t *testing.T) {
	h := actor(t)
	archiver(t, h)
	h.addRow("Quiz 2", "2026-10-23", "", "Algebra")
	h.addRow("Sheet 5", "2026-10-22", "", "Discrete Mathematics")
	feed := h.read("/feed")
	if courseItems(feed, "Alg") == 0 || !slices.Contains(keysOf(feed["courses"]), "Alg") {
		t.Fatal("Algebra is there before", feed)
	}
	changed := h.ask("POST", "/course/archive", map[string]any{"key": "Alg", "archived": true}, 200)["change"]
	feed = h.read("/feed")
	if courseItems(feed, "Alg") != 0 || courseItems(feed, "DM") == 0 || slices.Contains(keysOf(feed["courses"]), "Alg") ||
		!slices.Equal(keysOf(feed["archived"]), []string{"Alg"}) {
		t.Fatal("archived: out of the feed and the lists, in the archive", feed)
	}
	week := h.read("/week?start=2026-10-19")
	if courseItems(week, "Alg") != 0 || !slices.Equal(keysOf(week["archived"]), []string{"Alg"}) {
		t.Fatal("out of the week", week)
	}
	if courseItems(h.read("/feed?course=Alg"), "Alg") == 0 || h.read("/course?key=Alg")["archived"] != true {
		t.Fatal("its own lens keeps it")
	}
	if slices.Contains(keysOf(h.read("/add")["courses"]), "Alg") {
		t.Fatal("not a course to pick in «+»")
	}
	for _, c := range list(h.read("/add")["classes"]) {
		if obj(c)["course"] == "Alg" {
			t.Fatal("not a class to attach to", c)
		}
	}
	quiz := h.item("Quiz 2")
	if archived, _ := h.app.Data.ArchivedDeadline(quiz); !archived {
		t.Fatal("not pushed")
	}
	if archived, _ := h.app.Data.ArchivedDeadline(h.item("Sheet 5")); archived {
		t.Fatal("another course's is pushed")
	}
	h.undo(changed)
	feed = h.read("/feed")
	if courseItems(feed, "Alg") == 0 || len(list(feed["archived"])) != 0 || h.read("/course?key=Alg")["archived"] != false {
		t.Fatal("the undo brings it back", feed)
	}
	h.ask("POST", "/course/archive", map[string]any{"key": "Alg"}, 400)
}

// A knowledge base document is deleted by delete_document (D92), with the undo in the answer.
func TestDeleteDocument(t *testing.T) {
	h := actor(t)
	seen := &calls{}
	stub(t, h.connector, "delete_document", []string{"doc_id"}, seen.recorder("delete_document", true))
	changed := obj(h.ask("POST", "/documents/31/delete", map[string]any{}, 200)["change"])
	if changed["undo"] == nil || len(seen.list) != 1 || fmt.Sprint(seen.list[0]["doc_id"]) != "31" {
		t.Fatal("deleted through the connector", changed, seen.list)
	}
	h.ask("POST", "/documents/x/delete", map[string]any{}, 404)
}
