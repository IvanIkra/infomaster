package directory

import (
	"testing"
	"time"

	"github.com/IvanIkra/infomaster/go/internal/processing/subjects"
	"github.com/IvanIkra/infomaster/go/internal/store"
)

func taught(start, end, discipline, kind string, who ...map[string]any) map[string]any {
	l := lesson(start, end, discipline, kind, "R507", 1046, "Покровский б-р, д.11")
	l["lecturer_profiles"] = who
	return l
}

func person(name, email string) map[string]any {
	return map[string]any{"full_name": name, "email": email, "type": "STAFF", "description": "Доцент"}
}

func TestSyncTeachers(t *testing.T) {
	d, fake := newDirectory()
	lecturer, seminarist := person("Testov Ivan", "itestov@example.edu"), person("Probnaya Maria", "mprobnaya@example.edu")
	fake.Answers["GET /v3/ruz/lessons"] = []any{
		taught("2026-10-20T06:30:00Z", "2026-10-20T07:50:00Z", "Алгебра (рус)", "Лекция", lecturer),
		taught("2026-10-20T10:00:00Z", "2026-10-20T11:20:00Z", "Алгебра (рус)", "Семинар", seminarist),
		// the owner is never a teacher, an exam's examiner is none of the course's, an unknown course is skipped
		taught("2026-10-21T10:00:00Z", "2026-10-21T11:20:00Z", "Алгебра (рус)", "Семинар",
			person("Owner", "owner@example.edu")),
		taught("2026-10-22T10:00:00Z", "2026-10-22T11:20:00Z", "Алгебра (рус)", "Экзамен", person("Examiner", "x@example.edu")),
		taught("2026-10-22T12:00:00Z", "2026-10-22T13:20:00Z", "ДИСКРЕТНАЯ математика", "Лекция", seminarist, lecturer),
		taught("2026-10-23T12:00:00Z", "2026-10-23T13:20:00Z", "Неизвестный курс", "Лекция", lecturer),
		// a person without an address is told apart by name
		taught("2026-10-24T12:00:00Z", "2026-10-24T13:20:00Z", "Экономика", "Лекция", map[string]any{"full_name": "No Mail"}),
	}
	st, err := store.Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	dictionary := subjects.New(st, nil)
	for _, name := range []string{"Алгебра", "Дискретная математика", "Экономика"} {
		if err := dictionary.Put(name, name, name[:3], false); err != nil {
			t.Fatal(err)
		}
	}

	changed, err := d.SyncTeachers(ctx, dictionary)
	if err != nil || changed != 3 {
		t.Fatal(changed, err)
	}
	algebra, _ := dictionary.Teachers("Алгебра")
	want := []subjects.Teacher{{Name: "Testov Ivan", Role: subjects.RoleLecture, Email: "itestov@example.edu"},
		{Name: "Probnaya Maria", Role: subjects.RoleSeminar, Email: "mprobnaya@example.edu"}}
	if algebra.Manual || len(algebra.List) != 2 || algebra.List[0] != want[0] || algebra.List[1] != want[1] {
		t.Fatalf("%+v", algebra)
	}
	// two people at one lecture are both lecturers, by name; a class's title matches the dictionary without regard to case
	discrete, _ := dictionary.Teachers("Дискретная математика")
	if len(discrete.List) != 2 || discrete.List[0].Role != subjects.RoleLecture || discrete.List[1].Role != subjects.RoleLecture {
		t.Fatalf("%+v", discrete)
	}
	economics, _ := dictionary.Teachers("Экономика")
	if len(economics.List) != 1 || economics.List[0].Name != "No Mail" || economics.List[0].Email != "" {
		t.Fatalf("%+v", economics)
	}

	// Once a day: a second call asks nothing, and a day later reads again.
	calls := len(fake.Requests("GET /v3/ruz/lessons"))
	if calls != 2 {
		t.Fatal("two windows of two weeks", calls)
	}
	if n, err := d.SyncTeachers(ctx, dictionary); err != nil || n != 0 || len(fake.Requests("GET /v3/ruz/lessons")) != calls {
		t.Fatal("kept for a day", n, err)
	}

	// The owner's list is never overwritten, and a course with no class in the window keeps what it has.
	if err := dictionary.SetTeachers("Алгебра", []subjects.Teacher{{Name: "Own Choice"}}); err != nil {
		t.Fatal(err)
	}
	fake.Answers["GET /v3/ruz/lessons"] = []any{
		taught("2026-10-20T06:30:00Z", "2026-10-20T07:50:00Z", "Алгебра (рус)", "Лекция", seminarist),
	}
	later := d.Now().Add(25 * time.Hour)
	d.Now = func() time.Time { return later }
	if _, err := d.SyncTeachers(ctx, dictionary); err != nil {
		t.Fatal(err)
	}
	algebra, _ = dictionary.Teachers("Алгебра")
	discrete, _ = dictionary.Teachers("Дискретная математика")
	if !algebra.Manual || algebra.List[0].Name != "Own Choice" || len(discrete.List) != 2 {
		t.Fatalf("%+v %+v", algebra, discrete)
	}
}

func TestSyncTeachersFailureWaitsAnHour(t *testing.T) {
	d, fake := newDirectory()
	fake.Answers["GET /v3/ruz/lessons"] = errNoAnswer
	st, err := store.Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	dictionary := subjects.New(st, nil)
	if _, err := d.SyncTeachers(ctx, dictionary); err == nil {
		t.Fatal("the failure is told")
	}
	calls := len(fake.Calls)
	if _, err := d.SyncTeachers(ctx, dictionary); err != nil || len(fake.Calls) != calls {
		t.Fatal("not again at once", err)
	}
	later := d.Now().Add(2 * time.Hour)
	d.Now = func() time.Time { return later }
	if _, err := d.SyncTeachers(ctx, dictionary); err == nil || len(fake.Calls) == calls {
		t.Fatal("again after an hour", err)
	}
}

var errNoAnswer = fakeError("HSE App X is down")

type fakeError string

func (e fakeError) Error() string { return string(e) }
