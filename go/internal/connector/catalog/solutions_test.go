package catalog_test

// The owner's own solutions and the study profile (D116), through the connector.

import (
	"strings"
	"testing"

	"github.com/IvanIkra/infomaster/go/internal/collectors/files"
	sheetspub "github.com/IvanIkra/infomaster/go/internal/outputs/sheets"
)

// A solution is a material of the owner linked to a sheet and/or a deadline; it comes by the usual upload link, is
// never "new" raw material, shows up in get_sheet, and is removed and changed with an undo.
func TestSolutions(t *testing.T) {
	var pub *sheetspub.Publisher
	f, _ := libraryFixtureWith(t, func(f *fixture) {
		pub = f.sheets()
		f.services.Sheets = pub
	})
	sheetID := must(pub.Sheets.AddOwn(&files.Row{MsgID: 1, Sha256: ptr("abc")}, "algebra", "3", nil, f.clock.now(), ""))
	otherID := must(pub.Sheets.AddOwn(&files.Row{MsgID: 2, Sha256: ptr("def")}, "algebra", "4", nil, f.clock.now(), ""))
	equal(t, f.data("get_sheet", map[string]any{"sheet_id": sheetID})["my_solutions"], []any{})

	check(t, strings.Contains(f.refused("add_material", map[string]any{"kind": "solution", "text": "x"}),
		"linked to the problem sheet"), "a link is needed")
	check(t, strings.Contains(f.refused("add_material", map[string]any{"kind": "solution", "text": "x",
		"sheet_id": 999}), "no sheet 999"), "no such sheet")
	check(t, strings.Contains(f.refused("add_material", map[string]any{"kind": "solution", "text": "x",
		"deadline_uid": "nope"}), "no deadline"), "no such deadline")
	check(t, strings.Contains(f.refused("add_material", map[string]any{"kind": "notes", "text": "x",
		"sheet_id": sheetID}), "kind solution only"), "only a solution is linked")

	// a scan arrives by an upload link; kind and course follow from the link to the sheet
	draft := f.data("add_material", map[string]any{"file_name": "idz3.png", "sheet_id": sheetID,
		"problems": "1-4, 7", "title": "IDZ 3"})
	equal(t, []any{draft["kind"], draft["status"], draft["course"], draft["sheet_id"], draft["problems"]},
		[]any{"solution", "uploading", "Algebra", float64(sheetID), "1-4, 7"})
	equal(t, f.data("get_sheet", map[string]any{"sheet_id": sheetID})["my_solutions"], []any{})
	status, _ := f.transfer("PUT", draft["upload_url"].(string), png)
	equal(t, status, 200)
	solutionID := draft["id"].(float64)

	shown := list(f.data("get_sheet", map[string]any{"sheet_id": sheetID})["my_solutions"])
	equal(t, len(shown), 1)
	mine := obj(shown[0])
	equal(t, []any{mine["id"], mine["title"], mine["problems"], mine["status"]},
		[]any{solutionID, "IDZ 3", "1-4, 7", "processed"})
	check(t, strings.HasPrefix(mine["download_url"].(string), publicURL), "download %v", mine["download_url"])
	equal(t, f.data("get_sheet", map[string]any{"sheet_id": otherID})["my_solutions"], []any{})

	// processed: it counts among no new raw items
	equal(t, f.data("list_materials", map[string]any{"course": "Algebra", "status": "new"})["items"], []any{})
	byKind := list(f.data("list_materials", map[string]any{"kind": "solution"})["items"])
	bySheet := list(f.data("list_materials", map[string]any{"sheet_id": sheetID})["items"])
	equal(t, []int{len(byKind), len(bySheet)}, []int{1, 1})
	equal(t, len(list(f.data("list_materials", map[string]any{"sheet_id": otherID})["items"])), 0)

	// a typed solution for the same sheet; the links can be changed, and the change undone
	typed := f.data("add_material", map[string]any{"kind": "solution", "text": "\\int x\\,dx", "sheet_id": sheetID,
		"course": "Algebra"})
	typedID := typed["id"].(float64)
	equal(t, len(list(f.data("get_sheet", map[string]any{"sheet_id": sheetID})["my_solutions"])), 2)
	f.data("update_material", map[string]any{"id": typedID, "sheet_id": otherID, "problems": "5"})
	equal(t, len(list(f.data("get_sheet", map[string]any{"sheet_id": sheetID})["my_solutions"])), 1)
	equal(t, len(list(f.data("get_sheet", map[string]any{"sheet_id": otherID})["my_solutions"])), 1)
	f.undoLast()
	equal(t, len(list(f.data("get_sheet", map[string]any{"sheet_id": sheetID})["my_solutions"])), 2)
	got := f.data("get_material", map[string]any{"id": typedID})
	equal(t, []any{got["sheet_id"], got["problems"]}, []any{float64(sheetID), nil})

	// a solution keeps a link, stays a solution, and nothing else becomes one
	check(t, strings.Contains(f.refused("update_material", map[string]any{"id": typedID, "sheet_id": nil}),
		"linked to the problem sheet"), "keeps a link")
	check(t, strings.Contains(f.refused("update_material", map[string]any{"id": typedID, "kind": "notes"}),
		"stays one"), "stays a solution")
	notes := f.data("add_material", map[string]any{"kind": "notes", "text": "n", "course": "Algebra"})
	check(t, strings.Contains(f.refused("update_material", map[string]any{"id": notes["id"], "kind": "solution"}),
		"stays one"), "not converted")
	check(t, strings.Contains(f.refused("update_material", map[string]any{"id": notes["id"], "problems": "1"}),
		"only a solution"), "links of a solution only")

	// removed with an undo
	f.data("remove_material", map[string]any{"id": solutionID})
	equal(t, len(list(f.data("get_sheet", map[string]any{"sheet_id": sheetID})["my_solutions"])), 1)
	f.undoLast()
	equal(t, len(list(f.data("get_sheet", map[string]any{"sheet_id": sheetID})["my_solutions"])), 2)
}

// A solution for a deadline is found by its uid.
func TestSolutionOfADeadline(t *testing.T) {
	f, _ := libraryFixture(t)
	f.addRow("IDZ 2", "2026-10-30")
	uid := obj(list(f.data("list_deadlines", nil)["items"])[0])["uid"].(string)
	added := f.data("add_material", map[string]any{"kind": "solution", "text": "answer", "deadline_uid": uid,
		"course": "Calculus", "problems": "all"})
	equal(t, []any{added["deadline_uid"], added["sheet_id"], added["course"]}, []any{uid, nil, "Calculus"})
	found := list(f.data("list_materials", map[string]any{"deadline_uid": uid})["items"])
	equal(t, len(found), 1)
	equal(t, obj(found[0])["id"], added["id"])
	equal(t, len(list(f.data("list_materials", map[string]any{"deadline_uid": "other"})["items"])), 0)
}

// The study profile is set through update_general_settings, shown by get_settings, undone, and comes with the cheat
// sheet and a sheet's hint for its course, whatever name of the course is used.
func TestStudyProfile(t *testing.T) {
	var pub *sheetspub.Publisher
	f, _ := libraryFixtureWith(t, func(f *fixture) {
		pub = f.sheets()
		f.services.Sheets = pub
	})
	empty := obj(f.data("get_cheatsheet", map[string]any{"course": "Algebra"})["study_profile"])
	equal(t, []any{empty["group"], empty["variant"]}, []any{nil, nil})
	check(t, strings.Contains(empty["hint"].(string), "study_profile"), "hint %v", empty)

	profile := map[string]any{"group": "G-1", "subgroup": "2", "courses": []any{
		map[string]any{"course": "algebra", "variant": "14", "problems": "1-4, 7"},
		map[string]any{"course": "Calculus", "variant": "", "problems": ""}}}
	f.data("update_general_settings", map[string]any{"study_profile": profile})
	change := must(f.conn.Changes.Recent(1, ""))[0]
	equal(t, change.Summary, `General settings: study_profile → group "G-1", subgroup "2", 1 course(s)`)

	settings := obj(obj(f.data("get_settings", nil)["general"])["study_profile"])
	equal(t, []any{settings["group"], len(list(settings["courses"]))}, []any{"G-1", 1})

	cheat := f.data("get_cheatsheet", map[string]any{"course": "Algebra"})
	mine := obj(cheat["study_profile"])
	equal(t, []any{mine["group"], mine["subgroup"], mine["variant"], mine["problems_of_my_group"]},
		[]any{"G-1", "2", "14", "1-4, 7"})
	other := obj(f.data("get_cheatsheet", map[string]any{"course": "Calculus"})["study_profile"])
	equal(t, []any{other["group"], other["variant"]}, []any{"G-1", nil})

	started := f.data("start_document_version", map[string]any{"course": "Algebra", "kind": "cheatsheet",
		"source_text": "# Notation"})
	f.data("publish_document_version", map[string]any{"draft_id": started["draft_id"]})
	id := must(pub.Sheets.AddOwn(&files.Row{MsgID: 1, Sha256: ptr("abc")}, "algebra", "3", nil, f.clock.now(), ""))
	sheet := f.data("get_sheet", map[string]any{"sheet_id": id})
	check(t, strings.Contains(sheet["before_solving"].(string), `variant in this course is "14"`), "before %v",
		sheet["before_solving"])
	equal(t, obj(sheet["study_profile"])["variant"], "14")

	check(t, f.call("update_general_settings", map[string]any{"study_profile": map[string]any{"courses": []any{
		map[string]any{"course": "A", "variant": "1"}, map[string]any{"course": "a", "variant": "2"}}}})["isError"] ==
		true, "a course twice")
	f.data("update_general_settings", map[string]any{"study_profile": map[string]any{"group": "G-2"}})
	equal(t, obj(obj(f.data("get_settings", nil)["general"])["study_profile"])["group"], "G-2")
	f.undoLast()
	back := obj(obj(f.data("get_settings", nil)["general"])["study_profile"])
	equal(t, []any{back["group"], len(list(back["courses"]))}, []any{"G-1", 1})
}
