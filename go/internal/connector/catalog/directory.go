package catalog

// HSE App X's search, timetables and free rooms (D93, D94): read through the directory when asked, never stored.

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/IvanIkra/infomaster/go/internal/actions"
	"github.com/IvanIkra/infomaster/go/internal/clock"
	"github.com/IvanIkra/infomaster/go/internal/collectors/hseapp"
	"github.com/IvanIkra/infomaster/go/internal/connector/tools"
	"github.com/IvanIkra/infomaster/go/internal/directory"
	"github.com/IvanIkra/infomaster/go/internal/httpx"
)

// directoryError is a failure of HSE App X as the tool's refusal; anything else stays an error.
func directoryError(err error) error {
	var refused *directory.Refused
	var status *hseapp.HTTPError
	switch {
	case errors.Is(err, hseapp.ErrNoLogin):
		return refuse("HSE App X needs a login: the owner logs in from the web app, «Machine → HSE App X»")
	case errors.As(err, &refused):
		return refuse("%s", refused.Text)
	case errors.As(err, &status):
		return refuse("HSE App X answered HTTP %d: try again later", status.Status)
	}
	return err
}

func (c *Catalog) searchPeople(_ *tools.Context, args map[string]any) (tools.Output, error) {
	query := strings.TrimSpace(str(args, "query"))
	if len([]rune(query)) < directory.MinQuery {
		return tools.Output{}, refuse("query: at least %d characters", directory.MinQuery)
	}
	found, err := c.A.Directory.Search(context.TODO(), query)
	if err != nil {
		return tools.Output{}, directoryError(err)
	}
	return tools.Result(httpx.Object{{Key: "query", Value: found.Query}, {Key: "people", Value: found.People},
		{Key: "groups", Value: found.Groups}, {Key: "rooms", Value: found.Rooms}}), nil
}

func (c *Catalog) getHseTimetable(_ *tools.Context, args map[string]any) (tools.Output, error) {
	start := c.today()
	if truthy(args, "start") {
		day, err := actions.FromISODate(str(args, "start"))
		if err != nil {
			return tools.Output{}, refuse("start: a date, YYYY-MM-DD")
		}
		start = time.Date(day.Year(), day.Month(), day.Day(), 0, 0, 0, 0, clock.TZ)
	}
	days := int64(7)
	if n, ok := integer(args, "days"); ok {
		days = n
	}
	kind, id := str(args, "kind"), str(args, "id")
	lessons, err := c.A.Directory.Lessons(context.TODO(), kind, id, start, int(days))
	if err != nil {
		return tools.Output{}, directoryError(err)
	}
	return tools.Result(httpx.Object{{Key: "kind", Value: kind}, {Key: "id", Value: id},
		{Key: "start", Value: start.Format(clock.DateLayout)}, {Key: "days", Value: days},
		{Key: "classes", Value: lessons}}), nil
}

func (c *Catalog) findFreeRooms(_ *tools.Context, args map[string]any) (tools.Output, error) {
	ctx := context.TODO()
	d := c.A.Directory
	buildings, err := d.Buildings(ctx)
	if err != nil {
		return tools.Output{}, directoryError(err)
	}
	var building *directory.Building
	if truthy(args, "building") {
		if building = directory.FindBuilding(str(args, "building"), buildings); building == nil {
			names := []string{}
			for _, b := range buildings {
				names = append(names, fmt.Sprintf("%s (%s)", b.Name, b.Cluster))
			}
			return tools.Output{}, refuse("no such building; there are: %s", strings.Join(names, "; "))
		}
	} else {
		around, err := d.Where(ctx)
		if err != nil {
			return tools.Output{}, directoryError(err)
		}
		for i := range buildings {
			if buildings[i].ID == around.Building {
				building = &buildings[i]
			}
		}
		if building == nil {
			building = &directory.Building{ID: around.Building}
		}
	}
	now := c.Conn.Now().In(clock.TZ).Truncate(time.Minute)
	from, to := now, now.Add(time.Hour)
	for _, field := range []struct {
		name string
		to   *time.Time
	}{{"start", &from}, {"end", &to}} {
		if !truthy(args, field.name) {
			continue
		}
		if *field.to, err = time.ParseInLocation("2006-01-02T15:04", str(args, field.name), clock.TZ); err != nil {
			return tools.Output{}, refuse("%s: Moscow local time, YYYY-MM-DDTHH:MM", field.name)
		}
	}
	if truthy(args, "start") && !truthy(args, "end") {
		to = from.Add(time.Hour)
	}
	seats, _ := integer(args, "seats")
	facilities := []string{}
	if list, ok := args["facilities"].([]any); ok {
		for _, f := range list {
			facilities = append(facilities, fmt.Sprint(f))
		}
	}
	rooms, err := d.FreeRooms(ctx, directory.Wanted{Building: building.ID, From: from, To: to, Seats: seats,
		Facilities: facilities})
	if err != nil {
		return tools.Output{}, directoryError(err)
	}
	return tools.Result(httpx.Object{{Key: "building", Value: building},
		{Key: "start", Value: from.Format("2006-01-02T15:04")}, {Key: "end", Value: to.Format("2006-01-02T15:04")},
		{Key: "rooms", Value: rooms}}), nil
}
