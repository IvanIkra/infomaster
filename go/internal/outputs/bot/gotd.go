package bot

import (
	"context"
	"crypto/rand"
	"encoding/binary"
	"log/slog"

	"github.com/gotd/td/telegram/bot"
	"github.com/gotd/td/telegram/message/markup"
	"github.com/gotd/td/tg"

	"github.com/IvanIkra/infomaster/go/internal/collectors/telegram"
	"github.com/IvanIkra/infomaster/go/internal/config"
)

// The gotd side of the bot: nothing in it runs in the tests.

type gotdBot struct {
	b        *bot.Bot
	username string
}

// ConnectGotd logs the bot in from TG_BOT_TOKEN, keeping its session in sessionPath, and passes the private messages
// to handle. The update state is in memory, as Telethon's was.
func ConnectGotd(ctx context.Context, env config.Env, sessionPath string,
	handle func(context.Context, Event), press func(context.Context, Press)) (API, error) {
	d := tg.NewUpdateDispatcher()
	b, err := bot.New(int(env.APIID), env.APIHash, env.BotToken, bot.Options{Client: telegram.Options(sessionPath),
		Handler: d})
	if err != nil {
		return nil, err
	}
	d.OnNewMessage(func(ctx context.Context, e tg.Entities, u *tg.UpdateNewMessage) error {
		if event, ok := PrivateEvent(u.Message, e); ok {
			handle(ctx, event)
		}
		return nil
	})
	d.OnBotCallbackQuery(func(ctx context.Context, _ tg.Entities, u *tg.UpdateBotCallbackQuery) error {
		if press != nil {
			press(ctx, Press{QueryID: u.QueryID, UserID: u.UserID, MsgID: u.MsgID, Data: string(u.Data)})
		}
		return nil
	})
	if err := b.Start(ctx); err != nil {
		return nil, err
	}
	return &gotdBot{b: b, username: ownName(ctx, b)}, nil
}

// ownName is the bot's @name: from the user the login gave, else asked of Telegram, since a session restored from
// the file may give a user without it (the plugin's sign-in link was "bot not running" so, D108).
func ownName(ctx context.Context, b *bot.Bot) string {
	if name := nameOf(b.Self()); name != "" {
		return name
	}
	users, err := b.API().UsersGetUsers(ctx, []tg.InputUserClass{&tg.InputUserSelf{}})
	if err != nil {
		slog.Info("the bot's own name not read", "err", err)
		return ""
	}
	for _, u := range users {
		if user, ok := u.(*tg.User); ok {
			if name := nameOf(user); name != "" {
				return name
			}
		}
	}
	slog.Info("the bot has no name of its own")
	return ""
}

// nameOf is a user's username, or its first active one of several (Fragment's collectible names).
func nameOf(u *tg.User) string {
	if u == nil {
		return ""
	}
	if u.Username != "" {
		return u.Username
	}
	for _, name := range u.Usernames {
		if name.Active {
			return name.Username
		}
	}
	return ""
}

func (g *gotdBot) inputUser(ctx context.Context, userID int64) (tg.InputPeerClass, tg.InputUserClass) {
	if u, err := g.b.Peers().ResolveUserID(ctx, userID); err == nil {
		if input, ok := u.InputPeer().(*tg.InputPeerUser); ok {
			return input, &tg.InputUser{UserID: input.UserID, AccessHash: input.AccessHash}
		}
	}
	// A bot may name a user by the id alone, as Telethon does.
	return &tg.InputPeerUser{UserID: userID}, &tg.InputUser{UserID: userID}
}

func randomID() int64 {
	var buf [8]byte
	_, _ = rand.Read(buf[:])
	return int64(binary.LittleEndian.Uint64(buf[:]))
}

func (g *gotdBot) Send(ctx context.Context, userID int64, text string, options SendOptions) error {
	peer, _ := g.inputUser(ctx, userID)
	request := &tg.MessagesSendMessageRequest{Peer: peer, Message: text, RandomID: randomID(),
		Silent: options.Silent, NoWebpage: options.NoPreview}
	if options.Button != nil {
		request.ReplyMarkup = markup.InlineRow(markup.URL(options.Button.Text, options.Button.URL))
	}
	_, err := g.b.API().MessagesSendMessage(ctx, request)
	return err
}

var _ Asker = (*gotdBot)(nil)

func (g *gotdBot) Ask(ctx context.Context, userID int64, text string, choices []Choice) (int, error) {
	peer, _ := g.inputUser(ctx, userID)
	buttons := []tg.KeyboardInlineButton{}
	for _, c := range choices {
		buttons = append(buttons, markup.Callback(c.Text, []byte(c.Data)))
	}
	r := randomID()
	result, err := g.b.API().MessagesSendMessage(ctx, &tg.MessagesSendMessageRequest{Peer: peer, Message: text,
		RandomID: r, NoWebpage: true, ReplyMarkup: markup.InlineRow(buttons...)})
	if err != nil {
		return 0, err
	}
	switch v := result.(type) {
	case *tg.UpdateShortSentMessage:
		return v.ID, nil
	case *tg.Updates:
		for _, u := range v.Updates {
			if sent, ok := u.(*tg.UpdateMessageID); ok && sent.RandomID == r {
				return sent.ID, nil
			}
		}
	}
	return 0, nil
}

func (g *gotdBot) Edit(ctx context.Context, userID int64, msgID int, text string) error {
	peer, _ := g.inputUser(ctx, userID)
	_, err := g.b.API().MessagesEditMessage(ctx, &tg.MessagesEditMessageRequest{Peer: peer, ID: msgID,
		Message: text, NoWebpage: true})
	return err
}

func (g *gotdBot) Answer(ctx context.Context, queryID int64, text string) error {
	_, err := g.b.API().MessagesSetBotCallbackAnswer(ctx, &tg.MessagesSetBotCallbackAnswerRequest{QueryID: queryID,
		Message: text})
	return err
}

func (g *gotdBot) ResetMenu(ctx context.Context, userID int64) error {
	var user tg.InputUserClass = &tg.InputUserEmpty{}
	if userID != 0 {
		_, user = g.inputUser(ctx, userID)
	}
	_, err := g.b.API().BotsSetBotMenuButton(ctx, &tg.BotsSetBotMenuButtonRequest{UserID: user,
		Button: &tg.BotMenuButtonDefault{}})
	return err
}

func (g *gotdBot) ResetCommands(ctx context.Context) error {
	_, err := g.b.API().BotsResetBotCommands(ctx, &tg.BotsResetBotCommandsRequest{
		Scope: &tg.BotCommandScopeDefault{}, LangCode: ""})
	return err
}

func (g *gotdBot) Download(ctx context.Context, m *tg.Message, path string) (bool, error) {
	return telegram.DownloadMedia(ctx, g.b.Client(), m, path)
}

func (g *gotdBot) Username() string { return g.username }

func (g *gotdBot) Done() <-chan struct{} { return g.b.Done() }

func (g *gotdBot) Close() error { return g.b.Close() }

// PrivateEvent is a new message of a private chat with the bot (Telethon's is_private); false for anything else.
func PrivateEvent(message tg.MessageClass, entities tg.Entities) (Event, bool) {
	m, ok := message.(*tg.Message)
	if !ok {
		return Event{}, false
	}
	if _, private := m.PeerID.(*tg.PeerUser); !private {
		return Event{}, false
	}
	var sender int64
	if id := telegram.SenderID(m); id != nil {
		sender = *id
	}
	return Event{SenderID: sender, ChatID: telegram.PeerID(m.PeerID), Message: m, Entities: entities}, true
}
