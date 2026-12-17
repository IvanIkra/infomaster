package app

// The drafts of the twin (D120): Claude drafts a message or a forward; the owner hears of it by Web Push and from the
// bot, with Send and Cancel under the bot's message; the web app's Machine → Twin's drafts does the same. A send by
// the owner's approval is journaled with its undo (deleted for everyone within 48 hours).

import (
	"context"
	"log/slog"
	"strconv"
	"strings"

	"github.com/IvanIkra/infomaster/go/internal/connector/catalog"
	"github.com/IvanIkra/infomaster/go/internal/i18n"
	"github.com/IvanIkra/infomaster/go/internal/outputs/bot"
	"github.com/IvanIkra/infomaster/go/internal/twinctl"
)

const choicePrefix = "twin:"

func (s *Service) wireDrafts() {
	if s.TwinControl == nil {
		return
	}
	s.TwinControl.OnDraft = s.announceDraft
	s.TwinControl.OnSent = s.journalSent
	if s.Bot != nil {
		s.Bot.OnChoice = s.draftChoice
	}
}

func (s *Service) announceDraft(d *twinctl.Draft) {
	lang := s.language()
	text := d.Notice(lang)
	if s.Notifier != nil {
		s.Notifier.Draft(text, d.ID)
	}
	if s.Bot == nil {
		return
	}
	id := strconv.FormatInt(d.ID, 10)
	choices := []bot.Choice{{Text: i18n.Tr(lang, "Send", "Отправить"), Data: choicePrefix + "send:" + id},
		{Text: i18n.Tr(lang, "Cancel", "Отмена"), Data: choicePrefix + "cancel:" + id}}
	s.Bot.Spawn(func(ctx context.Context) error {
		if _, err := s.Bot.Ask(ctx, text, choices); err != nil {
			slog.Info("the bot did not tell of a draft", "draft", d.ID, "err", err)
		}
		return nil
	})
}

func (s *Service) journalSent(d *twinctl.Draft, by string) {
	if s.Connector == nil || d.SentAt == nil {
		return
	}
	tool := "tg_send"
	if d.Kind == "forward" {
		tool = "tg_forward"
	}
	if _, err := s.Connector.Journal(tool, map[string]any{"draft_id": d.ID}, catalog.SentSummary(d),
		catalog.SentUndo(d), "", by); err != nil {
		slog.Error("a sent draft not journaled", "draft", d.ID, "err", err)
	}
}

// draftChoice is the owner's press under the bot's message: the press's notice and the message's new text.
func (s *Service) draftChoice(ctx context.Context, data string) (string, string) {
	lang := s.language()
	rest, ok := strings.CutPrefix(data, choicePrefix)
	if !ok {
		return i18n.Tr(lang, "Unknown button.", "Неизвестная кнопка."), ""
	}
	action, number, _ := strings.Cut(rest, ":")
	id, err := strconv.ParseInt(number, 10, 64)
	if err != nil {
		return i18n.Tr(lang, "Unknown button.", "Неизвестная кнопка."), ""
	}
	var d *twinctl.Draft
	switch action {
	case "send":
		d, err = s.TwinControl.Approve(ctx, id, "bot")
	case "cancel":
		d, err = s.TwinControl.Cancel(id)
	default:
		return i18n.Tr(lang, "Unknown button.", "Неизвестная кнопка."), ""
	}
	if err != nil {
		notice := i18n.Tr(lang, "Not done: ", "Не сделано: ") + err.Error()
		if d == nil {
			return notice, ""
		}
		if state := d.State(s.TwinControl.Now()); state == "new" || state == "approved" {
			return notice, "" // the send failed: the buttons stay, the owner can try again
		}
		return notice, d.Notice(lang) + "\n\n" + notice
	}
	if action == "cancel" {
		return i18n.Tr(lang, "Cancelled", "Отменено"), d.Notice(lang) + "\n\n" +
			i18n.Tr(lang, "✖ Cancelled.", "✖ Отменено.")
	}
	return i18n.Tr(lang, "Sent", "Отправлено"), d.Notice(lang) + "\n\n" +
		i18n.Tr(lang, "✔ Sent. Undo within 48 hours in Machine → Journal.",
			"✔ Отправлено. Отменить можно 48 часов в «Машина → Журнал».")
}
