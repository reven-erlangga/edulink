// Package biz contains the operations feature entities, repository contract,
// and usecases: PPDB admissions, staff attendance, teacher leaves,
// extracurriculars, and staff tasks.
package biz

import "time"

// PpdbApplication is a new-student admission application.
type PpdbApplication struct {
	ID                 string    `json:"id"`
	RegistrationNo     string    `json:"registration_no"`
	FullName           string    `json:"full_name"`
	NISN               string    `json:"nisn"`
	ParentName         string    `json:"parent_name"`
	ParentPhone        string    `json:"parent_phone"`
	PreviousSchool     string    `json:"previous_school"`
	TargetGrade        string    `json:"target_grade"`
	Status             string    `json:"status"`
	ConvertedStudentID string    `json:"converted_student_id,omitempty"`
	CreatedAt          time.Time `json:"created_at"`
	UpdatedAt          time.Time `json:"updated_at"`
}

// StaffAttendance is one staff attendance record per user and date.
type StaffAttendance struct {
	ID             string     `json:"id"`
	UserID         string     `json:"user_id"`
	AttendanceDate string     `json:"attendance_date"`
	CheckInAt      *time.Time `json:"check_in_at,omitempty"`
	CheckOutAt     *time.Time `json:"check_out_at,omitempty"`
	Status         string     `json:"status"`
	Notes          string     `json:"notes"`
	CreatedAt      time.Time  `json:"created_at"`
	UpdatedAt      time.Time  `json:"updated_at"`
}

// TeacherLeave is a teacher leave request.
type TeacherLeave struct {
	ID                  string    `json:"id"`
	UserID              string    `json:"user_id"`
	StartDate           string    `json:"start_date"`
	EndDate             string    `json:"end_date"`
	LeaveType           string    `json:"leave_type"`
	Reason              string    `json:"reason"`
	SubstituteTeacherID string    `json:"substitute_teacher_id,omitempty"`
	Status              string    `json:"status"`
	CreatedAt           time.Time `json:"created_at"`
	UpdatedAt           time.Time `json:"updated_at"`
}

// Extracurricular is a school extracurricular activity.
type Extracurricular struct {
	ID          string    `json:"id"`
	Name        string    `json:"name"`
	CoachUserID string    `json:"coach_user_id,omitempty"`
	Schedule    string    `json:"schedule"`
	Description string    `json:"description"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
}

// StaffTask is a task assigned to a staff member.
type StaffTask struct {
	ID             string     `json:"id"`
	Title          string     `json:"title"`
	Description    string     `json:"description"`
	TaskType       string     `json:"task_type"`
	AssigneeUserID string     `json:"assignee_user_id"`
	AssignedBy     string     `json:"assigned_by,omitempty"`
	DueDate        string     `json:"due_date,omitempty"`
	Status         string     `json:"status"`
	CompletedAt    *time.Time `json:"completed_at,omitempty"`
	CreatedAt      time.Time  `json:"created_at"`
	UpdatedAt      time.Time  `json:"updated_at"`
}

// StaffAttendanceFilter narrows staff attendance listing.
type StaffAttendanceFilter struct {
	Date   string
	UserID string
}

// TaskFilter narrows staff task listing.
type TaskFilter struct {
	Status         string
	AssigneeUserID string
}
