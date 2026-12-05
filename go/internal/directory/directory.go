// Package directory is what HSE App X knows beyond the deadlines (D93, D94): people, groups and rooms of its search,
// a person's card, the timetable of a person, a group or a room, the buildings and the rooms free in a window.
//
// Everything is read when asked, through HseApp.Call, with the deadlines' tokens: one refresh at a time, so the
// rotating refresh token is never spent twice. Nothing is stored; the buildings, the pairs' grid and the owner's
// campus are kept in memory for a day. Names and texts are HSE's own, in Russian; the types of classes are the
// timetable's English types (schedule.TypeOf).
package directory

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/IvanIkra/infomaster/go/internal/clock"
	"github.com/IvanIkra/infomaster/go/internal/collectors/hseapp"
	"github.com/IvanIkra/infomaster/go/internal/processing/schedule"
	"github.com/IvanIkra/infomaster/go/internal/pytext"
)

const (
	MaxPeople    = 30             // people a search lists at most
	MaxDays      = 14             // days of a timetable at most
	MaxWindow    = 16 * time.Hour // the longest window of free rooms
	PairLength   = 80 * time.Minute
	HomeBuilding = "58" // Pokrovsky Boulevard 11: the owner's building, and the one a class without a mark is in (D87)
	HomeCampus   = "CAMPUS_MOS"
	KeepFor      = 24 * time.Hour  // the buildings, the grid and the campus
	MinQuery     = 2               // characters a search needs
	DayKeep      = 5 * time.Minute // a day's free rooms by pair
	DaysKept     = 16              // days of free rooms kept at most
)

// Caller is HSE App X's API (hseapp.HseApp.Call).
type Caller interface {
	Call(ctx context.Context, method, path string, body any) (any, error)
}

// ErrNoLogin: HSE App X has no login; the owner logs in from «Machine → HSE App X».
var ErrNoLogin = hseapp.ErrNoLogin

// Directory reads HSE App X's search, timetables and rooms.
type Directory struct {
	API      Caller
	Schedule *schedule.Schedule // the owner's classes: where the free rooms start; nil: from home
	Now      func() time.Time
	HTTP     *http.Client // fetches photos; nil: public addresses only (net.Client)

	mu        sync.Mutex
	buildings kept
	grid      kept
	campus    kept
	me        kept // the owner's email
	teachers  kept
	days      map[string]kept // a building's day of free rooms by pair, by "building date"
	photos    photos
}

type kept struct {
	value any
	at    time.Time
}

// New makes the directory; now nil is clock.NowUTC.
func New(api Caller, sch *schedule.Schedule, now func() time.Time) *Directory {
	if now == nil {
		now = clock.NowUTC
	}
	return &Directory{API: api, Schedule: sch, Now: now}
}

// --- the search ----------------------------------------------------------------------------------------------

// Hit is one result of the search.
type Hit struct {
	Kind     string `json:"kind"`             // person, group, room
	ID       string `json:"id"`               // a person's email; a group's or a room's RUZ id ("ruz45973")
	Title    string `json:"title"`            // a name, a group, a room
	Subtitle string `json:"subtitle"`         // a person's or a group's description, a room's address
	Role     string `json:"role,omitempty"`   // a person: student, staff, …
	Course   int64  `json:"course,omitempty"` // a group's year
	Type     string `json:"type,omitempty"`   // a room's type: «Семинарская»
	Photo    string `json:"photo,omitempty"`  // a person's photo (PhotoPrefix); "" for none
}

// Found is a search's results by kind.
type Found struct {
	Query  string `json:"query"`
	People []Hit  `json:"people"`
	Groups []Hit  `json:"groups"`
	Rooms  []Hit  `json:"rooms"`
}

// SearchKinds are the kinds a search may be narrowed to, by the API's type: people of one role, groups or rooms.
var SearchKinds = map[string]string{"student": "STUDENT", "staff": "STAFF", "group": "GROUP", "room": "AUDITORIUM"}

// Search asks HSE App X for people, groups and rooms at once. A query under two characters finds nothing.
func (d *Directory) Search(ctx context.Context, query string) (Found, error) {
	return d.SearchKind(ctx, query, "")
}

// SearchKind is Search narrowed to one of SearchKinds; "" for all.
func (d *Directory) SearchKind(ctx context.Context, query, kind string) (Found, error) {
	query = pytext.Strip(query)
	found := Found{Query: query, People: []Hit{}, Groups: []Hit{}, Rooms: []Hit{}}
	kinds := []string{"", "GROUP", "AUDITORIUM"}
	if kind != "" {
		only, ok := SearchKinds[kind]
		if !ok {
			return Found{}, &Refused{"kind: student, staff, group or room"}
		}
		kinds = []string{only}
	}
	if pytext.Len(query) < MinQuery {
		return found, nil
	}
	lists := make([][]any, len(kinds))
	errs := make([]error, len(kinds))
	var wg sync.WaitGroup
	for i, kind := range kinds {
		wg.Add(1)
		go func() {
			defer wg.Done()
			path := "/v3/dump/search?q=" + url.QueryEscape(query)
			if kind != "" {
				path += "&type=" + kind
			}
			answer, err := d.API.Call(ctx, "GET", path, nil)
			if err == nil {
				lists[i], _ = answer.([]any)
			}
			errs[i] = err
		}()
	}
	wg.Wait()
	for _, err := range errs {
		if err != nil {
			return Found{}, err
		}
	}
	for i, kind := range kinds {
		for _, entry := range lists[i] {
			switch kind {
			case "", "STUDENT", "STAFF":
				if hit, ok := personHit(entry); ok && len(found.People) < MaxPeople {
					found.People = append(found.People, hit)
				}
			case "GROUP":
				if hit, ok := groupHit(entry); ok {
					found.Groups = append(found.Groups, hit)
				}
			case "AUDITORIUM":
				if hit, ok := roomHit(entry); ok {
					found.Rooms = append(found.Rooms, hit)
				}
			}
		}
	}
	return found, nil
}

func groupHit(entry any) (Hit, bool) {
	item, _ := entry.(map[string]any)
	id := text(item, "id")
	if id == "" || text(item, "label") == "" {
		return Hit{}, false
	}
	hit := Hit{Kind: "group", ID: id, Title: text(item, "label"), Subtitle: text(item, "program_name")}
	if hit.Subtitle == "" {
		hit.Subtitle = text(item, "description")
	}
	hit.Course = number(item, "course")
	return hit, true
}

func roomHit(entry any) (Hit, bool) {
	item, _ := entry.(map[string]any)
	id := text(item, "id")
	if id == "" || text(item, "room") == "" {
		return Hit{}, false
	}
	return Hit{Kind: "room", ID: id, Title: text(item, "room"), Subtitle: text(item, "description"),
		Type: text(item, "auditorium_type")}, true
}

func personHit(entry any) (Hit, bool) {
	item, _ := entry.(map[string]any)
	email, name := text(item, "email"), text(item, "full_name")
	if email == "" || name == "" {
		return Hit{}, false
	}
	return Hit{Kind: "person", ID: email, Title: name, Subtitle: text(item, "description"),
		Role: strings.ToLower(text(item, "type")), Photo: photoOf(item)}, true
}

// Person is a person's card, as HSE App X shows it.
type Person struct {
	Email     string      `json:"email"`
	Name      string      `json:"name"`
	Role      string      `json:"role"`     // student, staff, …
	Subtitle  string      `json:"subtitle"` // HSE's description: a position, a programme
	Timetable bool        `json:"timetable"`
	Photo     string      `json:"photo,omitempty"`
	Birthday  string      `json:"birthday,omitempty"` // YYYY-MM-DD, or --MM-DD when HSE hides the year (most do)
	Mobile    string      `json:"mobile,omitempty"`   // a staff member's mobile, when HSE lists it
	Portal    string      `json:"portal,omitempty"`   // their page on hse.ru
	Positions []Position  `json:"positions"`
	Places    []Place     `json:"places"`
	Studies   []Education `json:"studies"`
}

// Position is a staff member's job.
type Position struct {
	Title string `json:"title"` // «Доцент»
	Unit  string `json:"unit"`  // the unit, from the top: «Учебные подразделения → Факультет …»
	Main  bool   `json:"main"`
	Chief *Hit   `json:"chief,omitempty"` // the unit's head
}

// Place is where a staff member works.
type Place struct {
	Address string `json:"address"`
	Room    string `json:"room"`
	Hours   string `json:"hours"`      // «10:00-18:30»
	Kind    string `json:"hours_kind"` // «Время работы», «Время консультаций»
	Phone   string `json:"phone"`      // the internal phone
	Main    bool   `json:"main"`
}

// Education is a student's programme.
type Education struct {
	Degree  string `json:"degree"` // «Бакалавриат БПМИ261»
	Faculty string `json:"faculty"`
	Program string `json:"program"`
	Group   string `json:"group"`
	Year    int64  `json:"year"` // the year they started
}

// birthday is HSE's birth date as the card shows it: the year only when it is not the placeholder HSE puts for
// others (55 of 60 cards on 05.12.2026 had a year before 1930).
func birthday(value string) string {
	at, err := time.Parse(clock.DateLayout, value)
	if err != nil {
		return ""
	}
	if at.Year() < 1930 || at.Year() > time.Now().Year() {
		return at.Format("--01-02")
	}
	return at.Format(clock.DateLayout)
}

// Person is the card of a person by their email.
func (d *Directory) Person(ctx context.Context, email string) (Person, error) {
	email = pytext.Strip(email)
	if !strings.Contains(email, "@") || strings.ContainsAny(email, "/?#") {
		return Person{}, &Refused{"an email expected"}
	}
	var link any
	done := make(chan struct{})
	go func() { // the page on hse.ru, at once; a failure only leaves it out
		defer close(done)
		link, _ = d.API.Call(ctx, "GET", "/v3/dump/email/"+url.PathEscape(email)+"/link", nil)
	}()
	answer, err := d.API.Call(ctx, "GET", "/v3/dump/email/"+url.PathEscape(email), nil)
	<-done
	if err != nil {
		return Person{}, err
	}
	item, _ := answer.(map[string]any)
	if text(item, "full_name") == "" {
		return Person{}, &Refused{"no such person"}
	}
	person := Person{Email: text(item, "email"), Name: text(item, "full_name"),
		Role: strings.ToLower(text(item, "type")), Subtitle: text(item, "description"),
		Timetable: item["is_timetable_available"] == true, Photo: photoOf(item),
		Birthday: birthday(text(item, "birth_date")), Mobile: text(item, "staff_phone_mobile"),
		Positions: []Position{}, Places: []Place{}, Studies: []Education{}}
	if person.Email == "" {
		person.Email = email
	}
	if page, _ := link.(map[string]any); strings.HasPrefix(text(page, "url"), "https://www.hse.ru/") {
		person.Portal = text(page, "url")
	}
	for _, entry := range list(item, "staff_positions") {
		p := Position{Title: text(entry, "position_name"), Unit: text(entry, "unit_name"), Main: entry["is_main"] == true}
		if chief, ok := entry["chief"].(map[string]any); ok {
			if hit, ok := personHit(chief); ok && hit.ID != person.Email {
				p.Chief = &hit
			}
		}
		if p.Title != "" || p.Unit != "" {
			person.Positions = append(person.Positions, p)
		}
	}
	for _, entry := range list(item, "staff_address") {
		place := Place{Address: text(entry, "label"), Room: text(entry, "room_code"), Hours: text(entry, "presence_time"),
			Kind: text(entry, "presence_type"), Phone: text(entry, "phone_internal_full"), Main: entry["is_main"] == true}
		if place.Phone == "" {
			place.Phone = text(entry, "phone_internal_ext")
		}
		if place.Address != "" || place.Room != "" || place.Hours != "" || place.Phone != "" {
			person.Places = append(person.Places, place)
		}
	}
	for _, entry := range list(item, "education") {
		person.Studies = append(person.Studies, Education{Degree: text(entry, "degree"),
			Faculty: text(entry, "faculty_title"), Program: text(entry, "program_title"),
			Group: text(entry, "group_title"), Year: number(entry, "start_year")})
	}
	// The main ones first
	sort.SliceStable(person.Positions, func(i, j int) bool { return person.Positions[i].Main && !person.Positions[j].Main })
	sort.SliceStable(person.Places, func(i, j int) bool { return person.Places[i].Main && !person.Places[j].Main })
	return person, nil
}

// list is an item's list of objects.
func list(item map[string]any, key string) []map[string]any {
	values, _ := item[key].([]any)
	out := []map[string]any{}
	for _, v := range values {
		if entry, ok := v.(map[string]any); ok {
			out = append(out, entry)
		}
	}
	return out
}

// Refused is a request the directory turns down: the text says why.
type Refused struct{ Text string }

func (r *Refused) Error() string { return r.Text }

// --- timetables ------------------------------------------------------------------------------------------------

// Lesson is one class of a timetable.
type Lesson struct {
	Start     string     `json:"start"` // Moscow local, YYYY-MM-DDTHH:MM
	End       string     `json:"end"`
	Title     string     `json:"title"` // the course as RUZ names it
	Type      string     `json:"type"`  // Lecture, Seminar, … (schedule.TypeOf)
	Room      string     `json:"room"`
	RoomID    string     `json:"room_id"` // "ruz1046"; "" for none
	Building  string     `json:"building"`
	Lecturers []Lecturer `json:"lecturers"`
	Groups    string     `json:"groups"` // the stream's name, "" for none
}

// Lecturer is who gives a class.
type Lecturer struct {
	Name     string `json:"name"`
	Email    string `json:"email"`
	Subtitle string `json:"subtitle,omitempty"` // their position: «Доцент»
	Photo    string `json:"photo,omitempty"`
}

// Kinds are the timetables there are, by the API's parameter.
var Kinds = map[string]string{"person": "email", "group": "group", "room": "auditorium"}

// Lessons is the timetable of a person (by email), a group or a room (by RUZ id) for days from start's day, in
// order.
func (d *Directory) Lessons(ctx context.Context, kind, id string, start time.Time, days int) ([]Lesson, error) {
	param, ok := Kinds[kind]
	id = pytext.Strip(id)
	if !ok || id == "" {
		return nil, &Refused{"kind: person, group or room, with its id"}
	}
	if days < 1 || days > MaxDays {
		return nil, &Refused{fmt.Sprintf("days: from 1 to %d", MaxDays)}
	}
	first := start.In(clock.TZ)
	last := first.AddDate(0, 0, days-1)
	query := url.Values{"start": {first.Format(clock.DateLayout)}, "end": {last.Format(clock.DateLayout)},
		param: {id}}
	answer, err := d.API.Call(ctx, "GET", "/v3/ruz/lessons?"+query.Encode(), nil)
	if err != nil {
		return nil, err
	}
	list, _ := answer.([]any)
	lessons := []Lesson{}
	for _, entry := range list {
		item, _ := entry.(map[string]any)
		begin, err1 := moment(text(item, "date_start"))
		end, err2 := moment(text(item, "date_end"))
		if err1 != nil || err2 != nil {
			continue
		}
		kindOf := text(item, "kindOfWork")
		if kindOf == "" {
			kindOf = text(item, "type")
		}
		lesson := Lesson{Start: begin.Format(minuteLayout), End: end.Format(minuteLayout),
			Title: text(item, "discipline"), Type: schedule.TypeOf(kindOf, true), Room: text(item, "auditorium"),
			Building: text(item, "building"), Lecturers: []Lecturer{}}
		if n := number(item, "auditorium_id"); n > 0 {
			lesson.RoomID = "ruz" + strconv.FormatInt(n, 10)
		}
		if stream := text(item, "stream"); stream != "" {
			parts := strings.Split(stream, "#")
			lesson.Groups = parts[0]
		}
		profiles, _ := item["lecturer_profiles"].([]any)
		for _, p := range profiles {
			profile, _ := p.(map[string]any)
			if name := text(profile, "full_name"); name != "" {
				lesson.Lecturers = append(lesson.Lecturers, Lecturer{Name: name, Email: text(profile, "email"),
					Subtitle: text(profile, "description"), Photo: photoOf(profile)})
			}
		}
		lessons = append(lessons, lesson)
	}
	sort.SliceStable(lessons, func(i, j int) bool { return lessons[i].Start < lessons[j].Start })
	return lessons, nil
}

const minuteLayout = "2006-01-02T15:04"

func moment(value string) (time.Time, error) {
	t, err := time.Parse(time.RFC3339, value)
	if err != nil {
		return t, err
	}
	return t.In(clock.TZ), nil
}

// --- buildings and free rooms ----------------------------------------------------------------------------------

// Building is a building of the owner's campus with rooms in the finder.
type Building struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Address string `json:"address"`
	Cluster string `json:"cluster"` // the area: «Покровка», «Мясницкая»; "" for none
}

// Buildings are the buildings of the owner's campus, by area; a campus with areas lists only the buildings in one
// (the others are partners' offices and institutes).
func (d *Directory) Buildings(ctx context.Context) ([]Building, error) {
	value, err := d.cached(ctx, &d.buildings, func(ctx context.Context) (any, error) {
		answer, err := d.API.Call(ctx, "POST", "/v3/dump/buildings/groups", map[string]any{"is_free": false})
		if err != nil {
			return nil, err
		}
		campus, err := d.Campus(ctx)
		if err != nil {
			return nil, err
		}
		groups, _ := answer.([]any)
		out := []Building{}
		for _, g := range groups {
			group, _ := g.(map[string]any)
			if text(group, "campus") != campus {
				continue
			}
			list, _ := group["buildings"].([]any)
			for _, b := range list {
				item, _ := b.(map[string]any)
				if text(item, "id") == "" {
					continue
				}
				cluster, _ := item["cluster"].(map[string]any)
				out = append(out, Building{ID: text(item, "id"), Name: text(item, "name"),
					Address: text(item, "address"), Cluster: text(cluster, "name")})
			}
		}
		clustered := []Building{}
		for _, b := range out {
			if b.Cluster != "" {
				clustered = append(clustered, b)
			}
		}
		if len(clustered) > 0 {
			out = clustered
		}
		sort.SliceStable(out, func(i, j int) bool {
			if (out[i].Cluster == "") != (out[j].Cluster == "") || out[i].Cluster != out[j].Cluster {
				return out[i].Cluster < out[j].Cluster
			}
			return out[i].Name < out[j].Name
		})
		return out, nil
	})
	if err != nil {
		return nil, err
	}
	return value.([]Building), nil
}

// Campus is the owner's campus by their profile ("CAMPUS_MOS"); Moscow when it does not say.
func (d *Directory) Campus(ctx context.Context) (string, error) {
	value, err := d.cached(ctx, &d.campus, func(ctx context.Context) (any, error) {
		answer, err := d.API.Call(ctx, "GET", "/v3/dump/me", nil)
		if err != nil {
			return nil, err
		}
		me, _ := answer.(map[string]any)
		education, _ := me["education"].([]any)
		for _, e := range education {
			entry, _ := e.(map[string]any)
			if campus := text(entry, "campus"); campus != "" {
				return campus, nil
			}
		}
		return HomeCampus, nil
	})
	if err != nil {
		return "", err
	}
	return value.(string), nil
}

// Slot is a pair of the grid: its number in the day and Moscow local HH:MM.
type Slot struct {
	N     int    `json:"n"` // 1 for the first pair, as the timetable numbers its classes
	Start string `json:"start"`
	End   string `json:"end"`
}

// Slots are the pairs of the owner's campus, in the grid's order. The grid gives each pair as [start, end]; a bare
// start (as it did on 02.12.2026) makes an 80-minute pair.
func (d *Directory) Slots(ctx context.Context) ([]Slot, error) {
	value, err := d.cached(ctx, &d.grid, func(ctx context.Context) (any, error) {
		answer, err := d.API.Call(ctx, "GET", "/rooms/grid", nil)
		if err != nil {
			return nil, err
		}
		campus, err := d.Campus(ctx)
		if err != nil {
			return nil, err
		}
		grids, _ := answer.(map[string]any)
		grid, _ := grids[campus].(map[string]any)
		starts, _ := grid["grid"].([]any)
		slots := []Slot{}
		for i, s := range starts {
			first, last := fmt.Sprint(s), ""
			if pair, ok := s.([]any); ok && len(pair) > 0 {
				first = fmt.Sprint(pair[0])
				if len(pair) > 1 {
					last = fmt.Sprint(pair[1])
				}
			}
			begin, err := time.Parse("15:04", first)
			if err != nil {
				continue
			}
			end, err := time.Parse("15:04", last)
			if err != nil || !end.After(begin) {
				end = begin.Add(PairLength)
			}
			slots = append(slots, Slot{N: i + 1, Start: begin.Format("15:04"), End: end.Format("15:04")})
		}
		return slots, nil
	})
	if err != nil {
		return nil, err
	}
	return value.([]Slot), nil
}

// Room is a room free for the whole window.
type Room struct {
	ID    string   `json:"id"`   // "ruz986": its timetable
	Name  string   `json:"name"` // «D102»
	Type  string   `json:"type"` // «Семинарская»
	Seats int64    `json:"seats"`
	Floor int64    `json:"floor"`
	Map   string   `json:"map"` // a picture of where it is on its floor (navigation.hse.ru); "" for none
	Has   []string `json:"has"` // of Facilities, those it has
}

// Facilities are what a room may be asked to have, by the API's names.
var Facilities = []string{"FACILITY_PROJECTOR", "FACILITY_COMPUTER_SEAT", "FACILITY_WHITEBOARD", "FACILITY_SOCKET"}

// Wanted is a search of free rooms.
type Wanted struct {
	Building   string    // its id
	From, To   time.Time // the window: a room is listed only when free all of it
	Seats      int64     // at least, 0 for any
	Facilities []string  // of Facilities
}

// FreeRooms are the rooms of a building free for the whole window, by name.
func (d *Directory) FreeRooms(ctx context.Context, w Wanted) ([]Room, error) {
	if pytext.Strip(w.Building) == "" {
		return nil, &Refused{"building: an id"}
	}
	if !w.To.After(w.From) || w.To.Sub(w.From) > MaxWindow {
		return nil, &Refused{"the window: its end after its start, 16 hours at most"}
	}
	facilities := []string{}
	for _, f := range w.Facilities {
		known := false
		for _, k := range Facilities {
			known = known || k == f
		}
		if !known {
			return nil, &Refused{"facilities: " + strings.Join(Facilities, ", ")}
		}
		facilities = append(facilities, f)
	}
	return d.free(ctx, w.Building, w.From, w.To, max(w.Seats, 0), facilities)
}

// free asks HSE App X for the rooms free for the whole of from–to, by name.
func (d *Directory) free(ctx context.Context, building string, from, to time.Time, seats int64,
	facilities []string) ([]Room, error) {
	answer, err := d.API.Call(ctx, "POST", "/rooms/free", map[string]any{
		"building_id": building, "date_from": from.UTC().Format(time.RFC3339),
		"date_to": to.UTC().Format(time.RFC3339), "capacity_gte": seats, "facilities": facilities})
	if err != nil {
		return nil, err
	}
	page, _ := answer.(map[string]any)
	list, _ := page["rooms"].([]any)
	rooms := []Room{}
	for _, entry := range list {
		item, _ := entry.(map[string]any)
		room := Room{ID: text(item, "id"), Name: text(item, "room"), Type: text(item, "auditorium_type")}
		if room.ID == "" || room.Name == "" {
			continue
		}
		navigation, _ := item["navigation"].(map[string]any)
		room.Floor = number(navigation, "floor")
		if preview := text(navigation, "preview_url"); strings.HasPrefix(preview, "https://navigation.hse.ru/") {
			room.Map = preview
		}
		all, _ := item["facilities"].([]any)
		for _, f := range all {
			facility, _ := f.(map[string]any)
			kind := text(facility, "type")
			if kind == "FACILITY_SEAT" {
				room.Seats, _ = strconv.ParseInt(strings.TrimSpace(text(facility, "string_value")), 10, 64)
			}
			if slices.Contains(Facilities, kind) && present(facility) {
				room.Has = append(room.Has, kind)
			}
		}
		if room.Has == nil {
			room.Has = []string{}
		}
		rooms = append(rooms, room)
	}
	sort.SliceStable(rooms, func(i, j int) bool { return natural(rooms[i].Name, rooms[j].Name) })
	return rooms, nil
}

// present: a facility a room has, as /rooms/free filters by it: true, or a value that is not empty or "0" (sockets
// "8", a whiteboard «Одна штука»). Checked against the API's own filter on 05.12.2026.
func present(facility map[string]any) bool {
	if yes, ok := facility["boolean_value"].(bool); ok {
		return yes
	}
	value := strings.TrimSpace(text(facility, "string_value"))
	return value != "" && value != "0"
}

// Pair is a pair of a day with the rooms free for all of it.
type Pair struct {
	Slot
	From string   `json:"from"` // the window asked, Moscow local YYYY-MM-DDTHH:MM: the start, now for the pair going on
	To   string   `json:"to"`
	Now  bool     `json:"now"`  // going on
	Free []string `json:"free"` // the ids of the rooms free for all of the window
}

// Day is a building's day of free rooms by pair: the screen picks pairs, filters and tells until when a room stays
// free without asking again.
type Day struct {
	Building string `json:"building"`
	Date     string `json:"date"`
	Pairs    []Pair `json:"pairs"` // the pairs not over yet
	Rooms    []Room `json:"rooms"` // every room free in one of them, by name
	Mine     []int  `json:"mine"`  // the numbers of the pairs the owner has a class in
}

// Day asks HSE App X for the rooms free in each pair of a day not over yet, all pairs at once, unfiltered; a
// building's day is kept for DayKeep. The date is Moscow's YYYY-MM-DD, from today to MaxDays ahead.
func (d *Directory) Day(ctx context.Context, building, date string) (Day, error) {
	if pytext.Strip(building) == "" {
		return Day{}, &Refused{"building: an id"}
	}
	now := d.Now().In(clock.TZ).Truncate(time.Minute)
	midnight, err := time.ParseInLocation(clock.DateLayout, date, clock.TZ)
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, clock.TZ)
	if err != nil || midnight.Before(today) || midnight.After(today.AddDate(0, 0, MaxDays)) {
		return Day{}, &Refused{fmt.Sprintf("date: YYYY-MM-DD, today to %d days ahead", MaxDays)}
	}
	slots, err := d.Slots(ctx)
	if err != nil {
		return Day{}, err
	}
	key := building + " " + date
	d.mu.Lock()
	held, ok := d.days[key]
	d.mu.Unlock()
	var day Day
	if ok && now.Sub(held.at) < DayKeep {
		day = held.value.(Day)
	} else {
		if day, err = d.askDay(ctx, building, midnight, now, slots); err != nil {
			return Day{}, err
		}
		d.keepDay(key, day, now)
	}
	day.Mine = d.mine(midnight, slots)
	return day, nil
}

func (d *Directory) askDay(ctx context.Context, building string, midnight, now time.Time, slots []Slot) (Day, error) {
	day := Day{Building: building, Date: midnight.Format(clock.DateLayout), Pairs: []Pair{}, Rooms: []Room{}}
	at := func(hm string) time.Time {
		t, _ := time.Parse("15:04", hm)
		return midnight.Add(time.Duration(t.Hour())*time.Hour + time.Duration(t.Minute())*time.Minute)
	}
	for _, s := range slots {
		from, to := at(s.Start), at(s.End)
		if !to.After(now) {
			continue
		}
		pair := Pair{Slot: s, To: to.Format(minuteLayout)}
		if from.Before(now) {
			from, pair.Now = now, true
		}
		pair.From = from.Format(minuteLayout)
		day.Pairs = append(day.Pairs, pair)
	}
	lists := make([][]Room, len(day.Pairs))
	errs := make([]error, len(day.Pairs))
	var wg sync.WaitGroup
	for i, p := range day.Pairs {
		wg.Add(1)
		go func() {
			defer wg.Done()
			from, _ := time.ParseInLocation(minuteLayout, p.From, clock.TZ)
			to, _ := time.ParseInLocation(minuteLayout, p.To, clock.TZ)
			lists[i], errs[i] = d.free(ctx, building, from, to, 0, []string{})
		}()
	}
	wg.Wait()
	for _, err := range errs {
		if err != nil {
			return Day{}, err
		}
	}
	byID := map[string]Room{}
	for i, list := range lists {
		day.Pairs[i].Free = []string{}
		for _, r := range list {
			day.Pairs[i].Free = append(day.Pairs[i].Free, r.ID)
			byID[r.ID] = r
		}
	}
	for _, r := range byID {
		day.Rooms = append(day.Rooms, r)
	}
	sort.SliceStable(day.Rooms, func(i, j int) bool { return natural(day.Rooms[i].Name, day.Rooms[j].Name) })
	return day, nil
}

// keepDay keeps a day for DayKeep, DaysKept days at most: the stale go first, else the oldest.
func (d *Directory) keepDay(key string, day Day, now time.Time) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.days == nil {
		d.days = map[string]kept{}
	}
	for k, v := range d.days {
		if now.Sub(v.at) >= DayKeep {
			delete(d.days, k)
		}
	}
	for len(d.days) >= DaysKept {
		oldest := ""
		for k, v := range d.days {
			if oldest == "" || v.at.Before(d.days[oldest].at) {
				oldest = k
			}
		}
		delete(d.days, oldest)
	}
	d.days[key] = kept{value: day, at: now}
}

// mine are the numbers of a day's pairs the owner has a class in (not cancelled), from the timetable.
func (d *Directory) mine(midnight time.Time, slots []Slot) []int {
	numbers := []int{}
	if d.Schedule == nil {
		return numbers
	}
	entries, err := d.Schedule.ClassEntries()
	if err != nil {
		return numbers
	}
	date := midnight.Format(clock.DateLayout)
	for _, s := range slots {
		begin, _ := time.ParseInLocation(minuteLayout, date+"T"+s.Start, clock.TZ)
		end, _ := time.ParseInLocation(minuteLayout, date+"T"+s.End, clock.TZ)
		for _, e := range entries {
			if !e.Cancelled && !e.AllDay && e.Start.Before(end) && e.End.After(begin) {
				numbers = append(numbers, s.N)
				break
			}
		}
	}
	return numbers
}

// Around is where the free rooms start: the building of the class going on or the next one today, else home.
type Around struct {
	Building string `json:"building"` // its id
	Class    *Class `json:"class"`    // nil: no class left today
}

// Class is the owner's class the free rooms start from.
type Class struct {
	Title    string `json:"title"`
	Start    string `json:"start"` // Moscow local, YYYY-MM-DDTHH:MM
	End      string `json:"end"`
	Room     string `json:"room"`
	Building string `json:"building"` // its mark (D87), "" for Pokrovka
}

// Where is the building of the class going on or the next one today (D87's mark, Pokrovka when it has none), else
// home.
func (d *Directory) Where(ctx context.Context) (Around, error) {
	around := Around{Building: HomeBuilding}
	if d.Schedule == nil {
		return around, nil
	}
	entry, err := d.Schedule.ClassAround(d.Now())
	if err != nil || entry == nil {
		return around, err
	}
	around.Class = &Class{Title: entry.Title, Start: entry.Start.In(clock.TZ).Format(minuteLayout),
		End: entry.End.In(clock.TZ).Format(minuteLayout), Room: entry.Location, Building: entry.Building}
	if entry.Building == "" {
		return around, nil
	}
	buildings, err := d.Buildings(ctx)
	if err != nil {
		return around, err
	}
	around.Building = BuildingFor(entry.Building, buildings)
	return around, nil
}

// BuildingFor is the building a class's mark (D87: a word of its street, «Трёхсвят») is in: the first whose name or
// address has the word, ё and е alike; home for none.
func BuildingFor(mark string, buildings []Building) string {
	word := fold(mark)
	if word == "" {
		return HomeBuilding
	}
	for _, b := range buildings {
		if strings.Contains(fold(b.Name), word) || strings.Contains(fold(b.Address), word) {
			return b.ID
		}
	}
	return HomeBuilding
}

// FindBuilding is a building by its id, or by a word of its name, address or area; nil for none.
func FindBuilding(query string, buildings []Building) *Building {
	word := fold(query)
	if word == "" {
		return nil
	}
	for i := range buildings {
		if buildings[i].ID == query {
			return &buildings[i]
		}
	}
	for i := range buildings {
		b := &buildings[i]
		if strings.Contains(fold(b.Cluster), word) || strings.Contains(fold(b.Name), word) ||
			strings.Contains(fold(b.Address), word) {
			return b
		}
	}
	return nil
}

func fold(s string) string {
	return strings.ReplaceAll(pytext.Casefold(pytext.Strip(s)), "ё", "е")
}

// natural orders «D102» before «D1010» and «R205» after «D509»: letters first, then the number.
func natural(a, b string) bool {
	pa, na := split(a)
	pb, nb := split(b)
	if pa != pb {
		return pa < pb
	}
	if na != nb {
		return na < nb
	}
	return a < b
}

func split(name string) (string, int) {
	i := 0
	for i < len(name) && (name[i] < '0' || name[i] > '9') {
		i++
	}
	j := i
	for j < len(name) && name[j] >= '0' && name[j] <= '9' {
		j++
	}
	n, _ := strconv.Atoi(name[i:j])
	return name[:i], n
}

// --- helpers ------------------------------------------------------------------------------------------------

// cached is a value kept for a day; a failure is not kept.
func (d *Directory) cached(ctx context.Context, slot *kept, load func(context.Context) (any, error)) (any, error) {
	d.mu.Lock()
	if slot.value != nil && d.Now().Sub(slot.at) < KeepFor {
		value := slot.value
		d.mu.Unlock()
		return value, nil
	}
	d.mu.Unlock()
	value, err := load(ctx)
	if err != nil {
		return nil, err
	}
	d.mu.Lock()
	*slot = kept{value: value, at: d.Now()}
	d.mu.Unlock()
	return value, nil
}

func text(item map[string]any, key string) string {
	if item == nil {
		return ""
	}
	switch v := item[key].(type) {
	case string:
		return strings.Join(pytext.Split(v), " ")
	case json.Number:
		return v.String()
	}
	return ""
}

func number(item map[string]any, key string) int64 {
	if item == nil {
		return 0
	}
	switch v := item[key].(type) {
	case json.Number:
		n, err := v.Int64()
		if err != nil {
			f, _ := v.Float64()
			return int64(f)
		}
		return n
	case float64:
		return int64(v)
	case string:
		n, _ := strconv.ParseInt(strings.TrimSpace(v), 10, 64)
		return n
	}
	return 0
}

// IsNoLogin tells the error of a missing login.
func IsNoLogin(err error) bool { return errors.Is(err, ErrNoLogin) }
