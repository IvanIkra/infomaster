package telegram

// The twin's account in Claude's hands (D120): search Telegram, look at a chat before joining, join and leave, read
// any history, send and forward what the owner approved. Only gotd's client does these (account_gotd.go); the
// limits, the drafts and the journal are the caller's (internal/twinctl, the connector's tools).

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/gotd/td/tg"

	"github.com/IvanIkra/infomaster/go/internal/tgid"
)

// Ref is a chat as the owner's Claude names it: a username, a t.me link, an invite link or a marked id. MsgID is the
// message of a link to one (t.me/name/123, t.me/c/123/45).
type Ref struct {
	Username string
	Invite   string // the hash of an invite link
	ID       int64  // marked
	MsgID    int
}

func (r Ref) String() string {
	switch {
	case r.Invite != "":
		return "t.me/+" + r.Invite
	case r.Username != "":
		return "@" + r.Username
	}
	return strconv.FormatInt(r.ID, 10)
}

var (
	usernameRe = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_]{3,31}$`)
	inviteRe   = regexp.MustCompile(`^[A-Za-z0-9_-]{8,64}$`)
)

// ParseRef reads a chat as given: "@name", "name", "t.me/name", "https://t.me/name/123", "t.me/+hash",
// "t.me/joinchat/hash", "t.me/c/123/45" or a marked id ("-1001234567890").
func ParseRef(s string) (Ref, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return Ref{}, errors.New("no chat given")
	}
	if n, err := strconv.ParseInt(s, 10, 64); err == nil {
		if n == 0 {
			return Ref{}, errors.New("0 is no chat")
		}
		return Ref{ID: n}, nil
	}
	if strings.HasPrefix(s, "@") {
		return username(s[1:], 0)
	}
	rest := s
	for _, scheme := range []string{"https://", "http://"} {
		rest = strings.TrimPrefix(rest, scheme)
	}
	rest = strings.TrimPrefix(rest, "www.")
	linked := false
	for _, host := range []string{"t.me/", "telegram.me/", "telegram.dog/"} {
		if strings.HasPrefix(strings.ToLower(rest), host) {
			rest, linked = rest[len(host):], true
			break
		}
	}
	if !linked {
		if strings.Contains(s, "/") || strings.Contains(s, ":") {
			return Ref{}, fmt.Errorf("%q is no Telegram link, username or id", s)
		}
		return username(s, 0)
	}
	if i := strings.IndexAny(rest, "?#"); i >= 0 {
		rest = rest[:i]
	}
	rest = strings.TrimSuffix(rest, "/")
	parts := strings.Split(rest, "/")
	switch {
	case strings.HasPrefix(parts[0], "+"):
		return invite(parts[0][1:])
	case parts[0] == "joinchat" && len(parts) == 2:
		return invite(parts[1])
	case parts[0] == "c" && len(parts) >= 2:
		bare, err := strconv.ParseInt(parts[1], 10, 64)
		if err != nil || bare <= 0 {
			return Ref{}, fmt.Errorf("%q is no private chat link", s)
		}
		ref := Ref{ID: tgid.Marked(tgid.Channel, bare)}
		if len(parts) >= 3 {
			if msg, err := strconv.Atoi(parts[len(parts)-1]); err == nil && msg > 0 {
				ref.MsgID = msg
			}
		}
		return ref, nil
	case parts[0] == "s" && len(parts) >= 2: // the web preview of a public channel
		parts = parts[1:]
	}
	msg := 0
	if len(parts) >= 2 {
		n, err := strconv.Atoi(parts[len(parts)-1])
		if err != nil || n <= 0 {
			return Ref{}, fmt.Errorf("%q is no chat or message link", s)
		}
		msg = n
	}
	return username(parts[0], msg)
}

func username(name string, msg int) (Ref, error) {
	if !usernameRe.MatchString(name) {
		return Ref{}, fmt.Errorf("%q is no username", name)
	}
	return Ref{Username: name, MsgID: msg}, nil
}

func invite(hash string) (Ref, error) {
	if !inviteRe.MatchString(hash) {
		return Ref{}, fmt.Errorf("%q is no invite hash", hash)
	}
	return Ref{Invite: hash}, nil
}

// Peer is a chat, a channel or a person as Telegram gives it.
type Peer struct {
	ID       int64 // marked
	Kind     string
	Title    string
	Username string
	Members  int  // 0: not given
	Member   bool // the twin is in it (a group or a channel)
	Verified bool
	Scam     bool
	Fake     bool
}

// PeerOf is the peer of an entity (*tg.User, *tg.Chat, *tg.Channel and the forbidden ones).
func PeerOf(entity any) Peer {
	p := Peer{ID: EntityID(entity), Kind: ChatKind(entity), Title: ChatTitle(entity)}
	if name := Username(entity); name != nil {
		p.Username = *name
	}
	switch v := entity.(type) {
	case *tg.User:
		p.Verified, p.Scam, p.Fake = v.Verified, v.Scam, v.Fake
	case *tg.Chat:
		p.Members, p.Member = v.ParticipantsCount, !v.Left && !v.Deactivated
	case *tg.Channel:
		if n, ok := v.GetParticipantsCount(); ok {
			p.Members = n
		}
		p.Member, p.Verified, p.Scam, p.Fake = !v.Left, v.Verified, v.Scam, v.Fake
	}
	return p
}

// Info is a chat's card: its about text and its newest pinned message.
type Info struct {
	Peer
	About    string
	PinnedID int
}

// Invite is what an invite link shows without joining. Already is the chat when the twin is in it.
type Invite struct {
	Title         string
	About         string
	Kind          string // group, supergroup, channel
	Members       int
	Public        bool
	RequestNeeded bool // joining sends a request to the admins
	Already       *Peer
}

// Page is one request of a chat's messages, newest first: before OffsetID (0: from the newest), within Since and
// Until (zero: no bound), with Text, only the pinned ones, or only files of a Filter (photo, document).
type Page struct {
	OffsetID int
	Since    time.Time
	Until    time.Time
	Text     string
	Pinned   bool
	Filter   string
	Limit    int // at most 100
}

// Posts are the public posts a search found, and its free quota (channels.searchPosts: a few free full-text searches
// a day, then Stars; the twin never pays).
type Posts struct {
	Msgs     []Msg
	Free     bool      // this query costs nothing
	Remains  int       // free searches left today
	WaitTill time.Time // when a free search comes back, when none is left
}

// ErrJoinRequested: the chat takes members by its admins' approval; the request is sent.
var ErrJoinRequested = errors.New("the chat approves its members: a join request was sent to its admins")

// ErrPaidSearch: no free full-text search is left; the twin never pays Stars.
var ErrPaidSearch = errors.New("no free full-text post search is left today")

// Account is what the twin's client does for Claude, beyond reading its chats (Client).
type Account interface {
	SearchPeers(ctx context.Context, query string, limit int) ([]Peer, error)
	// SearchPosts searches public channels' posts: a "#hashtag" for free, else full text while free searches last
	// (ErrPaidSearch with the quota otherwise).
	SearchPosts(ctx context.Context, query string, limit int) (*Posts, error)
	// Resolve is the chat of a username or an id the twin has met.
	Resolve(ctx context.Context, ref Ref) (Peer, error)
	Info(ctx context.Context, chatID int64) (*Info, error)
	Invite(ctx context.Context, hash string) (*Invite, error)
	// Join joins a public chat or channel, or one by an invite (ErrJoinRequested when admins approve).
	Join(ctx context.Context, ref Ref) (Peer, error)
	Leave(ctx context.Context, chatID int64) error
	Page(ctx context.Context, chatID int64, q Page) ([]Msg, error)
	// Send sends a text, as a reply when replyTo is given, and gives the new message's id.
	Send(ctx context.Context, chatID int64, text string, replyTo int) (int, error)
	// Forward forwards messages and gives the new ids.
	Forward(ctx context.Context, fromChat int64, ids []int, toChat int64) ([]int, error)
	// Delete deletes the twin's own messages for everyone.
	Delete(ctx context.Context, chatID int64, ids []int) error
	// DialogCount is how many chats the account is in (archived ones too).
	DialogCount(ctx context.Context) (int, error)
	Message(ctx context.Context, chatID int64, msgID int) (*Msg, error)
	Download(ctx context.Context, m *tg.Message, path string) (bool, error)
}

// Account is the logged-in client's account; *NotNow when the twin is offline.
func (t *Twin) Account() (Account, error) {
	client := t.current()
	if client == nil || !client.Connected() {
		return nil, &NotNow{Msg: "the twin is not connected to Telegram"}
	}
	account, ok := client.(Account)
	if !ok {
		return nil, errors.New("the twin's client cannot do this")
	}
	return account, nil
}

// List puts a chat the twin just joined among its chats, off (the owner or Claude enables it): true when it is new.
func (t *Twin) List(p Peer) (bool, error) {
	var name *string
	if p.Username != "" {
		name = &p.Username
	}
	return t.inbox.PutChat(p.ID, p.Title, p.Kind, name, 0)
}
