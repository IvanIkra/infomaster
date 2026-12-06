package app

import (
	"context"
	"errors"

	"github.com/IvanIkra/infomaster/go/internal/connector/changes"
	"github.com/IvanIkra/infomaster/go/internal/connector/tools"
	"github.com/IvanIkra/infomaster/go/internal/outputs/evenhub"
)

// glassesDone is «Done» on the Even Hub plugin's screen (D106), as the web app's «Done» is: an own deadline deleted,
// a source's one hidden as handed in. It is the connector's tool, journaled `via` glasses, so the web app undoes it.
func (s *Service) glassesDone(ctx context.Context, uid, source string) error {
	if s.Connector == nil {
		return errors.New("evenhub: no connector")
	}
	tool, arguments := "hide_deadline", map[string]any{"uid": uid, "reason": "done"}
	if source == "ha" {
		tool, arguments = "delete_deadline", map[string]any{"uid": uid}
	}
	_, _, err := s.Connector.Act(ctx, tool, arguments, changes.ViaGlasses)
	if text, refused := tools.Refusal(err); refused {
		return &evenhub.Refusal{Text: text}
	}
	return err
}
