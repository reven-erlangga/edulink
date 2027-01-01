// Package biz contains the academics feature entity, repository contract, pure
// period rules, and usecases.
package biz

import "time"

// Curriculum is a curriculum catalogue entry (K13/Merdeka).
type Curriculum struct {
	Code        string
	Name        string
	Description string
	IsActive    bool
}

// AcademicYear belongs to a school and carries a period range.
type AcademicYear struct {
	ID             string
	OrgID          string
	SchoolID       string
	Name           string
	IsActive       bool
	StartDate      string // YYYY-MM-DD or empty
	EndDate        string // YYYY-MM-DD or empty
	CurriculumCode string
	CreatedAt      time.Time
	UpdatedAt      time.Time
}

// Semester belongs to an academic year.
type Semester struct {
	ID             string
	OrgID          string
	AcademicYearID string
	Name           string
	IsActive       bool
	StartDate      string
	EndDate        string
	CreatedAt      time.Time
	UpdatedAt      time.Time
}

// Subject is an organization-scoped subject (mata pelajaran).
type Subject struct {
	ID        string
	OrgID     string
	Code      string
	Name      string
	IsActive  bool
	CreatedAt time.Time
	UpdatedAt time.Time
}

// Class is a class in an academic year for a school.
type Class struct {
	ID                string
	OrgID             string
	SchoolID          string
	AcademicYearID    string
	Name              string
	GradeLevelID      string
	MajorID           string
	HomeroomTeacherID string
	Capacity          int
	CreatedAt         time.Time
	UpdatedAt         time.Time
}

// ClassDetail is a class with resolved display metadata.
type ClassDetail struct {
	Class
	StudentCount        int
	HomeroomTeacherName string
}

// ClassSubject links a subject to a class with teacher, weekly hours and KKM.
type ClassSubject struct {
	ID           string
	OrgID        string
	SchoolID     string
	ClassID      string
	SubjectID    string
	TeacherID    string
	WeeklyHours  int
	PassingGrade float64
	CreatedAt    time.Time
	UpdatedAt    time.Time
}

// TimetableSlot is a scheduled lesson.
type TimetableSlot struct {
	ID         string
	OrgID      string
	SchoolID   string
	ClassID    string
	SubjectID  string
	TeacherID  string
	DayOfWeek  int
	StartTime  string
	EndTime    string
	Room       string
	SemesterID string
	CreatedAt  time.Time
	UpdatedAt  time.Time
}

// AcademicContext is the resolved school/year/semester/time context.
type AcademicContext struct {
	SchoolID             string
	SchoolName           string
	Timezone             string
	AcademicYearID       string
	AcademicYearName     string
	AcademicYearStart    string
	AcademicYearEnd      string
	AcademicYearIsActive bool
	SemesterID           string
	SemesterName         string
	SemesterStart        string
	SemesterEnd          string
	SemesterIsActive     bool
	Today                string
	LocalTime            string
	NowMinutes           int
	Weekday              int
}

// ListYearsInput filters academic years.
type ListYearsInput struct {
	SchoolID string
}

// CreateYearInput creates a simple academic year.
type CreateYearInput struct {
	SchoolID string
	Name     string
	IsActive bool
}

// CreatePeriodInput creates a period with optional shifted years.
type CreatePeriodInput struct {
	StartDate      string
	EndDate        string
	CurriculumCode string
	SchoolID       string
	AutoYears      int32
	MakeActive     bool
}

// UpdatePeriodInput updates an academic year period.
type UpdatePeriodInput struct {
	ID             string
	StartDate      string
	EndDate        string
	CurriculumCode *string
	Force          bool
}

// CreateSemesterInput creates a semester in an academic year.
type CreateSemesterInput struct {
	AcademicYearID string
	Name           string
	IsActive       bool
}

// CreateSubjectInput creates a subject.
type CreateSubjectInput struct {
	Code string
	Name string
}

// UpdateSubjectInput updates a subject.
type UpdateSubjectInput struct {
	ID       string
	Name     *string
	IsActive *bool
}

// ListClassesInput filters classes.
type ListClassesInput struct {
	AcademicYearID string
	SchoolID       string
}

// CreateClassInput creates a class.
type CreateClassInput struct {
	SchoolID          string
	Name              string
	AcademicYearID    string
	GradeLevelID      string
	HomeroomTeacherID string
	Capacity          int32
}

// UpdateClassInput updates mutable class fields.
type UpdateClassInput struct {
	ID                string
	Name              *string
	Capacity          *int32
	HomeroomTeacherID *string
}

// CopyClassesInput copies class structure between academic years.
type CopyClassesInput struct {
	SchoolID           string
	FromAcademicYearID string
	ToAcademicYearID   string
}

// UpsertClassSubjectInput creates or updates a class-subject link.
type UpsertClassSubjectInput struct {
	ClassID      string
	SubjectID    string
	TeacherID    string
	WeeklyHours  int32
	PassingGrade *float64
}

// UpdateClassSubjectInput updates a class-subject link.
type UpdateClassSubjectInput struct {
	ClassID      string
	SubjectID    string
	TeacherID    *string
	WeeklyHours  *int32
	PassingGrade *float64
}

// ListSlotsInput filters timetable slots.
type ListSlotsInput struct {
	ClassID        string
	SchoolID       string
	AcademicYearID string
	SemesterID     string
	TeacherID      string
}

// CreateSlotInput creates a timetable slot.
type CreateSlotInput struct {
	ClassID    string
	SubjectID  string
	TeacherID  string
	DayOfWeek  int32
	StartTime  string
	EndTime    string
	Room       string
	SemesterID string
}

// CreateSlotResult is the created slot plus the weekly JP warning flag.
type CreateSlotResult struct {
	Slot             *TimetableSlot
	TeacherJPWarning bool
}
