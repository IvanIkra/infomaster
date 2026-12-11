package catalog_test

// A PDF's pages as images (D118): get_material, get_sheet and get_document draw them by the TeX builder of TEX_URL.

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"

	"github.com/IvanIkra/infomaster/go/internal/collectors/files"
	"github.com/IvanIkra/infomaster/go/internal/llm"
	sheetspub "github.com/IvanIkra/infomaster/go/internal/outputs/sheets"
	"github.com/IvanIkra/infomaster/go/internal/processing/sheets"
	"github.com/IvanIkra/infomaster/go/internal/texbuild"
)

// threePages is a PDF of three empty pages, the shortest that the service's own reader counts.
func threePages() []byte {
	objects := []string{"<< /Type /Catalog /Pages 2 0 R >>",
		"<< /Type /Pages /Kids [3 0 R 4 0 R 5 0 R] /Count 3 >>"}
	for i := 0; i < 3; i++ {
		objects = append(objects, "<< /Type /Page /Parent 2 0 R /MediaBox [0 0 612 792] >>")
	}
	out := "%PDF-1.4\n"
	var offsets []int
	for n, body := range objects {
		offsets = append(offsets, len(out))
		out += fmt.Sprintf("%d 0 obj\n%s\nendobj\n", n+1, body)
	}
	xref := len(out)
	out += fmt.Sprintf("xref\n0 %d\n0000000000 65535 f \n", len(objects)+1)
	for _, offset := range offsets {
		out += fmt.Sprintf("%010d 00000 n \n", offset)
	}
	out += fmt.Sprintf("trailer\n<< /Size %d /Root 1 0 R >>\nstartxref\n%d\n%%%%EOF\n", len(objects)+1, xref)
	return []byte(out)
}

// builder is a TeX builder that draws: it answers every page asked with a picture and keeps the ranges asked.
type builder struct {
	*httptest.Server
	asked  []string
	status int // not 200: the answer to give instead
}

func newBuilder(t *testing.T) *builder {
	b := &builder{}
	b.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/render" {
			http.NotFound(w, r)
			return
		}
		from, _ := strconv.Atoi(r.URL.Query().Get("from"))
		to, _ := strconv.Atoi(r.URL.Query().Get("to"))
		b.asked = append(b.asked, fmt.Sprintf("%d-%d", from, to))
		if b.status != 0 {
			w.WriteHeader(b.status)
			return
		}
		out := texbuild.Rendered{}
		for n := from; n <= to; n++ {
			out.Pages = append(out.Pages, texbuild.Page{Page: n, Media: "image/png", Data: append(append([]byte{}, png...), byte(n))})
		}
		json.NewEncoder(w).Encode(out)
	}))
	t.Cleanup(b.Close)
	return b
}

func TestMaterialPages(t *testing.T) {
	b := newBuilder(t)
	f, _ := libraryFixtureWith(t, func(f *fixture) { f.services.Env.TexURL = b.URL })
	added := f.data("add_material", map[string]any{"file_name": "scan.pdf", "class_uid": "calc-1"})
	status, _ := f.transfer("PUT", added["upload_url"].(string), threePages())
	equal(t, status, 200)
	id := added["id"]

	result := f.call("get_material", map[string]any{"id": id, "pages": "2-3"})
	content := list(result["content"])
	equal(t, len(content), 3)
	var data map[string]any
	noErr(t, json.Unmarshal([]byte(obj(content[0])["text"].(string)), &data))
	shown := obj(data["page_images"])
	equal(t, []any{shown["attached"], shown["page_count"]}, []any{[]any{2.0, 3.0}, 3.0})
	for i, n := range []byte{2, 3} {
		image := obj(content[i+1])
		equal(t, []any{image["type"], image["mimeType"], must(base64.StdEncoding.DecodeString(image["data"].(string)))},
			[]any{"image", "image/png", append(append([]byte{}, png...), n)})
	}
	equal(t, b.asked, []string{"2-3"})

	// past the end: the pages the file has; wholly past it: nothing is asked
	f.data("get_material", map[string]any{"id": id, "pages": "3-4"})
	equal(t, b.asked[1], "3-3")
	past := f.data("get_material", map[string]any{"id": id, "pages": "4"})
	check(t, strings.Contains(past["page_images"].(string), "has 3 page"), "past %v", past["page_images"])
	equal(t, len(b.asked), 2)

	// no pages asked: none drawn; a bad range is refused
	equal(t, len(list(f.call("get_material", map[string]any{"id": id})["content"])), 1)
	for _, bad := range []string{"0", "x", "3-2", "1-5", "-1"} {
		check(t, strings.Contains(f.refused("get_material", map[string]any{"id": id, "pages": bad}), "pages:"),
			"range %q", bad)
	}
	equal(t, len(b.asked), 2)

	// the builder's own words when it cannot draw
	b.status = http.StatusNotImplemented
	got := f.data("get_material", map[string]any{"id": id, "pages": "1"})
	check(t, strings.Contains(got["page_images"].(string), "mupdf-tools"), "no mutool %v", got["page_images"])
	b.status = http.StatusNotFound
	got = f.data("get_material", map[string]any{"id": id, "pages": "1"})
	check(t, strings.Contains(got["page_images"].(string), "older"), "old builder %v", got["page_images"])
	b.status = http.StatusUnprocessableEntity
	got = f.data("get_material", map[string]any{"id": id, "pages": "1"})
	check(t, strings.HasPrefix(got["page_images"].(string), "not available: the renderer refused"), "refused")

	// not a PDF
	photo := f.data("add_material", map[string]any{"file_name": "board.png", "class_uid": "calc-1"})
	f.transfer("PUT", photo["upload_url"].(string), png)
	got = f.data("get_material", map[string]any{"id": photo["id"], "pages": "1"})
	check(t, strings.Contains(got["page_images"].(string), "only a PDF"), "photo")
}

func TestMaterialPagesWithoutBuilder(t *testing.T) {
	f, _ := libraryFixture(t)
	added := f.data("add_material", map[string]any{"file_name": "scan.pdf", "class_uid": "calc-1"})
	f.transfer("PUT", added["upload_url"].(string), threePages())
	got := f.data("get_material", map[string]any{"id": added["id"], "pages": "1"})
	check(t, strings.Contains(got["page_images"].(string), "no TeX builder"), "no builder: %v", got["page_images"])
	gone := httptest.NewServer(http.NotFoundHandler())
	url := gone.URL
	gone.Close()
	f, _ = libraryFixtureWith(t, func(f *fixture) { f.services.Env.TexURL = url })
	added = f.data("add_material", map[string]any{"file_name": "scan.pdf", "class_uid": "calc-1"})
	f.transfer("PUT", added["upload_url"].(string), threePages())
	got = f.data("get_material", map[string]any{"id": added["id"], "pages": "1"})
	check(t, strings.Contains(got["page_images"].(string), "not reachable"), "down: %v", got["page_images"])
}

func TestDocumentPages(t *testing.T) {
	b := newBuilder(t)
	f, _ := libraryFixtureWith(t, func(f *fixture) { f.services.Env.TexURL = b.URL })
	started := f.data("start_document_version", map[string]any{"course": "Calculus", "kind": "lecture",
		"class_uid": "calc-1", "title": "Limits", "source_text": `\section{Limits}`, "pdf_file": "limits.pdf"})
	f.transfer("PUT", obj(obj(started["missing"])["pdf"])["upload_url"].(string), threePages())
	f.data("publish_document_version", map[string]any{"draft_id": started["draft_id"]})

	args := map[string]any{"course": "Calculus", "kind": "lecture", "class_uid": "calc-1"}
	equal(t, len(list(f.call("get_document", args)["content"])), 1)
	args["pages"] = "1"
	result := f.call("get_document", args)
	equal(t, obj(list(result["content"])[1])["mimeType"], "image/png")
	var data map[string]any
	noErr(t, json.Unmarshal([]byte(text(result)), &data))
	equal(t, obj(obj(data["chosen"])["page_images"])["attached"], []any{1.0})
	equal(t, obj(data["source"])["text"], `\section{Limits}`)
}

func TestSheetPages(t *testing.T) {
	b := newBuilder(t)
	var kept *files.Files
	var sheet int64
	f, _ := libraryFixtureWith(t, func(f *fixture) {
		f.services.Env.TexURL = b.URL
		kept = files.New(f.store, t.TempDir())
		sh := sheets.New(f.store, f.settings, f.services.ChatSettings, f.services.Inbox, kept, f.schedule.Deadlines,
			f.services.Subjects, &llm.Fake{}, f.clock.now)
		f.services.Sheets = sheetspub.New(sh)
		row := must(kept.Keep(threePages(), "sheet.pdf", f.clock.now()))
		sheet = must(sh.AddOwn(row, "", "1", nil, f.clock.now(), ""))
	})
	args := map[string]any{"sheet_id": sheet}
	equal(t, len(list(f.call("get_sheet", args)["content"])), 1)
	args["pages"] = "2"
	result := f.call("get_sheet", args)
	content := list(result["content"])
	equal(t, len(content), 2)
	equal(t, obj(content[1])["mimeType"], "image/png")
	var data map[string]any
	noErr(t, json.Unmarshal([]byte(text(result)), &data))
	equal(t, obj(data["page_images"])["page_count"], 3.0)
	equal(t, b.asked, []string{"2-2"})
	check(t, strings.Contains(f.refused("get_sheet", map[string]any{"sheet_id": sheet, "pages": "1-9"}), "at most 4"),
		"too many")
}
