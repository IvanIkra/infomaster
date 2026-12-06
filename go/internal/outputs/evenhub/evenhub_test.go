package evenhub

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/IvanIkra/infomaster/go/internal/processing/todo"
)

const (
	key    = "k-0123456789abcdefghij"
	serial = "SN-FAKE-0001" // the Even app sends it with a request; nothing here reads it
)

type fakeList struct{ shown []todo.Deadline }

func (f fakeList) Visible() ([]todo.Deadline, error) { return f.shown, nil }
func (f fakeList) Today() time.Time                  { return today }

type rig struct {
	hub  *Hub
	mux  *http.ServeMux
	now  time.Time
	list *fakeList
}

func newRig(t *testing.T) *rig {
	t.Helper()
	r := &rig{now: time.Date(2026, 12, 7, 9, 0, 0, 0, time.UTC), list: &fakeList{}}
	r.hub = New(key, r.list)
	r.hub.Lang = func() string { return "ru" }
	r.hub.Now = func() time.Time { return r.now }
	r.mux = http.NewServeMux()
	r.hub.Routes(r.mux)
	return r
}

func (r *rig) do(method, target, sn, body string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, target, strings.NewReader(body))
	if sn != "" {
		req.Header.Set("X-EvenHub-Device-SN", sn)
	}
	rec := httptest.NewRecorder()
	r.mux.ServeHTTP(rec, req)
	return rec
}

func TestWidgetKey(t *testing.T) {
	r := newRig(t)
	r.list.shown = []todo.Deadline{deadline("Линал", "ДЗ 3", 2)}
	for _, target := range []string{"/evenhub/widget", "/evenhub/widget?key=", "/evenhub/widget?key=wrong",
		"/evenhub/widget?key=" + key + "x", "/evenhub/deadlines?key=wrong"} {
		if rec := r.do("GET", target, serial, ""); rec.Code != 401 {
			t.Errorf("%s: %d", target, rec.Code)
		}
	}
	rec := r.do("GET", "/evenhub/widget?key="+key, "", "")
	if rec.Code != 200 || rec.Header().Get("Cache-Control") != "no-store" ||
		!strings.HasPrefix(rec.Header().Get("Content-Type"), "application/json") {
		t.Fatalf("%d %v", rec.Code, rec.Header())
	}
	var w Widget
	if err := json.Unmarshal(rec.Body.Bytes(), &w); err != nil {
		t.Fatal(err)
	}
	if w.CardHead != "Сроки · 1" || w.CardBody != "Линал · ДЗ 3 — ср 09.12" || w.ExpBody != w.CardBody {
		t.Errorf("%+v", w)
	}
}

func TestDeadlinesList(t *testing.T) {
	r := newRig(t)
	d := deadline("Линал", "ДЗ 3", -1)
	d.Submit = str("https://example.org/hand-in")
	r.list.shown = []todo.Deadline{deadline("Алгоритмы", "Эссе", 1), d}
	rec := r.do("GET", "/evenhub/deadlines?key="+key, serial, "")
	if rec.Code != 200 || rec.Header().Get("Access-Control-Allow-Origin") != "*" ||
		rec.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("%d %v", rec.Code, rec.Header())
	}
	var out struct {
		Items []Item `json:"items"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	if len(out.Items) != 2 || !out.Items[0].Overdue || out.Items[0].Link != "https://example.org/hand-in" ||
		out.Items[0].DueText != "вс 06.12" || out.Items[1].Course != "Алгоритмы" {
		t.Errorf("%+v", out.Items)
	}
	// raw keys, as 8.2 reads them
	var raw struct {
		Items []map[string]any `json:"items"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &raw)
	for _, name := range []string{"id", "course", "title", "due", "due_text", "overdue", "source", "link"} {
		if _, ok := raw.Items[0][name]; !ok {
			t.Errorf("no %q", name)
		}
	}
	r.hub.Skip = func(d todo.Deadline) bool { return d.Title == "Эссе" } // an archived course's
	_ = json.Unmarshal(r.do("GET", "/evenhub/deadlines?key="+key, "", "").Body.Bytes(), &out)
	if len(out.Items) != 1 {
		t.Errorf("an archived deadline is listed: %+v", out.Items)
	}
	r.list.shown = nil
	if body := r.do("GET", "/evenhub/deadlines?key="+key, "", "").Body.String(); body != `{"items":[]}` {
		t.Errorf("empty: %s", body)
	}
	if w := r.do("GET", "/evenhub/widget?key="+key, "", "").Body.String(); !strings.Contains(w, "Сроков нет") {
		t.Errorf("empty widget: %s", w)
	}
}

func TestPreflight(t *testing.T) {
	r := newRig(t)
	rec := r.do("OPTIONS", "/evenhub/deadlines", "", "")
	if rec.Code != 204 || rec.Header().Get("Access-Control-Allow-Origin") != "*" ||
		!strings.Contains(rec.Header().Get("Access-Control-Allow-Headers"), "X-EvenHub-Device-SN") {
		t.Errorf("%d %v", rec.Code, rec.Header())
	}
	if rec := r.do("POST", "/evenhub/widget?key="+key, "", ""); rec.Code != 405 {
		t.Errorf("POST /widget: %d", rec.Code)
	}
}

func TestRoutesAreOffWithoutKey(t *testing.T) {
	r := newRig(t)
	r.hub.Key = ""
	mux := http.NewServeMux()
	r.hub.Routes(mux)
	for _, target := range []string{"/evenhub/widget?key=", "/evenhub/deadlines"} {
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, httptest.NewRequest("GET", target, nil))
		if rec.Code != 404 {
			t.Errorf("%s: %d", target, rec.Code)
		}
	}
}

// D105: the plugin has no notification poll any more; a stale Even app that still asks gets a plain 404.
func TestNoNotificationPoll(t *testing.T) {
	r := newRig(t)
	if rec := r.do("POST", "/evenhub/some-secret-0123456789/notify", serial, `{"receivedIds":[]}`); rec.Code != 404 {
		t.Errorf("the poll answers: %d", rec.Code)
	}
}
