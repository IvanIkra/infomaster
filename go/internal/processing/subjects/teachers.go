package subjects

// The teachers of a course (D115): a list kept in the course's dictionary row. The timetable of HSE App X fills it
// (directory.SyncTeachers, at most once a day); a list set by hand is `teachers_manual`, and the fill never touches
// it, as Haiku never touches a manual entry (D3).

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/IvanIkra/infomaster/go/internal/i18n"
	"github.com/IvanIkra/infomaster/go/internal/pytext"
)

const (
	// RoleLecture and RoleSeminar are the roles a teacher has in a course; "" for none known.
	RoleLecture = "lecture"
	RoleSeminar = "seminar"
	// MaxTeachers is the longest list of a course.
	MaxTeachers = 12
	// TeacherChars is the longest name or address of a teacher.
	TeacherChars = 200
	// TeachersEvery is how often the timetable is read for the teachers; a failed read is tried again after
	// TeachersRetry.
	TeachersEvery = 24 * time.Hour
	TeachersRetry = time.Hour

	teachersSyncKey = "teachers_sync"
)

// Teacher is one who teaches a course.
type Teacher struct {
	Name  string `json:"name"`
	Role  string `json:"role,omitempty"`  // lecture, seminar; "" when not known
	Email string `json:"email,omitempty"` // the person's id in HSE App X: it opens their card; "" when not known
}

// TeacherList is the teachers of a dictionary entry.
type TeacherList struct {
	List   []Teacher `json:"list"`
	Manual bool      `json:"manual"` // set by the owner: the fill from the timetable leaves it alone
}

func teachersError(en, ru string) error { return &Error{i18n.P(en, ru)} }

// ParseTeachers reads a list of teachers from a JSON value (an array of {name, role, email}) or a []Teacher: names
// and addresses trimmed, a role of the two known or none.
func ParseTeachers(raw any) ([]Teacher, error) {
	var items []any
	switch v := raw.(type) {
	case nil:
	case []Teacher:
		for _, t := range v {
			items = append(items, map[string]any{"name": t.Name, "role": t.Role, "email": t.Email})
		}
	case []any:
		items = v
	case []map[string]any:
		for _, m := range v {
			items = append(items, m)
		}
	default:
		return nil, teachersError("teachers: a list of {name, role, email}", "преподаватели: список {name, role, email}")
	}
	if len(items) > MaxTeachers {
		return nil, teachersError(fmt.Sprintf("teachers: at most %d", MaxTeachers),
			fmt.Sprintf("преподавателей не больше %d", MaxTeachers))
	}
	out := []Teacher{}
	for _, item := range items {
		m, ok := item.(map[string]any)
		if !ok {
			return nil, teachersError("a teacher is {name, role, email}", "преподаватель задаётся как {name, role, email}")
		}
		str := func(key string) string { s, _ := m[key].(string); return strings.TrimSpace(s) }
		t := Teacher{Name: strings.Join(pytext.Split(str("name")), " "), Role: pytext.Casefold(str("role")),
			Email: str("email")}
		if t.Name == "" || pytext.Len(t.Name) > TeacherChars {
			return nil, teachersError(fmt.Sprintf("a teacher's name: 1 to %d characters", TeacherChars),
				fmt.Sprintf("имя преподавателя: от 1 до %d символов", TeacherChars))
		}
		if t.Role != "" && t.Role != RoleLecture && t.Role != RoleSeminar {
			return nil, teachersError("a teacher's role: lecture or seminar", "роль преподавателя: lecture или seminar")
		}
		if pytext.Len(t.Email) > TeacherChars || strings.ContainsAny(t.Email, " \t\r\n/?#") {
			return nil, teachersError("a teacher's email: an address without spaces",
				"почта преподавателя: адрес без пробелов")
		}
		out = append(out, t)
	}
	return out, nil
}

func decodeTeachers(text string) []Teacher {
	list := []Teacher{}
	if err := json.Unmarshal([]byte(text), &list); err != nil || list == nil {
		return []Teacher{}
	}
	return list
}

func encodeTeachers(list []Teacher) string {
	if list == nil {
		list = []Teacher{}
	}
	text, _ := json.Marshal(list) // strings only: it always encodes
	return string(text)
}

// Teachers are the teachers of an entry (the name is cleaned first); an empty list for no entry.
func (s *Subjects) Teachers(name string) (TeacherList, error) {
	var text string
	var manual bool
	err := s.db.QueryRow("select teachers, teachers_manual from subjects where name = ?", Clean(name)).
		Scan(&text, &manual)
	if errors.Is(err, sql.ErrNoRows) {
		return TeacherList{List: []Teacher{}}, nil
	}
	if err != nil {
		return TeacherList{}, err
	}
	return TeacherList{List: decodeTeachers(text), Manual: manual}, nil
}

// AllTeachers are the teachers of every entry that has some, by name; an entry of a manual list too.
func (s *Subjects) AllTeachers() (map[string]TeacherList, error) {
	rows, err := s.db.Query("select name, teachers, teachers_manual from subjects " +
		"where teachers_manual or teachers != '[]'")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]TeacherList{}
	for rows.Next() {
		var name, text string
		var manual bool
		if err := rows.Scan(&name, &text, &manual); err != nil {
			return nil, err
		}
		out[name] = TeacherList{List: decodeTeachers(text), Manual: manual}
	}
	return out, rows.Err()
}

// OfCourse are the teachers of a course by all the names it goes by: the lists set by hand when any name has one,
// else every name's list from the timetable; each person once (by address, or by name without one).
func (s *Subjects) OfCourse(names []string) ([]Teacher, error) {
	var manual, auto []Teacher
	haveManual := false
	for _, name := range slices.Sorted(slices.Values(names)) {
		got, err := s.Teachers(name)
		if err != nil {
			return nil, err
		}
		if got.Manual {
			haveManual = true
			manual = append(manual, got.List...)
		} else {
			auto = append(auto, got.List...)
		}
	}
	list := auto
	if haveManual {
		list = manual
	}
	seen := map[string]bool{}
	out := []Teacher{}
	for _, t := range list {
		key := t.Email
		if key == "" {
			key = "name:" + pytext.Casefold(t.Name)
		}
		if !seen[key] {
			seen[key] = true
			out = append(out, t)
		}
	}
	return out, nil
}

// SetTeachers replaces the teachers of an entry by hand: a list becomes the owner's. An empty list gives the entry
// back to the fill from the timetable, which runs at the next poll.
func (s *Subjects) SetTeachers(name string, list []Teacher) error {
	manual := len(list) > 0
	result, err := s.db.Exec("update subjects set teachers = ?, teachers_manual = ? where name = ?",
		encodeTeachers(list), manual, Clean(name))
	if err != nil {
		return err
	}
	if n, _ := result.RowsAffected(); n == 0 {
		return teachersError("no such course in the dictionary: add it first",
			"такого курса нет в словаре: сначала добавьте его")
	}
	if !manual {
		_, err = s.db.Exec("delete from kv where key = ?", teachersSyncKey)
	}
	return err
}

// ApplyTeachers puts the timetable's teachers into the entries of those names (cleaned). An entry whose list is the
// owner's, or that the dictionary has not, is left alone, and so is one that already has this list. It tells how
// many entries changed.
func (s *Subjects) ApplyTeachers(byName map[string][]Teacher) (int, error) {
	changed := 0
	err := inTx(s.db, func(q Querier) error {
		for name, list := range byName {
			text := encodeTeachers(list)
			result, err := q.Exec("update subjects set teachers = ? where name = ? and not teachers_manual "+
				"and teachers != ?", text, Clean(name), text)
			if err != nil {
				return err
			}
			n, _ := result.RowsAffected()
			changed += int(n)
		}
		return nil
	})
	return changed, err
}

type teachersSync struct {
	At string `json:"at"`
	OK bool   `json:"ok"`
}

// TeachersDue tells whether the timetable should be read for the teachers now: never read, a day since the last
// read, or an hour since a failed one.
func (s *Subjects) TeachersDue(now time.Time) (bool, error) {
	var text string
	err := s.db.QueryRow("select value from kv where key = ?", teachersSyncKey).Scan(&text)
	if errors.Is(err, sql.ErrNoRows) {
		return true, nil
	}
	if err != nil {
		return false, err
	}
	var last teachersSync
	if json.Unmarshal([]byte(text), &last) != nil {
		return true, nil
	}
	at, err := time.Parse(time.RFC3339, last.At)
	if err != nil {
		return true, nil
	}
	wait := TeachersEvery
	if !last.OK {
		wait = TeachersRetry
	}
	return !now.Before(at.Add(wait)), nil
}

// TeachersTried records a read of the timetable for the teachers, and whether it went through.
func (s *Subjects) TeachersTried(now time.Time, ok bool) error {
	text, _ := json.Marshal(teachersSync{At: now.UTC().Format(time.RFC3339), OK: ok})
	_, err := s.db.Exec("insert into kv(key, value) values(?, ?) on conflict(key) do update set value = excluded.value",
		teachersSyncKey, string(text))
	return err
}
