package web

// The search of people, groups and rooms (D93) and the free rooms (D94): HSE App X's, read when asked through the
// directory, never kept. A missing login of HSE App X is a 409 the screens turn into a way to «Machine → HSE App X».

import (
	"context"
	"errors"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/IvanIkra/infomaster/go/internal/clock"
	appx "github.com/IvanIkra/infomaster/go/internal/collectors/hseapp"
	"github.com/IvanIkra/infomaster/go/internal/directory"
	"github.com/IvanIkra/infomaster/go/internal/httpx"
	"github.com/IvanIkra/infomaster/go/internal/places"
)

// Directory is HSE App X's search, timetables and rooms (directory.Directory).
type Directory interface {
	SearchKind(ctx context.Context, query, kind string) (directory.Found, error)
	Photo(ctx context.Context, link string) (directory.Photo, error)
	Teachers(ctx context.Context) ([]directory.Teacher, error)
	AppFavourites(ctx context.Context) ([]directory.Hit, error)
	Room(ctx context.Context, id string) (directory.RoomCard, error)
	Person(ctx context.Context, email string) (directory.Person, error)
	Lessons(ctx context.Context, kind, id string, start time.Time, days int) ([]directory.Lesson, error)
	Buildings(ctx context.Context) ([]directory.Building, error)
	Slots(ctx context.Context) ([]directory.Slot, error)
	FreeRooms(ctx context.Context, w directory.Wanted) ([]directory.Room, error)
	Day(ctx context.Context, building, date string) (directory.Day, error)
	Where(ctx context.Context) (directory.Around, error)
}

func (w *WebApp) findRoutes() []route {
	return []route{
		{"GET", "/find", false, findAll},
		{"GET", "/find/person", false, findPerson},
		{"GET", "/find/timetable", false, findTimetable},
		{"GET", "/find/photo", false, findPhoto},
		{"GET", "/find/room", false, findRoom},
		{"GET", "/find/teachers", false, findTeachers},
		{"GET", "/find/favourites", false, findFavourites},
		{"POST", "/find/favourites", false, starFavourite},
		{"GET", "/rooms", false, roomsState},
		{"GET", "/rooms/free", false, roomsFree},
		{"GET", "/rooms/day", false, roomsDay},
	}
}

// directory is the directory, or a 503 when the service runs without one.
func (c *call) directory() (Directory, error) {
	if c.app.Parts.Directory == nil {
		return nil, unavailable()
	}
	return c.app.Parts.Directory, nil
}

// moscow is the time now as the timetable keeps it.
func (c *call) moscow() time.Time {
	if c.app.Data != nil {
		return c.app.Data.Now()
	}
	return c.app.now().In(clock.TZ)
}

// lookupError says what went wrong with HSE App X in the app's language.
func (c *call) lookupError(err error) error {
	var refused *directory.Refused
	var status *appx.HTTPError
	switch {
	case err == nil:
		return nil
	case errors.Is(err, appx.ErrNoLogin):
		return httpx.Fail(http.StatusConflict, c.say("Log in to HSE App X in «Machine»",
			"Войдите в HSE App X в «Машине»"))
	case errors.As(err, &refused):
		return httpx.BadRequest(refused.Text)
	case errors.As(err, &status):
		return httpx.Fail(http.StatusBadGateway, c.say("HSE App X answered HTTP ", "HSE App X ответил HTTP ")+
			strconv.Itoa(status.Status))
	case errors.Is(err, context.Canceled):
		return err
	}
	return httpx.Fail(http.StatusBadGateway, c.say("HSE App X is not answering: try again",
		"HSE App X не отвечает: попробуйте ещё раз"))
}

func findAll(c *call) error {
	d, err := c.directory()
	if err != nil {
		return err
	}
	query, _ := c.query("q")
	kind, _ := c.query("kind")
	found, err := d.SearchKind(c.ctx(), query, kind)
	if err != nil {
		return c.lookupError(err)
	}
	for i := range found.Rooms { // a room's subtitle is its building's address (D111)
		found.Rooms[i].Subtitle = places.Name(found.Rooms[i].Subtitle, c.app.Lang())
	}
	return c.json(found)
}

// findRoom is ?id=ruz…: a room's card, with when it is busy today and tomorrow (D102).
func findRoom(c *call) error {
	d, err := c.directory()
	if err != nil {
		return err
	}
	id, _ := c.query("id")
	card, err := d.Room(c.ctx(), id)
	if err != nil {
		return c.lookupError(err)
	}
	card.Address = places.Name(card.Address, c.app.Lang())
	return c.json(card)
}

func findPerson(c *call) error {
	d, err := c.directory()
	if err != nil {
		return err
	}
	email, _ := c.query("email")
	person, err := d.Person(c.ctx(), email)
	if err != nil {
		return c.lookupError(err)
	}
	return c.json(person)
}

// lessonDay is one day of a timetable.
type lessonDay struct {
	Date    string             `json:"date"`
	Lessons []directory.Lesson `json:"lessons"`
}

// findTimetable is ?kind=person|group|room&id=…&start=YYYY-MM-DD&days=N: a week from its Monday by default, or the
// days asked for, every day listed (an empty one too).
func findTimetable(c *call) error {
	d, err := c.directory()
	if err != nil {
		return err
	}
	kind, _ := c.query("kind")
	id, _ := c.query("id")
	days := 7
	if text, ok := c.query("days"); ok {
		if days, err = strconv.Atoi(text); err != nil {
			return httpx.BadRequest("days: a number")
		}
	}
	now := c.moscow()
	today := midnight(dateOf(now))
	start := today.AddDate(0, 0, -((int(today.Weekday()) + 6) % 7))
	if days != 7 {
		start = today
	}
	if text, ok := c.query("start"); ok && text != "" {
		if start, err = time.ParseInLocation(clock.DateLayout, text, clock.TZ); err != nil {
			return httpx.BadRequest("start: a date, YYYY-MM-DD")
		}
	}
	lessons, err := d.Lessons(c.ctx(), kind, id, start, days)
	if err != nil {
		return c.lookupError(err)
	}
	list := make([]lessonDay, days)
	for i := range list {
		list[i] = lessonDay{Date: start.AddDate(0, 0, i).Format(clock.DateLayout), Lessons: []directory.Lesson{}}
	}
	lang := c.app.Lang()
	for _, lesson := range lessons {
		lesson.Building = places.Name(lesson.Building, lang)
		for i := range list {
			if strings.HasPrefix(lesson.Start, list[i].Date) {
				list[i].Lessons = append(list[i].Lessons, lesson)
			}
		}
	}
	return c.json(httpx.Object{{Key: "kind", Value: kind}, {Key: "id", Value: id},
		{Key: "start", Value: start.Format(clock.DateLayout)}, {Key: "today", Value: dateOf(now)},
		{Key: "now", Value: isoMinutes(now)}, {Key: "days", Value: list}})
}

// roomsState is what the free rooms' screen starts from: the buildings, the one of the owner's class going on or
// next today (home else), the pairs of the grid and the time now.
func roomsState(c *call) error {
	d, err := c.directory()
	if err != nil {
		return err
	}
	buildings, err := d.Buildings(c.ctx())
	if err != nil {
		return c.lookupError(err)
	}
	slots, err := d.Slots(c.ctx())
	if err != nil {
		return c.lookupError(err)
	}
	around, err := d.Where(c.ctx())
	if err != nil {
		return c.lookupError(err)
	}
	buildings = namedBuildings(buildings, c.app.Lang())
	if around.Class != nil {
		class := *around.Class
		class.Building = places.Name(class.Building, c.app.Lang())
		around.Class = &class
	}
	now := c.moscow()
	return c.json(httpx.Object{{Key: "buildings", Value: buildings}, {Key: "building", Value: around.Building},
		{Key: "class", Value: around.Class}, {Key: "slots", Value: slots}, {Key: "today", Value: dateOf(now)},
		{Key: "now", Value: isoMinutes(now)}, {Key: "facilities", Value: directory.Facilities}})
}

// namedBuildings are the buildings with their names, addresses and areas in the language (D111), by area and name
// as the language writes them; a copy, the directory's cache keeps the Russian.
func namedBuildings(buildings []directory.Building, lang string) []directory.Building {
	if lang == "ru" {
		return buildings
	}
	out := make([]directory.Building, len(buildings))
	for i, b := range buildings {
		out[i] = directory.Building{ID: b.ID, Name: places.Name(b.Name, lang), Address: places.Name(b.Address, lang),
			Cluster: places.Name(b.Cluster, lang)}
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Cluster != out[j].Cluster {
			return out[i].Cluster < out[j].Cluster
		}
		return out[i].Name < out[j].Name
	})
	return out
}

// roomsDay is ?building=&date=YYYY-MM-DD: the rooms free in each pair of the day not over yet, and the owner's
// pairs (D99).
func roomsDay(c *call) error {
	d, err := c.directory()
	if err != nil {
		return err
	}
	building, _ := c.query("building")
	date, _ := c.query("date")
	day, err := d.Day(c.ctx(), building, date)
	if err != nil {
		return c.lookupError(err)
	}
	return c.json(day)
}

// roomsFree is ?building=&from=&to= (Moscow local YYYY-MM-DDTHH:MM) [&seats=N][&facilities=A,B]: the rooms free
// for the whole window.
func roomsFree(c *call) error {
	d, err := c.directory()
	if err != nil {
		return err
	}
	var wanted directory.Wanted
	wanted.Building, _ = c.query("building")
	for _, field := range []struct {
		name string
		to   *time.Time
	}{{"from", &wanted.From}, {"to", &wanted.To}} {
		text, _ := c.query(field.name)
		if *field.to, err = time.ParseInLocation("2006-01-02T15:04", text, clock.TZ); err != nil {
			return httpx.BadRequest(field.name + ": Moscow local time, YYYY-MM-DDTHH:MM")
		}
	}
	if text, ok := c.query("seats"); ok && text != "" {
		if wanted.Seats, err = strconv.ParseInt(text, 10, 64); err != nil || wanted.Seats < 0 {
			return httpx.BadRequest("seats: a number")
		}
	}
	if text, ok := c.query("facilities"); ok && text != "" {
		wanted.Facilities = strings.Split(text, ",")
	}
	rooms, err := d.FreeRooms(c.ctx(), wanted)
	if err != nil {
		return c.lookupError(err)
	}
	return c.json(httpx.Object{{Key: "building", Value: wanted.Building},
		{Key: "from", Value: isoMinutes(wanted.From)}, {Key: "to", Value: isoMinutes(wanted.To)},
		{Key: "rooms", Value: rooms}})
}
