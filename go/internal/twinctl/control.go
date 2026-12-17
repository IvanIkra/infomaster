// Package twinctl keeps Claude's hands on the twin's account within bounds (D120): the limits of joins, searches,
// reading, downloads and sends per hour and day, the pauses Telegram asks for, and what Telegram text Claude read in
// the last hour (so that the journal shows a join or a message suggested by someone else's words). The server holds
// the limits, not Claude: a call over them is refused with when it can be tried again.
package twinctl

import (
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/gotd/td/tgerr"

	"github.com/IvanIkra/infomaster/go/internal/clock"
	"github.com/IvanIkra/infomaster/go/internal/collectors/telegram"
	"github.com/IvanIkra/infomaster/go/internal/httpx"
	"github.com/IvanIkra/infomaster/go/internal/store"
)

// The kinds of actions counted.
const (
	Join     = "join"
	Leave    = "leave"
	Search   = "search"
	History  = "history"  // messages read
	Download = "download" // bytes
	Send     = "send"     // sends and forwards
)

// Kinds are the kinds in the order the status shows them.
var Kinds = []string{Join, Leave, Search, History, Download, Send}

// Limits are the bounds; the owner changes them in the web app, Claude cannot.
type Limits struct {
	JoinHour       int `json:"join_hour"`
	JoinDay        int `json:"join_day"`
	LeaveHour      int `json:"leave_hour"`
	SearchHour     int `json:"search_hour"`
	HistoryHour    int `json:"history_hour"` // messages
	DownloadMBHour int `json:"download_mb_hour"`
	BulkFiles      int `json:"bulk_files"` // files of one tg_download_bulk
	SendHour       int `json:"send_hour"`
	MaxChats       int `json:"max_chats"` // no join from this many chats on (Telegram's limit is 500 channels)
}

// DefaultLimits are the limits until the owner changes them.
var DefaultLimits = Limits{JoinHour: 5, JoinDay: 20, LeaveHour: 10, SearchHour: 30, HistoryHour: 3000,
	DownloadMBHour: 500, BulkFiles: 50, SendHour: 20, MaxChats: 400}

// Bounds are the highest values the owner may set: well within what Telegram bears.
var Bounds = Limits{JoinHour: 20, JoinDay: 50, LeaveHour: 50, SearchHour: 100, HistoryHour: 20000,
	DownloadMBHour: 5000, BulkFiles: 200, SendHour: 60, MaxChats: 480}

// Fields are the limits by their JSON names, for the settings screen.
func (l Limits) Fields() []LimitField {
	return []LimitField{{"join_hour", l.JoinHour, Bounds.JoinHour}, {"join_day", l.JoinDay, Bounds.JoinDay},
		{"leave_hour", l.LeaveHour, Bounds.LeaveHour}, {"search_hour", l.SearchHour, Bounds.SearchHour},
		{"history_hour", l.HistoryHour, Bounds.HistoryHour},
		{"download_mb_hour", l.DownloadMBHour, Bounds.DownloadMBHour},
		{"bulk_files", l.BulkFiles, Bounds.BulkFiles}, {"send_hour", l.SendHour, Bounds.SendHour},
		{"max_chats", l.MaxChats, Bounds.MaxChats}}
}

// LimitField is one limit, its value and its bound.
type LimitField struct {
	Name  string
	Value int
	Max   int
}

// With is the limits with one changed by name; an error for an unknown name or a value out of 1..its bound.
func (l Limits) With(name string, value int) (Limits, error) {
	fields := map[string]*int{"join_hour": &l.JoinHour, "join_day": &l.JoinDay, "leave_hour": &l.LeaveHour,
		"search_hour": &l.SearchHour, "history_hour": &l.HistoryHour, "download_mb_hour": &l.DownloadMBHour,
		"bulk_files": &l.BulkFiles, "send_hour": &l.SendHour, "max_chats": &l.MaxChats}
	field, ok := fields[name]
	if !ok {
		return l, fmt.Errorf("no limit %s", name)
	}
	for _, f := range Bounds.Fields() {
		if f.Name == name && (value < 1 || value > f.Max) {
			return l, fmt.Errorf("%s is from 1 to %d", name, f.Max)
		}
	}
	*field = value
	return l, nil
}

// Source is the twin as the control needs it.
type Source interface {
	Account() (telegram.Account, error)
	List(p telegram.Peer) (bool, error)
}

// Control is the limits, the pauses and what was read, over the twin's account.
type Control struct {
	Store *store.Store
	Twin  Source
	Now   func() time.Time
	Seen  *Seen
	// OnDraft tells the owner of a new draft (Web Push, the bot's message with its buttons); OnSent journals a
	// draft the owner's approval sent, by "web" or "bot".
	OnDraft func(d *Draft)
	OnSent  func(d *Draft, by string)

	mu sync.Mutex // one check-and-use at a time
}

// New makes the control.
func New(st *store.Store, twin Source, now func() time.Time) *Control {
	if now == nil {
		now = clock.NowUTC
	}
	return &Control{Store: st, Twin: twin, Now: now, Seen: &Seen{}}
}

const (
	limitsKey = "twin.limits"
	pausesKey = "twin.pauses"
)

// Limits are the limits now: the owner's over the defaults.
func (c *Control) Limits() (Limits, error) {
	l := DefaultLimits
	if _, err := c.Store.GetJSON(limitsKey, &l); err != nil {
		return DefaultLimits, err
	}
	// A value out of its bounds (an old row, a hand edit) falls back to the default.
	fixed := l
	for _, f := range l.Fields() {
		if f.Value < 1 || f.Value > f.Max {
			for _, d := range DefaultLimits.Fields() {
				if d.Name == f.Name {
					fixed, _ = fixed.With(f.Name, d.Value)
				}
			}
		}
	}
	return fixed, nil
}

// SetLimits keeps the owner's limits.
func (c *Control) SetLimits(l Limits) error {
	for _, f := range l.Fields() {
		if _, err := DefaultLimits.With(f.Name, f.Value); err != nil {
			return err
		}
	}
	return c.Store.PutJSON(limitsKey, l)
}

// Limited is an action refused by a limit or a pause, and when it can be tried again.
type Limited struct {
	Kind  string
	Until time.Time // UTC
	Why   string
}

func (e *Limited) Error() string {
	return fmt.Sprintf("%s; retry_after: %d s (at %s Moscow time)", e.Why, e.RetryAfter(time.Now()),
		e.Until.In(clock.TZ).Format("2006-01-02 15:04"))
}

// RetryAfter is the seconds to wait from now, at least 1.
func (e *Limited) RetryAfter(now time.Time) int {
	return max(1, int(e.Until.Sub(now).Seconds()+0.999))
}

func (c *Control) pauses() (map[string]string, error) {
	out := map[string]string{}
	_, err := c.Store.GetJSON(pausesKey, &out)
	return out, err
}

// paused is the pause of a kind still on; zero when none.
func (c *Control) paused(kind string) (time.Time, error) {
	all, err := c.pauses()
	if err != nil {
		return time.Time{}, err
	}
	if at, ok := all[kind]; ok {
		until, err := clock.ParseUTC(at)
		if err == nil && until.After(c.Now()) {
			return until, nil
		}
	}
	return time.Time{}, nil
}

func (c *Control) used(kind string, since time.Time) (int64, error) {
	var n sql.NullInt64
	err := c.Store.DB.QueryRow("select sum(amount) from twin_usage where kind = ? and at >= ?", kind,
		clock.UTCISO(since)).Scan(&n)
	return n.Int64, err
}

// window is a kind's limit over a span, the amount in a unit the usage counts.
type window struct {
	span  time.Duration
	limit int64
	name  string
}

func (c *Control) windows(kind string) ([]window, error) {
	l, err := c.Limits()
	if err != nil {
		return nil, err
	}
	switch kind {
	case Join:
		return []window{{time.Hour, int64(l.JoinHour), "joins an hour"}, {24 * time.Hour, int64(l.JoinDay),
			"joins a day"}}, nil
	case Leave:
		return []window{{time.Hour, int64(l.LeaveHour), "leaves an hour"}}, nil
	case Search:
		return []window{{time.Hour, int64(l.SearchHour), "searches an hour"}}, nil
	case History:
		return []window{{time.Hour, int64(l.HistoryHour), "messages read an hour"}}, nil
	case Download:
		return []window{{time.Hour, int64(l.DownloadMBHour) << 20, "MB downloaded an hour"}}, nil
	case Send:
		return []window{{time.Hour, int64(l.SendHour), "sends and forwards an hour"}}, nil
	}
	return nil, fmt.Errorf("unknown kind %s", kind)
}

// freeAt is when a window has room for amount again: the moment enough of its oldest usage leaves it.
func (c *Control) freeAt(kind string, w window, amount int64) (time.Time, error) {
	now := c.Now()
	rows, err := c.Store.DB.Query("select at, amount from twin_usage where kind = ? and at >= ? order by at", kind,
		clock.UTCISO(now.Add(-w.span)))
	if err != nil {
		return time.Time{}, err
	}
	defer rows.Close()
	type use struct {
		at     time.Time
		amount int64
	}
	var uses []use
	var total int64
	for rows.Next() {
		var at string
		var n int64
		if err := rows.Scan(&at, &n); err != nil {
			return time.Time{}, err
		}
		t, err := clock.ParseUTC(at)
		if err != nil {
			return time.Time{}, err
		}
		uses = append(uses, use{t, n})
		total += n
	}
	if err := rows.Err(); err != nil {
		return time.Time{}, err
	}
	for _, u := range uses {
		total -= u.amount
		if total+amount <= w.limit {
			return u.at.Add(w.span), nil
		}
	}
	return now.Add(w.span), nil
}

// Left is how much of a kind can be used now (the least of its windows); a *Limited when paused or none is left.
func (c *Control) Left(kind string) (int64, error) {
	if until, err := c.paused(kind); err != nil {
		return 0, err
	} else if !until.IsZero() {
		return 0, &Limited{Kind: kind, Until: until, Why: "Telegram asked the twin to wait (FLOOD_WAIT): " + kind +
			" is paused"}
	}
	windows, err := c.windows(kind)
	if err != nil {
		return 0, err
	}
	left := int64(-1)
	for _, w := range windows {
		used, err := c.used(kind, c.Now().Add(-w.span))
		if err != nil {
			return 0, err
		}
		room := w.limit - used
		if room <= 0 {
			at, err := c.freeAt(kind, w, 1)
			if err != nil {
				return 0, err
			}
			return 0, &Limited{Kind: kind, Until: at, Why: fmt.Sprintf("the limit of %d %s is reached", w.limit,
				w.name)}
		}
		if left < 0 || room < left {
			left = room
		}
	}
	return left, nil
}

// Check refuses an action of amount over a limit or in a pause (*Limited).
func (c *Control) Check(kind string, amount int64) error {
	left, err := c.Left(kind)
	if err != nil {
		return err
	}
	if amount <= left {
		return nil
	}
	windows, err := c.windows(kind)
	if err != nil {
		return err
	}
	until := c.Now()
	why := ""
	for _, w := range windows {
		at, err := c.freeAt(kind, w, amount)
		if err != nil {
			return err
		}
		if at.After(until) {
			until, why = at, fmt.Sprintf("the limit of %d %s would be passed", w.limit, w.name)
		}
	}
	return &Limited{Kind: kind, Until: until, Why: why}
}

// Use counts an action; usage older than two days is dropped.
func (c *Control) Use(kind string, amount int64) error {
	if amount <= 0 {
		return nil
	}
	now := c.Now()
	if _, err := c.Store.DB.Exec("insert into twin_usage(kind, at, amount) values(?, ?, ?)", kind,
		clock.UTCISO(now), amount); err != nil {
		return err
	}
	_, err := c.Store.DB.Exec("delete from twin_usage where at < ?", clock.UTCISO(now.Add(-48*time.Hour)))
	return err
}

// Lock holds the control for one check-and-use: two calls at once do not both pass a limit with one place left.
func (c *Control) Lock() func() {
	c.mu.Lock()
	return c.mu.Unlock
}

// Failed is a Telegram error of an action: a FLOOD_WAIT (longer than the client waits out itself) pauses the kind
// and comes back as a *Limited; any other error as it is.
func (c *Control) Failed(kind string, err error) error {
	d, ok := tgerr.AsFloodWait(err)
	if !ok {
		return err
	}
	until := c.Now().Add(d)
	all, getErr := c.pauses()
	if getErr != nil {
		return errors.Join(err, getErr)
	}
	all[kind] = clock.UTCISO(until)
	if putErr := c.Store.PutJSON(pausesKey, all); putErr != nil {
		return errors.Join(err, putErr)
	}
	return &Limited{Kind: kind, Until: until, Why: "Telegram asked the twin to wait (FLOOD_WAIT): " + kind +
		" is paused"}
}

// Account is the twin's account, *telegram.NotNow when it is offline.
func (c *Control) Account() (telegram.Account, error) { return c.Twin.Account() }

// Status is the counts of the last hour and day (downloads in MB), the limits and the pauses still on (Moscow
// time): get_status and «Machine» show it.
func (c *Control) Status() (httpx.Object, error) {
	limits, err := c.Limits()
	if err != nil {
		return nil, err
	}
	now := c.Now()
	hour, day := httpx.Object{}, httpx.Object{}
	for _, kind := range Kinds {
		h, err := c.used(kind, now.Add(-time.Hour))
		if err != nil {
			return nil, err
		}
		d, err := c.used(kind, now.Add(-24*time.Hour))
		if err != nil {
			return nil, err
		}
		if kind == Download {
			h, d = (h+(1<<20)-1)>>20, (d+(1<<20)-1)>>20
		}
		hour = append(hour, httpx.Field{Key: kind, Value: h})
		day = append(day, httpx.Field{Key: kind, Value: d})
	}
	pauses, err := c.pauses()
	if err != nil {
		return nil, err
	}
	paused := httpx.Object{}
	for _, kind := range Kinds {
		if at, ok := pauses[kind]; ok {
			if until, err := clock.ParseUTC(at); err == nil && until.After(now) {
				paused = append(paused, httpx.Field{Key: kind, Value: clock.LocalISO(until)})
			}
		}
	}
	limitObject := httpx.Object{}
	for _, f := range limits.Fields() {
		limitObject = append(limitObject, httpx.Field{Key: f.Name, Value: f.Value})
	}
	return httpx.Object{{Key: "last_hour", Value: hour}, {Key: "last_day", Value: day},
		{Key: "limits", Value: limitObject}, {Key: "paused", Value: paused}}, nil
}

// --- what Claude read -------------------------------------------------------------------------------------------

// SeenFor is how long a text Claude read counts as a possible suggestion.
const SeenFor = time.Hour

const seenBytes = 8 << 20

// Seen is the Telegram text Claude read through the twin in the last hour.
type Seen struct {
	mu    sync.Mutex
	texts []seenText
	bytes int
}

type seenText struct {
	at   time.Time
	text string
}

// Add keeps texts read now (lowercased).
func (s *Seen) Add(now time.Time, texts ...string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, t := range texts {
		if t = strings.TrimSpace(t); t != "" {
			t = strings.ToLower(t)
			s.texts = append(s.texts, seenText{now, t})
			s.bytes += len(t)
		}
	}
	s.prune(now)
}

func (s *Seen) prune(now time.Time) {
	drop := 0
	for drop < len(s.texts) && (now.Sub(s.texts[drop].at) > SeenFor || s.bytes > seenBytes) {
		s.bytes -= len(s.texts[drop].text)
		drop++
	}
	s.texts = s.texts[drop:]
}

// Contains tells whether any of the needles (a username, an invite hash, a text) is in a text read within the hour.
func (s *Seen) Contains(now time.Time, needles ...string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.prune(now)
	for _, n := range needles {
		if n = strings.ToLower(strings.TrimSpace(n)); len(n) < 4 {
			continue
		}
		for _, t := range s.texts {
			if strings.Contains(t.text, n) {
				return true
			}
		}
	}
	return false
}
