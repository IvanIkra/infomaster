package directory

// The teachers of the owner's courses (D115), read from the lecturers of their timetable and kept in the course
// dictionary (subjects.Teachers) so they are there without a login and the owner can correct them by hand.

import (
	"context"
	"fmt"
	"log/slog"
	"sort"
	"strings"

	"github.com/IvanIkra/infomaster/go/internal/clock"
	"github.com/IvanIkra/infomaster/go/internal/processing/subjects"
	"github.com/IvanIkra/infomaster/go/internal/pytext"
)

// TeacherWeeks is how far the teachers are looked for each way from today: a course meets once a week, or once in
// two, and a holiday leaves gaps (a course not seen keeps the teachers it has).
const TeacherWeeks = 2

// roleOf is the role a class gives its lecturers: none for an exam, a consultation and the like, which a teacher of
// another course may give.
func roleOf(kind string) (role string, counts bool) {
	switch kind {
	case "Lecture":
		return subjects.RoleLecture, true
	case "Seminar", "Lab":
		return subjects.RoleSeminar, true
	case "Class":
		return "", true
	}
	return "", false
}

// TeachersOf groups the lecturers of the owner's classes by course. course names the dictionary entry of a class's
// title, "" to leave it out. The owner themselves is never a teacher. A teacher who only lectures is a lecturer, one
// who only runs seminars a seminar teacher, one who does both (or whose classes say neither) has no role. Lecturers
// come first, then those with both, then seminar teachers; each by name.
func TeachersOf(lessons []Lesson, owner string, course func(title string) string) map[string][]subjects.Teacher {
	type seen struct {
		teacher      subjects.Teacher
		lecture, sem bool
	}
	byCourse := map[string]map[string]*seen{}
	for _, l := range lessons {
		role, counts := roleOf(l.Type)
		name := course(l.Title)
		if name == "" || !counts {
			continue
		}
		for _, who := range l.Lecturers {
			if who.Name == "" || (owner != "" && strings.EqualFold(who.Email, owner)) {
				continue
			}
			key := strings.ToLower(who.Email)
			if key == "" {
				key = "name:" + pytext.Casefold(who.Name)
			}
			if byCourse[name] == nil {
				byCourse[name] = map[string]*seen{}
			}
			t := byCourse[name][key]
			if t == nil {
				t = &seen{teacher: subjects.Teacher{Name: who.Name, Email: who.Email}}
				byCourse[name][key] = t
			}
			t.lecture = t.lecture || role == subjects.RoleLecture
			t.sem = t.sem || role == subjects.RoleSeminar
		}
	}
	out := map[string][]subjects.Teacher{}
	for name, people := range byCourse {
		type ranked struct {
			rank    int
			teacher subjects.Teacher
		}
		var list []ranked
		for _, t := range people {
			rank := 1
			switch {
			case t.lecture && !t.sem:
				rank, t.teacher.Role = 0, subjects.RoleLecture
			case t.sem && !t.lecture:
				rank, t.teacher.Role = 2, subjects.RoleSeminar
			}
			list = append(list, ranked{rank, t.teacher})
		}
		sort.Slice(list, func(i, j int) bool {
			if list[i].rank != list[j].rank {
				return list[i].rank < list[j].rank
			}
			return list[i].teacher.Name < list[j].teacher.Name
		})
		teachers := make([]subjects.Teacher, 0, len(list))
		for _, r := range list {
			teachers = append(teachers, r.teacher)
		}
		if len(teachers) > subjects.MaxTeachers {
			teachers = teachers[:subjects.MaxTeachers]
		}
		out[name] = teachers
	}
	return out
}

// SyncTeachers reads the owner's timetable of two weeks back and ahead and puts the lecturers of each course into the
// dictionary entry the class's title names (by its name, or without regard to case). It reads at most once a day (an
// hour after a failed read) and leaves alone a course whose list the owner set, a title the dictionary has no entry
// for, and a course with no class in the window. It tells how many entries changed.
func (d *Directory) SyncTeachers(ctx context.Context, dictionary *subjects.Subjects) (int, error) {
	now := d.Now()
	due, err := dictionary.TeachersDue(now)
	if err != nil || !due {
		return 0, err
	}
	changed, err := d.syncTeachers(ctx, dictionary)
	if IsNoLogin(err) {
		return 0, err // nothing was asked: the next poll after a login reads
	}
	if tried := dictionary.TeachersTried(now, err == nil); tried != nil {
		slog.Error("keeping the time of the teachers' read failed", "error", tried)
	}
	if err == nil && changed > 0 {
		slog.Info(fmt.Sprintf("teachers: %d course(s) updated from the timetable", changed))
	}
	return changed, err
}

func (d *Directory) syncTeachers(ctx context.Context, dictionary *subjects.Subjects) (int, error) {
	email, err := d.Me(ctx)
	if err != nil {
		return 0, err
	}
	first := d.Now().In(clock.TZ).AddDate(0, 0, -7*TeacherWeeks)
	var lessons []Lesson
	for i := range 2 {
		got, err := d.Lessons(ctx, "person", email, first.AddDate(0, 0, i*MaxDays), MaxDays)
		if err != nil {
			return 0, err
		}
		lessons = append(lessons, got...)
	}
	all, err := dictionary.All()
	if err != nil {
		return 0, err
	}
	byFold := map[string]string{}
	for _, n := range all {
		byFold[pytext.Casefold(n.Name)] = n.Name
	}
	return dictionary.ApplyTeachers(TeachersOf(lessons, email, func(title string) string {
		return byFold[pytext.Casefold(subjects.Clean(title))]
	}))
}
