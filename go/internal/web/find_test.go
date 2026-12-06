package web

import (
	"encoding/json"
	"fmt"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/IvanIkra/infomaster/go/internal/clock"
	appx "github.com/IvanIkra/infomaster/go/internal/collectors/hseapp"
	"github.com/IvanIkra/infomaster/go/internal/directory"
)

func directoryHarness(t *testing.T) (*harness, *directory.Fake, string) {
	h := newHarness(t, options{screens: true})
	fake := directory.NewFake()
	h.app.Parts.Directory = directory.New(fake, h.sch, h.clock.now)
	h.serve()
	return h, fake, h.logIn(iphone)
}

func decoded(t *testing.T, body string) map[string]any {
	t.Helper()
	var value map[string]any
	if err := json.Unmarshal([]byte(body), &value); err != nil {
		t.Fatal(body, err)
	}
	return value
}

func TestFindPeopleGroupsAndRooms(t *testing.T) {
	h, _, token := directoryHarness(t)
	r := h.call("GET", "/find?q="+url.QueryEscape("Пет"), nil, req{token: token})
	if r.Code != 200 {
		t.Fatal(r.Code, r.Body)
	}
	found := decoded(t, r.Body.String())
	people := found["people"].([]any)
	if len(people) != 2 || people[0].(map[string]any)["id"] != "apetrova@example.edu" ||
		len(found["groups"].([]any)) != 1 || len(found["rooms"].([]any)) != 1 ||
		cyrillicIn(found["rooms"].([]any)[0].(map[string]any)["subtitle"].(string)) {
		t.Fatal(found)
	}
	r = h.call("GET", "/find/person?email=apetrova%40example.edu", nil, req{token: token})
	if person := decoded(t, r.Body.String()); r.Code != 200 || person["timetable"] != true {
		t.Fatal(r.Code, r.Body)
	}
	if r = h.call("GET", "/find?q=x", nil, req{}); r.Code != 401 {
		t.Fatal("open without a session", r.Code)
	}
}

func TestFindTimetableFromMonday(t *testing.T) {
	h, fake, token := directoryHarness(t)
	r := h.call("GET", "/find/timetable?kind=group&id=ruz900", nil, req{token: token})
	if r.Code != 200 {
		t.Fatal(r.Code, r.Body)
	}
	answer := decoded(t, r.Body.String())
	days := answer["days"].([]any)
	if answer["start"] != "2026-10-19" || answer["today"] != "2026-10-20" || len(days) != 7 {
		t.Fatal(answer)
	}
	tuesday := days[1].(map[string]any)
	if tuesday["date"] != "2026-10-20" || len(tuesday["lessons"].([]any)) != 2 ||
		len(days[2].(map[string]any)["lessons"].([]any)) != 1 || len(days[0].(map[string]any)["lessons"].([]any)) != 0 {
		t.Fatal(days)
	}
	if path := fake.Calls[0].Path; !strings.Contains(path, "start=2026-10-19") || !strings.Contains(path, "end=2026-10-25") {
		t.Fatal(path)
	}
	r = h.call("GET", "/find/timetable?kind=room&id=ruz1046&start=2026-10-21&days=1", nil, req{token: token})
	if answer := decoded(t, r.Body.String()); r.Code != 200 || answer["start"] != "2026-10-21" ||
		len(answer["days"].([]any)) != 1 {
		t.Fatal(r.Code, r.Body)
	}
	for _, bad := range []string{"kind=teacher&id=x", "kind=room&id=ruz1&days=99", "kind=room&id=ruz1&start=21.10"} {
		if r = h.call("GET", "/find/timetable?"+bad, nil, req{token: token}); r.Code != 400 {
			t.Fatal(bad, r.Code, r.Body)
		}
	}
}

func TestRoomsStartFromTheNextClass(t *testing.T) {
	h, _, token := directoryHarness(t)
	r := h.call("GET", "/rooms", nil, req{token: token})
	if r.Code != 200 {
		t.Fatal(r.Code, r.Body)
	}
	state := decoded(t, r.Body.String())
	class := state["class"].(map[string]any)
	if state["building"] != "58" || class["start"] != "2026-10-20T13:00" || state["now"] != "2026-10-20T12:00" ||
		len(state["buildings"].([]any)) != 3 || len(state["slots"].([]any)) != 7 {
		t.Fatal(state)
	}
	// On Friday morning the class is in the other building of Pokrovka
	h.clock.mu.Lock()
	h.clock.at = time.Date(2026, 10, 23, 8, 0, 0, 0, clock.TZ).UTC()
	h.clock.mu.Unlock()
	state = decoded(t, h.call("GET", "/rooms", nil, req{token: token}).Body.String())
	if state["building"] != "12" || state["class"].(map[string]any)["building"] != "Trekhsvyat" {
		t.Fatal(state)
	}
	// The buildings in English (D111), by area and name; in Russian as HSE App X names them
	first := state["buildings"].([]any)[0].(map[string]any)
	if first["name"] != "Myasnitskaya St, 11" || first["cluster"] != "Myasnitskaya" {
		t.Fatal(state["buildings"])
	}
	h.app.Lang = func() string { return "ru" }
	state = decoded(t, h.call("GET", "/rooms", nil, req{token: token}).Body.String())
	if state["class"].(map[string]any)["building"] != "Трёхсвят" ||
		state["buildings"].([]any)[0].(map[string]any)["cluster"] != "Мясницкая" {
		t.Fatal(state)
	}
	h.app.Lang = func() string { return "en" }
	// In the evening no class is left: home
	h.clock.mu.Lock()
	h.clock.at = time.Date(2026, 10, 23, 20, 0, 0, 0, clock.TZ).UTC()
	h.clock.mu.Unlock()
	state = decoded(t, h.call("GET", "/rooms", nil, req{token: token}).Body.String())
	if state["building"] != "58" || state["class"] != nil {
		t.Fatal(state)
	}
}

func TestFreeRooms(t *testing.T) {
	h, fake, token := directoryHarness(t)
	r := h.call("GET", "/rooms/free?building=58&from=2026-10-20T13:00&to=2026-10-20T14:20&seats=20"+
		"&facilities=FACILITY_PROJECTOR,FACILITY_SOCKET", nil, req{token: token})
	if r.Code != 200 {
		t.Fatal(r.Code, r.Body)
	}
	answer := decoded(t, r.Body.String())
	if len(answer["rooms"].([]any)) != 4 || answer["from"] != "2026-10-20T13:00" {
		t.Fatal(answer)
	}
	body := fake.Requests("POST /rooms/free")[0].Body
	if body["date_from"] != "2026-10-20T10:00:00Z" || body["capacity_gte"] != 20.0 || len(body["facilities"].([]any)) != 2 {
		t.Fatal(body)
	}
	for _, bad := range []string{"building=58&from=13:00&to=14:00", "building=58&from=2026-10-20T13:00&to=2026-10-20T12:00",
		"building=58&from=2026-10-20T13:00&to=2026-10-20T14:00&seats=-1",
		"building=58&from=2026-10-20T13:00&to=2026-10-20T14:00&facilities=POOL"} {
		if r = h.call("GET", "/rooms/free?"+bad, nil, req{token: token}); r.Code != 400 {
			t.Fatal(bad, r.Code, r.Body)
		}
	}
}

func TestRoomsDay(t *testing.T) {
	h, fake, token := directoryHarness(t)
	r := h.call("GET", "/rooms/day?building=58&date=2026-10-20", nil, req{token: token})
	if r.Code != 200 {
		t.Fatal(r.Code, r.Body)
	}
	day := decoded(t, r.Body.String())
	pairs := day["pairs"].([]any)
	first := pairs[0].(map[string]any)
	// 12:00: pair 2 goes on; the owner's Algebra is pair 3
	if len(pairs) != 6 || first["n"] != 2.0 || first["now"] != true || first["from"] != "2026-10-20T12:00" ||
		len(day["rooms"].([]any)) != 4 || fmt.Sprint(day["mine"]) != "[3]" {
		t.Fatal(day)
	}
	if len(fake.Requests("POST /rooms/free")) != 6 {
		t.Fatal(fake.Calls)
	}
	for _, bad := range []string{"building=58", "building=58&date=2026-10-19", "date=2026-10-20"} {
		if r = h.call("GET", "/rooms/day?"+bad, nil, req{token: token}); r.Code != 400 {
			t.Fatal(bad, r.Code, r.Body)
		}
	}
}

func TestDirectoryFailures(t *testing.T) {
	h, fake, token := directoryHarness(t)
	fake.Answers["GET /v3/dump/search"] = appx.ErrNoLogin
	r := h.call("GET", "/find?q=Петров", nil, req{token: token})
	if r.Code != 409 || !strings.Contains(r.Body.String(), "Log in to HSE App X") {
		t.Fatal(r.Code, r.Body)
	}
	fake.Answers["GET /v3/dump/search"] = &appx.HTTPError{Status: 500, Message: "Internal Server Error"}
	if r = h.call("GET", "/find?q=Петров", nil, req{token: token}); r.Code != 502 ||
		!strings.Contains(r.Body.String(), "HTTP 500") {
		t.Fatal(r.Code, r.Body)
	}

	plain := newHarness(t, options{screens: true}).serve()
	token = plain.logIn(iphone)
	if r = plain.call("GET", "/rooms", nil, req{token: token}); r.Code != 503 {
		t.Fatal(r.Code, r.Body)
	}
}

func TestFindOneKind(t *testing.T) {
	h, fake, token := directoryHarness(t)
	r := h.call("GET", "/find?q=Пет&kind=student", nil, req{token: token})
	if r.Code != 200 || !strings.HasSuffix(fake.Calls[len(fake.Calls)-1].Path, "&type=STUDENT") {
		t.Fatal(r.Code, r.Body, fake.Calls)
	}
	if r = h.call("GET", "/find?q=Пет&kind=pool", nil, req{token: token}); r.Code != 400 {
		t.Fatal(r.Code, r.Body)
	}
}

func TestPhotoAndTeachers(t *testing.T) {
	h := newHarness(t, options{screens: true})
	d := directory.New(directory.NewFake(), h.sch, h.clock.now)
	d.HTTP = directory.FakePhotos()
	h.app.Parts.Directory = d
	h.serve()
	token := h.logIn(iphone)
	r := h.call("GET", "/find/photo?u="+url.QueryEscape(directory.FakePhoto), nil, req{token: token})
	if r.Code != 200 || r.Header().Get("Content-Type") != "image/png" ||
		r.Header().Get("X-Content-Type-Options") != "nosniff" || !strings.HasPrefix(r.Body.String(), "\x89PNG") {
		t.Fatal(r.Code, r.Header(), r.Body)
	}
	if r = h.call("GET", "/find/photo?u="+url.QueryEscape("http://127.0.0.1/x.png"), nil, req{token: token}); r.Code != 400 {
		t.Fatal(r.Code, r.Body)
	}
	if r = h.call("GET", "/find/photo?u="+url.QueryEscape(directory.FakePhoto), nil, req{}); r.Code != 401 {
		t.Fatal("a photo without a session:", r.Code)
	}
	teachers := decoded(t, h.call("GET", "/find/teachers", nil, req{token: token}).Body.String())["teachers"].([]any)
	if len(teachers) != 1 || teachers[0].(map[string]any)["email"] != "apetrova@example.edu" {
		t.Fatal(teachers)
	}
}

func TestFavourites(t *testing.T) {
	h := newHarness(t, options{screens: true, connector: true})
	fake := directory.NewFake()
	h.app.Parts.Directory = directory.New(fake, h.sch, h.clock.now)
	h.serve().in()
	// HSE App X's are brought over once
	favourites := list(h.read("/find/favourites")["favourites"])
	if len(favourites) != 1 || obj(favourites[0])["id"] != "msidorova@example.edu" ||
		obj(favourites[0])["photo"] != directory.FakePhoto {
		t.Fatal(favourites)
	}
	fake.Answers["GET /v3/dump/favourites/me"] = []any{}
	h.ask("POST", "/find/favourites", map[string]any{"on": false, "kind": "person", "id": "msidorova@example.edu",
		"title": "Сидорова Мария"}, 200)
	if len(list(h.read("/find/favourites")["favourites"])) != 0 || len(fake.Requests("GET /v3/dump/favourites")) != 1 {
		t.Fatal("brought over again")
	}
	// A star, journaled; its undo takes it away
	star := h.ask("POST", "/find/favourites", map[string]any{"on": true, "kind": "room", "id": "ruz1046",
		"title": "R507", "subtitle": "Покровский б-р, д.11", "photo": "https://evil.example/x.png"}, 200)
	if obj(star["change"])["summary"] != "Starred R507" {
		t.Fatal(star)
	}
	favourites = list(h.read("/find/favourites")["favourites"])
	if len(favourites) != 1 || obj(favourites[0])["kind"] != "room" || obj(favourites[0])["photo"] != nil {
		t.Fatal(favourites)
	}
	h.undo(star["change"])
	if len(list(h.read("/find/favourites")["favourites"])) != 0 {
		t.Fatal("not undone")
	}
	for _, bad := range []map[string]any{{"on": true, "kind": "pool", "id": "x", "title": "x"},
		{"on": true, "kind": "room", "id": "", "title": "x"}} {
		h.ask("POST", "/find/favourites", bad, 400)
	}
}

func TestFavouritesWaitForALogin(t *testing.T) {
	h := newHarness(t, options{screens: true, connector: true})
	fake := directory.NewFake()
	fake.Answers["GET /v3/dump/favourites/me"] = appx.ErrNoLogin
	h.app.Parts.Directory = directory.New(fake, h.sch, h.clock.now)
	h.serve().in()
	if len(list(h.read("/find/favourites")["favourites"])) != 0 {
		t.Fatal("favourites")
	}
	delete(fake.Answers, "GET /v3/dump/favourites/me")
	fake.Answers["GET /v3/dump/favourites/me"] = directory.NewFake().Answers["GET /v3/dump/favourites/me"]
	if len(list(h.read("/find/favourites")["favourites"])) != 1 {
		t.Fatal("not brought over after the login")
	}
}

func TestRoomCardRoute(t *testing.T) {
	h, _, token := directoryHarness(t)
	card := decoded(t, h.call("GET", "/find/room?id=ruz1046", nil, req{token: token}).Body.String())
	if card["name"] != "R507" || len(card["busy"].([]any)) != 3 || card["address"] != "Pokrovsky Blvd, 11" {
		t.Fatal(card)
	}
	if r := h.call("GET", "/find/room?id=../me", nil, req{token: token}); r.Code != 400 {
		t.Fatal(r.Code, r.Body)
	}
}

func cyrillicIn(text string) bool {
	for _, r := range text {
		if r >= 'А' && r <= 'я' || r == 'ё' || r == 'Ё' {
			return true
		}
	}
	return false
}
