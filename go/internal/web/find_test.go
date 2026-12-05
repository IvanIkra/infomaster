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
		len(found["groups"].([]any)) != 1 || len(found["rooms"].([]any)) != 1 {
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
	if state["building"] != "12" || state["class"].(map[string]any)["building"] != "Трёхсвят" {
		t.Fatal(state)
	}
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
