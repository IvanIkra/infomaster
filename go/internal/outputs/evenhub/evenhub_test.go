package evenhub

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/IvanIkra/infomaster/go/internal/processing/todo"
	"github.com/IvanIkra/infomaster/go/internal/store"
)

const (
	key    = "k-0123456789abcdefghij"
	secret = "s-0123456789abcdefghij"
	serial = "SN-FAKE-0001"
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
	s, err := store.Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	r := &rig{now: time.Date(2026, 12, 7, 9, 0, 0, 0, time.UTC), list: &fakeList{}}
	r.hub, err = New(s, key, secret, r.list)
	if err != nil {
		t.Fatal(err)
	}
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

func (r *rig) poll(t *testing.T, sn string, received ...string) map[string]any {
	t.Helper()
	body, _ := json.Marshal(map[string]any{"receivedIds": received})
	rec := r.do("POST", "/evenhub/"+secret+"/notify", sn, string(body))
	if rec.Code != 200 {
		t.Fatalf("poll: %d %s", rec.Code, rec.Body)
	}
	var out struct {
		Notification map[string]any `json:"notification"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	return out.Notification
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
	if r.hub.Device() != "" {
		t.Error("a wrong key taught the serial number")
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
	if r.hub.Device() != "" {
		t.Error("a request without the serial number set one")
	}
}

func TestSerialNumberIsLearned(t *testing.T) {
	r := newRig(t)
	r.do("GET", "/evenhub/widget?key="+key, serial, "")
	if got := r.hub.Device(); got != serial {
		t.Fatalf("device %q", got)
	}
	r.do("GET", "/evenhub/widget?key="+key, "bad serial with spaces", "")
	r.do("GET", "/evenhub/widget?key="+key, strings.Repeat("A", 65), "")
	if got := r.hub.Device(); got != serial {
		t.Errorf("an odd serial number replaced it: %q", got)
	}
	r.do("GET", "/evenhub/widget?key="+key, "SN-FAKE-0002", "") // the owner's new glasses
	if got := r.hub.Device(); got != "SN-FAKE-0002" {
		t.Errorf("device %q", got)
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

func TestNotifyAccess(t *testing.T) {
	r := newRig(t)
	r.hub.Notify("deadlines", "a", "Новый срок: ДЗ 3", "ср 09.12 · Линал")
	// the glasses are not known yet: no one is let in
	if rec := r.do("POST", "/evenhub/"+secret+"/notify", "", `{"receivedIds":[]}`); rec.Code != 403 {
		t.Errorf("no serial number known: %d", rec.Code)
	}
	if rec := r.do("POST", "/evenhub/"+secret+"/notify", serial, `{"receivedIds":[]}`); rec.Code != 403 {
		t.Errorf("a serial number nobody taught: %d", rec.Code)
	}
	r.do("GET", "/evenhub/widget?key="+key, serial, "")
	if rec := r.do("POST", "/evenhub/"+secret+"/notify", "", `{"receivedIds":[]}`); rec.Code != 403 {
		t.Errorf("without a serial number: %d", rec.Code)
	}
	if rec := r.do("POST", "/evenhub/"+secret+"/notify", "SN-OTHER-0009", `{"receivedIds":[]}`); rec.Code != 403 {
		t.Errorf("another serial number: %d", rec.Code)
	}
	if rec := r.do("POST", "/evenhub/wrong-secret-0123456789/notify", serial, `{"receivedIds":[]}`); rec.Code != 404 {
		t.Errorf("a wrong secret: %d", rec.Code)
	}
	if rec := r.do("POST", "/evenhub/"+key+"/notify", serial, `{"receivedIds":[]}`); rec.Code != 404 {
		t.Errorf("the widget's key as the secret: %d", rec.Code)
	}
	if rec := r.do("GET", "/evenhub/"+secret+"/notify", serial, ""); rec.Code != 405 {
		t.Errorf("GET: %d", rec.Code)
	}
	if rec := r.do("POST", "/evenhub/"+secret+"/notify", serial, `{not json`); rec.Code != 400 {
		t.Errorf("a broken body: %d", rec.Code)
	}
	if rec := r.do("POST", "/evenhub/"+secret+"/notify", serial, strings.Repeat("x", BodyMax+1)); rec.Code != 413 {
		t.Errorf("a long body: %d", rec.Code)
	}
	if n, _ := r.hub.Queue.Len(); n != 1 {
		t.Errorf("a refused poll changed the queue: %d", n)
	}
	rec := r.do("POST", "/evenhub/"+secret+"/notify", serial, `{"receivedIds":[]}`)
	if rec.Code != 200 || rec.Header().Get("Cache-Control") != "no-store" {
		t.Errorf("%d %v", rec.Code, rec.Header())
	}
}

func TestNotifyQueue(t *testing.T) {
	r := newRig(t)
	r.do("GET", "/evenhub/widget?key="+key, serial, "")
	if got := r.poll(t, serial); got["available"] != false || len(got) != 1 {
		t.Fatalf("an empty queue: %v", got)
	}
	r.hub.Notify("deadlines", "deadline-1", "Новый срок: ДЗ 3", "ср 09.12 · Линал")
	r.hub.Notify("reminders", "reminder-eve-2026-12-08", "Завтра срок", "ДЗ 4 · Алгоритмы")
	first := r.poll(t, serial)
	if first["available"] != true || first["title"] != "Новый срок: ДЗ 3" || first["description"] != "ср 09.12 · Линал" {
		t.Fatalf("%v", first)
	}
	id := first["id"].(string)
	// the head stays until its id comes back; the same again until then
	if again := r.poll(t, serial); again["id"] != id {
		t.Errorf("the head moved without an acknowledgment: %v", again)
	}
	if again := r.poll(t, serial, "n999999", "garbage", ""); again["id"] != id { // unknown ids change nothing
		t.Errorf("an unknown id took the head: %v", again)
	}
	second := r.poll(t, serial, id)
	if second["title"] != "Завтра срок" || second["id"] == id {
		t.Fatalf("%v", second)
	}
	// an acknowledgment is idempotent
	if again := r.poll(t, serial, id); again["id"] != second["id"] {
		t.Errorf("a repeated acknowledgment took the next one: %v", again)
	}
	if last := r.poll(t, serial, id, second["id"].(string)); last["available"] != false {
		t.Errorf("the queue is not empty: %v", last)
	}
}

func TestNotifyKindsTagsAndIDs(t *testing.T) {
	r := newRig(t)
	r.do("GET", "/evenhub/widget?key="+key, serial, "")
	for _, kind := range []string{"failures", "llm", ""} {
		r.hub.Notify(kind, "", "Сбой", "Источник не отвечает")
	}
	if n, _ := r.hub.Queue.Len(); n != 0 {
		t.Errorf("a failure went to the glasses: %d", n)
	}
	r.hub.Notify("deadlines", "deadline-1", "Срок: ДЗ 3", "ср 09.12")
	r.hub.Notify("deadlines", "deadline-1", "Срок перенесён: ДЗ 3", "ср 09.12 → пт 11.12") // moved: replaces the news
	got := r.poll(t, serial)
	if got["title"] != "Срок перенесён: ДЗ 3" {
		t.Fatalf("%v", got)
	}
	if n, _ := r.hub.Queue.Len(); n != 1 {
		t.Errorf("%d events", n)
	}
	// an id is never used twice, though the same news comes back: the app drops an id it has shown
	id := got["id"].(string)
	r.poll(t, serial, id)
	r.hub.Notify("deadlines", "deadline-1", "Срок перенесён: ДЗ 3", "пт 11.12 → ср 09.12")
	if back := r.poll(t, serial); back["id"] == id || back["available"] != true {
		t.Errorf("a repeated id: %v", back)
	}
}

func TestNotifyQuietHoursWait(t *testing.T) {
	r := newRig(t)
	r.do("GET", "/evenhub/widget?key="+key, serial, "")
	quiet := true
	r.hub.Quiet = func() bool { return quiet }
	r.hub.Notify("reminders", "r", "Завтра срок", "ДЗ 4")
	if got := r.poll(t, serial); got["available"] != false {
		t.Errorf("a notification in the quiet hours: %v", got)
	}
	quiet = false
	if got := r.poll(t, serial); got["available"] != true {
		t.Errorf("it did not wait: %v", got)
	}
}

func TestQueueLimits(t *testing.T) {
	r := newRig(t)
	q := r.hub.Queue
	for i := 0; i < MaxQueue+5; i++ {
		if err := q.Add("", "Срок "+string(rune('A'+i%26)), "текст", r.now); err != nil {
			t.Fatal(err)
		}
	}
	if n, _ := q.Len(); n != MaxQueue {
		t.Errorf("%d events kept", n)
	}
	head, _ := q.Poll(nil, r.now, false)
	if head.ID != "n6" { // the first five went
		t.Errorf("the head is %s", head.ID)
	}
	// the TTL
	if head, _ := q.Poll(nil, r.now.Add(TTL+time.Minute), false); head != nil {
		t.Errorf("an event outlived its TTL: %+v", head)
	}
	if n, _ := q.Len(); n != 0 {
		t.Errorf("%d events after the TTL", n)
	}
}

func TestEventText(t *testing.T) {
	r := newRig(t)
	q := r.hub.Queue
	if err := q.Add("", strings.Repeat("Ж", 150), strings.Repeat("щ", 1500), r.now); err != nil {
		t.Fatal(err)
	}
	if err := q.Add("", "  ", "  ", r.now); err == nil {
		t.Error("an empty event was queued")
	}
	if err := q.Add("", "Только заголовок", "", r.now); err != nil {
		t.Fatal(err)
	}
	e, _ := q.Poll(nil, r.now, false)
	if n := len([]rune(e.Title)); n != TitleMax || !strings.HasSuffix(e.Title, "…") {
		t.Errorf("title of %d characters", n)
	}
	if n := len([]rune(e.Description)); n != DescriptionMax {
		t.Errorf("description of %d characters", n)
	}
	e, _ = q.Poll([]string{e.ID}, r.now, false)
	if e.Title != "Только заголовок" || e.Description != "Только заголовок" { // the app wants a text
		t.Errorf("%+v", e)
	}
}

func TestRoutesAreOffWithoutSecrets(t *testing.T) {
	r := newRig(t)
	r.hub.Key, r.hub.Secret = "", ""
	mux := http.NewServeMux()
	r.hub.Routes(mux)
	for _, target := range []string{"/evenhub/widget?key=", "/evenhub/deadlines"} {
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, httptest.NewRequest("GET", target, nil))
		if rec.Code != 404 {
			t.Errorf("%s: %d", target, rec.Code)
		}
	}
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest("POST", "/evenhub//notify", nil))
	if rec.Code == 200 {
		t.Error("notify is on without a secret")
	}
}
