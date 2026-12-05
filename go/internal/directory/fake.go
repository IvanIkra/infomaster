package directory

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/IvanIkra/infomaster/go/internal/clock"
)

// Fake is HSE App X's API for tests: canned answers by "METHOD path" (the path without its query, or with it when a
// key has one), shaped as the real API answers, with made-up people. Calls records every request.
type Fake struct {
	Answers map[string]any // "GET /v3/dump/search": a decoded JSON value, or an error to fail with
	// Hooks answer by the request's body when Answers has none: "POST /rooms/free" by the window
	Hooks map[string]func(body map[string]any) any
	mu    sync.Mutex
	Calls []FakeCall
}

// FakeCall is one request the fake got.
type FakeCall struct {
	Method, Path string
	Body         map[string]any
}

// Call answers from Answers: first by the whole path, then without its query.
func (f *Fake) Call(_ context.Context, method, path string, body any) (any, error) {
	var decoded map[string]any
	if body != nil {
		data, _ := json.Marshal(body)
		json.Unmarshal(data, &decoded)
	}
	f.mu.Lock()
	f.Calls = append(f.Calls, FakeCall{method, path, decoded})
	f.mu.Unlock()
	answer, ok := f.Answers[method+" "+path]
	if hook := f.Hooks[method+" "+path]; hook != nil && !ok {
		answer, ok = hook(decoded), true
	}
	if !ok {
		bare, _, _ := strings.Cut(path, "?")
		if answer, ok = f.Answers[method+" "+bare]; !ok {
			return nil, fmt.Errorf("fake HSE App X: no answer for %s %s", method, path)
		}
	}
	if err, failing := answer.(error); failing {
		return nil, err
	}
	// Through JSON, as the client decodes it: numbers as json.Number.
	data, err := json.Marshal(answer)
	if err != nil {
		return nil, err
	}
	d := json.NewDecoder(bytes.NewReader(data))
	d.UseNumber()
	var value any
	return value, d.Decode(&value)
}

// Requests are the calls whose path starts with prefix.
func (f *Fake) Requests(prefix string) []FakeCall {
	f.mu.Lock()
	defer f.mu.Unlock()
	out := []FakeCall{}
	for _, c := range f.Calls {
		if strings.HasPrefix(c.Method+" "+c.Path, prefix) {
			out = append(out, c)
		}
	}
	return out
}

// NewFake answers as HSE App X did when D93 and D94 were made (the grid as on 05.12.2026), with made-up people and
// groups. The free rooms depend on the window: R1010 is busy 14:40–16:00, D102 from 16:20, D1010 9:30–10:50 (Moscow,
// any day), R205 never.
func NewFake() *Fake {
	pokrovka := map[string]any{"id": "pokrovka", "name": "Покровка"}
	rooms := []any{
		room("ruz1010", "R1010", 120, 10, "https://navigation.hse.ru/preview/room/1.png"),
		room("ruz986", "D102", 22, 1, "https://navigation.hse.ru/preview/room/59.png"),
		room("ruz990", "D1010", 30, 10, "https://evil.example/x.png"),
		room("ruz987", "R205", 0, 2, ""),
	}
	busy := map[string][2]int{"ruz1010": {14*60 + 40, 16 * 60}, "ruz986": {16*60 + 20, 24 * 60},
		"ruz990": {9*60 + 30, 10*60 + 50}}
	answers := map[string]any{}
	// The rooms' cards: busy as the free rooms above, on 20.10.2026 (UTC times, as HSE gives them); R507 has a
	// booking in a break
	for id, spans := range map[string][][3]string{
		"ruz1046": {{"06:30", "07:50", "LESSON"}, {"09:35", "09:55", "EVENT"}, {"10:00", "11:20", "LESSON"}},
		"ruz1010": {{"11:40", "13:00", "LESSON"}}, "ruz986": {{"13:20", "18:00", "LESSON"}},
		"ruz990": {{"06:30", "07:50", "LESSON"}}, "ruz987": {},
	} {
		schedule := []any{}
		for _, s := range spans {
			schedule = append(schedule, map[string]any{"start": "2026-10-20T" + s[0] + ":00Z",
				"end": "2026-10-20T" + s[1] + ":00Z", "type": "AUDITORIUM_SCHEDULE_TYPE_" + s[2],
				"description": "Занятие"})
		}
		answers["GET /v3/dump/auditorium/"+id] = roomCard(id, schedule)
	}
	fake := &Fake{Hooks: map[string]func(map[string]any) any{"POST /rooms/free": func(body map[string]any) any {
		from, to := minuteOfDay(body["date_from"]), minuteOfDay(body["date_to"])
		free := []any{}
		for _, r := range rooms {
			b, ok := busy[r.(map[string]any)["id"].(string)]
			if !ok || to <= b[0] || from >= b[1] {
				free = append(free, r)
			}
		}
		return map[string]any{"rooms": free, "filters": map[string]any{"capacity": map[string]any{"max": 240}}}
	}}, Answers: map[string]any{
		"GET /v3/dump/search": []any{
			map[string]any{"id": "lk100", "full_name": "Петрова Анна Сергеевна", "email": "apetrova@example.edu",
				"has_phone": false, "type": "STAFF", "description": "Доцент", "avatar_url": FakePhoto},
			map[string]any{"id": "lk101", "full_name": "Петров Иван", "email": "ipetrov@example.edu",
				"type": "STUDENT", "description": "Бакалавриат ТСТ101", "avatar_url": "https://evil.example/p.jpeg"},
			map[string]any{"id": "lk102", "full_name": "Без почты", "type": "STUDENT"},
		},
		"GET /v3/dump/search?q=%D0%9F%D0%B5%D1%82&type=GROUP": []any{
			map[string]any{"type": "GROUP", "id": "ruz900", "label": "ТСТ101", "description": "Б 01.03.02",
				"course": 2, "program_name": "Тестовая программа", "kind": "edu"},
		},
		"GET /v3/dump/search?q=%D0%9F%D0%B5%D1%82&type=AUDITORIUM": []any{
			map[string]any{"type": "AUDITORIUM", "id": "ruz1046", "room": "R507", "description": "Покровский б-р, д.11",
				"auditorium_type": "Специализированная"},
		},
		"GET /v3/dump/email/apetrova@example.edu": map[string]any{"id": "lk100",
			"full_name": "Петрова Анна Сергеевна", "email": "apetrova@example.edu", "description": "Доцент",
			"type": "STAFF", "is_timetable_available": true, "birth_date": "1900-04-12", "avatar_url": FakePhoto,
			"staff_positions": []any{
				map[string]any{"position_name": "Ассистент", "unit_name": "Лаборатория", "is_main": false},
				map[string]any{"position_name": "Доцент", "unit_name": "Учебные подразделения → Факультет → Кафедра",
					"is_main": true, "chief": map[string]any{"full_name": "Иванов Пётр Ильич",
						"email": "pivanov@example.edu", "type": "STAFF", "description": "Заведующий кафедрой"}},
			},
			"staff_address": []any{map[string]any{"label": "Москва, Покровский б-р, д. 11", "room_code": "T922",
				"presence_type": "Время работы", "presence_time": "10:00-18:30", "phone_internal_full": "27294",
				"is_main": true}}},
		"GET /v3/dump/email/apetrova@example.edu/link": map[string]any{"url": "https://www.hse.ru/staff/apetrova"},
		"GET /v3/dump/email/ipetrov@example.edu": map[string]any{"id": "lk101", "full_name": "Петров Иван",
			"email": "ipetrov@example.edu", "description": "Бакалавриат ТСТ101", "type": "STUDENT",
			"is_timetable_available": true, "birth_date": "2007-05-03", "education": []any{map[string]any{
				"degree": "Бакалавриат ТСТ101", "faculty_title": "Факультет тестов", "program_title": "Тестовая программа",
				"group_title": "ТСТ101", "start_year": 2025}}},
		"GET /v3/dump/email/ipetrov@example.edu/link": map[string]any{"url": "https://evil.example/ipetrov"},
		"GET /v3/ruz/lessons": []any{
			lesson("2026-10-20T10:00:00Z", "2026-10-20T11:20:00Z", "Алгебра (рус)", "Проведение семинаров (студенты)",
				"R507", 1046, "Покровский б-р, д.11"),
			lesson("2026-10-20T06:30:00Z", "2026-10-20T07:50:00Z", "Алгебра (рус)", "Лекция", "R507", 1046,
				"Покровский б-р, д.11"),
			lesson("2026-10-21T06:30:00Z", "2026-10-21T07:50:00Z", "Экономика", "Лекция", "109", 2001,
				"Б. Трехсвятительский пер., д. 3"),
			map[string]any{"date_start": "broken", "date_end": "2026-10-21T07:50:00Z", "discipline": "Bad"},
		},
		"GET /v3/dump/me": map[string]any{"id": "lk1", "email": "owner@example.edu",
			"education": []any{map[string]any{"campus": "CAMPUS_MOS"}}},
		"GET /v3/dump/favourites/me": []any{
			map[string]any{"id": "lk103", "full_name": "Сидорова Мария", "email": "msidorova@example.edu",
				"type": "STUDENT", "description": "Бакалавриат ТСТ102", "avatar_url": FakePhoto},
		},
		"POST /v3/dump/buildings/groups": []any{
			map[string]any{"campus": "CAMPUS_PERM", "buildings": []any{map[string]any{"id": "29", "name": "П Б.Гагарина 37",
				"address": "Пермь", "cluster": nil}}},
			map[string]any{"campus": "CAMPUS_MOS", "buildings": []any{
				map[string]any{"id": "2241", "name": "Учебный центр партнёра", "address": "Москва", "cluster": nil},
				map[string]any{"id": "58", "name": "Покровский б-р, д.11", "address": "Москва, Покровский б-р, д.11",
					"cluster": pokrovka},
				map[string]any{"id": "12", "name": "Б. Трехсвятительский пер., д. 3",
					"address": "Москва, Б. Трехсвятительский пер., д. 3", "cluster": pokrovka},
				map[string]any{"id": "15", "name": "Мясницкая ул., д. 11", "address": "Москва, Мясницкая ул., д. 11",
					"cluster": map[string]any{"id": "myasnitskaya", "name": "Мясницкая"}},
			}},
		},
		"GET /rooms/grid": map[string]any{
			"CAMPUS_MOS": map[string]any{"timezone_offset": 3, "grid": []any{
				[]any{"09:30", "10:50"}, []any{"11:10", "12:30"}, []any{"13:00", "14:20"}, []any{"14:40", "16:00"},
				[]any{"16:20", "17:40"}, []any{"18:10", "19:30"}, []any{"19:40", "21:00"}}},
			"CAMPUS_SPB": map[string]any{"timezone_offset": 3, "grid": []any{[]any{"08:00", "09:20"}}},
		},
	}}
	for k, v := range answers {
		fake.Answers[k] = v
	}
	return fake
}

func roomCard(id string, schedule []any) map[string]any {
	names := map[string]string{"ruz1046": "R507", "ruz1010": "R1010", "ruz986": "D102", "ruz990": "D1010", "ruz987": "R205"}
	return map[string]any{"type": "AUDITORIUM", "id": id, "room": names[id], "description": "Покровский б-р, д.11",
		"auditorium_type": "Лекционная", "auditorium_building": names[id][:1], "schedule": schedule,
		"navigation": map[string]any{"room": 626, "floor": 5, "preview_url": "https://navigation.hse.ru/preview/room/626.png"},
		"facilities": []any{
			map[string]any{"type": "FACILITY_SEAT", "string_value": "240", "caption": "Количество посадочных мест"},
			map[string]any{"type": "FACILITY_SOCKET", "string_value": "8", "caption": "Розетки"},
			map[string]any{"type": "FACILITY_PROJECTOR", "boolean_value": true, "caption": "Проектор"},
			map[string]any{"type": "FACILITY_INTERNET_SOCKET", "string_value": "0", "caption": "Интернет-розетки"},
			map[string]any{"type": "FACILITY_WHITEBOARD", "string_value": "Одна штука", "caption": "Маркерная доска"},
			map[string]any{"type": "FACILITY_FIRE_ALARM", "caption": "Пожарная сигнализация"},
		}}
}

// minuteOfDay is an ISO UTC time's minute of the Moscow day; -1 for none.
func minuteOfDay(value any) int {
	at, err := time.Parse(time.RFC3339, fmt.Sprint(value))
	if err != nil {
		return -1
	}
	at = at.In(clock.TZ)
	return at.Hour()*60 + at.Minute()
}

func lesson(start, end, discipline, kind, room string, roomID int, building string) map[string]any {
	return map[string]any{"id": "1", "date_start": start, "date_end": end, "discipline": discipline, "type": kind,
		"kindOfWork": kind, "auditorium": room, "auditorium_id": roomID, "building": building,
		"stream": "26_27_ТСТ_1#Г#" + discipline, "lecturer_profiles": []any{
			map[string]any{"full_name": "Петрова Анна Сергеевна", "email": "apetrova@example.edu", "type": "STAFF",
				"description": "Доцент", "avatar_url": FakePhoto},
		}}
}

func room(id, name string, seats, floor int, preview string) map[string]any {
	facilities := []any{map[string]any{"type": "FACILITY_PROJECTOR", "boolean_value": true}}
	if seats > 0 {
		facilities = append(facilities, map[string]any{"type": "FACILITY_SEAT", "string_value": fmt.Sprint(seats),
			"caption": "Количество посадочных мест"})
	}
	return map[string]any{"type": "AUDITORIUM", "id": id, "room": name, "auditorium_type": "Семинарская",
		"navigation": map[string]any{"room": 59, "floor": floor, "preview_url": preview}, "facilities": facilities}
}

// FakePhoto is a photo link of the fake's people; FakePhotos serves it.
const FakePhoto = PhotoPrefix + "user/fake.png"

// FakePhotos is an HTTP client that answers any photo with a tiny PNG, as HSE's storage does: as octet-stream.
func FakePhotos() *http.Client {
	return &http.Client{Transport: roundTrip(func(r *http.Request) (*http.Response, error) {
		png := []byte("\x89PNG\r\n\x1a\n\x00\x00\x00\rIHDR\x00\x00\x00\x01\x00\x00\x00\x01\x08\x06\x00\x00" +
			"\x00\x1f\x15\xc4\x89\x00\x00\x00\rIDATx\x9cc\xf8\xcf\xc0\xf0\x1f\x00\x05\x00\x01\xff\x89\x99=\x1d" +
			"\x00\x00\x00\x00IEND\xaeB`\x82")
		if !strings.HasPrefix(r.URL.String(), PhotoPrefix) {
			return &http.Response{StatusCode: 404, Body: io.NopCloser(strings.NewReader("")), Request: r}, nil
		}
		return &http.Response{StatusCode: 200, Header: http.Header{"Content-Type": {"application/octet-stream"}},
			Body: io.NopCloser(bytes.NewReader(png)), Request: r}, nil
	})}
}

type roundTrip func(*http.Request) (*http.Response, error)

func (f roundTrip) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }
