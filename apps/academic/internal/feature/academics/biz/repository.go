package biz

import "context"

// Repository persists all academics-owned data. Implementations must scope
// every write and lookup by organization id.
type Repository interface {
	// Curricula
	SeedCurricula(ctx context.Context, rows []Curriculum) error
	ListCurricula(ctx context.Context) ([]*Curriculum, error)
	CurriculumActive(ctx context.Context, code string) (bool, error)

	// Academic years & semesters
	ListYears(ctx context.Context, orgID, schoolID string) ([]*AcademicYear, error)
	GetYear(ctx context.Context, orgID, id string) (*AcademicYear, error)
	YearNameExists(ctx context.Context, orgID, schoolID, name string) (bool, error)
	OverlappingYear(ctx context.Context, orgID, schoolID, start, end, excludeID string) (*AcademicYear, error)
	CreateYear(ctx context.Context, year *AcademicYear) error
	CreatePeriod(ctx context.Context, orgID, schoolID string, years []*AcademicYear, semesters []*Semester, deactivate bool) error
	UpdateYearPeriod(ctx context.Context, year *AcademicYear, semesters []*Semester) error
	DeactivateYears(ctx context.Context, orgID, schoolID string) error
	ActivateYear(ctx context.Context, orgID, schoolID, yearID string) error
	ActiveYearForSchool(ctx context.Context, orgID, schoolID string) (*AcademicYear, error)
	PeriodImpact(ctx context.Context, orgID, yearID string) (enrollments int, classes int, err error)
	ListSemesters(ctx context.Context, orgID, yearID string) ([]*Semester, error)
	GetSemester(ctx context.Context, orgID, id string) (*Semester, error)
	SemesterDuplicate(ctx context.Context, orgID, yearID, nameLower string) (bool, error)
	CreateSemester(ctx context.Context, semester *Semester, deactivate bool) error
	DeactivateSemesters(ctx context.Context, orgID, yearID string) error
	UpdateSemesterBounds(ctx context.Context, orgID, yearID string, bounds []*Semester) error

	// Subjects
	ListSubjects(ctx context.Context, orgID string) ([]*Subject, error)
	GetSubject(ctx context.Context, orgID, id string) (*Subject, error)
	CreateSubject(ctx context.Context, subject *Subject) error
	UpdateSubject(ctx context.Context, subject *Subject) error

	// Classes
	ListClasses(ctx context.Context, orgID, academicYearID, schoolID string) ([]*Class, error)
	GetClass(ctx context.Context, orgID, id string) (*Class, error)
	ClassNameExists(ctx context.Context, orgID, schoolID, academicYearID, name, excludeID string) (bool, error)
	CreateClass(ctx context.Context, class *Class) error
	UpdateClass(ctx context.Context, class *Class) error
	DeleteClass(ctx context.Context, orgID, classID string) error
	CountClassSubjects(ctx context.Context, orgID, classID string) (int, error)

	// Class subjects
	GetClassSubject(ctx context.Context, orgID, classID, subjectID string) (*ClassSubject, error)
	UpsertClassSubject(ctx context.Context, cs *ClassSubject) error
	UpdateClassSubject(ctx context.Context, cs *ClassSubject) error
	ListClassSubjects(ctx context.Context, orgID, classID string) ([]*ClassSubject, error)

	// Timetable
	ListTimetableSlots(ctx context.Context, orgID string, in ListSlotsInput) ([]*TimetableSlot, error)
	GetTimetableSlot(ctx context.Context, orgID, id string) (*TimetableSlot, error)
	CreateTimetableSlot(ctx context.Context, slot *TimetableSlot) error
	DeleteTimetableSlot(ctx context.Context, orgID, id string) (bool, error)
	TimetableConflict(ctx context.Context, orgID string, day int32, classID, teacherID, room, start, end string) (string, error)
	TeacherTimetableCount(ctx context.Context, orgID, teacherID string) (int, error)
}
