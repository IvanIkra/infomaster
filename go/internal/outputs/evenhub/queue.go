package evenhub

// The notifications' queue (D97). The Even app polls us, it is never pushed: every poll says which ids it has taken
// (`receivedIds`) and gets the head of what is left. So the queue holds an event until its id comes back, which is the
// protocol's acknowledgment.
//
// An id is the row's number: new for every event, ever (autoincrement), because the app remembers the last 256 ids it
// has shown and silently drops a repeat — an id made of the deadline and its date would swallow a deadline moved back to
// an earlier date.

import (
	"database/sql"
	"errors"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/IvanIkra/infomaster/go/internal/store"
)

const (
	// TTL is how long an event waits: a reminder of yesterday is no news.
	TTL = 48 * time.Hour
	// MaxQueue is the longest queue: when it is longer the oldest events go.
	MaxQueue = 30
	// TitleMax and DescriptionMax are the app's limits, in characters.
	TitleMax, DescriptionMax = 100, 1000
	// IDPrefix starts every id.
	IDPrefix = "n"
	maxAcked = 256
)

const schema = `create table if not exists evenhub_queue (
    id integer primary key autoincrement,
    tag text not null default '',   -- the next event of the same thing replaces this one, if it is still waiting
    title text not null,
    description text not null,
    created_at real not null        -- unix seconds
)`

var errNothing = errors.New("nothing to say")

// Event is a notification of the queue.
type Event struct {
	ID, Title, Description string
}

// Queue is the table.
type Queue struct{ db *sql.DB }

// OpenQueue makes the table.
func OpenQueue(s *store.Store) (*Queue, error) {
	if _, err := s.DB.Exec(schema); err != nil {
		return nil, err
	}
	return &Queue{db: s.DB}, nil
}

func seconds(t time.Time) float64 { return float64(t.UnixNano()) / 1e9 }

// cut is text of at most max characters, an ellipsis ending the cut one.
func cut(text string, max int) string {
	if utf8.RuneCountInString(text) <= max {
		return text
	}
	return string([]rune(text)[:max-1]) + "…"
}

// Add queues an event; the one of the same tag still waiting is replaced (a deadline moved twice is one news). The
// queue is kept to MaxQueue events and TTL.
func (q *Queue) Add(tag, title, description string, now time.Time) error {
	title, description = strings.TrimSpace(title), strings.TrimSpace(description)
	if description == "" { // the app wants a text
		description = title
	}
	if description == "" {
		return errNothing
	}
	tx, err := q.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if tag != "" {
		if _, err := tx.Exec("delete from evenhub_queue where tag = ?", tag); err != nil {
			return err
		}
	}
	if _, err := tx.Exec("insert into evenhub_queue (tag, title, description, created_at) values (?, ?, ?, ?)",
		tag, cut(title, TitleMax), cut(description, DescriptionMax), seconds(now)); err != nil {
		return err
	}
	if err := prune(tx, now); err != nil {
		return err
	}
	return tx.Commit()
}

func prune(tx *sql.Tx, now time.Time) error {
	if _, err := tx.Exec("delete from evenhub_queue where created_at < ?", seconds(now.Add(-TTL))); err != nil {
		return err
	}
	_, err := tx.Exec("delete from evenhub_queue where id not in (select id from evenhub_queue order by id desc limit ?)",
		MaxQueue)
	return err
}

// Poll takes the ids the app acknowledges out of the queue (an unknown or a repeated one changes nothing) and gives
// the head of what is left, nil for none. The head stays until its id comes back. While quiet is true nothing is
// given: the events wait, within their TTL, for the end of the quiet hours.
func (q *Queue) Poll(received []string, now time.Time, quiet bool) (*Event, error) {
	tx, err := q.db.Begin()
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	if len(received) > maxAcked {
		received = received[:maxAcked]
	}
	for _, id := range received {
		n, err := strconv.ParseInt(strings.TrimPrefix(id, IDPrefix), 10, 64)
		if err != nil || !strings.HasPrefix(id, IDPrefix) {
			continue
		}
		if _, err := tx.Exec("delete from evenhub_queue where id = ?", n); err != nil {
			return nil, err
		}
	}
	if err := prune(tx, now); err != nil {
		return nil, err
	}
	var event *Event
	if !quiet {
		var id int64
		var title, description string
		switch err := tx.QueryRow("select id, title, description from evenhub_queue order by id limit 1").
			Scan(&id, &title, &description); {
		case err == nil:
			event = &Event{ID: IDPrefix + strconv.FormatInt(id, 10), Title: title, Description: description}
		case !errors.Is(err, sql.ErrNoRows):
			return nil, err
		}
	}
	return event, tx.Commit()
}

// Len is the number of events waiting.
func (q *Queue) Len() (int, error) {
	var n int
	return n, q.db.QueryRow("select count(*) from evenhub_queue").Scan(&n)
}
