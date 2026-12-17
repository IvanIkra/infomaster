package catalog_test

import (
	"context"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/gotd/td/tg"
	"github.com/gotd/td/tgerr"

	"github.com/IvanIkra/infomaster/go/internal/collectors/telegram"
	"github.com/IvanIkra/infomaster/go/internal/connector/catalog"
	"github.com/IvanIkra/infomaster/go/internal/library"
	"github.com/IvanIkra/infomaster/go/internal/library/links"
	"github.com/IvanIkra/infomaster/go/internal/twinctl"
)

// fakeAccount is a Telegram of a few made-up chats: a public channel with a long history and PDFs, and a group by
// invite.
type fakeAccount struct {
	chats    map[int64]*telegram.Peer
	names    map[string]int64
	invites  map[string]int64
	history  map[int64][]*tg.Message // oldest first
	about    map[int64]string
	dialogs  int
	joins    int
	left     []int64
	flood    string // the next join fails with this error
	pages    int
	files    map[int]string // msg id -> the bytes a download writes
	requests []telegram.Page
	sent     []string // "chat:text" of each send, "chat<-from:ids" of each forward
	deleted  []int
	sendErr  error
}

const (
	channelID = int64(-1001111111111)
	groupID   = int64(-1002222222222)
)

func newFakeAccount() *fakeAccount {
	a := &fakeAccount{chats: map[int64]*telegram.Peer{}, names: map[string]int64{}, invites: map[string]int64{},
		history: map[int64][]*tg.Message{}, about: map[int64]string{}, dialogs: 30, files: map[int]string{}}
	a.chats[channelID] = &telegram.Peer{ID: channelID, Kind: "channel", Title: "Конспекты матанализа",
		Username: "matan_notes", Members: 1200}
	a.names["matan_notes"] = channelID
	a.chats[groupID] = &telegram.Peer{ID: groupID, Kind: "supergroup", Title: "ПИ объявления", Members: 80}
	a.invites["AbCdEf123456"] = groupID
	a.about[groupID] = "Объявления потока"
	start := time.Date(2025, 9, 1, 9, 0, 0, 0, time.UTC)
	for i := 1; i <= 250; i++ {
		m := &tg.Message{ID: i, Date: int(start.Add(time.Duration(i) * 24 * time.Hour).Unix()),
			Message: fmt.Sprintf("Лекция %d", i), PeerID: &tg.PeerChannel{ChannelID: 1111111111}}
		if i%50 == 0 {
			m.Media = &tg.MessageMediaDocument{Document: &tg.Document{ID: int64(i), MimeType: "application/pdf",
				Size: 1000, Attributes: []tg.DocumentAttributeClass{
					&tg.DocumentAttributeFilename{FileName: fmt.Sprintf("lecture-%d.pdf", i)}}}}
			a.files[i] = fmt.Sprintf("%%PDF-1.4 lecture %d", i)
		}
		a.history[channelID] = append(a.history[channelID], m)
	}
	pinned := &tg.Message{ID: 7, Date: int(start.Unix()), Pinned: true, PeerID: &tg.PeerChannel{ChannelID: 2222222222},
		Message: "Все ссылки: таблица и форма сдачи",
		Entities: []tg.MessageEntityClass{&tg.MessageEntityTextURL{Offset: 12, Length: 7,
			URL: "https://docs.google.com/spreadsheets/d/a-very-long-table-id-that-is-not-cut/edit"}}}
	a.history[groupID] = []*tg.Message{pinned}
	return a
}

func (a *fakeAccount) SearchPeers(_ context.Context, query string, limit int) ([]telegram.Peer, error) {
	out := []telegram.Peer{}
	for _, p := range a.chats {
		if strings.Contains(strings.ToLower(p.Title), strings.ToLower(strings.Fields(query)[0])) && p.Username != "" {
			out = append(out, *p)
		}
	}
	return out, nil
}

func (a *fakeAccount) SearchPosts(_ context.Context, query string, limit int) (*telegram.Posts, error) {
	if query == "без премиума" {
		return nil, tgerr.New(400, "PREMIUM_ACCOUNT_REQUIRED")
	}
	if query == "платный" {
		return &telegram.Posts{Remains: 0, WaitTill: time.Date(2026, 12, 18, 9, 0, 0, 0, time.UTC)},
			telegram.ErrPaidSearch
	}
	return &telegram.Posts{Free: true, Remains: 9}, nil
}

func (a *fakeAccount) Resolve(_ context.Context, ref telegram.Ref) (telegram.Peer, error) {
	id := ref.ID
	if ref.Username != "" {
		found, ok := a.names[ref.Username]
		if !ok {
			return telegram.Peer{}, tgerr.New(400, "USERNAME_NOT_OCCUPIED")
		}
		id = found
	}
	p, ok := a.chats[id]
	if !ok {
		return telegram.Peer{}, fmt.Errorf("the twin has not met %d: give its username or link", id)
	}
	return *p, nil
}

func (a *fakeAccount) Info(ctx context.Context, chatID int64) (*telegram.Info, error) {
	p, err := a.Resolve(ctx, telegram.Ref{ID: chatID})
	return &telegram.Info{Peer: p, About: a.about[chatID]}, err
}

func (a *fakeAccount) Invite(_ context.Context, hash string) (*telegram.Invite, error) {
	id, ok := a.invites[hash]
	if !ok {
		return nil, tgerr.New(400, "INVITE_HASH_INVALID")
	}
	p := a.chats[id]
	out := &telegram.Invite{Title: p.Title, Kind: p.Kind, Members: p.Members, About: a.about[id]}
	if p.Member {
		out.Already = p
	}
	return out, nil
}

func (a *fakeAccount) Join(_ context.Context, ref telegram.Ref) (telegram.Peer, error) {
	if a.flood != "" {
		err := tgerr.New(420, a.flood)
		a.flood = ""
		return telegram.Peer{}, err
	}
	id := a.names[ref.Username]
	if ref.Invite != "" {
		id = a.invites[ref.Invite]
	}
	p := a.chats[id]
	p.Member = true
	a.joins++
	a.dialogs++
	return *p, nil
}

func (a *fakeAccount) Leave(_ context.Context, chatID int64) error {
	a.chats[chatID].Member = false
	a.left = append(a.left, chatID)
	a.dialogs--
	return nil
}

func (a *fakeAccount) Page(_ context.Context, chatID int64, q telegram.Page) ([]telegram.Msg, error) {
	a.pages++
	a.requests = append(a.requests, q)
	all := a.history[chatID]
	out := []telegram.Msg{}
	for i := len(all) - 1; i >= 0 && len(out) < q.Limit; i-- {
		m := all[i]
		if q.OffsetID != 0 && m.ID >= q.OffsetID || q.Pinned && !m.Pinned ||
			q.Filter == "document" && m.Media == nil {
			continue
		}
		if !q.Until.IsZero() && telegram.Date(m.Date).After(q.Until) {
			continue
		}
		out = append(out, telegram.Msg{Message: m})
	}
	return out, nil
}

func (a *fakeAccount) Send(_ context.Context, chat int64, text string, _ int) (int, error) {
	if a.sendErr != nil {
		return 0, a.sendErr
	}
	a.sent = append(a.sent, fmt.Sprintf("%d:%s", chat, text))
	return 900 + len(a.sent), nil
}

func (a *fakeAccount) Forward(_ context.Context, from int64, ids []int, to int64) ([]int, error) {
	a.sent = append(a.sent, fmt.Sprintf("%d<-%d:%v", to, from, ids))
	out := []int{}
	for range ids {
		out = append(out, 900+len(a.sent)+len(out))
	}
	return out, nil
}

func (a *fakeAccount) Delete(_ context.Context, _ int64, ids []int) error {
	a.deleted = append(a.deleted, ids...)
	return nil
}
func (a *fakeAccount) DialogCount(context.Context) (int, error) { return a.dialogs, nil }

func (a *fakeAccount) Message(_ context.Context, chatID int64, msgID int) (*telegram.Msg, error) {
	for _, m := range a.history[chatID] {
		if m.ID == msgID {
			return &telegram.Msg{Message: m}, nil
		}
	}
	return nil, nil
}

func (a *fakeAccount) Download(_ context.Context, m *tg.Message, path string) (bool, error) {
	body, ok := a.files[m.ID]
	if !ok {
		return false, nil
	}
	return true, os.WriteFile(path, []byte(body), 0o600)
}

// fakeTwin is the twin as the control sees it.
type fakeTwin struct {
	account *fakeAccount
	listed  []telegram.Peer
}

func (t *fakeTwin) Account() (telegram.Account, error) { return t.account, nil }
func (t *fakeTwin) List(p telegram.Peer) (bool, error) {
	t.listed = append(t.listed, p)
	return true, nil
}

func twinFixture(t *testing.T) (*fixture, *fakeTwin) {
	catalog.PageGap = 0
	f := setup(t)
	f.services.Library = must(library.New(f.store, t.TempDir()))
	f.services.Links = must(links.New(f.store, f.services.Library, publicURL))
	twin := &fakeTwin{account: newFakeAccount()}
	f.services.Control = twinctl.New(f.store, twin, f.clock.now)
	f.register()
	return f, twin
}

// A public channel is found by name, read without joining at any depth, and joined; the join is undone by leaving.
func TestTwinSearchReadJoin(t *testing.T) {
	f, twin := twinFixture(t)
	found := f.data("tg_search", map[string]any{"query": "конспекты матанализа"})
	first := obj(list(found["found"])[0])
	equal(t, first["username"], "matan_notes")
	equal(t, first["members"], float64(1200))

	read := f.data("tg_history", map[string]any{"chat": "@matan_notes", "limit": 150})
	messages := list(read["messages"])
	equal(t, len(messages), 150)
	equal(t, obj(messages[0])["id"], float64(250))
	equal(t, obj(messages[0])["link"], "https://t.me/matan_notes/250")
	equal(t, read["next_offset_id"], float64(101))
	equal(t, twin.account.pages, 2) // 100 and 50

	older := f.data("tg_history", map[string]any{"chat": "https://t.me/matan_notes", "offset_id": 101,
		"until": "2025-09-30"})
	for _, m := range list(older["messages"]) {
		check(t, obj(m)["at"].(string) < "2025-10-01", "after until: %v", m)
	}

	joined := f.data("tg_join", map[string]any{"chat": "t.me/matan_notes"})
	equal(t, obj(joined["joined"])["id"], float64(channelID))
	equal(t, joined["enabled"], false)
	equal(t, joined["suggested_by_telegram_text"], false)
	equal(t, len(twin.listed), 1)
	check(t, strings.Contains(f.refused("tg_join", map[string]any{"chat": "@matan_notes"}), "already"),
		"a second join")

	f.undoLast()
	equal(t, twin.account.left, []int64{channelID})
}

// The pinned message of a group by invite: the preview first, then its card with the link whole.
func TestTwinInviteAndPinned(t *testing.T) {
	f, twin := twinFixture(t)
	preview := f.data("tg_chat_info", map[string]any{"chat": "https://t.me/+AbCdEf123456"})
	equal(t, preview["title"], "ПИ объявления")
	equal(t, preview["member"], false)
	equal(t, twin.account.joins, 0)

	f.data("tg_join", map[string]any{"chat": "https://t.me/+AbCdEf123456"})
	card := f.data("tg_chat_info", map[string]any{"chat": fmt.Sprint(groupID)})
	pinned := list(card["pinned"])
	equal(t, len(pinned), 1)
	text := obj(pinned[0])["text"].(string)
	check(t, strings.Contains(text, "a-very-long-table-id-that-is-not-cut/edit"), "the link is cut: %s", text)
	equal(t, card["about"], "Объявления потока")
	equal(t, card["in_infomaster"], false)
}

// The sixth join within an hour is refused with retry_after; a FLOOD_WAIT pauses joins and shows in the status.
func TestTwinJoinLimits(t *testing.T) {
	f, twin := twinFixture(t)
	for i := range 5 {
		name := fmt.Sprintf("chan_number_%d", i)
		id := int64(-1003000000000 - i)
		twin.account.chats[id] = &telegram.Peer{ID: id, Kind: "channel", Title: name, Username: name}
		twin.account.names[name] = id
		f.data("tg_join", map[string]any{"chat": "@" + name})
	}
	refusal := f.refused("tg_join", map[string]any{"chat": "@matan_notes"})
	check(t, strings.Contains(refusal, "retry_after"), "no retry_after: %s", refusal)
	equal(t, twin.account.joins, 5)

	f.clock.moment = f.clock.moment.Add(2 * time.Hour)
	twin.account.flood = "FLOOD_WAIT_3600"
	refusal = f.refused("tg_join", map[string]any{"chat": "@matan_notes"})
	check(t, strings.Contains(refusal, "FLOOD_WAIT") && strings.Contains(refusal, "retry_after"), "%s", refusal)
	status := f.data("get_status", nil)
	paused := obj(obj(status["twin_control"])["paused"])
	check(t, paused["join"] != nil, "no pause in the status: %v", status["twin_control"])
	f.data("tg_search", map[string]any{"query": "матан"}) // other kinds go on
}

// Joins stop at the chat limit.
func TestTwinMaxChats(t *testing.T) {
	f, twin := twinFixture(t)
	twin.account.dialogs = 400
	check(t, strings.Contains(f.refused("tg_join", map[string]any{"chat": "@matan_notes"}), "400"), "joined")
}

// A join whose link Claude read in Telegram within the hour is marked in the result and the journal.
func TestTwinSuggestedJoin(t *testing.T) {
	f, twin := twinFixture(t)
	twin.account.history[channelID][249].Message = "Вступайте: t.me/+AbCdEf123456"
	f.data("tg_history", map[string]any{"chat": "@matan_notes", "limit": 1})
	joined := f.data("tg_join", map[string]any{"chat": "https://t.me/+AbCdEf123456"})
	equal(t, joined["suggested_by_telegram_text"], true)
	recent := must(f.conn.Changes.Recent(1, ""))
	check(t, strings.Contains(recent[0].Summary, "Telegram text"), "journal: %s", recent[0].Summary)
}

// The PDFs of a period go to the library once; a second call adds nothing; the undo removes them.
func TestTwinDownloadBulk(t *testing.T) {
	f, _ := twinFixture(t)
	first := f.data("tg_download_bulk", map[string]any{"chat": "@matan_notes", "kind": "pdf",
		"since": "2025-10-22"})
	added := list(first["added"])
	equal(t, len(added), 4) // messages 100..250: message 50 is of 2025-10-21
	f.undoLast()
	undone := f.data("tg_download_bulk", map[string]any{"chat": "@matan_notes", "kind": "pdf",
		"since": "2025-10-22"})
	equal(t, len(list(undone["added"])), 4) // the undo removed them: they come again
	before := must(f.conn.Changes.Recent(1, ""))[0].ID
	again := f.data("tg_download_bulk", map[string]any{"chat": "@matan_notes", "kind": "pdf",
		"since": "2025-10-22"})
	equal(t, len(list(again["added"])), 0)
	equal(t, again["already_in_library"], float64(4))
	equal(t, must(f.conn.Changes.Recent(1, ""))[0].ID, before) // nothing taken: no «Took 0» in the journal
	items := f.data("list_materials", map[string]any{})
	check(t, strings.Contains(fmt.Sprint(items), "lecture-250.pdf"), "not in the library: %v", items)

	f.data("tg_download", map[string]any{"chat": "https://t.me/matan_notes/50"})
	check(t, strings.Contains(f.refused("tg_download", map[string]any{"chat": "@matan_notes", "msg_id": 50}),
		"already"), "taken twice")
	check(t, strings.Contains(f.refused("tg_download", map[string]any{"chat": "@matan_notes", "msg_id": 101}),
		"no file"), "a message without a file")
}

// Reading stops at the hour's limit and says where to go on.
func TestTwinHistoryLimit(t *testing.T) {
	f, twin := twinFixture(t)
	limits := twinctl.DefaultLimits
	limits.HistoryHour = 120
	_ = twin
	noErr(t, f.services.Control.SetLimits(limits))
	read := f.data("tg_history", map[string]any{"chat": "@matan_notes", "limit": 500})
	equal(t, len(list(read["messages"])), 120)
	equal(t, read["next_offset_id"], float64(131))
	check(t, strings.Contains(f.refused("tg_history", map[string]any{"chat": "@matan_notes"}), "retry_after"),
		"read over the limit")
}

// A draft is never sent by Claude: tg_send refuses it until the owner approves it; the approval sends it and the
// journal's undo deletes it; Claude's tg_send after that only tells it went.
func TestTwinDraftNeedsTheOwner(t *testing.T) {
	f, twin := twinFixture(t)
	ctl := f.services.Control
	var told []int64
	ctl.OnDraft = func(d *twinctl.Draft) { told = append(told, d.ID) }
	ctl.OnSent = func(d *twinctl.Draft, by string) {
		_, err := f.conn.Journal("tg_send", map[string]any{"draft_id": d.ID}, catalog.SentSummary(d),
			catalog.SentUndo(d), "", by)
		noErr(t, err)
	}
	draft := f.data("tg_prepare_send", map[string]any{"chat": "@matan_notes", "text": "Спасибо за конспект!"})
	id := int64(draft["id"].(float64))
	equal(t, draft["state"], "new")
	equal(t, len(told), 1)
	check(t, strings.Contains(f.refused("tg_send", map[string]any{"draft_id": id}), "not approved"), "sent unapproved")
	equal(t, len(twin.account.sent), 0)

	d, err := ctl.Approve(context.Background(), id, "web")
	noErr(t, err)
	equal(t, d.State(f.clock.now()), "sent")
	equal(t, twin.account.sent, []string{fmt.Sprintf("%d:Спасибо за конспект!", channelID)})
	again := f.data("tg_send", map[string]any{"draft_id": id})
	equal(t, again["state"], "sent")
	equal(t, len(twin.account.sent), 1) // not twice

	f.undoLast()
	equal(t, twin.account.deleted, []int{901})
	_, err = ctl.Approve(context.Background(), id, "web")
	check(t, err != nil, "a sent draft approved again")
}

// A failed send keeps the draft approved: Claude's tg_send sends it then. A cancelled or expired draft is never sent.
func TestTwinDraftStates(t *testing.T) {
	f, twin := twinFixture(t)
	ctl := f.services.Control
	twin.account.sendErr = tgerr.New(420, "FLOOD_WAIT_3600")
	id := int64(f.data("tg_prepare_send", map[string]any{"chat": "@matan_notes", "text": "Привет"})["id"].(float64))
	_, err := ctl.Approve(context.Background(), id, "bot")
	check(t, err != nil, "the send did not fail")
	d := must(ctl.Draft(id))
	equal(t, d.State(f.clock.now()), "approved")
	twin.account.sendErr = nil
	check(t, strings.Contains(f.refused("tg_send", map[string]any{"draft_id": id}), "paused"), "no pause")

	cancelled := int64(f.data("tg_prepare_send", map[string]any{"chat": "@matan_notes", "text": "Нет"})["id"].(float64))
	_, err = ctl.Cancel(cancelled)
	noErr(t, err)
	_, err = ctl.Approve(context.Background(), cancelled, "web")
	check(t, err != nil, "a cancelled draft approved")

	old := int64(f.data("tg_prepare_send", map[string]any{"chat": "@matan_notes", "text": "Поздно"})["id"].(float64))
	f.clock.moment = f.clock.moment.Add(25 * time.Hour)
	_, err = ctl.Approve(context.Background(), old, "web")
	check(t, err != nil, "an expired draft approved")
	equal(t, len(twin.account.sent), 0)
	check(t, strings.Contains(f.refused("tg_prepare_send", map[string]any{"chat": "@matan_notes", "text": " "}),
		"empty"), "an empty text drafted")
}

// A forward draft names both chats; the undo of a draft is its cancel.
func TestTwinForwardDraft(t *testing.T) {
	f, twin := twinFixture(t)
	ctl := f.services.Control
	draft := f.data("tg_prepare_forward", map[string]any{"from_chat": "@matan_notes", "msg_ids": []any{250, 249},
		"to_chat": "@matan_notes"})
	id := int64(draft["id"].(float64))
	equal(t, len(list(draft["msg_ids"])), 2)
	f.undoLast()
	equal(t, must(ctl.Draft(id)).State(f.clock.now()), "cancelled")
	equal(t, len(twin.account.sent), 0)
}

// Post search by text says why it cannot run: no Premium, or no free search left; a hashtag goes through.
func TestTwinSearchPosts(t *testing.T) {
	f, _ := twinFixture(t)
	check(t, strings.Contains(f.refused("tg_search_posts", map[string]any{"query": "без премиума"}), "Premium"),
		"no Premium")
	check(t, strings.Contains(f.refused("tg_search_posts", map[string]any{"query": "платный"}),
		"2026-12-18T12:00:00"), "the next free search")
	tagged := f.data("tg_search_posts", map[string]any{"query": "#матанализ"})
	_, counted := tagged["free_searches_left"]
	equal(t, counted, false)
}
