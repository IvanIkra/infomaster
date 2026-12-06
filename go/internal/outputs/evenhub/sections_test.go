package evenhub

import (
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/IvanIkra/infomaster/go/internal/directory"
	"github.com/IvanIkra/infomaster/go/internal/processing/todo"
)

func f(v float64) *float64 { return &v }

// Made-up courses and news, as the web app's lenses give them.
func sampleCourses() []Course {
	return []Course{
		{Title: "Линал", Now: f(7.4), Works: []Work{
			{Label: "ДЗ 1", Value: f(8)}, {Label: "ДЗ 2", Value: f(6), New: true}, {Label: "ДЗ 3", Pending: true},
		}},
		{Title: "История", Works: nil}, // no works: not listed
		{Title: "Алгоритмы", Now: f(8.333), Works: []Work{{Label: "Контест\n2", Value: f(7.25), New: true}}},
	}
}

func sampleNews() []News {
	return []News{
		{ID: 7, Source: "tg", Chat: "Матан", PostedAt: "2026-12-07T08:05:00", Short: "Пара переносится", Full: " Пара в четверг переносится. "},
		{ID: 8, Source: "mail", PostedAt: "2026-12-06T20:00:00", Short: "Запись на майнор"},
		{ID: 9, Source: "tg", Chat: "Линал", PostedAt: "2026-12-04T10:00:00", Short: "Решения"},
	}
}

func decode[T any](t *testing.T, body []byte) T {
	t.Helper()
	var out T
	if err := json.Unmarshal(body, &out); err != nil {
		t.Fatalf("%v: %s", err, body)
	}
	return out
}

func TestSectionsNeedTheKey(t *testing.T) {
	r := newRig(t)
	for _, target := range []string{"/evenhub/home", "/evenhub/grades?key=x", "/evenhub/news?key=", "/evenhub/rooms?key=no"} {
		if rec := r.do("GET", target, "", ""); rec.Code != 401 {
			t.Errorf("%s: %d", target, rec.Code)
		}
	}
	if rec := r.do("POST", "/evenhub/done?key=wrong&id=x", "", ""); rec.Code != 401 {
		t.Errorf("done: %d", rec.Code)
	}
}

func TestGradesAndNews(t *testing.T) {
	r := newRig(t) // now: Mon 07.12, 12:00 in Moscow
	r.hub.Grades = func() ([]Course, error) { return sampleCourses(), nil }
	r.hub.News = func() ([]News, error) { return sampleNews(), nil }

	rec := r.do("GET", "/evenhub/grades?key="+key, "", "")
	if rec.Code != 200 || rec.Header().Get("Access-Control-Allow-Origin") != "*" {
		t.Fatalf("%d %v", rec.Code, rec.Header())
	}
	grades := decode[struct{ Courses []courseOut }](t, rec.Body.Bytes()).Courses
	want := []courseOut{
		{Title: "Линал", Now: "7.4", New: 1, Works: []workOut{{"ДЗ 1", "8", false, false}, {"ДЗ 2", "6", true, false},
			{"ДЗ 3", "", false, true}}},
		{Title: "Алгоритмы", Now: "8.33", New: 1, Works: []workOut{{"Контест 2", "7.25", true, false}}},
	}
	if !reflect.DeepEqual(grades, want) {
		t.Errorf("grades:\n%+v\n%+v", grades, want)
	}

	news := decode[struct{ Items []newsOut }](t, r.do("GET", "/evenhub/news?key="+key, "", "").Body.Bytes()).Items
	if len(news) != 3 || news[0].When != "08:05" || news[0].Chat != "Матан" || news[0].Full != "Пара в четверг переносится." ||
		news[1].When != "вчера" || news[1].Chat != "почта" || news[2].When != "04.12" {
		t.Errorf("news: %+v", news)
	}

	home := decode[homeOut](t, r.do("GET", "/evenhub/home?key="+key, "", "").Body.Bytes())
	if home.Grades.New != 2 || home.Grades.Latest != "Линал 6 · Алгоритмы 7.25" || home.News.Count != 3 ||
		home.News.Latest != "Пара переносится" {
		t.Errorf("home: %+v", home)
	}

	// a source that fails leaves its tile empty, not the screen
	r.hub.News = func() ([]News, error) { return nil, errors.New("disk") }
	r.list.shown = []todo.Deadline{deadline("Линал", "ДЗ 2", -1), deadline("Линал", "ДЗ 3", 0), deadline("", "Эссе", 2)}
	rec = r.do("GET", "/evenhub/home?key="+key, "", "")
	home = decode[homeOut](t, rec.Body.Bytes())
	if rec.Code != 200 || home.News.Count != 0 || home.Deadlines.Count != 3 || home.Deadlines.Overdue != 1 ||
		home.Deadlines.Next != "сегодня" {
		t.Errorf("home: %d %+v", rec.Code, home)
	}
	if rec := r.do("GET", "/evenhub/news?key="+key, "", ""); rec.Code != 503 {
		t.Errorf("news that fails: %d %s", rec.Code, rec.Body)
	}
}

type fakeRooms struct {
	around directory.Around
	day    directory.Day
	err    error
	asked  []string
}

func (f *fakeRooms) Where(context.Context) (directory.Around, error) { return f.around, f.err }
func (f *fakeRooms) Buildings(context.Context) ([]directory.Building, error) {
	return []directory.Building{{ID: "58", Name: "Покровский бульвар, 11", Cluster: "Покровка"}, {ID: "12", Name: "Мясницкая, 20"}}, nil
}
func (f *fakeRooms) Day(_ context.Context, building, date string) (directory.Day, error) {
	f.asked = append(f.asked, building+" "+date)
	return f.day, nil
}

func pair(n int, start, end string, now bool, free ...string) directory.Pair {
	return directory.Pair{Slot: directory.Slot{N: n, Start: start, End: end}, From: "2026-12-07T" + start, To: "2026-12-07T" + end,
		Now: now, Free: free}
}

func TestRooms(t *testing.T) {
	r := newRig(t)
	fake := &fakeRooms{around: directory.Around{Building: "58"}, day: directory.Day{
		Pairs: []directory.Pair{
			pair(3, "12:10", "13:30", true, "r1", "r2", "r3"),
			pair(4, "14:00", "15:20", false, "r2", "r3"),
			pair(5, "15:40", "17:00", false, "r3", "r1"),
		},
		Rooms: []directory.Room{{ID: "r1", Name: "R101"}, {ID: "r2", Name: "R202"}, {ID: "r3", Name: "S303"}},
	}}
	fake.day.Pairs[0].From = "2026-12-07T12:00" // the pair going on: from now
	r.hub.Rooms = fake
	rec := r.do("GET", "/evenhub/rooms?key="+key, "", "")
	got := decode[roomsOut](t, rec.Body.Bytes())
	want := roomsOut{Building: "Покровский бульвар, 11", From: "12:00", To: "13:30",
		Items: []roomOut{{"S303", "17:00"}, {"R202", "15:20"}, {"R101", "13:30"}}}
	if rec.Code != 200 || !reflect.DeepEqual(got, want) || !reflect.DeepEqual(fake.asked, []string{"58 2026-12-07"}) {
		t.Errorf("%d %+v %v", rec.Code, got, fake.asked)
	}

	fake.day.Pairs = nil // the day's pairs are over
	got = decode[roomsOut](t, r.do("GET", "/evenhub/rooms?key="+key, "", "").Body.Bytes())
	if got.Items == nil || len(got.Items) != 0 || got.Building == "" {
		t.Errorf("no pairs: %+v", got)
	}

	fake.err = directory.ErrNoLogin
	rec = r.do("GET", "/evenhub/rooms?key="+key, "", "")
	if rec.Code != 400 || !strings.Contains(rec.Body.String(), "Войдите в HSE App X") {
		t.Errorf("no login: %d %s", rec.Code, rec.Body)
	}
	fake.err = errors.New("timeout")
	if rec := r.do("GET", "/evenhub/rooms?key="+key, "", ""); rec.Code != 400 || !strings.Contains(rec.Body.String(), "не отвечает") {
		t.Errorf("no answer: %d %s", rec.Code, rec.Body)
	}
	// the plugin may ask for its own language, whatever the app's
	rec = r.do("GET", "/evenhub/rooms?lang=en&key="+key, "", "")
	if rec.Code != 400 || !strings.Contains(rec.Body.String(), "is not answering") {
		t.Errorf("in English: %d %s", rec.Code, rec.Body)
	}
	if rec := r.do("GET", "/evenhub/rooms?lang=xx&key="+key, "", ""); !strings.Contains(rec.Body.String(), "не отвечает") {
		t.Errorf("an unknown language: %s", rec.Body)
	}
}

func TestDone(t *testing.T) {
	r := newRig(t)
	own := deadline("", "Эссе", 1)
	own.Source = "ha"
	r.list.shown = []todo.Deadline{deadline("Линал", "ДЗ 3", 0), own}
	type call struct{ uid, source string }
	var calls []call
	r.hub.Done = func(_ context.Context, uid, source string) error {
		calls = append(calls, call{uid, source})
		if source == "ha" {
			return &Refusal{"refused for the test"}
		}
		return nil
	}
	items := decode[struct{ Items []Item }](t, r.do("GET", "/evenhub/deadlines?key="+key, "", "").Body.Bytes()).Items

	rec := r.do("POST", "/evenhub/done?key="+key+"&id="+items[0].ID, "", "")
	if rec.Code != 200 || rec.Header().Get("Access-Control-Allow-Origin") != "*" || len(calls) != 1 ||
		calls[0] != (call{items[0].ID, items[0].Source}) {
		t.Fatalf("%d %s %v", rec.Code, rec.Body, calls)
	}
	rec = r.do("POST", "/evenhub/done?key="+key+"&id="+items[1].ID, "", "")
	if rec.Code != 400 || rec.Body.String() != `{"error":"refused for the test"}` {
		t.Errorf("a refusal: %d %s", rec.Code, rec.Body)
	}
	// only a deadline of the list: another id is not passed on
	for _, target := range []string{"/evenhub/done?key=" + key + "&id=elsewhere-1", "/evenhub/done?key=" + key} {
		rec = r.do("POST", target, "", "")
		if rec.Code != 400 || !strings.Contains(rec.Body.String(), "уже нет") || len(calls) != 2 {
			t.Errorf("%s: %d %s %v", target, rec.Code, rec.Body, calls)
		}
	}
	if rec := r.do("GET", "/evenhub/done?key="+key+"&id="+items[0].ID, "", ""); rec.Code != 405 {
		t.Errorf("GET done: %d", rec.Code)
	}
}

func TestSectionsPreflight(t *testing.T) {
	r := newRig(t)
	for _, path := range []string{"/evenhub/home", "/evenhub/grades", "/evenhub/news", "/evenhub/rooms", "/evenhub/done"} {
		rec := r.do("OPTIONS", path, "", "")
		if rec.Code != 204 || rec.Header().Get("Access-Control-Allow-Origin") != "*" ||
			!strings.Contains(rec.Header().Get("Access-Control-Allow-Methods"), "POST") ||
			!strings.Contains(rec.Header().Get("Access-Control-Allow-Headers"), "X-EvenHub-Device-SN") {
			t.Errorf("%s: %d %v", path, rec.Code, rec.Header())
		}
	}
}
