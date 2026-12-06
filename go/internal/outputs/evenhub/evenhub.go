// Package evenhub is infomaster's side of the Even Hub plugin (stage 21, D97): what the glasses' dashboard widget
// reads, and the plugin's own screen.
//
// Routes on the public port, none of them the web app's (it has its session; the Even app has no way to log in):
//
//	GET  /evenhub/widget?key=…        the widget's lines, cut to the pixel (widget.go)
//	GET  /evenhub/deadlines?key=…     the full list for the plugin's screen on the glasses
//	…                                 the plugin's other sections and «Done» (sections.go)
//
// The plugin's page signs in through the bot (login.go, D108), or takes the key (`EVENHUB_KEY`) typed once; either
// goes in the widget's request. The plugin has no
// notifications of its own (D105): the web app's Web Push reaches the glasses through the phone.
package evenhub

import (
	"context"
	"crypto/subtle"
	"encoding/json"
	"net/http"
	"time"

	"github.com/IvanIkra/infomaster/go/internal/clock"
	"github.com/IvanIkra/infomaster/go/internal/httpx"
	"github.com/IvanIkra/infomaster/go/internal/processing/todo"
)

// Deadlines is the merged list (merge.DeadlineList).
type Deadlines interface {
	Visible() ([]todo.Deadline, error)
	Today() time.Time
}

// Hub is the routes' state.
type Hub struct {
	Key       string // the key of the widget and the plugin; "" is off
	Deadlines Deadlines
	// Course is the short name of a deadline's course; its own abbreviation, else the source's name.
	Course func(todo.Deadline) string
	// Skip is a deadline left out of the list (an archived course's); nil for none.
	Skip func(todo.Deadline) bool
	Lang func() string
	Now  func() time.Time

	// The plugin's other sections (sections.go, D106); nil leaves a section empty.
	Grades func() ([]Course, error)
	News   func() ([]News, error)
	Rooms  Rooms
	// Done hides a deadline of the list as handed in (source is its Item's), journaled; a *Refusal is shown as it is.
	Done func(ctx context.Context, uid, source string) error
	// Login is the sign-in through the bot (login.go, D108); nil leaves only the key.
	Login *Login
}

// New is the hub of the merged list.
func New(key string, deadlines Deadlines) *Hub {
	h := &Hub{Key: key, Deadlines: deadlines, Now: clock.NowUTC}
	h.Course = func(d todo.Deadline) string {
		if d.Course != nil && *d.Course != "" {
			return *d.Course
		}
		if d.Name != nil {
			return *d.Name
		}
		return ""
	}
	h.Lang = func() string { return "en" }
	return h
}

// Routes adds the routes to the public port's mux; without the key they are not there (the key is the plugin's switch,
// the sign-in comes with it).
func (h *Hub) Routes(mux *http.ServeMux) {
	if h.Key != "" {
		mux.HandleFunc("GET /evenhub/widget", h.widget)
		mux.HandleFunc("GET /evenhub/deadlines", h.list)
		mux.HandleFunc("OPTIONS /evenhub/deadlines", h.preflight)
		h.sectionRoutes(mux)
		h.loginRoutes(mux)
	}
}

// --- who is asking -----------------------------------------------------------------------------------------

func same(a, b string) bool { return subtle.ConstantTimeCompare([]byte(a), []byte(b)) == 1 }

// authorize lets a request in with the key, or with a session of the sign-in (D108).
func (h *Hub) authorize(w http.ResponseWriter, r *http.Request) bool {
	given := r.URL.Query().Get("key")
	ok := given != "" && h.Key != "" && same(given, h.Key)
	if !ok && given != "" && h.Login != nil && h.Login.Valid != nil {
		valid, err := h.Login.Valid(given)
		if err != nil {
			noStore(w)
			httpx.Error(w, http.StatusServiceUnavailable)
			return false
		}
		ok = valid
	}
	if !ok {
		noStore(w)
		httpx.Error(w, http.StatusUnauthorized)
		return false
	}
	return true
}

func noStore(w http.ResponseWriter) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	noStore(w)
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	body, err := json.Marshal(value)
	if err != nil {
		httpx.Error(w, http.StatusInternalServerError)
		return
	}
	w.WriteHeader(status)
	_, _ = w.Write(body)
}

// --- the deadlines -----------------------------------------------------------------------------------------

// langOf is the language the plugin asked for (?lang=en|ru), else the app's: the glasses may speak another than the
// web app.
func (h *Hub) langOf(r *http.Request) string {
	if l := r.URL.Query().Get("lang"); l == "en" || l == "ru" {
		return l
	}
	return h.Lang()
}

func (h *Hub) items(lang string) ([]Item, error) {
	shown, err := h.Deadlines.Visible()
	if err != nil {
		return nil, err
	}
	if h.Skip != nil {
		kept := shown[:0:0]
		for _, d := range shown {
			if !h.Skip(d) {
				kept = append(kept, d)
			}
		}
		shown = kept
	}
	return Items(shown, h.Deadlines.Today(), lang, h.Course), nil
}

func (h *Hub) widget(w http.ResponseWriter, r *http.Request) {
	if !h.authorize(w, r) {
		return
	}
	lang := h.langOf(r)
	items, err := h.items(lang)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, Build(items, h.Now(), lang))
}

// list answers the plugin's page, a web page in the Even app: it asks across origins, with no cookie, so any origin
// is let read what the key lets.
func (h *Hub) list(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Access-Control-Allow-Origin", "*")
	if !h.authorize(w, r) {
		return
	}
	items, err := h.items(h.langOf(r))
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	if items == nil {
		items = []Item{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (h *Hub) preflight(w http.ResponseWriter, r *http.Request) {
	header := w.Header()
	header.Set("Access-Control-Allow-Origin", "*")
	header.Set("Access-Control-Allow-Methods", "GET, POST, OPTIONS")
	header.Set("Access-Control-Allow-Headers", "Accept, Content-Type, X-EvenHub-Plugin-Version, X-EvenHub-Device-SN")
	header.Set("Access-Control-Max-Age", "600")
	w.WriteHeader(http.StatusNoContent)
}
