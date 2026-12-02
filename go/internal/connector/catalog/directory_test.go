package catalog_test

import (
	"strings"
	"testing"

	"github.com/IvanIkra/infomaster/go/internal/collectors/hseapp"
	"github.com/IvanIkra/infomaster/go/internal/directory"
)

// HSE App X's search, timetables and free rooms (D93, D94), against a fake API.
func TestDirectoryTools(t *testing.T) {
	f := setup(t)
	fake := directory.NewFake()
	f.services.Directory = directory.New(fake, f.schedule, f.clock.now)
	f.register()

	found := f.data("search_people", map[string]any{"query": "Пет"})
	equal(t, len(list(found["people"])), 2)
	equal(t, obj(list(found["groups"])[0])["id"], "ruz900")
	check(t, strings.Contains(f.refused("search_people", map[string]any{"query": "П"}), "at least 2"), "short")

	tt := f.data("get_hse_timetable", map[string]any{"kind": "room", "id": "ruz1046", "days": 2})
	equal(t, tt["start"], "2026-10-20")
	equal(t, len(list(tt["classes"])), 3)
	equal(t, obj(list(tt["classes"])[0])["type"], "Lecture")
	check(t, strings.Contains(f.refused("get_hse_timetable", map[string]any{"kind": "group", "id": " "}),
		"kind: person, group or room"), "id")
	f.refused("get_hse_timetable", map[string]any{"kind": "teacher", "id": "x"})

	// By default the building of the class going on or next today (Algebra at 13:00, Pokrovka) for an hour
	rooms := f.data("find_free_rooms", map[string]any{})
	equal(t, obj(rooms["building"])["id"], "58")
	equal(t, rooms["start"], "2026-10-20T12:00")
	equal(t, rooms["end"], "2026-10-20T13:00")
	equal(t, len(list(rooms["rooms"])), 4)
	rooms = f.data("find_free_rooms", map[string]any{"building": "Мясницкая", "start": "2026-10-21T09:30",
		"seats": 30, "facilities": []any{"FACILITY_PROJECTOR"}})
	equal(t, obj(rooms["building"])["id"], "15")
	equal(t, rooms["end"], "2026-10-21T10:30")
	body := fake.Requests("POST /rooms/free")[1].Body
	equal(t, body["capacity_gte"], 30.0)
	check(t, strings.Contains(f.refused("find_free_rooms", map[string]any{"building": "Строгино"}),
		"no such building; there are: Мясницкая ул., д. 11 (Мясницкая)"), "building")
	check(t, strings.Contains(f.refused("find_free_rooms", map[string]any{"start": "13:00"}), "Moscow local time"),
		"start")

	fake.Answers["GET /v3/dump/search"] = hseapp.ErrNoLogin
	check(t, strings.Contains(f.refused("search_people", map[string]any{"query": "Петров"}),
		"HSE App X needs a login"), "login")
}

// Without the directory the tools are not there.
func TestNoDirectoryNoTools(t *testing.T) {
	f := setup(t).register()
	check(t, f.conn.Registry.Tool("find_free_rooms") == nil, "a tool without its part")
}
