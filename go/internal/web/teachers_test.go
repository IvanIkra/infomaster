package web

import (
	"testing"

	"github.com/IvanIkra/infomaster/go/internal/processing/subjects"
)

// D115: a course's lens lists its teachers; the owner's list hides the fill from HSE App X.
func TestCourseTeachers(t *testing.T) {
	h := screens(t)
	if got := list(h.read("/course?key=DM")["teachers"]); len(got) != 0 {
		t.Fatal("none yet", got)
	}
	lecturer := subjects.Teacher{Name: "Ivan Testov", Role: "lecture", Email: "itestov@example.edu"}
	if _, err := h.sch.Subjects.ApplyTeachers(map[string][]subjects.Teacher{"Discrete Mathematics": {lecturer}}); err != nil {
		t.Fatal(err)
	}
	got := list(h.read("/course?key=DM")["teachers"])
	if len(got) != 1 || obj(got[0])["name"] != "Ivan Testov" || obj(got[0])["email"] != "itestov@example.edu" ||
		obj(got[0])["role"] != "lecture" {
		t.Fatal(got)
	}
	if got := list(h.read("/course?key=Alg")["teachers"]); len(got) != 0 {
		t.Fatal("another course has none", got)
	}
	if err := h.sch.Subjects.SetTeachers("Discrete Mathematics", []subjects.Teacher{{Name: "Own Choice"}}); err != nil {
		t.Fatal(err)
	}
	got = list(h.read("/course?key=DM")["teachers"])
	if len(got) != 1 || obj(got[0])["name"] != "Own Choice" || obj(got[0])["email"] != nil {
		t.Fatal(got)
	}
}
