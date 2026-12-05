package directory

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/IvanIkra/infomaster/go/internal/clock"
	"github.com/IvanIkra/infomaster/go/internal/collectors/hseapp"
)

var ctx = context.Background()

func newDirectory() (*Directory, *Fake) {
	fake := NewFake()
	now := time.Date(2026, 10, 20, 12, 0, 0, 0, clock.TZ)
	return New(fake, nil, func() time.Time { return now }), fake
}

func TestSearchAsksForAllThreeAndKeepsWhatItCanOpen(t *testing.T) {
	d, fake := newDirectory()
	found, err := d.Search(ctx, "  Пет ")
	if err != nil {
		t.Fatal(err)
	}
	if len(fake.Requests("GET /v3/dump/search")) != 3 {
		t.Fatal(fake.Calls)
	}
	want := []Hit{
		{Kind: "person", ID: "apetrova@example.edu", Title: "Петрова Анна Сергеевна", Subtitle: "Доцент", Role: "staff",
			Photo: FakePhoto},
		// a photo from elsewhere is left out
		{Kind: "person", ID: "ipetrov@example.edu", Title: "Петров Иван", Subtitle: "Бакалавриат ТСТ101", Role: "student"},
	}
	if found.Query != "Пет" || !reflect.DeepEqual(found.People, want) {
		t.Fatalf("%+v", found.People)
	}
	if len(found.Groups) != 1 || found.Groups[0] != (Hit{Kind: "group", ID: "ruz900", Title: "ТСТ101",
		Subtitle: "Тестовая программа", Course: 2}) {
		t.Fatalf("%+v", found.Groups)
	}
	if len(found.Rooms) != 1 || found.Rooms[0].ID != "ruz1046" || found.Rooms[0].Subtitle != "Покровский б-р, д.11" ||
		found.Rooms[0].Type != "Специализированная" {
		t.Fatalf("%+v", found.Rooms)
	}
}

func TestShortQueryAsksNothing(t *testing.T) {
	d, fake := newDirectory()
	found, err := d.Search(ctx, " П ")
	if err != nil || len(fake.Calls) != 0 || found.People == nil || len(found.People) != 0 {
		t.Fatal(found, err, fake.Calls)
	}
}

func TestNoLoginComesThrough(t *testing.T) {
	d, fake := newDirectory()
	fake.Answers["GET /v3/dump/search"] = hseapp.ErrNoLogin
	if _, err := d.Search(ctx, "Петров"); !IsNoLogin(err) {
		t.Fatal(err)
	}
}

func TestPerson(t *testing.T) {
	d, _ := newDirectory()
	person, err := d.Person(ctx, "apetrova@example.edu")
	chief := Hit{Kind: "person", ID: "pivanov@example.edu", Title: "Иванов Пётр Ильич", Subtitle: "Заведующий кафедрой",
		Role: "staff"}
	want := Person{Email: "apetrova@example.edu", Name: "Петрова Анна Сергеевна", Role: "staff", Subtitle: "Доцент",
		Timetable: true, Photo: FakePhoto, Birthday: "--04-12", Portal: "https://www.hse.ru/staff/apetrova",
		Positions: []Position{ // the main one first
			{Title: "Доцент", Unit: "Учебные подразделения → Факультет → Кафедра", Main: true, Chief: &chief},
			{Title: "Ассистент", Unit: "Лаборатория"}},
		Places: []Place{{Address: "Москва, Покровский б-р, д. 11", Room: "T922", Hours: "10:00-18:30",
			Kind: "Время работы", Phone: "27294", Main: true}},
		Studies: []Education{}}
	if err != nil || !reflect.DeepEqual(person, want) {
		t.Fatalf("%+v %v", person, err)
	}
	// A student: the programme; a real year is kept; a page off hse.ru is left out
	person, err = d.Person(ctx, "ipetrov@example.edu")
	if err != nil || person.Birthday != "2007-05-03" || person.Portal != "" || len(person.Studies) != 1 ||
		person.Studies[0] != (Education{Degree: "Бакалавриат ТСТ101", Faculty: "Факультет тестов",
			Program: "Тестовая программа", Group: "ТСТ101", Year: 2025}) || len(person.Positions) != 0 {
		t.Fatalf("%+v %v", person, err)
	}
	var refused *Refused
	if _, err := d.Person(ctx, "../dump/me"); !errors.As(err, &refused) {
		t.Fatal(err)
	}
}

func TestLessonsInMoscowTimeAndOrder(t *testing.T) {
	d, fake := newDirectory()
	start := time.Date(2026, 10, 20, 0, 0, 0, 0, clock.TZ)
	lessons, err := d.Lessons(ctx, "group", "ruz900", start, 7)
	if err != nil {
		t.Fatal(err)
	}
	if got := fake.Calls[0].Path; got != "/v3/ruz/lessons?end=2026-10-26&group=ruz900&start=2026-10-20" {
		t.Fatal(got)
	}
	if len(lessons) != 3 {
		t.Fatalf("%+v", lessons)
	}
	first := lessons[0]
	want := Lesson{Start: "2026-10-20T09:30", End: "2026-10-20T10:50", Title: "Алгебра (рус)", Type: "Lecture",
		Room: "R507", RoomID: "ruz1046", Building: "Покровский б-р, д.11",
		Lecturers: []Lecturer{{Name: "Петрова Анна Сергеевна", Email: "apetrova@example.edu", Subtitle: "Доцент",
			Photo: FakePhoto}}, Groups: "26_27_ТСТ_1"}
	if !reflect.DeepEqual(first, want) {
		t.Fatalf("%+v", first)
	}
	if lessons[1].Type != "Seminar" || lessons[1].Start != "2026-10-20T13:00" || lessons[2].Start[:10] != "2026-10-21" {
		t.Fatalf("%+v", lessons)
	}
	if _, err := d.Lessons(ctx, "person", "x@example.edu", start, 1); err != nil ||
		!strings.Contains(fake.Calls[1].Path, "email=x%40example.edu") ||
		!strings.Contains(fake.Calls[1].Path, "end=2026-10-20") {
		t.Fatal(err, fake.Calls[1].Path)
	}
	var refused *Refused
	for _, bad := range []struct {
		kind, id string
		days     int
	}{{"teacher", "x", 7}, {"room", "", 7}, {"room", "ruz1", 0}, {"room", "ruz1", 15}} {
		if _, err := d.Lessons(ctx, bad.kind, bad.id, start, bad.days); !errors.As(err, &refused) {
			t.Fatal(bad, err)
		}
	}
}

func TestBuildingsOfTheCampusByAreaKeptForADay(t *testing.T) {
	d, fake := newDirectory()
	buildings, err := d.Buildings(ctx)
	if err != nil {
		t.Fatal(err)
	}
	ids := []string{}
	for _, b := range buildings {
		ids = append(ids, b.ID)
	}
	// Moscow's, those with an area only (the partner's office goes), by area then name
	if !reflect.DeepEqual(ids, []string{"15", "12", "58"}) || buildings[2].Cluster != "Покровка" {
		t.Fatalf("%+v", buildings)
	}
	if _, err := d.Buildings(ctx); err != nil || len(fake.Requests("POST /v3/dump/buildings")) != 1 ||
		len(fake.Requests("GET /v3/dump/me")) != 1 {
		t.Fatal(err, fake.Calls)
	}
	slots, err := d.Slots(ctx)
	if err != nil || len(slots) != 7 || !reflect.DeepEqual(slots[:2], []Slot{{1, "09:30", "10:50"}, {2, "11:10", "12:30"}}) {
		t.Fatal(slots, err)
	}
	if len(fake.Requests("GET /v3/dump/me")) != 1 { // the campus is kept too
		t.Fatal(fake.Calls)
	}
}

func TestAFailureIsNotKept(t *testing.T) {
	d, fake := newDirectory()
	answer := fake.Answers["GET /rooms/grid"]
	fake.Answers["GET /rooms/grid"] = &hseapp.HTTPError{Status: 503, Message: "Service Unavailable"}
	if _, err := d.Slots(ctx); err == nil {
		t.Fatal("no error")
	}
	fake.Answers["GET /rooms/grid"] = answer
	if slots, err := d.Slots(ctx); err != nil || len(slots) != 7 {
		t.Fatal(slots, err)
	}
}

func TestSlotsOfBareStarts(t *testing.T) { // the grid as it was on 02.12.2026: starts only, 80-minute pairs
	d, fake := newDirectory()
	fake.Answers["GET /rooms/grid"] = map[string]any{"CAMPUS_MOS": map[string]any{
		"grid": []any{"09:30", "bad", "13:00"}}}
	slots, err := d.Slots(ctx)
	if err != nil || !reflect.DeepEqual(slots, []Slot{{1, "09:30", "10:50"}, {3, "13:00", "14:20"}}) {
		t.Fatal(slots, err)
	}
}

func TestFreeRooms(t *testing.T) {
	d, fake := newDirectory()
	from := time.Date(2026, 10, 20, 13, 0, 0, 0, clock.TZ)
	rooms, err := d.FreeRooms(ctx, Wanted{Building: "58", From: from, To: from.Add(80 * time.Minute), Seats: 20,
		Facilities: []string{"FACILITY_PROJECTOR"}})
	if err != nil {
		t.Fatal(err)
	}
	body := fake.Requests("POST /rooms/free")[0].Body
	if !reflect.DeepEqual(body, map[string]any{"building_id": "58", "date_from": "2026-10-20T10:00:00Z",
		"date_to": "2026-10-20T11:20:00Z", "capacity_gte": 20.0, "facilities": []any{"FACILITY_PROJECTOR"}}) {
		t.Fatal(body)
	}
	names := []string{}
	for _, r := range rooms {
		names = append(names, r.Name)
	}
	if !reflect.DeepEqual(names, []string{"D102", "D1010", "R205", "R1010"}) {
		t.Fatal(names)
	}
	if !reflect.DeepEqual(rooms[0], Room{ID: "ruz986", Name: "D102", Type: "Семинарская", Seats: 22, Floor: 1,
		Map: "https://navigation.hse.ru/preview/room/59.png", Has: []string{"FACILITY_PROJECTOR"}}) {
		t.Fatalf("%+v", rooms[0])
	}
	if rooms[1].Map != "" || rooms[2].Seats != 0 { // a picture from elsewhere is not linked
		t.Fatalf("%+v", rooms)
	}
	var refused *Refused
	for _, bad := range []Wanted{{Building: "", From: from, To: from.Add(time.Hour)},
		{Building: "58", From: from, To: from}, {Building: "58", From: from, To: from.Add(17 * time.Hour)},
		{Building: "58", From: from, To: from.Add(time.Hour), Facilities: []string{"FACILITY_POOL"}}} {
		if _, err := d.FreeRooms(ctx, bad); !errors.As(err, &refused) {
			t.Fatal(bad, err)
		}
	}
}

func TestBuildingForAClassMark(t *testing.T) {
	d, _ := newDirectory()
	buildings, _ := d.Buildings(ctx)
	for mark, want := range map[string]string{"": HomeBuilding, "Трёхсвят": "12", "Мясницкая": "15",
		"Шаболовка": HomeBuilding} {
		if got := BuildingFor(mark, buildings); got != want {
			t.Fatal(mark, got)
		}
	}
	if b := FindBuilding("мясницкая", buildings); b == nil || b.ID != "15" {
		t.Fatal(b)
	}
	if b := FindBuilding("58", buildings); b == nil || b.Name != "Покровский б-р, д.11" {
		t.Fatal(b)
	}
	if FindBuilding("Строгино", buildings) != nil || FindBuilding(" ", buildings) != nil {
		t.Fatal("found")
	}
	around, err := d.Where(ctx) // no timetable: home
	if err != nil || around.Building != HomeBuilding || around.Class != nil {
		t.Fatal(around, err)
	}
}

func TestPresentFacilities(t *testing.T) { // as the API's own filter counted them on 05.12.2026
	for _, c := range []struct {
		facility map[string]any
		want     bool
	}{{map[string]any{"boolean_value": true}, true}, {map[string]any{"boolean_value": false}, false},
		{map[string]any{"string_value": "8"}, true}, {map[string]any{"string_value": "0"}, false},
		{map[string]any{"string_value": "Две - три штуки"}, true}, {map[string]any{"string_value": nil}, false},
		{map[string]any{}, false}} {
		if present(c.facility) != c.want {
			t.Fatal(c.facility)
		}
	}
}

func TestDayByPairs(t *testing.T) {
	fake := NewFake()
	now := time.Date(2026, 10, 20, 12, 0, 0, 0, clock.TZ)
	d := New(fake, nil, func() time.Time { return now })
	day, err := d.Day(ctx, "58", "2026-10-20")
	if err != nil {
		t.Fatal(err)
	}
	// Pair 1 is over; pair 2 goes on and is asked from now
	if len(day.Pairs) != 6 || day.Pairs[0].N != 2 || !day.Pairs[0].Now || day.Pairs[0].From != "2026-10-20T12:00" ||
		day.Pairs[0].To != "2026-10-20T12:30" || day.Pairs[1].Now || day.Pairs[1].From != "2026-10-20T13:00" {
		t.Fatalf("%+v", day.Pairs)
	}
	free := map[int][]string{}
	for _, p := range day.Pairs {
		free[p.N] = p.Free
	}
	if !reflect.DeepEqual(free[3], []string{"ruz986", "ruz990", "ruz987", "ruz1010"}) ||
		!reflect.DeepEqual(free[4], []string{"ruz986", "ruz990", "ruz987"}) ||
		!reflect.DeepEqual(free[5], []string{"ruz990", "ruz987", "ruz1010"}) {
		t.Fatal(free)
	}
	if len(day.Rooms) != 4 || day.Rooms[0].Name != "D102" || len(day.Mine) != 0 {
		t.Fatalf("%+v", day)
	}
	for _, c := range fake.Requests("POST /rooms/free") { // unfiltered
		if c.Body["capacity_gte"] != 0.0 || len(c.Body["facilities"].([]any)) != 0 {
			t.Fatal(c.Body)
		}
	}
	// Kept for five minutes
	asked := len(fake.Requests("POST /rooms/free"))
	if _, err := d.Day(ctx, "58", "2026-10-20"); err != nil || len(fake.Requests("POST /rooms/free")) != asked {
		t.Fatal(err, len(fake.Requests("POST /rooms/free")))
	}
	now = now.Add(DayKeep)
	if day, err = d.Day(ctx, "58", "2026-10-20"); err != nil || len(fake.Requests("POST /rooms/free")) != asked+6 ||
		day.Pairs[0].From != "2026-10-20T12:05" {
		t.Fatal(err, len(fake.Requests("POST /rooms/free")), day.Pairs[0])
	}
	// Another day: all its pairs; a failure is not kept
	fake.Answers["POST /rooms/free"] = &hseapp.HTTPError{Status: 503, Message: "Service Unavailable"}
	if _, err := d.Day(ctx, "58", "2026-10-21"); err == nil {
		t.Fatal("no error")
	}
	delete(fake.Answers, "POST /rooms/free")
	if day, err = d.Day(ctx, "58", "2026-10-21"); err != nil || len(day.Pairs) != 7 || day.Pairs[0].Now {
		t.Fatal(err, day.Pairs)
	}
	var refused *Refused
	for _, bad := range [][2]string{{"", "2026-10-21"}, {"58", "2026-10-19"}, {"58", "2026-11-20"}, {"58", "21.10"}} {
		if _, err := d.Day(ctx, bad[0], bad[1]); !errors.As(err, &refused) {
			t.Fatal(bad, err)
		}
	}
}

func TestDaysKeptAreBounded(t *testing.T) {
	now := time.Date(2026, 10, 20, 8, 0, 0, 0, clock.TZ)
	d := New(NewFake(), nil, func() time.Time { return now })
	for i := 0; i <= MaxDays; i++ {
		for _, b := range []string{"58", "12"} {
			if _, err := d.Day(ctx, b, now.AddDate(0, 0, i).Format(clock.DateLayout)); err != nil {
				t.Fatal(err)
			}
		}
	}
	if len(d.days) != DaysKept {
		t.Fatal(len(d.days))
	}
}

func TestSearchOfOneKind(t *testing.T) {
	d, fake := newDirectory()
	found, err := d.SearchKind(ctx, "Пет", "staff")
	if err != nil || len(fake.Calls) != 1 || fake.Calls[0].Path != "/v3/dump/search?q=%D0%9F%D0%B5%D1%82&type=STAFF" ||
		len(found.People) != 2 || len(found.Groups) != 0 || len(found.Rooms) != 0 {
		t.Fatal(err, fake.Calls, found)
	}
	if found, err = d.SearchKind(ctx, "Пет", "room"); err != nil || len(found.Rooms) != 1 || len(found.People) != 0 {
		t.Fatal(err, found)
	}
	var refused *Refused
	if _, err := d.SearchKind(ctx, "Пет", "pool"); !errors.As(err, &refused) {
		t.Fatal(err)
	}
}

func TestPhotoThroughTheServer(t *testing.T) {
	d, _ := newDirectory()
	d.HTTP = FakePhotos()
	photo, err := d.Photo(ctx, FakePhoto)
	if err != nil || photo.Type != "image/png" || len(photo.Data) < 8 {
		t.Fatal(err, photo.Type)
	}
	// Kept: the storage is not asked again
	d.HTTP = &http.Client{Transport: roundTrip(func(*http.Request) (*http.Response, error) { return nil, io.EOF })}
	if again, err := d.Photo(ctx, FakePhoto); err != nil || len(again.Data) != len(photo.Data) {
		t.Fatal(err)
	}
	var refused *Refused
	for _, bad := range []string{"https://evil.example/p.png", PhotoPrefix + "../x", "http://elk.obs.ru-moscow-1.hc.sbercloud.ru/img/x"} {
		if _, err := d.Photo(ctx, bad); !errors.As(err, &refused) {
			t.Fatal(bad, err)
		}
	}
	// Not a picture: refused, and not kept
	d.HTTP = &http.Client{Transport: roundTrip(func(r *http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader("<html>")), Request: r}, nil
	})}
	if _, err := d.Photo(ctx, PhotoPrefix+"user/page.png"); !errors.As(err, &refused) {
		t.Fatal(err)
	}
}

func TestPhotosKeptAreBounded(t *testing.T) {
	var k photos
	now := time.Now()
	for i := 0; i < PhotosKept+10; i++ {
		k.keep(fmt.Sprint(i), Photo{Data: make([]byte, 10), at: now.Add(time.Duration(i) * time.Second)},
			now.Add(time.Duration(i)*time.Second))
	}
	if len(k.kept) != PhotosKept || k.bytes != 10*PhotosKept {
		t.Fatal(len(k.kept), k.bytes)
	}
	if _, ok := k.kept["0"]; ok { // the oldest went
		t.Fatal("kept the oldest")
	}
	k.keep("big", Photo{Data: make([]byte, PhotosBytes-5), at: now.Add(time.Hour)}, now.Add(time.Hour))
	if k.bytes > PhotosBytes {
		t.Fatal(k.bytes)
	}
}

func TestTeachersOfTheOwnersClasses(t *testing.T) {
	d, fake := newDirectory()
	teachers, err := d.Teachers(ctx)
	if err != nil || len(teachers) != 1 {
		t.Fatal(err, teachers)
	}
	want := Teacher{Email: "apetrova@example.edu", Name: "Петрова Анна Сергеевна", Subtitle: "Доцент", Photo: FakePhoto,
		Courses: []string{"Алгебра (рус)", "Экономика"}}
	if !reflect.DeepEqual(teachers[0], want) {
		t.Fatalf("%+v", teachers[0])
	}
	calls := fake.Requests("GET /v3/ruz/lessons")
	if len(calls) != 1 || !strings.Contains(calls[0].Path, "email=owner%40example.edu") {
		t.Fatal(calls)
	}
	if _, err := d.Teachers(ctx); err != nil || len(fake.Requests("GET /v3/ruz/lessons")) != 1 { // kept
		t.Fatal(err)
	}
}

func TestAppFavourites(t *testing.T) {
	d, _ := newDirectory()
	hits, err := d.AppFavourites(ctx)
	if err != nil || len(hits) != 1 || hits[0].ID != "msidorova@example.edu" || hits[0].Photo != FakePhoto {
		t.Fatal(err, hits)
	}
}

func TestRoomCard(t *testing.T) {
	d, _ := newDirectory()
	card, err := d.Room(ctx, "ruz1046")
	if err != nil {
		t.Fatal(err)
	}
	if card.Name != "R507" || card.Type != "Лекционная" || card.Seats != 240 || card.Floor != 5 || card.Building != "R" ||
		card.Map != "https://navigation.hse.ru/preview/room/626.png" {
		t.Fatalf("%+v", card)
	}
	// What it has, the seats apart; «0» sockets and a bare alarm are not had
	types := []string{}
	for _, f := range card.Facilities {
		types = append(types, f.Type+"="+f.Value)
	}
	if strings.Join(types, " ") != "FACILITY_SOCKET=8 FACILITY_PROJECTOR= FACILITY_WHITEBOARD=Одна штука" {
		t.Fatal(types)
	}
	// Busy to the minute in Moscow time, a booking in a break too
	if len(card.Busy) != 3 || card.Busy[0] != (Busy{Start: "2026-10-20T09:30", End: "2026-10-20T10:50", Title: "Занятие",
		Lesson: true}) || card.Busy[1].Start != "2026-10-20T12:35" || card.Busy[1].Lesson {
		t.Fatalf("%+v", card.Busy)
	}
	var refused *Refused
	for _, bad := range []string{"", "ruz", "../me", "ruz1/x"} {
		if _, err := d.Room(ctx, bad); !errors.As(err, &refused) {
			t.Fatal(bad, err)
		}
	}
}
