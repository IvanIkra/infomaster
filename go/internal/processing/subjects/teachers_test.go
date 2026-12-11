package subjects

import (
	"testing"
	"time"
)

// D115: the teachers of a course.
func TestTeachers(t *testing.T) {
	s, _ := setup(t)
	noErr(s.Put("Алгебра", "Algebra", "Alg", false))
	noErr(s.Put("Algebra", "Algebra", "Alg", false))
	noErr(s.Put("Матан", "Calculus", "Calc", false))
	lecturer := Teacher{Name: "Ivan Testov", Role: RoleLecture, Email: "itestov@example.edu"}
	seminar := Teacher{Name: "Maria Probnaya", Role: RoleSeminar, Email: "mprobnaya@example.edu"}

	// The fill writes the entries it knows and skips the others; the same list again changes nothing.
	changed := must(s.ApplyTeachers(map[string][]Teacher{"Алгебра": {lecturer, seminar}, "Нет такого": {lecturer}}))
	if changed != 1 || must(s.Teachers("Алгебра")).Manual || len(must(s.Teachers("Алгебра")).List) != 2 {
		t.Fatal("filled", changed)
	}
	if again := must(s.ApplyTeachers(map[string][]Teacher{"Алгебра": {lecturer, seminar}})); again != 0 {
		t.Fatal("the same list is no change", again)
	}

	// A list by hand wins over the fill, and over the fill of another name of the course.
	noErr(s.SetTeachers("Алгебра", []Teacher{{Name: "Own Choice"}}))
	if must(s.ApplyTeachers(map[string][]Teacher{"Алгебра": {lecturer}})) != 0 ||
		must(s.Teachers("Алгебра")).List[0].Name != "Own Choice" || !must(s.Teachers("Алгебра")).Manual {
		t.Fatal("manual wins")
	}
	must(s.ApplyTeachers(map[string][]Teacher{"Algebra": {lecturer, seminar}}))
	got := must(s.OfCourse([]string{"Алгебра", "Algebra"}))
	if len(got) != 1 || got[0].Name != "Own Choice" {
		t.Fatal("the course shows the owner's list only", got)
	}

	// [] gives the course back to the fill; then both names' lists are shown, each person once.
	noErr(s.SetTeachers("Алгебра", nil))
	must(s.ApplyTeachers(map[string][]Teacher{"Алгебра": {lecturer}}))
	got = must(s.OfCourse([]string{"Алгебра", "Algebra"}))
	if len(got) != 2 || got[0] != lecturer || got[1] != seminar {
		t.Fatal("each person once", got)
	}
	if err := s.SetTeachers("Нет такого", []Teacher{lecturer}); err == nil {
		t.Fatal("no entry, no teachers")
	}

	// A restore brings back the list as it was; a step of an older journal (nil) keeps the current one.
	noErr(s.SetTeachers("Матан", []Teacher{seminar}))
	noErr(s.Restore("Матан", "Calculus", "Calc", true, nil))
	if l := must(s.Teachers("Матан")); !l.Manual || len(l.List) != 1 {
		t.Fatal("kept", l)
	}
	noErr(s.Restore("Матан", "Calculus", "Calc", false, &TeacherList{List: []Teacher{}}))
	if l := must(s.Teachers("Матан")); l.Manual || len(l.List) != 0 {
		t.Fatal("restored", l)
	}
}

func TestParseTeachers(t *testing.T) {
	got, err := ParseTeachers([]any{map[string]any{"name": "  Ivan   Testov ", "role": "Lecture"}})
	if err != nil || len(got) != 1 || got[0] != (Teacher{Name: "Ivan Testov", Role: RoleLecture}) {
		t.Fatal(got, err)
	}
	for _, bad := range []any{"x", []any{"x"}, []any{map[string]any{"name": ""}},
		[]any{map[string]any{"name": "X", "role": "boss"}}, []any{map[string]any{"name": "X", "email": "a b"}},
		make([]any, MaxTeachers+1)} {
		if _, err := ParseTeachers(bad); err == nil {
			t.Fatal("accepted", bad)
		}
	}
}

func TestTeachersDue(t *testing.T) {
	s, _ := setup(t)
	at := time.Date(2026, 12, 11, 12, 0, 0, 0, time.UTC)
	if !must(s.TeachersDue(at)) {
		t.Fatal("never read: due")
	}
	noErr(s.TeachersTried(at, true))
	if must(s.TeachersDue(at.Add(23*time.Hour))) || !must(s.TeachersDue(at.Add(25*time.Hour))) {
		t.Fatal("a day")
	}
	noErr(s.TeachersTried(at, false))
	if must(s.TeachersDue(at.Add(30*time.Minute))) || !must(s.TeachersDue(at.Add(61*time.Minute))) {
		t.Fatal("an hour after a failure")
	}
}
