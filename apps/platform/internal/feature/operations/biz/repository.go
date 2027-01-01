package biz

import "context"

// Repository persists operations entities.
type Repository interface {
	// PPDB admissions
	CreatePpdb(ctx context.Context, app *PpdbApplication) error
	GetPpdb(ctx context.Context, id string) (*PpdbApplication, error)
	ListPpdb(ctx context.Context, status string) ([]*PpdbApplication, error)
	UpdatePpdb(ctx context.Context, app *PpdbApplication) error

	// Staff attendance
	GetStaffAttendance(ctx context.Context, userID, date string) (*StaffAttendance, error)
	CreateStaffAttendance(ctx context.Context, rec *StaffAttendance) error
	UpdateStaffAttendance(ctx context.Context, rec *StaffAttendance) error
	ListStaffAttendances(ctx context.Context, filter StaffAttendanceFilter) ([]*StaffAttendance, error)

	// Teacher leaves
	CreateLeave(ctx context.Context, leave *TeacherLeave) error
	GetLeave(ctx context.Context, id string) (*TeacherLeave, error)
	ListLeaves(ctx context.Context, status string) ([]*TeacherLeave, error)
	UpdateLeave(ctx context.Context, leave *TeacherLeave) error

	// Extracurriculars
	CreateExtracurricular(ctx context.Context, item *Extracurricular) error
	ListExtracurriculars(ctx context.Context) ([]*Extracurricular, error)

	// Staff tasks
	CreateTask(ctx context.Context, task *StaffTask) error
	GetTask(ctx context.Context, id string) (*StaffTask, error)
	ListTasks(ctx context.Context, filter TaskFilter) ([]*StaffTask, error)
	UpdateTask(ctx context.Context, task *StaffTask) error
	DeleteTask(ctx context.Context, id string) error
}
