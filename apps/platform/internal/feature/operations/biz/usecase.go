package biz

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"

	studentsbiz "github.com/edulink/platform/internal/feature/students/biz"
	"github.com/edulink/platform/internal/shared/apperr"
	"github.com/edulink/platform/internal/shared/repoerr"
	"github.com/edulink/platform/internal/shared/validate"
)

const codeAlphabet = "ABCDEFGHJKLMNPQRSTUVWXYZ23456789"

// UserExister checks that a referenced user exists.
type UserExister interface {
	Exists(ctx context.Context, id string) (bool, error)
}

// StudentGetter resolves students for PPDB conversion.
type StudentGetter interface {
	Get(ctx context.Context, id string) (*studentsbiz.Student, error)
}

// PpdbInput submits a PPDB application.
type PpdbInput struct {
	FullName       string
	NISN           string
	ParentName     string
	ParentPhone    string
	PreviousSchool string
	TargetGrade    string
}

// StaffAttendanceInput records a staff check-in/check-out.
type StaffAttendanceInput struct {
	UserID         string
	AttendanceDate string
	IsCheckout     bool
	Status         string
	Notes          string
}

// LeaveInput creates a teacher leave request.
type LeaveInput struct {
	UserID              string
	StartDate           string
	EndDate             string
	LeaveType           string
	Reason              string
	SubstituteTeacherID string
}

// ExtracurricularInput creates an extracurricular.
type ExtracurricularInput struct {
	Name        string
	CoachUserID string
	Schedule    string
	Description string
}

// TaskInput creates a staff task.
type TaskInput struct {
	Title          string
	Description    string
	TaskType       string
	AssigneeUserID string
	AssignedBy     string
	DueDate        string
}

// Usecase implements operations orchestration and validation.
type Usecase struct {
	repo     Repository
	users    UserExister
	students StudentGetter
	now      func() time.Time
	genCode  func() (string, error)
}

// NewUsecase builds the operations usecase.
func NewUsecase(repo Repository, users UserExister, students StudentGetter) *Usecase {
	return &Usecase{repo: repo, users: users, students: students, now: time.Now, genCode: randomCode}
}

// --- PPDB ---

// SubmitPpdb creates a new PPDB application.
func (uc *Usecase) SubmitPpdb(ctx context.Context, in PpdbInput) (*PpdbApplication, error) {
	fullName, ok := validate.RequiredText(in.FullName, 255)
	if !ok {
		return nil, apperr.Validation("nama lengkap wajib diisi")
	}
	parentName, ok := validate.RequiredText(in.ParentName, 255)
	if !ok {
		return nil, apperr.Validation("nama orang tua wajib diisi")
	}
	parentPhone, ok := validate.RequiredText(in.ParentPhone, 30)
	if !ok {
		return nil, apperr.Validation("nomor telepon orang tua wajib diisi")
	}
	nisn, ok := validate.OptionalText(in.NISN, 30)
	if !ok {
		return nil, apperr.Validation("NISN terlalu panjang")
	}
	previousSchool, ok := validate.OptionalText(in.PreviousSchool, 255)
	if !ok {
		return nil, apperr.Validation("asal sekolah terlalu panjang")
	}
	targetGrade, ok := validate.OptionalText(in.TargetGrade, 50)
	if !ok {
		return nil, apperr.Validation("target kelas terlalu panjang")
	}
	now := uc.now().UTC()
	datePart := now.Format("20060102")
	for attempt := 0; attempt < 5; attempt++ {
		suffix, err := uc.genCode()
		if err != nil {
			return nil, apperr.Internal("")
		}
		app := &PpdbApplication{
			ID:             uuid.NewString(),
			RegistrationNo: fmt.Sprintf("PPDB-%s-%s", datePart, suffix),
			FullName:       fullName,
			NISN:           nisn,
			ParentName:     parentName,
			ParentPhone:    parentPhone,
			PreviousSchool: previousSchool,
			TargetGrade:    targetGrade,
			Status:         "submitted",
			CreatedAt:      now,
			UpdatedAt:      now,
		}
		err = uc.repo.CreatePpdb(ctx, app)
		if err == nil {
			return app, nil
		}
		if !errors.Is(err, repoerr.ErrConflict) {
			return nil, mapRepoError(err, "gagal menyimpan pendaftaran PPDB")
		}
	}
	return nil, apperr.Conflict("gagal membuat nomor pendaftaran unik")
}

// ListPpdb lists PPDB applications, optionally filtered by status.
func (uc *Usecase) ListPpdb(ctx context.Context, status string) ([]*PpdbApplication, error) {
	status = strings.ToLower(strings.TrimSpace(status))
	if status != "" {
		if _, ok := validate.OneOf(status, "submitted", "verified", "accepted", "rejected", "converted"); !ok {
			return nil, apperr.Validation("status PPDB tidak valid")
		}
	}
	return uc.repo.ListPpdb(ctx, status)
}

// GetPpdb returns one PPDB application.
func (uc *Usecase) GetPpdb(ctx context.Context, id string) (*PpdbApplication, error) {
	if !validate.IsUUID(id) {
		return nil, apperr.Validation("id pendaftaran tidak valid")
	}
	app, err := uc.repo.GetPpdb(ctx, id)
	if err != nil {
		return nil, mapRepoError(err, "")
	}
	return app, nil
}

// UpdatePpdbStatus changes the status of a PPDB application.
func (uc *Usecase) UpdatePpdbStatus(ctx context.Context, id, status string) (*PpdbApplication, error) {
	if !validate.IsUUID(id) {
		return nil, apperr.Validation("id pendaftaran tidak valid")
	}
	status, ok := validate.OneOf(status, "submitted", "verified", "accepted", "rejected")
	if !ok {
		return nil, apperr.Validation("status PPDB tidak valid")
	}
	app, err := uc.repo.GetPpdb(ctx, id)
	if err != nil {
		return nil, mapRepoError(err, "")
	}
	if app.Status == "converted" {
		return nil, apperr.Validation("pendaftaran sudah dikonversi")
	}
	app.Status = status
	app.UpdatedAt = uc.now().UTC()
	if err := uc.repo.UpdatePpdb(ctx, app); err != nil {
		return nil, mapRepoError(err, "")
	}
	return app, nil
}

// ConvertPpdb marks an application converted and links the created student.
func (uc *Usecase) ConvertPpdb(ctx context.Context, id, studentID string) (*PpdbApplication, error) {
	if !validate.IsUUID(id) {
		return nil, apperr.Validation("id pendaftaran tidak valid")
	}
	if !validate.IsUUID(studentID) {
		return nil, apperr.Validation("student_id wajib berupa UUID yang valid")
	}
	if _, err := uc.students.Get(ctx, studentID); err != nil {
		return nil, err
	}
	app, err := uc.repo.GetPpdb(ctx, id)
	if err != nil {
		return nil, mapRepoError(err, "")
	}
	if app.Status == "converted" {
		return nil, apperr.Validation("pendaftaran sudah dikonversi")
	}
	app.Status = "converted"
	app.ConvertedStudentID = studentID
	app.UpdatedAt = uc.now().UTC()
	if err := uc.repo.UpdatePpdb(ctx, app); err != nil {
		return nil, mapRepoError(err, "")
	}
	return app, nil
}

// --- Staff attendance ---

// RecordStaffAttendance creates or updates a staff attendance record.
func (uc *Usecase) RecordStaffAttendance(ctx context.Context, in StaffAttendanceInput) (*StaffAttendance, error) {
	if !validate.IsUUID(in.UserID) {
		return nil, apperr.Validation("user_id tidak valid")
	}
	exists, err := uc.users.Exists(ctx, in.UserID)
	if err != nil {
		return nil, err
	}
	if !exists {
		return nil, apperr.NotFound("user tidak ditemukan")
	}
	date, ok := validate.Date(in.AttendanceDate)
	if !ok || date == "" {
		return nil, apperr.Validation("attendance_date harus YYYY-MM-DD")
	}
	status := strings.ToLower(strings.TrimSpace(in.Status))
	if status == "" {
		status = "present"
	}
	status, ok = validate.OneOf(status, "present", "late", "absent", "leave", "sick")
	if !ok {
		return nil, apperr.Validation("status kehadiran tidak valid")
	}
	notes, ok := validate.OptionalText(in.Notes, 500)
	if !ok {
		return nil, apperr.Validation("catatan terlalu panjang")
	}
	now := uc.now().UTC()
	existing, err := uc.repo.GetStaffAttendance(ctx, in.UserID, date)
	if err != nil && !errors.Is(err, repoerr.ErrNotFound) {
		return nil, err
	}
	if existing == nil {
		rec := &StaffAttendance{
			ID:             uuid.NewString(),
			UserID:         in.UserID,
			AttendanceDate: date,
			Status:         status,
			Notes:          notes,
			CreatedAt:      now,
			UpdatedAt:      now,
		}
		if in.IsCheckout {
			rec.CheckOutAt = &now
		} else {
			rec.CheckInAt = &now
		}
		if err := uc.repo.CreateStaffAttendance(ctx, rec); err != nil {
			return nil, mapRepoError(err, "kehadiran sudah tercatat")
		}
		return rec, nil
	}
	if in.IsCheckout {
		existing.CheckOutAt = &now
	} else {
		existing.CheckInAt = &now
	}
	existing.Status = status
	existing.Notes = notes
	existing.UpdatedAt = now
	if err := uc.repo.UpdateStaffAttendance(ctx, existing); err != nil {
		return nil, mapRepoError(err, "")
	}
	return existing, nil
}

// ListStaffAttendances lists staff attendance records.
func (uc *Usecase) ListStaffAttendances(ctx context.Context, filter StaffAttendanceFilter) ([]*StaffAttendance, error) {
	date := strings.TrimSpace(filter.Date)
	if date != "" {
		if _, ok := validate.Date(date); !ok {
			return nil, apperr.Validation("tanggal tidak valid")
		}
	}
	userID := strings.TrimSpace(filter.UserID)
	if userID != "" && !validate.IsUUID(userID) {
		return nil, apperr.Validation("user_id tidak valid")
	}
	return uc.repo.ListStaffAttendances(ctx, StaffAttendanceFilter{Date: date, UserID: userID})
}

// --- Teacher leaves ---

// CreateLeave creates a pending teacher leave request.
func (uc *Usecase) CreateLeave(ctx context.Context, in LeaveInput) (*TeacherLeave, error) {
	if !validate.IsUUID(in.UserID) {
		return nil, apperr.Validation("user_id tidak valid")
	}
	exists, err := uc.users.Exists(ctx, in.UserID)
	if err != nil {
		return nil, err
	}
	if !exists {
		return nil, apperr.NotFound("user tidak ditemukan")
	}
	startDate, ok := validate.Date(in.StartDate)
	if !ok || startDate == "" {
		return nil, apperr.Validation("start_date harus YYYY-MM-DD")
	}
	endDate, ok := validate.Date(in.EndDate)
	if !ok || endDate == "" {
		return nil, apperr.Validation("end_date harus YYYY-MM-DD")
	}
	if endDate < startDate {
		return nil, apperr.Validation("end_date tidak boleh sebelum start_date")
	}
	leaveType := strings.ToLower(strings.TrimSpace(in.LeaveType))
	if leaveType == "" {
		leaveType = "izin"
	}
	leaveType, ok = validate.OptionalText(leaveType, 30)
	if !ok || leaveType == "" {
		return nil, apperr.Validation("leave_type tidak valid")
	}
	reason, ok := validate.OptionalText(in.Reason, 500)
	if !ok {
		return nil, apperr.Validation("alasan terlalu panjang")
	}
	substitute := strings.TrimSpace(in.SubstituteTeacherID)
	if substitute != "" && !validate.IsUUID(substitute) {
		return nil, apperr.Validation("substitute_teacher_id tidak valid")
	}
	now := uc.now().UTC()
	leave := &TeacherLeave{
		ID:                  uuid.NewString(),
		UserID:              in.UserID,
		StartDate:           startDate,
		EndDate:             endDate,
		LeaveType:           leaveType,
		Reason:              reason,
		SubstituteTeacherID: substitute,
		Status:              "pending",
		CreatedAt:           now,
		UpdatedAt:           now,
	}
	if err := uc.repo.CreateLeave(ctx, leave); err != nil {
		return nil, mapRepoError(err, "gagal menyimpan pengajuan cuti")
	}
	return leave, nil
}

// ListLeaves lists teacher leaves, optionally filtered by status.
func (uc *Usecase) ListLeaves(ctx context.Context, status string) ([]*TeacherLeave, error) {
	status = strings.ToLower(strings.TrimSpace(status))
	if status != "" {
		if _, ok := validate.OneOf(status, "pending", "approved", "rejected", "cancelled"); !ok {
			return nil, apperr.Validation("status cuti tidak valid")
		}
	}
	return uc.repo.ListLeaves(ctx, status)
}

// UpdateLeaveStatus changes a teacher leave status.
func (uc *Usecase) UpdateLeaveStatus(ctx context.Context, id, status string) (*TeacherLeave, error) {
	if !validate.IsUUID(id) {
		return nil, apperr.Validation("id cuti tidak valid")
	}
	status, ok := validate.OneOf(status, "pending", "approved", "rejected", "cancelled")
	if !ok {
		return nil, apperr.Validation("status cuti tidak valid")
	}
	leave, err := uc.repo.GetLeave(ctx, id)
	if err != nil {
		return nil, mapRepoError(err, "")
	}
	leave.Status = status
	leave.UpdatedAt = uc.now().UTC()
	if err := uc.repo.UpdateLeave(ctx, leave); err != nil {
		return nil, mapRepoError(err, "")
	}
	return leave, nil
}

// --- Extracurriculars ---

// CreateExtracurricular creates an extracurricular activity.
func (uc *Usecase) CreateExtracurricular(ctx context.Context, in ExtracurricularInput) (*Extracurricular, error) {
	name, ok := validate.RequiredText(in.Name, 150)
	if !ok {
		return nil, apperr.Validation("nama ekskul wajib diisi")
	}
	coach := strings.TrimSpace(in.CoachUserID)
	if coach != "" {
		if !validate.IsUUID(coach) {
			return nil, apperr.Validation("coach_user_id tidak valid")
		}
		exists, err := uc.users.Exists(ctx, coach)
		if err != nil {
			return nil, err
		}
		if !exists {
			return nil, apperr.NotFound("coach user tidak ditemukan")
		}
	}
	schedule, ok := validate.OptionalText(in.Schedule, 255)
	if !ok {
		return nil, apperr.Validation("jadwal terlalu panjang")
	}
	description, ok := validate.OptionalText(in.Description, 1000)
	if !ok {
		return nil, apperr.Validation("deskripsi terlalu panjang")
	}
	now := uc.now().UTC()
	item := &Extracurricular{
		ID:          uuid.NewString(),
		Name:        name,
		CoachUserID: coach,
		Schedule:    schedule,
		Description: description,
		CreatedAt:   now,
		UpdatedAt:   now,
	}
	if err := uc.repo.CreateExtracurricular(ctx, item); err != nil {
		return nil, mapRepoError(err, "gagal menyimpan ekskul")
	}
	return item, nil
}

// ListExtracurriculars lists all extracurricular activities.
func (uc *Usecase) ListExtracurriculars(ctx context.Context) ([]*Extracurricular, error) {
	return uc.repo.ListExtracurriculars(ctx)
}

// --- Staff tasks ---

// CreateTask creates a staff task.
func (uc *Usecase) CreateTask(ctx context.Context, in TaskInput) (*StaffTask, error) {
	title, ok := validate.RequiredText(in.Title, 255)
	if !ok {
		return nil, apperr.Validation("judul tugas wajib diisi")
	}
	description, ok := validate.OptionalText(in.Description, 1000)
	if !ok {
		return nil, apperr.Validation("deskripsi terlalu panjang")
	}
	taskType := strings.ToLower(strings.TrimSpace(in.TaskType))
	if taskType == "" {
		taskType = "general"
	}
	taskType, ok = validate.OptionalText(taskType, 50)
	if !ok || taskType == "" {
		return nil, apperr.Validation("task_type tidak valid")
	}
	if !validate.IsUUID(in.AssigneeUserID) {
		return nil, apperr.Validation("assignee_user_id tidak valid")
	}
	exists, err := uc.users.Exists(ctx, in.AssigneeUserID)
	if err != nil {
		return nil, err
	}
	if !exists {
		return nil, apperr.NotFound("assignee user tidak ditemukan")
	}
	assignedBy := strings.TrimSpace(in.AssignedBy)
	if assignedBy != "" {
		if !validate.IsUUID(assignedBy) {
			return nil, apperr.Validation("assigned_by tidak valid")
		}
		exists, err := uc.users.Exists(ctx, assignedBy)
		if err != nil {
			return nil, err
		}
		if !exists {
			return nil, apperr.NotFound("assigned_by user tidak ditemukan")
		}
	}
	dueDate, ok := validate.Date(in.DueDate)
	if !ok {
		return nil, apperr.Validation("due_date harus YYYY-MM-DD")
	}
	now := uc.now().UTC()
	task := &StaffTask{
		ID:             uuid.NewString(),
		Title:          title,
		Description:    description,
		TaskType:       taskType,
		AssigneeUserID: in.AssigneeUserID,
		AssignedBy:     assignedBy,
		DueDate:        dueDate,
		Status:         "open",
		CreatedAt:      now,
		UpdatedAt:      now,
	}
	if err := uc.repo.CreateTask(ctx, task); err != nil {
		return nil, mapRepoError(err, "gagal menyimpan tugas")
	}
	return task, nil
}

// ListTasks lists staff tasks with optional filters.
func (uc *Usecase) ListTasks(ctx context.Context, filter TaskFilter) ([]*StaffTask, error) {
	status := strings.ToLower(strings.TrimSpace(filter.Status))
	if status != "" {
		if _, ok := validate.OneOf(status, "open", "in_progress", "done", "cancelled"); !ok {
			return nil, apperr.Validation("status tugas tidak valid")
		}
	}
	assignee := strings.TrimSpace(filter.AssigneeUserID)
	if assignee != "" && !validate.IsUUID(assignee) {
		return nil, apperr.Validation("assignee_user_id tidak valid")
	}
	return uc.repo.ListTasks(ctx, TaskFilter{Status: status, AssigneeUserID: assignee})
}

// UpdateTaskStatus changes a staff task status.
func (uc *Usecase) UpdateTaskStatus(ctx context.Context, id, status string) (*StaffTask, error) {
	if !validate.IsUUID(id) {
		return nil, apperr.Validation("id tugas tidak valid")
	}
	status, ok := validate.OneOf(status, "open", "in_progress", "done", "cancelled")
	if !ok {
		return nil, apperr.Validation("status tugas tidak valid")
	}
	task, err := uc.repo.GetTask(ctx, id)
	if err != nil {
		return nil, mapRepoError(err, "")
	}
	now := uc.now().UTC()
	task.Status = status
	task.UpdatedAt = now
	if status == "done" && task.CompletedAt == nil {
		task.CompletedAt = &now
	}
	if status != "done" {
		task.CompletedAt = nil
	}
	if err := uc.repo.UpdateTask(ctx, task); err != nil {
		return nil, mapRepoError(err, "")
	}
	return task, nil
}

// DeleteTask removes a staff task.
func (uc *Usecase) DeleteTask(ctx context.Context, id string) error {
	if !validate.IsUUID(id) {
		return apperr.Validation("id tugas tidak valid")
	}
	if err := uc.repo.DeleteTask(ctx, id); err != nil {
		return mapRepoError(err, "")
	}
	return nil
}

func mapRepoError(err error, conflictMsg string) error {
	if errors.Is(err, repoerr.ErrNotFound) {
		return apperr.NotFound("data tidak ditemukan")
	}
	if errors.Is(err, repoerr.ErrConflict) {
		if conflictMsg == "" {
			conflictMsg = "data sudah ada"
		}
		return apperr.Conflict(conflictMsg)
	}
	return err
}

func randomCode() (string, error) {
	buf := make([]byte, 4)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	var out strings.Builder
	for _, b := range buf {
		out.WriteByte(codeAlphabet[int(b)&31])
	}
	return out.String(), nil
}
