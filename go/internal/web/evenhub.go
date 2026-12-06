package web

// What the Even Hub plugin's sections read (stage 21.5, D106): the grades of the courses' lenses and the live news,
// as the web app has them, in the plugin's plain shapes (outputs/evenhub).

import (
	"encoding/json"

	"github.com/IvanIkra/infomaster/go/internal/httpx"
	"github.com/IvanIkra/infomaster/go/internal/outputs/evenhub"
)

// GlassesGrades are the courses' grades, the lenses' order (the soonest class first); a course without a graded or
// pending work is left out by the plugin's side.
func (d *Data) GlassesGrades() ([]evenhub.Course, error) {
	out := []evenhub.Course{}
	if d.Grades == nil {
		return out, nil
	}
	courses, err := d.Courses()
	if err != nil {
		return nil, err
	}
	for _, c := range courses {
		names, err := d.names(c.Key)
		if err != nil {
			return nil, err
		}
		view, err := d.courseGrades(c.Key, names)
		if err != nil {
			return nil, err
		}
		course, err := glassesCourse(c.Title, view)
		if err != nil {
			return nil, err
		}
		out = append(out, course)
	}
	return out, nil
}

// glassesCourse is a lens's grades read back in the few fields the glasses show.
func glassesCourse(title string, view httpx.Object) (evenhub.Course, error) {
	course := evenhub.Course{Title: title}
	raw, err := json.Marshal(view)
	if err != nil {
		return course, err
	}
	var read struct {
		Now *struct {
			Value json.RawMessage `json:"value"` // a formula's value: a number, else text or a bool
		} `json:"now"`
		Works []struct {
			Label   string   `json:"label"`
			Value   *float64 `json:"value"`
			Pending bool     `json:"pending"`
			New     bool     `json:"new"`
		} `json:"works"`
	}
	if err := json.Unmarshal(raw, &read); err != nil {
		return course, err
	}
	if read.Now != nil {
		var v float64
		if json.Unmarshal(read.Now.Value, &v) == nil {
			course.Now = &v
		}
	}
	for _, w := range read.Works {
		course.Works = append(course.Works, evenhub.Work{Label: w.Label, Value: w.Value, Pending: w.Pending, New: w.New})
	}
	return course, nil
}

// GlassesNews is the live news in rank order, each with its chat's title.
func (d *Data) GlassesNews() ([]evenhub.News, error) {
	out := []evenhub.News{}
	if d.News == nil {
		return out, nil
	}
	live, err := d.News.Live(d.Schedule.Now(), d.ttl())
	if err != nil {
		return nil, err
	}
	for _, item := range live {
		n := evenhub.News{ID: item.ID, Source: item.Source, PostedAt: item.PostedAt, Short: item.Short, Full: item.Full}
		if item.Source != "mail" {
			chat, err := d.Schedule.Inbox.Chat(item.ChatID)
			if err != nil {
				return nil, err
			}
			if chat != nil {
				n.Chat = chat.Title
			}
		}
		out = append(out, n)
	}
	return out, nil
}
