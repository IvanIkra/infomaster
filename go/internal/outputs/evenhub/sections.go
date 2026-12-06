package evenhub

// The plugin's sections besides the deadlines (stage 21.5, D106): the main screen's counts, the grades by course,
// the live news, the rooms free now near the owner's class, and «Done» on a deadline. Same key and same CORS as
// /evenhub/deadlines; every string is ready to show, in the app's language.
//
//	GET  /evenhub/home?key=       the main screen's tiles
//	GET  /evenhub/grades?key=     the courses with their works
//	GET  /evenhub/news?key=       the live news, in rank order
//	GET  /evenhub/rooms?key=      the rooms free in the pair going on or next, and until when
//	POST /evenhub/done?key=&id=   a deadline handed in: hidden (an own one deleted), journaled with its undo
//
// «Done» is a simple request (no body, no own header), so the plugin's page asks no preflight.

import (
	"context"
	"errors"
	"math"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/IvanIkra/infomaster/go/internal/clock"
	"github.com/IvanIkra/infomaster/go/internal/directory"
	"github.com/IvanIkra/infomaster/go/internal/places"
)

// Work is a graded work of a course; Value nil while it is not graded (Pending).
type Work struct {
	Label   string
	Value   *float64
	Pending bool
	New     bool
}

// Course is a course with its works and its grade now (nil when its gradebook counts none).
type Course struct {
	Title string
	Now   *float64
	Works []Work
}

// News is a live news item; Source "mail" for the mailbox (Chat is then "").
type News struct {
	ID       int64
	Source   string
	Chat     string
	PostedAt string // Moscow local ISO
	Short    string
	Full     string
}

// Rooms is the part of HSE App X's directory the free rooms need (directory.Directory).
type Rooms interface {
	Where(ctx context.Context) (directory.Around, error)
	Buildings(ctx context.Context) ([]directory.Building, error)
	Day(ctx context.Context, building, date string) (directory.Day, error)
}

// Refusal is what the plugin shows as it is: a change that cannot be made, a source that cannot be read.
type Refusal struct{ Text string }

func (r *Refusal) Error() string { return r.Text }

// --- the answers -------------------------------------------------------------------------------------------

type workOut struct {
	Label   string `json:"label"`
	Value   string `json:"value"`
	New     bool   `json:"new"`
	Pending bool   `json:"pending"`
}

type courseOut struct {
	Title string    `json:"title"`
	Now   string    `json:"now"`
	New   int       `json:"new"`
	Works []workOut `json:"works"`
}

type newsOut struct {
	ID    int64  `json:"id"`
	Chat  string `json:"chat"`
	When  string `json:"when"`
	Short string `json:"short"`
	Full  string `json:"full"`
}

type roomOut struct {
	Name  string `json:"name"`
	Until string `json:"until"`
}

type roomsOut struct {
	Building string    `json:"building"`
	From     string    `json:"from"`
	To       string    `json:"to"`
	Items    []roomOut `json:"items"`
}

type homeOut struct {
	Deadlines struct {
		Count   int    `json:"count"`
		Overdue int    `json:"overdue"`
		Next    string `json:"next"`
	} `json:"deadlines"`
	Grades struct {
		New    int    `json:"new"`
		Latest string `json:"latest"`
	} `json:"grades"`
	News struct {
		Count  int    `json:"count"`
		Latest string `json:"latest"`
	} `json:"news"`
}

// MaxRooms is the most rooms of the list: the glasses show 19 and count the rest.
const MaxRooms = 40

// number is a grade as the glasses show it: «8», «7.5», «7.25».
func number(v float64) string { return strconv.FormatFloat(math.Round(v*100)/100, 'f', -1, 64) }

func courses(in []Course) []courseOut {
	out := []courseOut{}
	for _, c := range in {
		if len(c.Works) == 0 {
			continue
		}
		o := courseOut{Title: squeeze(c.Title), Works: []workOut{}}
		if c.Now != nil {
			o.Now = number(*c.Now)
		}
		for _, w := range c.Works {
			wo := workOut{Label: squeeze(w.Label), New: w.New, Pending: w.Pending || w.Value == nil}
			if w.Value != nil && !wo.Pending {
				wo.Value = number(*w.Value)
			}
			if w.New {
				o.New++
			}
			o.Works = append(o.Works, wo)
		}
		out = append(out, o)
	}
	return out
}

// when is the time of a news item as the glasses say it: the time today, «yesterday», else the date.
func when(postedAt string, now time.Time, w words) string {
	at, err := time.ParseInLocation(clock.LocalLayout, postedAt, clock.TZ)
	if err != nil {
		return ""
	}
	now = now.In(clock.TZ)
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, clock.TZ)
	switch {
	case !at.Before(today):
		return at.Format("15:04")
	case !at.Before(today.AddDate(0, 0, -1)):
		return w.yesterday
	}
	return at.Format("02.01")
}

func (h *Hub) news(in []News, lang string) []newsOut {
	w := wordsOf(lang)
	out := []newsOut{}
	for _, n := range in {
		chat := squeeze(n.Chat)
		if n.Source == "mail" {
			chat = w.mail
		}
		out = append(out, newsOut{ID: n.ID, Chat: chat, When: when(n.PostedAt, h.Now(), w), Short: squeeze(n.Short),
			Full: strings.TrimSpace(n.Full)})
	}
	return out
}

// rooms are the rooms free in the pair going on (or the next one today) in the building of the owner's class, each
// with the end of the last pair it stays free through: the longest free first.
func (h *Hub) rooms(ctx context.Context, lang string) (roomsOut, error) {
	around, err := h.Rooms.Where(ctx)
	if err != nil {
		return roomsOut{}, lookup(err, lang)
	}
	buildings, err := h.Rooms.Buildings(ctx)
	if err != nil {
		return roomsOut{}, lookup(err, lang)
	}
	out := roomsOut{Building: around.Building, Items: []roomOut{}}
	for _, b := range buildings {
		if b.ID == around.Building {
			out.Building = places.Name(b.Name, lang)
		}
	}
	day, err := h.Rooms.Day(ctx, around.Building, h.Now().In(clock.TZ).Format(clock.DateLayout))
	if err != nil {
		return roomsOut{}, lookup(err, lang)
	}
	if len(day.Pairs) == 0 {
		return out, nil
	}
	first := day.Pairs[0]
	out.From, out.To = clockOf(first.From), first.End
	names := map[string]string{}
	for _, r := range day.Rooms {
		names[r.ID] = r.Name
	}
	free := make([]map[string]bool, len(day.Pairs))
	for i, p := range day.Pairs {
		free[i] = map[string]bool{}
		for _, id := range p.Free {
			free[i][id] = true
		}
	}
	for _, id := range first.Free {
		last := 0
		for last+1 < len(day.Pairs) && free[last+1][id] {
			last++
		}
		name := names[id]
		if name == "" {
			name = id
		}
		out.Items = append(out.Items, roomOut{Name: name, Until: day.Pairs[last].End})
	}
	sort.SliceStable(out.Items, func(i, j int) bool {
		if out.Items[i].Until != out.Items[j].Until {
			return out.Items[i].Until > out.Items[j].Until // "HH:MM" compares as text
		}
		return out.Items[i].Name < out.Items[j].Name
	})
	if len(out.Items) > MaxRooms {
		out.Items = out.Items[:MaxRooms]
	}
	return out, nil
}

// clockOf is "HH:MM" of a Moscow local "YYYY-MM-DDTHH:MM".
func clockOf(local string) string {
	if i := strings.IndexByte(local, 'T'); i >= 0 {
		return local[i+1:]
	}
	return local
}

// lookup is a directory's failure as the glasses say it.
func lookup(err error, lang string) error {
	var refused *directory.Refused
	w := wordsOf(lang)
	switch {
	case errors.Is(err, directory.ErrNoLogin):
		return &Refusal{w.noLogin}
	case errors.As(err, &refused):
		return &Refusal{refused.Text}
	case errors.Is(err, context.Canceled):
		return err
	}
	return &Refusal{w.noAnswer}
}

// --- the routes --------------------------------------------------------------------------------------------

func (h *Hub) sectionRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /evenhub/home", h.home)
	mux.HandleFunc("GET /evenhub/grades", h.grades)
	mux.HandleFunc("GET /evenhub/news", h.newsList)
	mux.HandleFunc("GET /evenhub/rooms", h.roomsNow)
	mux.HandleFunc("POST /evenhub/done", h.done)
	// The Even app may add its own headers to the page's requests, and then the browser asks first: every route
	// answers the preflight, as /evenhub/deadlines does.
	for _, path := range []string{"/evenhub/home", "/evenhub/grades", "/evenhub/news", "/evenhub/rooms", "/evenhub/done"} {
		mux.HandleFunc("OPTIONS "+path, h.preflight)
	}
}

// answer writes a section's value, a refusal as {"error"} with 400, any other failure as it would be written.
func (h *Hub) answer(w http.ResponseWriter, r *http.Request, get func() (any, error)) {
	w.Header().Set("Access-Control-Allow-Origin", "*")
	if !h.authorize(w, r) {
		return
	}
	value, err := get()
	var refused *Refusal
	switch {
	case errors.As(err, &refused):
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": refused.Text})
	case err != nil:
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "unavailable"})
	default:
		writeJSON(w, http.StatusOK, value)
	}
}

func (h *Hub) home(w http.ResponseWriter, r *http.Request) {
	h.answer(w, r, func() (any, error) {
		var out homeOut
		items, err := h.items(h.langOf(r))
		if err != nil {
			return nil, err
		}
		out.Deadlines.Count = len(items)
		for _, it := range items {
			if it.Overdue {
				out.Deadlines.Overdue++
			} else if out.Deadlines.Next == "" {
				out.Deadlines.Next = it.DueText
			}
		}
		// The other tiles are counts: a source that fails leaves its tile empty, not the screen.
		if h.Grades != nil {
			if list, err := h.Grades(); err == nil {
				var latest []string
				for _, c := range courses(list) {
					out.Grades.New += c.New
					for _, wk := range c.Works {
						if wk.New && wk.Value != "" && len(latest) < 2 {
							latest = append(latest, c.Title+" "+wk.Value)
						}
					}
				}
				out.Grades.Latest = strings.Join(latest, " · ")
			}
		}
		if h.News != nil {
			if list, err := h.News(); err == nil {
				out.News.Count = len(list)
				if len(list) > 0 {
					out.News.Latest = squeeze(list[0].Short)
				}
			}
		}
		return out, nil
	})
}

func (h *Hub) grades(w http.ResponseWriter, r *http.Request) {
	h.answer(w, r, func() (any, error) {
		if h.Grades == nil {
			return map[string]any{"courses": []courseOut{}}, nil
		}
		list, err := h.Grades()
		if err != nil {
			return nil, err
		}
		return map[string]any{"courses": courses(list)}, nil
	})
}

func (h *Hub) newsList(w http.ResponseWriter, r *http.Request) {
	h.answer(w, r, func() (any, error) {
		if h.News == nil {
			return map[string]any{"items": []newsOut{}}, nil
		}
		list, err := h.News()
		if err != nil {
			return nil, err
		}
		return map[string]any{"items": h.news(list, h.langOf(r))}, nil
	})
}

func (h *Hub) roomsNow(w http.ResponseWriter, r *http.Request) {
	h.answer(w, r, func() (any, error) {
		if h.Rooms == nil {
			return nil, &Refusal{wordsOf(h.langOf(r)).noLogin}
		}
		return h.rooms(r.Context(), h.langOf(r))
	})
}

func (h *Hub) done(w http.ResponseWriter, r *http.Request) {
	h.answer(w, r, func() (any, error) {
		id := strings.TrimSpace(r.URL.Query().Get("id"))
		if h.Done == nil || id == "" {
			return nil, &Refusal{wordsOf(h.langOf(r)).gone}
		}
		items, err := h.items(h.langOf(r))
		if err != nil {
			return nil, err
		}
		for _, it := range items {
			if it.ID == id {
				if err := h.Done(r.Context(), id, it.Source); err != nil {
					return nil, err
				}
				return map[string]string{"hidden": id}, nil
			}
		}
		// only a deadline the glasses were shown: an id from elsewhere is not taken
		return nil, &Refusal{wordsOf(h.langOf(r)).gone}
	})
}
