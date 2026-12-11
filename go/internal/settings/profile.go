package settings

import (
	"strings"

	"github.com/IvanIkra/infomaster/go/internal/pytext"
)

// The study profile (D116): which group the owner is in and, per course, the variant they were given and the problems
// their group solves. `about_me` stays free text for the batches; the profile is the structured part that Claude reads
// when it helps with a homework (get_cheatsheet, a sheet's before_solving) and the batches read besides it.
const (
	ProfileGroupChars    = 40
	ProfileCourseChars   = 100
	ProfileVariantChars  = 200
	ProfileProblemsChars = 300
	ProfileCourses       = 40
)

// CourseProfile is what the owner has of one course: the variant of their homework (a number, a letter, a topic) and
// the problems their group solves (free text, "1-4, 7").
type CourseProfile struct {
	Course   string `json:"course"`
	Variant  string `json:"variant"`
	Problems string `json:"problems"`
}

// StudyProfile is the owner's group and subgroup and their courses' variants.
type StudyProfile struct {
	Group    string          `json:"group"`
	Subgroup string          `json:"subgroup"`
	Courses  []CourseProfile `json:"courses"`
}

// Empty reports whether the profile says nothing.
func (p StudyProfile) Empty() bool {
	return p.Group == "" && p.Subgroup == "" && len(p.Courses) == 0
}

// Course is the entry of a course, nil for none; same tells two names of one course.
func (p StudyProfile) Course(name string, same func(a, b string) bool) *CourseProfile {
	for i := range p.Courses {
		if same(p.Courses[i].Course, name) {
			return &p.Courses[i]
		}
	}
	return nil
}

// Lines are the profile as the batches' prompt has it: one line for the group, one per course.
func (p StudyProfile) Lines() []string {
	var lines []string
	var who []string
	if p.Group != "" {
		who = append(who, "group "+p.Group)
	}
	if p.Subgroup != "" {
		who = append(who, "subgroup "+p.Subgroup)
	}
	if len(who) > 0 {
		lines = append(lines, strings.Join(who, ", "))
	}
	for _, c := range p.Courses {
		var parts []string
		if c.Variant != "" {
			parts = append(parts, "variant "+c.Variant)
		}
		if c.Problems != "" {
			parts = append(parts, "the group solves problems "+c.Problems)
		}
		lines = append(lines, c.Course+": "+strings.Join(parts, "; "))
	}
	return lines
}

// studyProfile: {group, subgroup, courses: [{course, variant, problems}]}, every part optional. A course is named once
// (its name compared without case); an entry with neither a variant nor problems is dropped.
func studyProfile(value any) (StudyProfile, error) {
	shape := NewError("expected {group, subgroup, courses: [{course, variant, problems}]}")
	var group, subgroup string
	var items []map[string]any
	switch v := value.(type) {
	case StudyProfile:
		group, subgroup = v.Group, v.Subgroup
		for _, c := range v.Courses {
			items = append(items, map[string]any{"course": c.Course, "variant": c.Variant, "problems": c.Problems})
		}
	case map[string]any:
		for key := range v {
			if key != "group" && key != "subgroup" && key != "courses" {
				return StudyProfile{}, shape
			}
		}
		var okGroup, okSubgroup bool
		group, okGroup = optionalString(v, "group")
		subgroup, okSubgroup = optionalString(v, "subgroup")
		if !okGroup || !okSubgroup {
			return StudyProfile{}, shape
		}
		if raw, has := v["courses"]; has && raw != nil {
			list, ok := raw.([]any)
			if !ok {
				return StudyProfile{}, shape
			}
			for _, entry := range list {
				item, ok := entry.(map[string]any)
				if !ok {
					return StudyProfile{}, shape
				}
				items = append(items, item)
			}
		}
	default:
		return StudyProfile{}, shape
	}
	profile := StudyProfile{Group: squeeze(group), Subgroup: squeeze(subgroup), Courses: []CourseProfile{}}
	if pytext.Len(profile.Group) > ProfileGroupChars || pytext.Len(profile.Subgroup) > ProfileGroupChars {
		return StudyProfile{}, errorf("a group and a subgroup have at most %d characters", ProfileGroupChars)
	}
	seen := map[string]bool{}
	for _, item := range items {
		for key := range item {
			if key != "course" && key != "variant" && key != "problems" {
				return StudyProfile{}, shape
			}
		}
		course, okCourse := optionalString(item, "course")
		variant, okVariant := optionalString(item, "variant")
		problems, okProblems := optionalString(item, "problems")
		if !okCourse || !okVariant || !okProblems {
			return StudyProfile{}, shape
		}
		course, variant, problems = squeeze(course), squeeze(variant), squeeze(problems)
		if course == "" {
			return StudyProfile{}, NewError("every course of the profile needs its name")
		}
		if pytext.Len(course) > ProfileCourseChars || pytext.Len(variant) > ProfileVariantChars ||
			pytext.Len(problems) > ProfileProblemsChars {
			return StudyProfile{}, errorf("a course's name has at most %d characters, its variant %d, its problems %d",
				ProfileCourseChars, ProfileVariantChars, ProfileProblemsChars)
		}
		if variant == "" && problems == "" {
			continue
		}
		key := pytext.Casefold(course)
		if seen[key] {
			return StudyProfile{}, errorf("the course %s is listed twice", repr(course))
		}
		seen[key] = true
		profile.Courses = append(profile.Courses, CourseProfile{Course: course, Variant: variant, Problems: problems})
	}
	if len(profile.Courses) > ProfileCourses {
		return StudyProfile{}, errorf("at most %d courses in the profile", ProfileCourses)
	}
	return profile, nil
}

// StudyProfile is the study_profile setting.
func (s *Settings) StudyProfile() (StudyProfile, error) {
	return typed[StudyProfile](s, "study_profile")
}
