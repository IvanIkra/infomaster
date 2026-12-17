package twinctl

import (
	"errors"
	"testing"
	"time"

	"github.com/gotd/td/tgerr"

	"github.com/IvanIkra/infomaster/go/internal/httpx"
	"github.com/IvanIkra/infomaster/go/internal/store"
)

type clockAt struct{ t time.Time }

func (c *clockAt) now() time.Time { return c.t }

func setup(t *testing.T) (*Control, *clockAt) {
	t.Helper()
	st, err := store.Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	at := &clockAt{time.Date(2026, 12, 17, 12, 0, 0, 0, time.UTC)}
	return New(st, nil, at.now), at
}

func limited(t *testing.T, err error) *Limited {
	t.Helper()
	var l *Limited
	if !errors.As(err, &l) {
		t.Fatalf("want a *Limited, got %v", err)
	}
	return l
}

// The sixth join within an hour is refused, with when the first one leaves the window.
func TestJoinsAnHour(t *testing.T) {
	c, at := setup(t)
	for i := range 5 {
		if err := c.Check(Join, 1); err != nil {
			t.Fatalf("join %d: %v", i+1, err)
		}
		if err := c.Use(Join, 1); err != nil {
			t.Fatal(err)
		}
		at.t = at.t.Add(5 * time.Minute)
	}
	l := limited(t, c.Check(Join, 1))
	if want := time.Date(2026, 12, 17, 13, 0, 0, 0, time.UTC); !l.Until.Equal(want) {
		t.Fatalf("until %v, want %v", l.Until, want)
	}
	if got := l.RetryAfter(at.t); got != 35*60 {
		t.Fatalf("retry after %d s", got)
	}
	at.t = time.Date(2026, 12, 17, 13, 0, 1, 0, time.UTC)
	if err := c.Check(Join, 1); err != nil {
		t.Fatalf("after the hour: %v", err)
	}
}

// Twenty joins a day, whatever the hours.
func TestJoinsADay(t *testing.T) {
	c, at := setup(t)
	for range 20 {
		if err := c.Check(Join, 1); err != nil {
			t.Fatal(err)
		}
		c.Use(Join, 1)
		at.t = at.t.Add(61 * time.Minute)
	}
	l := limited(t, c.Check(Join, 1))
	if l.Until.Sub(at.t) <= 0 || l.Until.Sub(at.t) > 24*time.Hour {
		t.Fatalf("until %v from %v", l.Until, at.t)
	}
}

// Reading counts messages: what is left is what a call may read.
func TestHistoryLeft(t *testing.T) {
	c, _ := setup(t)
	c.Use(History, 2900)
	left, err := c.Left(History)
	if err != nil || left != 100 {
		t.Fatalf("left %d, %v", left, err)
	}
	limited(t, c.Check(History, 101))
}

// A long FLOOD_WAIT pauses its kind only, and shows in the status.
func TestFloodPause(t *testing.T) {
	c, at := setup(t)
	err := c.Failed(Join, tgerr.New(420, "FLOOD_WAIT_600"))
	l := limited(t, err)
	if l.RetryAfter(at.t) != 600 {
		t.Fatalf("retry after %d", l.RetryAfter(at.t))
	}
	limited(t, c.Check(Join, 1))
	if err := c.Check(Search, 1); err != nil {
		t.Fatalf("search: %v", err)
	}
	status, err := c.Status()
	if err != nil {
		t.Fatal(err)
	}
	if status.Get("paused").(httpx.Object).Get(Join) == nil {
		t.Fatalf("status %v", status)
	}
	other := errors.New("CHAT_WRITE_FORBIDDEN")
	if got := c.Failed(Send, other); got != other {
		t.Fatalf("another error: %v", got)
	}
	at.t = at.t.Add(601 * time.Second)
	if err := c.Check(Join, 1); err != nil {
		t.Fatalf("after the pause: %v", err)
	}
}

// The owner's limits replace the defaults within their bounds.
func TestLimits(t *testing.T) {
	c, _ := setup(t)
	l, _ := c.Limits()
	l, err := l.With("join_hour", 2)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := l.With("join_hour", 999); err == nil {
		t.Fatal("over the bound")
	}
	if err := c.SetLimits(l); err != nil {
		t.Fatal(err)
	}
	c.Use(Join, 2)
	limited(t, c.Check(Join, 1))
}

func TestSeen(t *testing.T) {
	s := &Seen{}
	now := time.Date(2026, 12, 17, 12, 0, 0, 0, time.UTC)
	s.Add(now, "Заходите в t.me/+AbCdEf123456 и @Some_Channel")
	if !s.Contains(now, "some_channel") || !s.Contains(now, "AbCdEf123456") {
		t.Fatal("not found")
	}
	if s.Contains(now, "other_chan") {
		t.Fatal("found what was not read")
	}
	if s.Contains(now.Add(61*time.Minute), "some_channel") {
		t.Fatal("older than an hour")
	}
}
