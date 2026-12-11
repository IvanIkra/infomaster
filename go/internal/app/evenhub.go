package app

import (
	"context"
	"errors"

	"github.com/IvanIkra/infomaster/go/internal/connector/changes"
	"github.com/IvanIkra/infomaster/go/internal/connector/tools"
	"github.com/IvanIkra/infomaster/go/internal/outputs/evenhub"
)

// glassesDone is «Done» on the Even Hub plugin's screen (D106), as the web app's «Done» is: the work is marked handed
// in (D113), an own deadline too. It is the connector's tool, journaled `via` glasses, so the web app undoes it.
func (s *Service) glassesDone(ctx context.Context, uid, _ string) error {
	if s.Connector == nil {
		return errors.New("evenhub: no connector")
	}
	_, _, err := s.Connector.Act(ctx, "mark_handed_in", map[string]any{"uid": uid}, changes.ViaGlasses)
	if text, refused := tools.Refusal(err); refused {
		return &evenhub.Refusal{Text: text}
	}
	return err
}
