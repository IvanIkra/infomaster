// Package evenhub is infomaster's side of the Even Hub plugin (stage 21, D97): what the glasses' dashboard widget
// and notifications read, and the plugin's own screen.
//
// Three routes on the public port, none of them the web app's (it has its session; the Even app has no way to log in):
//
//	GET  /evenhub/widget?key=…        the widget's lines, cut to the pixel (widget.go)
//	GET  /evenhub/deadlines?key=…     the full list for the plugin's screen on the glasses
//	POST /evenhub/<secret>/notify     the notification queue, in the protocol of Even Hub (queue.go)
//
// The key (`EVENHUB_KEY`) is typed once into the plugin's page and goes in the widget's request; the secret
// (`EVENHUB_NOTIFY_SECRET`) is a segment of the path, because a notification poll sends nothing of ours. What links the
// two is the glasses' serial number: the app sends it as X-EvenHub-Device-SN, and the widget's request with the right
// key teaches it to us. A poll is let in only when its path has the secret and its serial number is that one.
package evenhub

import (
	"crypto/subtle"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"regexp"
	"strings"
	"time"

	"github.com/IvanIkra/infomaster/go/internal/clock"
	"github.com/IvanIkra/infomaster/go/internal/httpx"
	"github.com/IvanIkra/infomaster/go/internal/processing/todo"
	"github.com/IvanIkra/infomaster/go/internal/store"
)

// DeviceKey is the kv key of the glasses' serial number.
const DeviceKey = "evenhub.device"

// BodyMax is the most of a poll's body: its ids are 64 of a dozen characters.
const BodyMax = 16 << 10

var serialRe = regexp.MustCompile(`^[\x21-\x7e]{1,64}$`)

// Deadlines is the merged list (merge.DeadlineList).
type Deadlines interface {
	Visible() ([]todo.Deadline, error)
	Today() time.Time
}

// Hub is the three routes' state.
type Hub struct {
	Key, Secret string // the key of the widget and the plugin; the segment of the poll's path; "" is off
	Store       *store.Store
	Deadlines   Deadlines
	// Course is the short name of a deadline's course; its own abbreviation, else the source's name.
	Course func(todo.Deadline) string
	// Skip is a deadline left out of the list (an archived course's); nil for none.
	Skip func(todo.Deadline) bool
	Lang func() string
	Now  func() time.Time
	// Quiet reports the quiet hours (Machine → Notifications): a notification waits for their end; nil for none.
	Quiet func() bool

	Queue *Queue
}

// New is the hub of a store; it makes the queue's table.
func New(s *store.Store, key, secret string, deadlines Deadlines) (*Hub, error) {
	queue, err := OpenQueue(s)
	if err != nil {
		return nil, err
	}
	h := &Hub{Key: key, Secret: secret, Store: s, Deadlines: deadlines, Queue: queue, Now: clock.NowUTC}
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
	return h, nil
}

// Routes adds the routes to the public port's mux; a route whose secret is not set is not there.
func (h *Hub) Routes(mux *http.ServeMux) {
	if h.Key != "" {
		mux.HandleFunc("GET /evenhub/widget", h.widget)
		mux.HandleFunc("GET /evenhub/deadlines", h.list)
		mux.HandleFunc("OPTIONS /evenhub/deadlines", h.preflight)
	}
	if h.Secret != "" {
		mux.HandleFunc("POST /evenhub/{secret}/notify", h.notify)
	}
}

// --- who is asking -----------------------------------------------------------------------------------------

func same(a, b string) bool { return subtle.ConstantTimeCompare([]byte(a), []byte(b)) == 1 }

// Device is the remembered serial number of the glasses, "" for none.
func (h *Hub) Device() string {
	var device struct {
		SN string `json:"sn"`
	}
	if _, err := h.Store.GetJSON(DeviceKey, &device); err != nil {
		slog.Error("reading the glasses' serial number failed", "err", err)
	}
	return device.SN
}

// authorize lets a request with the key in, and learns the glasses' serial number from it; a new one replaces the
// old (the owner's new glasses): whoever has the key is the owner.
func (h *Hub) authorize(w http.ResponseWriter, r *http.Request) bool {
	if h.Key == "" || !same(r.URL.Query().Get("key"), h.Key) {
		noStore(w)
		httpx.Error(w, http.StatusUnauthorized)
		return false
	}
	if sn := strings.TrimSpace(r.Header.Get("X-EvenHub-Device-SN")); serialRe.MatchString(sn) && sn != h.Device() {
		if err := h.Store.PutJSON(DeviceKey, map[string]string{"sn": sn}); err != nil {
			slog.Error("keeping the glasses' serial number failed", "err", err)
		}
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

func (h *Hub) items() ([]Item, error) {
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
	return Items(shown, h.Deadlines.Today(), h.Lang(), h.Course), nil
}

func (h *Hub) widget(w http.ResponseWriter, r *http.Request) {
	if !h.authorize(w, r) {
		return
	}
	items, err := h.items()
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, Build(items, h.Now(), h.Lang()))
}

// list answers the plugin's page, a web page in the Even app: it asks across origins, with no cookie, so any origin
// is let read what the key lets.
func (h *Hub) list(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Access-Control-Allow-Origin", "*")
	if !h.authorize(w, r) {
		return
	}
	items, err := h.items()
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
	header.Set("Access-Control-Allow-Methods", "GET, OPTIONS")
	header.Set("Access-Control-Allow-Headers", "Accept, Content-Type, X-EvenHub-Plugin-Version, X-EvenHub-Device-SN")
	header.Set("Access-Control-Max-Age", "600")
	w.WriteHeader(http.StatusNoContent)
}

// --- the notifications -------------------------------------------------------------------------------------

type notification struct {
	Available   bool   `json:"available"`
	ID          string `json:"id,omitempty"`
	Title       string `json:"title,omitempty"`
	Description string `json:"description,omitempty"`
}

// notify is the poll of the Even app: the ids it took, and the queue's head back. The secret in the path is
// checked first and its failure is a 404, as if there were no such page; then the serial number.
func (h *Hub) notify(w http.ResponseWriter, r *http.Request) {
	if h.Secret == "" || !same(r.PathValue("secret"), h.Secret) {
		noStore(w)
		httpx.Error(w, http.StatusNotFound)
		return
	}
	device := h.Device()
	if sn := strings.TrimSpace(r.Header.Get("X-EvenHub-Device-SN")); device == "" || !same(sn, device) {
		noStore(w)
		httpx.Error(w, http.StatusForbidden)
		return
	}
	var body struct {
		ReceivedIDs []string `json:"receivedIds"`
	}
	data, err := httpx.ReadBody(r, BodyMax)
	if err != nil {
		noStore(w)
		httpx.WriteError(w, err)
		return
	}
	if len(data) > 0 && json.Unmarshal(data, &body) != nil {
		noStore(w)
		httpx.Error(w, http.StatusBadRequest)
		return
	}
	quiet := h.Quiet != nil && h.Quiet()
	event, err := h.Queue.Poll(body.ReceivedIDs, h.Now(), quiet)
	if err != nil {
		slog.Error("the notification queue failed", "err", err)
		noStore(w)
		httpx.Error(w, http.StatusInternalServerError)
		return
	}
	if event == nil {
		writeJSON(w, http.StatusOK, map[string]any{"notification": notification{}})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"notification": notification{Available: true, ID: event.ID,
		Title: event.Title, Description: event.Description}})
}

// Notify queues a notification for the glasses: the kinds of the glasses' are the deadlines' and the reminders'; tag
// is what the next one of the same thing replaces ("" for none).
func (h *Hub) Notify(kind, tag, title, body string) {
	if kind != "deadlines" && kind != "reminders" {
		return
	}
	if err := h.Queue.Add(tag, title, body, h.Now()); err != nil && !errors.Is(err, errNothing) {
		slog.Error("queueing a notification for the glasses failed", "err", err)
	}
}
