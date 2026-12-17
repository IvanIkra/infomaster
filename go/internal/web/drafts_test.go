package web

import (
	"context"
	"net/http"
	"testing"

	"github.com/IvanIkra/infomaster/go/internal/collectors/telegram"
	"github.com/IvanIkra/infomaster/go/internal/twinctl"
)

// sender is a twin's account that only sends; a send's id is 500 and up.
type sender struct {
	telegram.Account
	sent []string
}

func (s *sender) Send(_ context.Context, _ int64, text string, _ int) (int, error) {
	s.sent = append(s.sent, text)
	return 500 + len(s.sent), nil
}

type twinSource struct{ account *sender }

func (t *twinSource) Account() (telegram.Account, error) { return t.account, nil }
func (t *twinSource) List(telegram.Peer) (bool, error)   { return true, nil }

// Machine → Twin's drafts: the owner's Send sends a draft once, Cancel drops one; the use, the pauses (none: {})
// and the limits are shown, and the limits are changed within their bounds. Without a session nothing of it opens.
func TestTwinDrafts(t *testing.T) {
	h, _, _ := machine(t)
	account := &sender{}
	ctl := twinctl.New(h.store, &twinSource{account}, h.clock.now)
	var by []string
	ctl.OnSent = func(_ *twinctl.Draft, via string) { by = append(by, via) }
	h.app.Parts.Control = ctl
	first := must(ctl.NewDraft(twinctl.Draft{Kind: "send", ChatID: -1001, ChatTitle: "Example", Text: "Hello"}))
	second := must(ctl.NewDraft(twinctl.Draft{Kind: "send", ChatID: -1001, ChatTitle: "Example", Text: "No"}))

	if r := h.call("POST", "/machine/drafts/1/send", map[string]any{}, req{}); r.Code != http.StatusUnauthorized {
		t.Fatalf("no session: %d", r.Code)
	}
	if r := h.call("GET", "/machine/drafts", nil, req{}); r.Code != http.StatusUnauthorized {
		t.Fatalf("no session: %d", r.Code)
	}
	seen := h.machine("GET", "/drafts", nil, 200)
	if len(list(seen["drafts"])) != 2 || obj(seen["status"])["paused"] == nil || len(obj(obj(seen["status"])["paused"])) != 0 {
		t.Fatal(seen)
	}
	attention := h.machine("GET", "", nil, 200)["attention"]
	if obj(list(attention)[0])["screen"] != "machine/twin" {
		t.Fatal(attention)
	}

	sent := h.machine("POST", "/drafts/"+itoa(first.ID)+"/send", map[string]any{}, 200)
	if obj(list(sent["drafts"])[1])["state"] != "sent" || len(account.sent) != 1 || len(by) != 1 || by[0] != "web" {
		t.Fatal(sent, account.sent, by)
	}
	h.machine("POST", "/drafts/"+itoa(first.ID)+"/send", map[string]any{}, 400) // once
	cancelled := h.machine("POST", "/drafts/"+itoa(second.ID)+"/cancel", map[string]any{}, 200)
	if obj(list(cancelled["drafts"])[0])["state"] != "cancelled" || len(account.sent) != 1 {
		t.Fatal(cancelled)
	}
	h.machine("POST", "/drafts/99/send", map[string]any{}, 400)

	limits := h.machine("PATCH", "/twin-limits", map[string]any{"send_hour": 10}, 200)
	for _, l := range list(limits["limits"]) {
		if obj(l)["name"] == "send_hour" && obj(l)["value"] != int64(10) {
			t.Fatal(l)
		}
	}
	h.machine("PATCH", "/twin-limits", map[string]any{"send_hour": 100000}, 400)
	h.machine("PATCH", "/twin-limits", map[string]any{"send_hour": 1.5}, 400)
	h.machine("PATCH", "/twin-limits", map[string]any{"nothing": 1}, 400)
}
