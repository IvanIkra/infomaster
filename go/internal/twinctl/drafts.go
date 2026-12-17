package twinctl

// Drafts (D120): Claude never sends by the twin on its own. A tool makes a draft (a text for a chat, or messages to
// forward); the owner approves it with a button in the web app or under the bot's message, and the approval sends
// it. What was approved is kept as a digest: a draft that differs from it is not sent. A draft lives 24 hours; a
// sent message can be deleted for everyone within 48 hours (the journal's undo).

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/IvanIkra/infomaster/go/internal/clock"
	"github.com/IvanIkra/infomaster/go/internal/httpx"
)

const (
	DraftLife  = 24 * time.Hour
	DeleteLife = 48 * time.Hour
	TextMax    = 4096 // Telegram's limit of a message
	ForwardMax = 100
)

// Draft is one draft.
type Draft struct {
	ID          int64
	Kind        string // send, forward
	ChatID      int64
	ChatTitle   string
	Text        string
	ReplyTo     int
	FromChatID  int64
	FromTitle   string
	MsgIDs      []int
	Suggested   bool
	CreatedAt   time.Time
	ApprovedAt  *time.Time
	ApprovedBy  string
	digest      string
	SentAt      *time.Time
	SentIDs     []int
	CancelledAt *time.Time
	Error       string
}

// Refused is a draft that cannot be approved, sent or cancelled, and why.
type Refused struct{ Msg string }

func (e *Refused) Error() string { return e.Msg }

func refused(format string, args ...any) error { return &Refused{fmt.Sprintf(format, args...)} }

// Digest is what the owner approves: the draft's kind, chats and content.
func (d *Draft) Digest() string {
	ids, _ := json.Marshal(d.MsgIDs)
	sum := sha256.Sum256([]byte(fmt.Sprintf("%s\x00%d\x00%s\x00%d\x00%d\x00%s", d.Kind, d.ChatID, d.Text,
		d.ReplyTo, d.FromChatID, ids)))
	return hex.EncodeToString(sum[:])
}

// State is new, approved (not sent yet: the send failed), sent, cancelled or expired.
func (d *Draft) State(now time.Time) string {
	switch {
	case d.SentAt != nil:
		return "sent"
	case d.CancelledAt != nil:
		return "cancelled"
	case now.Sub(d.CreatedAt) > DraftLife:
		return "expired"
	case d.ApprovedAt != nil:
		return "approved"
	}
	return "new"
}

// View is the draft as the tools and the web app show it.
func (d *Draft) View(now time.Time) httpx.Object {
	out := httpx.Object{{Key: "id", Value: d.ID}, {Key: "kind", Value: d.Kind}, {Key: "state", Value: d.State(now)},
		{Key: "chat", Value: httpx.Object{{Key: "id", Value: d.ChatID}, {Key: "title", Value: d.ChatTitle}}}}
	if d.Kind == "send" {
		out = append(out, httpx.Field{Key: "text", Value: d.Text})
		if d.ReplyTo > 0 {
			out = append(out, httpx.Field{Key: "reply_to", Value: d.ReplyTo})
		}
	} else {
		out = append(out, httpx.Field{Key: "from", Value: httpx.Object{{Key: "id", Value: d.FromChatID},
			{Key: "title", Value: d.FromTitle}}}, httpx.Field{Key: "msg_ids", Value: d.MsgIDs})
	}
	out = append(out, httpx.Field{Key: "suggested_by_telegram_text", Value: d.Suggested},
		httpx.Field{Key: "created_at", Value: clock.LocalISO(d.CreatedAt)},
		httpx.Field{Key: "expires_at", Value: clock.LocalISO(d.CreatedAt.Add(DraftLife))})
	if d.ApprovedAt != nil {
		out = append(out, httpx.Field{Key: "approved_at", Value: clock.LocalISO(*d.ApprovedAt)},
			httpx.Field{Key: "approved_by", Value: d.ApprovedBy})
	}
	if d.SentAt != nil {
		out = append(out, httpx.Field{Key: "sent_at", Value: clock.LocalISO(*d.SentAt)},
			httpx.Field{Key: "sent_ids", Value: d.SentIDs})
	}
	if d.Error != "" && d.SentAt == nil {
		out = append(out, httpx.Field{Key: "error", Value: d.Error})
	}
	return out
}

const draftColumns = "id, kind, chat_id, chat_title, text, reply_to, from_chat_id, from_title, msg_ids, suggested, " +
	"created_at, approved_at, approved_by, digest, sent_at, sent_ids, cancelled_at, error"

func scanDraft(scan func(...any) error) (*Draft, error) {
	var d Draft
	var replyTo, fromChat sql.NullInt64
	var fromTitle, msgIDs, approvedAt, approvedBy, digest, sentAt, sentIDs, cancelledAt, failure sql.NullString
	var created string
	if err := scan(&d.ID, &d.Kind, &d.ChatID, &d.ChatTitle, &d.Text, &replyTo, &fromChat, &fromTitle, &msgIDs,
		&d.Suggested, &created, &approvedAt, &approvedBy, &digest, &sentAt, &sentIDs, &cancelledAt,
		&failure); err != nil {
		return nil, err
	}
	d.ReplyTo, d.FromChatID, d.FromTitle = int(replyTo.Int64), fromChat.Int64, fromTitle.String
	d.ApprovedBy, d.digest, d.Error = approvedBy.String, digest.String, failure.String
	var err error
	if d.CreatedAt, err = clock.ParseUTC(created); err != nil {
		return nil, err
	}
	at := func(s sql.NullString) *time.Time {
		if !s.Valid {
			return nil
		}
		t, err := clock.ParseUTC(s.String)
		if err != nil {
			return nil
		}
		return &t
	}
	d.ApprovedAt, d.SentAt, d.CancelledAt = at(approvedAt), at(sentAt), at(cancelledAt)
	if msgIDs.Valid {
		_ = json.Unmarshal([]byte(msgIDs.String), &d.MsgIDs)
	}
	if sentIDs.Valid {
		_ = json.Unmarshal([]byte(sentIDs.String), &d.SentIDs)
	}
	return &d, nil
}

// Draft is a draft by id; nil when there is none.
func (c *Control) Draft(id int64) (*Draft, error) {
	d, err := scanDraft(c.Store.DB.QueryRow("select "+draftColumns+" from twin_drafts where id = ?", id).Scan)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	return d, err
}

// Drafts are the drafts of the last two days, the newest first.
func (c *Control) Drafts() ([]*Draft, error) {
	rows, err := c.Store.DB.Query("select "+draftColumns+" from twin_drafts where created_at >= ? order by id desc",
		clock.UTCISO(c.Now().Add(-DeleteLife)))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []*Draft{}
	for rows.Next() {
		d, err := scanDraft(rows.Scan)
		if err != nil {
			return nil, err
		}
		out = append(out, d)
	}
	return out, rows.Err()
}

// Pending is how many drafts wait for the owner.
func (c *Control) Pending() (int, error) {
	var n int
	err := c.Store.DB.QueryRow("select count(*) from twin_drafts where sent_at is null and cancelled_at is null "+
		"and approved_at is null and created_at >= ?", clock.UTCISO(c.Now().Add(-DraftLife))).Scan(&n)
	return n, err
}

// NewDraft keeps a draft made by Claude and tells the owner (OnDraft).
func (c *Control) NewDraft(d Draft) (*Draft, error) {
	d.Text = strings.TrimSpace(d.Text)
	switch d.Kind {
	case "send":
		if d.Text == "" {
			return nil, refused("the text is empty")
		}
		if n := len([]rune(d.Text)); n > TextMax {
			return nil, refused("the text is %d characters: Telegram takes %d", n, TextMax)
		}
	case "forward":
		if len(d.MsgIDs) == 0 || len(d.MsgIDs) > ForwardMax {
			return nil, refused("forward 1 to %d messages", ForwardMax)
		}
	default:
		return nil, fmt.Errorf("unknown draft kind %s", d.Kind)
	}
	d.CreatedAt = c.Now()
	var reply, from, fromTitle, ids any
	if d.ReplyTo > 0 {
		reply = d.ReplyTo
	}
	if d.Kind == "forward" {
		text, _ := json.Marshal(d.MsgIDs)
		from, fromTitle, ids = d.FromChatID, d.FromTitle, string(text)
	}
	result, err := c.Store.DB.Exec("insert into twin_drafts(kind, chat_id, chat_title, text, reply_to, from_chat_id, "+
		"from_title, msg_ids, suggested, created_at) values(?, ?, ?, ?, ?, ?, ?, ?, ?, ?)", d.Kind, d.ChatID,
		d.ChatTitle, d.Text, reply, from, fromTitle, ids, d.Suggested, clock.UTCISO(d.CreatedAt))
	if err != nil {
		return nil, err
	}
	if d.ID, err = result.LastInsertId(); err != nil {
		return nil, err
	}
	if c.OnDraft != nil {
		c.OnDraft(&d)
	}
	return &d, nil
}

// Cancel drops a draft not sent.
func (c *Control) Cancel(id int64) (*Draft, error) {
	d, err := c.Draft(id)
	if err != nil {
		return nil, err
	}
	if d == nil {
		return nil, refused("no draft %d", id)
	}
	if state := d.State(c.Now()); state == "sent" || state == "cancelled" {
		return nil, refused("the draft is %s already", state)
	}
	_, err = c.Store.DB.Exec("update twin_drafts set cancelled_at = ? where id = ?", clock.UTCISO(c.Now()), id)
	if err != nil {
		return nil, err
	}
	return c.Draft(id)
}

// Approve is the owner's approval (by web or bot), which sends the draft at once. The draft stays approved when the
// send fails (a limit, Telegram offline): Claude's tg_send or the owner's button again send it. OnSent journals a
// send.
func (c *Control) Approve(ctx context.Context, id int64, by string) (*Draft, error) {
	d, err := c.Draft(id)
	if err != nil {
		return nil, err
	}
	if d == nil {
		return nil, refused("no draft %d", id)
	}
	switch state := d.State(c.Now()); state {
	case "sent", "cancelled", "expired":
		return d, refused("the draft is %s", state)
	case "new":
		now := c.Now()
		if _, err := c.Store.DB.Exec("update twin_drafts set approved_at = ?, approved_by = ?, digest = ? "+
			"where id = ?", clock.UTCISO(now), by, d.Digest(), id); err != nil {
			return nil, err
		}
		d.ApprovedAt, d.ApprovedBy, d.digest = &now, by, d.Digest()
	}
	if err := c.deliver(ctx, d); err != nil {
		return d, err
	}
	if c.OnSent != nil {
		c.OnSent(d, by)
	}
	return d, nil
}

// SendApproved is Claude's tg_send: a draft the owner approved and that is not sent yet is sent; one sent already
// (by the approval) is given as it is (sent false); anything else is refused.
func (c *Control) SendApproved(ctx context.Context, id int64, kind string) (*Draft, bool, error) {
	d, err := c.Draft(id)
	if err != nil {
		return nil, false, err
	}
	if d == nil || d.Kind != kind {
		return nil, false, refused("no %s draft %d", kind, id)
	}
	switch state := d.State(c.Now()); state {
	case "sent":
		return d, false, nil
	case "new":
		return d, false, refused("the owner has not approved draft %d: they approve it in the web app (Machine → "+
			"Twin's drafts) or under the bot's message, which sends it", id)
	case "approved":
	default:
		return d, false, refused("the draft is %s", state)
	}
	if err := c.deliver(ctx, d); err != nil {
		return d, false, err
	}
	return d, true, nil
}

// deliver sends an approved draft, within the send limit.
func (c *Control) deliver(ctx context.Context, d *Draft) error {
	if d.digest != d.Digest() {
		return refused("the draft changed after it was approved: it is not sent")
	}
	unlock := c.Lock()
	defer unlock()
	// Two presses at once (the bot's and the web app's) send it once: the second finds it sent or cancelled.
	fresh, err := c.Draft(d.ID)
	if err != nil {
		return err
	}
	if state := fresh.State(c.Now()); state != "approved" {
		return refused("the draft is %s", state)
	}
	fail := func(err error) error {
		_, _ = c.Store.DB.Exec("update twin_drafts set error = ? where id = ?", err.Error(), d.ID)
		d.Error = err.Error()
		return err
	}
	if err := c.Check(Send, 1); err != nil {
		return fail(err)
	}
	account, err := c.Account()
	if err != nil {
		return fail(err)
	}
	var ids []int
	if d.Kind == "send" {
		var id int
		id, err = account.Send(ctx, d.ChatID, d.Text, d.ReplyTo)
		ids = []int{id}
	} else {
		ids, err = account.Forward(ctx, d.FromChatID, d.MsgIDs, d.ChatID)
	}
	if err != nil {
		return fail(c.Failed(Send, err))
	}
	if err := c.Use(Send, 1); err != nil {
		return err
	}
	now := c.Now()
	text, _ := json.Marshal(ids)
	if _, err := c.Store.DB.Exec("update twin_drafts set sent_at = ?, sent_ids = ?, error = null where id = ?",
		clock.UTCISO(now), string(text), d.ID); err != nil {
		return err
	}
	d.SentAt, d.SentIDs, d.Error = &now, ids, ""
	return nil
}

// DeleteSent deletes sent messages for everyone: the undo of a send, within 48 hours of it.
func (c *Control) DeleteSent(ctx context.Context, chatID int64, ids []int, sentAt time.Time) error {
	if c.Now().Sub(sentAt) > DeleteLife {
		return refused("the message was sent over 48 hours ago: it is not deleted")
	}
	account, err := c.Account()
	if err != nil {
		return err
	}
	kept := []int{}
	for _, id := range ids {
		if id > 0 {
			kept = append(kept, id)
		}
	}
	if len(kept) == 0 {
		return refused("Telegram gave no id of the message sent: delete it by hand")
	}
	return c.Failed(Send, account.Delete(ctx, chatID, kept))
}

// Notice is how a draft is announced: who gets what, in a few lines.
func (d *Draft) Notice(lang string) string {
	ru := lang == "ru"
	var head, body string
	if d.Kind == "send" {
		head = fmt.Sprintf("Claude wants to send to «%s» from the twin:", d.ChatTitle)
		if ru {
			head = fmt.Sprintf("Claude хочет отправить в «%s» от твинка:", d.ChatTitle)
		}
		body = d.Text
	} else {
		head = fmt.Sprintf("Claude wants to forward %d message(s) of «%s» to «%s» from the twin.", len(d.MsgIDs),
			d.FromTitle, d.ChatTitle)
		if ru {
			head = fmt.Sprintf("Claude хочет переслать %d сообщ. из «%s» в «%s» от твинка.", len(d.MsgIDs),
				d.FromTitle, d.ChatTitle)
		}
	}
	text := head
	if body != "" {
		text += "\n\n" + body
	}
	if d.Suggested {
		if ru {
			text += "\n\n⚠️ Получатель встречался в тексте из Telegram, который Claude читал за последний час."
		} else {
			text += "\n\n⚠️ The recipient was in Telegram text Claude read within the hour."
		}
	}
	return text
}
