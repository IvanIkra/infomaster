package web

// Machine → Twin's drafts (D120): what Claude would send by the twin, with Send and Cancel; what Claude did with the
// account in the last hour and day; and the limits, which only the owner changes here.

import (
	"errors"
	"net/http"

	"github.com/IvanIkra/infomaster/go/internal/httpx"
	"github.com/IvanIkra/infomaster/go/internal/twinctl"
)

func (w *WebApp) draftRoutes() []route {
	return []route{
		{"GET", "/drafts", false, drafts},
		{"POST", "/drafts/{id}/{action}", false, draftAction},
		{"PATCH", "/twin-limits", false, twinLimits},
	}
}

func draftsScreen(c *call) (httpx.Object, error) {
	ctl := c.app.Parts.Control
	if ctl == nil {
		return nil, unavailable()
	}
	list, err := ctl.Drafts()
	if err != nil {
		return nil, err
	}
	now := ctl.Now()
	views := []httpx.Object{}
	for _, d := range list {
		views = append(views, d.View(now))
	}
	status, err := ctl.Status()
	if err != nil {
		return nil, err
	}
	limits, err := ctl.Limits()
	if err != nil {
		return nil, err
	}
	fields := []httpx.Object{}
	for _, f := range limits.Fields() {
		fields = append(fields, httpx.Object{{Key: "name", Value: f.Name}, {Key: "value", Value: f.Value},
			{Key: "max", Value: f.Max}})
	}
	return httpx.Object{{Key: "drafts", Value: views}, {Key: "status", Value: status},
		{Key: "limits", Value: fields}}, nil
}

func drafts(c *call) error {
	screen, err := draftsScreen(c)
	if err != nil {
		return err
	}
	return c.json(screen)
}

func draftAction(c *call) error {
	ctl := c.app.Parts.Control
	if ctl == nil {
		return unavailable()
	}
	id, err := c.id("id")
	if err != nil {
		return err
	}
	switch c.r.PathValue("action") {
	case "send":
		_, err = ctl.Approve(c.ctx(), id, "web")
	case "cancel":
		_, err = ctl.Cancel(id)
	default:
		return httpx.Fail(http.StatusNotFound, "no such action")
	}
	var refused *twinctl.Refused
	var limited *twinctl.Limited
	if errors.As(err, &refused) || errors.As(err, &limited) {
		return httpx.BadRequest(err.Error())
	}
	if err != nil {
		return httpx.BadRequest(err.Error()) // Telegram's refusal or an offline twin: the owner reads it
	}
	return drafts(c)
}

func twinLimits(c *call) error {
	ctl := c.app.Parts.Control
	if ctl == nil {
		return unavailable()
	}
	body, err := c.body()
	if err != nil {
		return err
	}
	limits, err := ctl.Limits()
	if err != nil {
		return err
	}
	for name, value := range body {
		n, ok := value.(int64)
		if !ok {
			return httpx.BadRequest(name + " is a whole number")
		}
		if limits, err = limits.With(name, int(n)); err != nil {
			return httpx.BadRequest(err.Error())
		}
	}
	if err := ctl.SetLimits(limits); err != nil {
		return err
	}
	return drafts(c)
}
