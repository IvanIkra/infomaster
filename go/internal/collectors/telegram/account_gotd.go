package telegram

// gotd's side of Account (D120). Nothing here runs in the tests.

import (
	"context"
	"crypto/rand"
	"encoding/binary"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/gotd/td/telegram/peers"
	"github.com/gotd/td/tg"
	"github.com/gotd/td/tgerr"

	"github.com/IvanIkra/infomaster/go/internal/tgid"
)

var _ Account = (*gotdClient)(nil)

func (c *gotdClient) entities(users []tg.UserClass, chats []tg.ChatClass) tg.Entities {
	e := tg.EntitiesFrom(users, chats)
	c.apply(context.Background(), e)
	return e
}

func (c *gotdClient) SearchPeers(ctx context.Context, query string, limit int) ([]Peer, error) {
	found, err := c.u.API().ContactsSearch(ctx, &tg.ContactsSearchRequest{Q: query, Limit: limit})
	if err != nil {
		return nil, err
	}
	e := c.entities(found.Users, found.Chats)
	out := []Peer{}
	seen := map[int64]bool{}
	for _, p := range append(append([]tg.PeerClass{}, found.MyResults...), found.Results...) {
		id := PeerID(p)
		if seen[id] {
			continue
		}
		seen[id] = true
		if entity := Lookup(e, id); entity != nil {
			out = append(out, PeerOf(entity))
		}
	}
	// Telegram gives up to limit of the twin's own chats and up to limit of the others.
	return out[:min(len(out), limit)], nil
}

func (c *gotdClient) SearchPosts(ctx context.Context, query string, limit int) (*Posts, error) {
	query = strings.TrimSpace(query)
	req := &tg.ChannelsSearchPostsRequest{OffsetPeer: &tg.InputPeerEmpty{}, Limit: limit}
	out := &Posts{Free: true}
	if tag, ok := strings.CutPrefix(query, "#"); ok && !strings.ContainsAny(tag, " \t\n") && tag != "" {
		req.SetHashtag(tag) // hashtags are free
	} else {
		flood, err := c.u.API().ChannelsCheckSearchPostsFlood(ctx, &tg.ChannelsCheckSearchPostsFloodRequest{
			Query: query})
		if err != nil {
			return nil, err
		}
		out.Free, out.Remains = flood.QueryIsFree, flood.Remains
		if wait, ok := flood.GetWaitTill(); ok {
			out.WaitTill = Date(wait)
		}
		if !flood.QueryIsFree && flood.Remains <= 0 {
			return out, ErrPaidSearch
		}
		req.SetQuery(query) // never AllowPaidStars: the twin does not pay
	}
	result, err := c.u.API().ChannelsSearchPosts(ctx, req)
	if err != nil {
		return nil, err
	}
	messages, e := unpack(result)
	c.apply(ctx, e)
	for _, message := range messages {
		if m, ok := message.(*tg.Message); ok {
			out.Msgs = append(out.Msgs, Msg{Message: m, Entities: e})
		}
	}
	return out, nil
}

func (c *gotdClient) resolve(ctx context.Context, ref Ref) (peers.Peer, error) {
	switch {
	case ref.Username != "":
		return c.u.Peers().ResolveDomain(ctx, ref.Username)
	case ref.ID != 0:
		p, err := c.peer(ctx, ref.ID)
		if err != nil {
			return nil, fmt.Errorf("the twin has not met %d: give its username or link (%w)", ref.ID, err)
		}
		return p, nil
	}
	return nil, errors.New("an invite link names no chat before joining")
}

func peerOf(p peers.Peer) Peer {
	switch v := p.(type) {
	case peers.User:
		return PeerOf(v.Raw())
	case peers.Chat:
		return PeerOf(v.Raw())
	case peers.Channel:
		return PeerOf(v.Raw())
	}
	return Peer{ID: int64(p.TDLibPeerID()), Title: p.VisibleName()}
}

func (c *gotdClient) Resolve(ctx context.Context, ref Ref) (Peer, error) {
	p, err := c.resolve(ctx, ref)
	if err != nil {
		return Peer{}, err
	}
	return peerOf(p), nil
}

func (c *gotdClient) Info(ctx context.Context, chatID int64) (*Info, error) {
	p, err := c.peer(ctx, chatID)
	if err != nil {
		return nil, err
	}
	info := &Info{Peer: peerOf(p)}
	switch v := p.(type) {
	case peers.Channel:
		full, err := v.FullRaw(ctx)
		if err != nil {
			return nil, err
		}
		info.About, info.PinnedID = full.About, full.PinnedMsgID
		if n, ok := full.GetParticipantsCount(); ok {
			info.Members = n
		}
	case peers.Chat:
		full, err := v.FullRaw(ctx)
		if err != nil {
			return nil, err
		}
		info.About, info.PinnedID = full.About, full.PinnedMsgID
	case peers.User:
		full, err := v.FullRaw(ctx)
		if err != nil {
			return nil, err
		}
		info.About, info.PinnedID = full.About, full.PinnedMsgID
	}
	return info, nil
}

func (c *gotdClient) Invite(ctx context.Context, hash string) (*Invite, error) {
	result, err := c.u.API().MessagesCheckChatInvite(ctx, hash)
	if err != nil {
		return nil, err
	}
	switch v := result.(type) {
	case *tg.ChatInviteAlready:
		e := c.entities(nil, []tg.ChatClass{v.Chat})
		p := PeerOf(Lookup(e, chatClassID(v.Chat)))
		return &Invite{Title: p.Title, Kind: p.Kind, Members: p.Members, Already: &p}, nil
	case *tg.ChatInvitePeek:
		e := c.entities(nil, []tg.ChatClass{v.Chat})
		p := PeerOf(Lookup(e, chatClassID(v.Chat)))
		return &Invite{Title: p.Title, Kind: p.Kind, Members: p.Members}, nil
	case *tg.ChatInvite:
		kind := "group"
		switch {
		case v.Broadcast:
			kind = "channel"
		case v.Megagroup || v.Channel:
			kind = "supergroup"
		}
		if v.SubscriptionFormID != 0 {
			return nil, errors.New("the chat is paid by subscription: the twin does not pay")
		}
		return &Invite{Title: v.Title, About: v.About, Kind: kind, Members: v.ParticipantsCount, Public: v.Public,
			RequestNeeded: v.RequestNeeded}, nil
	}
	return nil, fmt.Errorf("unexpected answer %T", result)
}

func chatClassID(chat tg.ChatClass) int64 {
	switch v := chat.(type) {
	case *tg.Channel:
		return tgid.Marked(tgid.Channel, v.ID)
	case *tg.ChannelForbidden:
		return tgid.Marked(tgid.Channel, v.ID)
	}
	return tgid.Marked(tgid.Chat, chat.GetID())
}

func joinError(err error) error {
	if tgerr.Is(err, "INVITE_REQUEST_SENT") {
		return ErrJoinRequested
	}
	if tgerr.Is(err, "CHANNELS_TOO_MUCH") {
		return errors.New("the account is in too many chats and channels (Telegram's limit): leave some first")
	}
	return err
}

func (c *gotdClient) Join(ctx context.Context, ref Ref) (Peer, error) {
	if ref.Invite != "" {
		invite, err := c.Invite(ctx, ref.Invite)
		if err != nil {
			return Peer{}, err
		}
		if invite.Already != nil {
			return *invite.Already, nil
		}
		p, err := c.u.Peers().ImportInvite(ctx, ref.Invite)
		if err != nil {
			return Peer{}, joinError(err)
		}
		return peerOf(p), nil
	}
	p, err := c.resolve(ctx, ref)
	if err != nil {
		return Peer{}, err
	}
	channel, ok := p.(peers.Channel)
	if !ok {
		return Peer{}, fmt.Errorf("%s is no public group or channel to join", ref)
	}
	if err := channel.Join(ctx); err != nil && !tgerr.Is(err, "USER_ALREADY_PARTICIPANT") {
		return Peer{}, joinError(err)
	}
	joined := peerOf(channel)
	joined.Member = true
	return joined, nil
}

func (c *gotdClient) Leave(ctx context.Context, chatID int64) error {
	p, err := c.peer(ctx, chatID)
	if err != nil {
		return err
	}
	switch v := p.(type) {
	case peers.Channel:
		return v.Leave(ctx)
	case peers.Chat:
		return v.Leave(ctx)
	}
	return fmt.Errorf("%d is a person, not a chat to leave", chatID)
}

func unix(t time.Time) int {
	if t.IsZero() {
		return 0
	}
	return int(t.Unix())
}

func (c *gotdClient) Page(ctx context.Context, chatID int64, q Page) ([]Msg, error) {
	p, err := c.peer(ctx, chatID)
	if err != nil {
		return nil, err
	}
	limit := min(max(q.Limit, 1), 100)
	var filter tg.MessagesFilterClass
	switch {
	case q.Pinned:
		filter = &tg.InputMessagesFilterPinned{}
	case q.Filter == "photo":
		filter = &tg.InputMessagesFilterPhotos{}
	case q.Filter == "document":
		filter = &tg.InputMessagesFilterDocument{}
	}
	var result tg.MessagesMessagesClass
	if filter == nil && q.Text == "" {
		req := &tg.MessagesGetHistoryRequest{Peer: p.InputPeer(), OffsetID: q.OffsetID, Limit: limit}
		if q.OffsetID == 0 && !q.Until.IsZero() {
			req.OffsetDate = unix(q.Until)
		}
		result, err = c.u.API().MessagesGetHistory(ctx, req)
	} else {
		if filter == nil {
			filter = &tg.InputMessagesFilterEmpty{}
		}
		// No MinDate: with it Telegram left out the oldest match of the range (a test on 17.12.2026 lost one file
		// of two, and the only one of a day); the caller stops at the first message older than Since instead.
		result, err = c.u.API().MessagesSearch(ctx, &tg.MessagesSearchRequest{Peer: p.InputPeer(), Q: q.Text,
			Filter: filter, MaxDate: unix(q.Until), OffsetID: q.OffsetID, Limit: limit})
	}
	if err != nil {
		return nil, err
	}
	messages, e := unpack(result)
	c.apply(ctx, e)
	out := []Msg{}
	for _, message := range messages {
		m, ok := message.(*tg.Message)
		if !ok {
			continue
		}
		if !q.Until.IsZero() && Date(m.Date).After(q.Until) {
			continue
		}
		out = append(out, Msg{Message: m, Entities: e})
	}
	return out, nil
}

func randomID() int64 {
	var b [8]byte
	if _, err := rand.Read(b[:]); err != nil {
		panic(err)
	}
	return int64(binary.LittleEndian.Uint64(b[:]))
}

// sentIDs are the new messages' ids of the random ids, in their order; 0 where the answer does not give one.
func sentIDs(result tg.UpdatesClass, randomIDs []int64) []int {
	out := make([]int, len(randomIDs))
	var updates []tg.UpdateClass
	switch v := result.(type) {
	case *tg.UpdateShortSentMessage:
		if len(out) == 1 {
			out[0] = v.ID
		}
		return out
	case *tg.Updates:
		updates = v.Updates
	case *tg.UpdatesCombined:
		updates = v.Updates
	}
	for _, u := range updates {
		if sent, ok := u.(*tg.UpdateMessageID); ok {
			for i, r := range randomIDs {
				if r == sent.RandomID {
					out[i] = sent.ID
				}
			}
		}
	}
	return out
}

func (c *gotdClient) Send(ctx context.Context, chatID int64, text string, replyTo int) (int, error) {
	p, err := c.peer(ctx, chatID)
	if err != nil {
		return 0, err
	}
	r := randomID()
	req := &tg.MessagesSendMessageRequest{Peer: p.InputPeer(), Message: text, RandomID: r}
	if replyTo > 0 {
		req.SetReplyTo(&tg.InputReplyToMessage{ReplyToMsgID: replyTo})
	}
	result, err := c.u.API().MessagesSendMessage(ctx, req)
	if err != nil {
		return 0, err
	}
	return sentIDs(result, []int64{r})[0], nil
}

func (c *gotdClient) Forward(ctx context.Context, fromChat int64, ids []int, toChat int64) ([]int, error) {
	from, err := c.peer(ctx, fromChat)
	if err != nil {
		return nil, err
	}
	to, err := c.peer(ctx, toChat)
	if err != nil {
		return nil, err
	}
	randoms := make([]int64, len(ids))
	for i := range randoms {
		randoms[i] = randomID()
	}
	result, err := c.u.API().MessagesForwardMessages(ctx, &tg.MessagesForwardMessagesRequest{
		FromPeer: from.InputPeer(), ID: ids, RandomID: randoms, ToPeer: to.InputPeer()})
	if err != nil {
		return nil, err
	}
	return sentIDs(result, randoms), nil
}

func (c *gotdClient) Delete(ctx context.Context, chatID int64, ids []int) error {
	if kind, bare := tgid.Resolve(chatID); kind == tgid.Channel {
		channel, err := c.u.Peers().ResolveChannelID(ctx, bare)
		if err != nil {
			return err
		}
		_, err = c.u.API().ChannelsDeleteMessages(ctx, &tg.ChannelsDeleteMessagesRequest{
			Channel: channel.InputChannel(), ID: ids})
		return err
	}
	_, err := c.u.API().MessagesDeleteMessages(ctx, &tg.MessagesDeleteMessagesRequest{Revoke: true, ID: ids})
	return err
}

func (c *gotdClient) DialogCount(ctx context.Context) (int, error) {
	total := 0
	for _, folder := range []int{0, 1} { // the main list and the archive
		req := &tg.MessagesGetDialogsRequest{OffsetPeer: &tg.InputPeerEmpty{}, Limit: 1}
		req.SetFolderID(folder)
		result, err := c.u.API().MessagesGetDialogs(ctx, req)
		if err != nil {
			return 0, err
		}
		switch v := result.(type) {
		case *tg.MessagesDialogsSlice:
			total += v.Count
		case *tg.MessagesDialogs:
			total += len(v.Dialogs)
		}
	}
	return total, nil
}
