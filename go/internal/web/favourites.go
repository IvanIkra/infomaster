package web

// The search's favourites (D100): people, groups and rooms the owner starred, kept by infomaster (not HSE App X's,
// which stars people only; those are brought over once). A star or its removal goes into the connector's journal
// with its undo, as the other changes of the web app do.

import (
	"context"
	"log"
	"net/http"
	"strings"

	"github.com/IvanIkra/infomaster/go/internal/clock"
	"github.com/IvanIkra/infomaster/go/internal/connector/tools"
	"github.com/IvanIkra/infomaster/go/internal/directory"
	"github.com/IvanIkra/infomaster/go/internal/httpx"
	"github.com/IvanIkra/infomaster/go/internal/store"
)

// FavouritesSchema is the table of the favourites.
const FavouritesSchema = `
create table if not exists web_favourites (  -- the search's favourites (D100)
    kind text not null,         -- person, group, room
    id text not null,           -- a person's email, a group's or a room's RUZ id
    title text not null,
    subtitle text not null default '',
    photo text not null default '',  -- a person's photo link (directory.PhotoPrefix)
    at text not null,           -- local time it was starred
    primary key (kind, id)
);
`

// FavouritesImported marks HSE App X's favourites as brought over: it is done once.
const FavouritesImported = "web.favourites_imported"

// MaxFavourites is how many favourites there may be.
const MaxFavourites = 100

// Favourite is one starred person, group or room.
type Favourite struct {
	Kind     string `json:"kind"`
	ID       string `json:"id"`
	Title    string `json:"title"`
	Subtitle string `json:"subtitle"`
	Photo    string `json:"photo,omitempty"`
}

// Favourites keeps the stars.
type Favourites struct{ Store *store.Store }

// NewFavourites makes the table.
func NewFavourites(s *store.Store) (*Favourites, error) {
	if _, err := s.DB.Exec(FavouritesSchema); err != nil {
		return nil, err
	}
	return &Favourites{Store: s}, nil
}

// List is the favourites, the latest starred first.
func (f *Favourites) List() ([]Favourite, error) {
	rows, err := f.Store.DB.Query("select kind, id, title, subtitle, photo from web_favourites order by at desc, rowid desc")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	list := []Favourite{}
	for rows.Next() {
		var v Favourite
		if err := rows.Scan(&v.Kind, &v.ID, &v.Title, &v.Subtitle, &v.Photo); err != nil {
			return nil, err
		}
		list = append(list, v)
	}
	return list, rows.Err()
}

// Put stars one (again: its title and photo are updated); false when there are MaxFavourites already.
func (f *Favourites) Put(v Favourite) (bool, error) {
	var count int
	if err := f.Store.DB.QueryRow("select count(*) from web_favourites where not (kind = ? and id = ?)", v.Kind,
		v.ID).Scan(&count); err != nil {
		return false, err
	}
	if count >= MaxFavourites {
		return false, nil
	}
	_, err := f.Store.DB.Exec("insert into web_favourites(kind, id, title, subtitle, photo, at) values(?, ?, ?, ?, ?, ?) "+
		"on conflict(kind, id) do update set title = excluded.title, subtitle = excluded.subtitle, "+
		"photo = excluded.photo", v.Kind, v.ID, v.Title, v.Subtitle, v.Photo, clock.LocalISO(clock.NowUTC()))
	return err == nil, err
}

// Remove takes a star away.
func (f *Favourites) Remove(kind, id string) error {
	_, err := f.Store.DB.Exec("delete from web_favourites where kind = ? and id = ?", kind, id)
	return err
}

// importOnce brings HSE App X's favourites over the first time it can read them; a failure (no login yet) is
// tried again next time.
func (f *Favourites) importOnce(ctx context.Context, d Directory) {
	var done bool
	if found, err := f.Store.GetJSON(FavouritesImported, &done); err != nil || found {
		return
	}
	hits, err := d.AppFavourites(ctx)
	if err != nil {
		log.Printf("the search's favourites: HSE App X's are not brought over yet: %v", err)
		return
	}
	for _, h := range hits {
		if _, err := f.Put(Favourite{Kind: "person", ID: h.ID, Title: h.Title, Subtitle: h.Subtitle,
			Photo: h.Photo}); err != nil {
			log.Printf("the search's favourites: %v", err)
			return
		}
	}
	if err := f.Store.PutJSON(FavouritesImported, true); err != nil {
		log.Printf("the search's favourites: %v", err)
	}
}

func favouriteOf(args map[string]any) (Favourite, error) {
	get := func(name string) string { value, _ := args[name].(string); return strings.TrimFunc(value, isSpace) }
	v := Favourite{Kind: get("kind"), ID: get("id"), Title: get("title"), Subtitle: get("subtitle"),
		Photo: get("photo")}
	if v.Kind != "person" && v.Kind != "group" && v.Kind != "room" {
		return v, httpx.BadRequest("kind: person, group or room")
	}
	if v.ID == "" || v.Title == "" || len(v.ID) > 200 || len(v.Title) > 200 || len(v.Subtitle) > 300 {
		return v, httpx.BadRequest("id and title expected")
	}
	if v.Photo != "" && !strings.HasPrefix(v.Photo, directory.PhotoPrefix) {
		v.Photo = ""
	}
	return v, nil
}

func (v Favourite) arguments(on bool) map[string]any {
	return map[string]any{"on": on, "kind": v.Kind, "id": v.ID, "title": v.Title, "subtitle": v.Subtitle,
		"photo": v.Photo}
}

// star puts or takes away a star: the undo op and the route share it.
func (f *Favourites) star(v Favourite, on bool) (bool, error) {
	if on {
		return f.Put(v)
	}
	return true, f.Remove(v.Kind, v.ID)
}

// findFavourites is the favourites, HSE App X's brought over the first time.
func findFavourites(c *call) error {
	if c.app.Favourites == nil {
		return unavailable()
	}
	if c.app.Parts.Directory != nil {
		c.app.Favourites.importOnce(c.ctx(), c.app.Parts.Directory)
	}
	list, err := c.app.Favourites.List()
	if err != nil {
		return err
	}
	return c.json(httpx.Object{{Key: "favourites", Value: list}})
}

// starFavourite is {on, kind, id, title, subtitle?, photo?}: a star put or taken away, journaled with its undo.
func starFavourite(c *call) error {
	if c.app.Favourites == nil {
		return unavailable()
	}
	body, err := c.body()
	if err != nil {
		return err
	}
	on, _ := body["on"].(bool)
	v, err := favouriteOf(body)
	if err != nil {
		return err
	}
	connector, err := c.connector()
	if err != nil {
		return err
	}
	put, err := c.app.Favourites.star(v, on)
	if err != nil {
		return err
	}
	if !put {
		fail(c.w, http.StatusBadRequest, c.say("There are 100 favourites already", "В избранном уже 100"))
		return nil
	}
	summary := "Starred " + v.Title
	if !on {
		summary = "Unstarred " + v.Title
	}
	undo := []tools.Step{{Tool: "_star", Arguments: v.arguments(!on)}}
	id, err := connector.Journal("star", v.arguments(on), summary, undo, "", "web")
	if err != nil {
		return err
	}
	return c.json(httpx.Object{{Key: "change", Value: httpx.Object{{Key: "id", Value: id},
		{Key: "summary", Value: summary}, {Key: "undo", Value: true}, {Key: "note", Value: ""}}}})
}

// findTeachers are those who give the owner's classes, with their courses.
func findTeachers(c *call) error {
	d, err := c.directory()
	if err != nil {
		return err
	}
	teachers, err := d.Teachers(c.ctx())
	if err != nil {
		return c.lookupError(err)
	}
	return c.json(httpx.Object{{Key: "teachers", Value: teachers}})
}

// findPhoto is ?u=<a photo link of HSE App X>: the picture, through the server (the CSP keeps other hosts out).
func findPhoto(c *call) error {
	d, err := c.directory()
	if err != nil {
		return err
	}
	link, _ := c.query("u")
	photo, err := d.Photo(c.ctx(), link)
	if err != nil {
		return c.lookupError(err)
	}
	h := c.w.Header()
	h.Set("Content-Type", photo.Type)
	h.Set("Cache-Control", "private, max-age=86400")
	h.Set("X-Content-Type-Options", "nosniff")
	c.w.WriteHeader(http.StatusOK)
	_, err = c.w.Write(photo.Data)
	return err
}
