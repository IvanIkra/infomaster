package directory

// Photos, the owner's teachers and HSE App X's own favourites (D100).

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/IvanIkra/infomaster/go/internal/clock"
	"github.com/IvanIkra/infomaster/go/internal/net"
)

const (
	// PhotoPrefix is where HSE App X keeps people's photos (every one of 209 seen on 05.12.2026); a link elsewhere
	// is not shown, so the photo proxy fetches nothing else.
	PhotoPrefix = "https://elk.obs.ru-moscow-1.hc.sbercloud.ru/img/"
	PhotoMax    = 2 << 20 // bytes of a photo at most
	PhotosKept  = 200     // photos kept in memory at most
	PhotosBytes = 24 << 20
	PhotoKeep   = 24 * time.Hour
	TeacherDays = 14 // the owner's classes the teachers are read from: a week back and a week ahead
)

func photoOf(item map[string]any) string {
	link := text(item, "avatar_url")
	if !strings.HasPrefix(link, PhotoPrefix) || strings.ContainsAny(link, " \"'<>\\") {
		return ""
	}
	return link
}

// Photo is an image the proxy serves.
type Photo struct {
	Data []byte
	Type string // image/jpeg, image/png, image/webp or image/gif, by its bytes (HSE sends octet-stream)
	at   time.Time
}

type photos struct {
	mu    sync.Mutex
	kept  map[string]Photo
	bytes int
}

// Photo fetches a person's photo by its link (PhotoPrefix only), kept in memory for a day.
func (d *Directory) Photo(ctx context.Context, link string) (Photo, error) {
	if !strings.HasPrefix(link, PhotoPrefix) || strings.Contains(link, "..") {
		return Photo{}, &Refused{"a photo of HSE App X expected"}
	}
	now := d.Now()
	d.photos.mu.Lock()
	if p, ok := d.photos.kept[link]; ok && now.Sub(p.at) < PhotoKeep {
		d.photos.mu.Unlock()
		return p, nil
	}
	d.photos.mu.Unlock()
	client := d.HTTP
	if client == nil {
		client = net.Client(20 * time.Second)
	}
	req, err := http.NewRequestWithContext(ctx, "GET", link, nil)
	if err != nil {
		return Photo{}, err
	}
	resp, err := client.Do(req)
	if err != nil {
		return Photo{}, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return Photo{}, fmt.Errorf("a photo: HTTP %d", resp.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, PhotoMax+1))
	if err != nil {
		return Photo{}, err
	}
	if len(data) > PhotoMax {
		return Photo{}, &Refused{"the photo is too large"}
	}
	kind := http.DetectContentType(data)
	if !slices.Contains([]string{"image/jpeg", "image/png", "image/webp", "image/gif"}, kind) {
		return Photo{}, &Refused{"not a picture"}
	}
	p := Photo{Data: data, Type: kind, at: now}
	d.photos.keep(link, p, now)
	return p, nil
}

// keep holds a photo; past PhotosKept or PhotosBytes the stale ones go, then the oldest.
func (k *photos) keep(link string, p Photo, now time.Time) {
	k.mu.Lock()
	defer k.mu.Unlock()
	if k.kept == nil {
		k.kept = map[string]Photo{}
	}
	if old, ok := k.kept[link]; ok {
		k.bytes -= len(old.Data)
		delete(k.kept, link)
	}
	for len(k.kept) > 0 && (len(k.kept) >= PhotosKept || k.bytes+len(p.Data) > PhotosBytes) {
		oldest := ""
		for l, v := range k.kept {
			if now.Sub(v.at) >= PhotoKeep {
				oldest = l
				break
			}
			if oldest == "" || v.at.Before(k.kept[oldest].at) {
				oldest = l
			}
		}
		k.bytes -= len(k.kept[oldest].Data)
		delete(k.kept, oldest)
	}
	k.kept[link] = p
	k.bytes += len(p.Data)
}

// Me is the owner's email in HSE App X, kept for a day.
func (d *Directory) Me(ctx context.Context) (string, error) {
	value, err := d.cached(ctx, &d.me, func(ctx context.Context) (any, error) {
		answer, err := d.API.Call(ctx, "GET", "/v3/dump/me", nil)
		if err != nil {
			return nil, err
		}
		item, _ := answer.(map[string]any)
		email := text(item, "email")
		if email == "" {
			return nil, fmt.Errorf("HSE App X: the profile has no email")
		}
		return email, nil
	})
	if err != nil {
		return "", err
	}
	return value.(string), nil
}

// Teacher is one who gives the owner's classes.
type Teacher struct {
	Email    string   `json:"email"`
	Name     string   `json:"name"`
	Subtitle string   `json:"subtitle"` // their position
	Photo    string   `json:"photo,omitempty"`
	Courses  []string `json:"courses"` // the courses they give the owner, as RUZ names them
}

// Teachers are those who give the owner's classes of a week back and a week ahead, by name; kept for a day.
func (d *Directory) Teachers(ctx context.Context) ([]Teacher, error) {
	value, err := d.cached(ctx, &d.teachers, func(ctx context.Context) (any, error) {
		email, err := d.Me(ctx)
		if err != nil {
			return nil, err
		}
		start := d.Now().In(clock.TZ).AddDate(0, 0, -TeacherDays/2)
		lessons, err := d.Lessons(ctx, "person", email, start, TeacherDays)
		if err != nil {
			return nil, err
		}
		byEmail := map[string]*Teacher{}
		for _, l := range lessons {
			for _, who := range l.Lecturers {
				if who.Email == "" || who.Email == email {
					continue
				}
				t := byEmail[who.Email]
				if t == nil {
					t = &Teacher{Email: who.Email, Name: who.Name, Subtitle: who.Subtitle, Photo: who.Photo,
						Courses: []string{}}
					byEmail[who.Email] = t
				}
				if l.Title != "" && !slices.Contains(t.Courses, l.Title) {
					t.Courses = append(t.Courses, l.Title)
				}
			}
		}
		teachers := []Teacher{}
		for _, t := range byEmail {
			teachers = append(teachers, *t)
		}
		sort.Slice(teachers, func(i, j int) bool { return teachers[i].Name < teachers[j].Name })
		return teachers, nil
	})
	if err != nil {
		return nil, err
	}
	return value.([]Teacher), nil
}

// AppFavourites are the people the owner starred in HSE App X (it stars people only), as search hits.
func (d *Directory) AppFavourites(ctx context.Context) ([]Hit, error) {
	answer, err := d.API.Call(ctx, "GET", "/v3/dump/favourites/me", nil)
	if err != nil {
		return nil, err
	}
	list, _ := answer.([]any)
	hits := []Hit{}
	for _, entry := range list {
		if hit, ok := personHit(entry); ok {
			hits = append(hits, hit)
		}
	}
	return hits, nil
}

// RoomCard is a room as HSE App X's card shows it.
type RoomCard struct {
	ID         string     `json:"id"`
	Name       string     `json:"name"`     // «R401»
	Type       string     `json:"type"`     // «Лекционная»
	Address    string     `json:"address"`  // «Покровский б-р, д.11»
	Building   string     `json:"building"` // its letter: «R»
	Seats      int64      `json:"seats"`
	Floor      int64      `json:"floor"`
	Map        string     `json:"map"`        // the room on HSE's live map (MapOf); "" for none
	Facilities []Facility `json:"facilities"` // those it has
	Busy       []Busy     `json:"busy"`       // when it is taken today and tomorrow (all HSE gives), by start
}

// Facility is what a room has: a projector, sockets, a whiteboard…
type Facility struct {
	Type    string `json:"type"`    // FACILITY_SOCKET
	Caption string `json:"caption"` // HSE's words for it
	Value   string `json:"value"`   // «8», «Одна штука»; "" for a plain yes
}

// Busy is a time a room is taken, to the minute: a class, or a booking (in a break too).
type Busy struct {
	Start  string `json:"start"` // Moscow local, YYYY-MM-DDTHH:MM
	End    string `json:"end"`
	Title  string `json:"title"`
	Lesson bool   `json:"lesson"`
}

// Room is a room's card by its RUZ id ("ruz1051").
func (d *Directory) Room(ctx context.Context, id string) (RoomCard, error) {
	if !roomID.MatchString(id) {
		return RoomCard{}, &Refused{"a room's id expected: ruz and digits"}
	}
	answer, err := d.API.Call(ctx, "GET", "/v3/dump/auditorium/"+id, nil)
	if err != nil {
		return RoomCard{}, err
	}
	item, _ := answer.(map[string]any)
	if text(item, "room") == "" {
		return RoomCard{}, &Refused{"no such room"}
	}
	card := RoomCard{ID: id, Name: text(item, "room"), Type: text(item, "auditorium_type"),
		Address: text(item, "description"), Building: text(item, "auditorium_building"), Facilities: []Facility{},
		Busy: []Busy{}}
	navigation, _ := item["navigation"].(map[string]any)
	card.Floor = number(navigation, "floor")
	card.Map = MapOf(navigation)
	for _, f := range list(item, "facilities") {
		kind := text(f, "type")
		if kind == "FACILITY_SEAT" {
			card.Seats, _ = strconv.ParseInt(strings.TrimSpace(text(f, "string_value")), 10, 64)
			continue
		}
		if present(f) {
			value := strings.TrimSpace(text(f, "string_value"))
			card.Facilities = append(card.Facilities, Facility{Type: kind, Caption: text(f, "caption"), Value: value})
		}
	}
	for _, s := range list(item, "schedule") {
		begin, err1 := moment(text(s, "start"))
		end, err2 := moment(text(s, "end"))
		if err1 != nil || err2 != nil || !end.After(begin) {
			continue
		}
		card.Busy = append(card.Busy, Busy{Start: begin.Format(minuteLayout), End: end.Format(minuteLayout),
			Title: text(s, "description"), Lesson: text(s, "type") == "AUDITORIUM_SCHEDULE_TYPE_LESSON"})
	}
	sort.SliceStable(card.Busy, func(i, j int) bool { return card.Busy[i].Start < card.Busy[j].Start })
	return card, nil
}

var roomID = regexp.MustCompile(`^ruz[0-9]{1,12}$`)

// NavigationRoom opens a room on HSE's live map (navigation.hse.ru): its floor with the room picked and a way there.
// App X's preview_url is only a still crop of it, too small to find one's way by (D103).
const NavigationRoom = "https://navigation.hse.ru/?room="

// MapOf is a room's page on the live map, by the map's own room number; "" for a room it has not.
func MapOf(navigation map[string]any) string {
	if n := number(navigation, "room"); n > 0 && n < 1e9 {
		return NavigationRoom + strconv.FormatInt(n, 10)
	}
	return ""
}
