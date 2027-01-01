// Package service exposes operations (PPDB, staff attendance, teacher leaves,
// extracurriculars, staff tasks) over Kratos HTTP/JSON.
package service

import (
	"net/http"

	"github.com/go-kratos/kratos/v2/log"
	khttp "github.com/go-kratos/kratos/v2/transport/http"

	"github.com/edulink/platform/internal/feature/operations/biz"
	"github.com/edulink/platform/internal/shared/apperr"
	"github.com/edulink/platform/internal/shared/authctx"
	"github.com/edulink/platform/internal/shared/httpx"
)

// Service handles operations HTTP requests.
type Service struct {
	uc  *biz.Usecase
	log *log.Helper
}

// New builds the operations service.
func New(uc *biz.Usecase, logger log.Logger) *Service {
	if logger == nil {
		logger = log.DefaultLogger
	}
	return &Service{uc: uc, log: log.NewHelper(logger)}
}

// RegisterHTTP mounts operations routes on the versioned API router.
func (s *Service) RegisterHTTP(r *khttp.Router) {
	r.POST("/ppdb/applications", s.httpSubmitPpdb)
	r.GET("/ppdb/applications", s.httpListPpdb)
	r.GET("/ppdb/applications/{id}", s.httpGetPpdb)
	r.PATCH("/ppdb/applications/{id}/status", s.httpUpdatePpdbStatus)
	r.POST("/ppdb/applications/{id}/convert", s.httpConvertPpdb)

	r.POST("/staff-attendances", s.httpRecordStaffAttendance)
	r.GET("/staff-attendances", s.httpListStaffAttendances)

	r.POST("/teacher-leaves", s.httpCreateLeave)
	r.GET("/teacher-leaves", s.httpListLeaves)
	r.PATCH("/teacher-leaves/{id}/status", s.httpUpdateLeaveStatus)

	r.POST("/extracurriculars", s.httpCreateExtracurricular)
	r.GET("/extracurriculars", s.httpListExtracurriculars)

	r.POST("/staff-tasks", s.httpCreateTask)
	r.GET("/staff-tasks", s.httpListTasks)
	r.GET("/my-tasks", s.httpMyTasks)
	r.PATCH("/staff-tasks/{id}/status", s.httpUpdateTaskStatus)
	r.DELETE("/staff-tasks/{id}", s.httpDeleteTask)
}

type itemsResponse[T any] struct {
	Items []T `json:"items"`
}

// --- PPDB ---

type ppdbRequest struct {
	FullName       string `json:"full_name"`
	NISN           string `json:"nisn"`
	ParentName     string `json:"parent_name"`
	ParentPhone    string `json:"parent_phone"`
	PreviousSchool string `json:"previous_school"`
	TargetGrade    string `json:"target_grade"`
}

type statusRequest struct {
	Status string `json:"status"`
}

type convertRequest struct {
	StudentID string `json:"student_id"`
}

func (s *Service) httpSubmitPpdb(ctx khttp.Context) error {
	var req ppdbRequest
	if err := httpx.DecodeJSON(ctx.Request(), &req); err != nil {
		return httpx.ToKratosError(s.log, err)
	}
	app, err := s.uc.SubmitPpdb(ctx.Request().Context(), biz.PpdbInput{
		FullName: req.FullName, NISN: req.NISN, ParentName: req.ParentName,
		ParentPhone: req.ParentPhone, PreviousSchool: req.PreviousSchool, TargetGrade: req.TargetGrade,
	})
	if err != nil {
		return httpx.ToKratosError(s.log, err)
	}
	return httpx.WriteJSON(ctx, http.StatusCreated, app)
}

func (s *Service) httpListPpdb(ctx khttp.Context) error {
	items, err := s.uc.ListPpdb(ctx.Request().Context(), ctx.Query().Get("status"))
	if err != nil {
		return httpx.ToKratosError(s.log, err)
	}
	return httpx.WriteJSON(ctx, http.StatusOK, itemsResponse[*biz.PpdbApplication]{Items: items})
}

func (s *Service) httpGetPpdb(ctx khttp.Context) error {
	app, err := s.uc.GetPpdb(ctx.Request().Context(), ctx.Vars().Get("id"))
	if err != nil {
		return httpx.ToKratosError(s.log, err)
	}
	return httpx.WriteJSON(ctx, http.StatusOK, app)
}

func (s *Service) httpUpdatePpdbStatus(ctx khttp.Context) error {
	var req statusRequest
	if err := httpx.DecodeJSON(ctx.Request(), &req); err != nil {
		return httpx.ToKratosError(s.log, err)
	}
	app, err := s.uc.UpdatePpdbStatus(ctx.Request().Context(), ctx.Vars().Get("id"), req.Status)
	if err != nil {
		return httpx.ToKratosError(s.log, err)
	}
	return httpx.WriteJSON(ctx, http.StatusOK, app)
}

func (s *Service) httpConvertPpdb(ctx khttp.Context) error {
	var req convertRequest
	if err := httpx.DecodeJSON(ctx.Request(), &req); err != nil {
		return httpx.ToKratosError(s.log, err)
	}
	app, err := s.uc.ConvertPpdb(ctx.Request().Context(), ctx.Vars().Get("id"), req.StudentID)
	if err != nil {
		return httpx.ToKratosError(s.log, err)
	}
	return httpx.WriteJSON(ctx, http.StatusOK, app)
}

// --- Staff attendance ---

type staffAttendanceRequest struct {
	UserID         string `json:"user_id"`
	AttendanceDate string `json:"attendance_date"`
	IsCheckout     bool   `json:"is_checkout"`
	Status         string `json:"status"`
	Notes          string `json:"notes"`
}

func (s *Service) httpRecordStaffAttendance(ctx khttp.Context) error {
	var req staffAttendanceRequest
	if err := httpx.DecodeJSON(ctx.Request(), &req); err != nil {
		return httpx.ToKratosError(s.log, err)
	}
	rec, err := s.uc.RecordStaffAttendance(ctx.Request().Context(), biz.StaffAttendanceInput{
		UserID: req.UserID, AttendanceDate: req.AttendanceDate, IsCheckout: req.IsCheckout,
		Status: req.Status, Notes: req.Notes,
	})
	if err != nil {
		return httpx.ToKratosError(s.log, err)
	}
	return httpx.WriteJSON(ctx, http.StatusOK, rec)
}

func (s *Service) httpListStaffAttendances(ctx khttp.Context) error {
	items, err := s.uc.ListStaffAttendances(ctx.Request().Context(), biz.StaffAttendanceFilter{
		Date: ctx.Query().Get("date"), UserID: ctx.Query().Get("user_id"),
	})
	if err != nil {
		return httpx.ToKratosError(s.log, err)
	}
	return httpx.WriteJSON(ctx, http.StatusOK, itemsResponse[*biz.StaffAttendance]{Items: items})
}

// --- Teacher leaves ---

type leaveRequest struct {
	UserID              string `json:"user_id"`
	StartDate           string `json:"start_date"`
	EndDate             string `json:"end_date"`
	LeaveType           string `json:"leave_type"`
	Reason              string `json:"reason"`
	SubstituteTeacherID string `json:"substitute_teacher_id"`
}

func (s *Service) httpCreateLeave(ctx khttp.Context) error {
	var req leaveRequest
	if err := httpx.DecodeJSON(ctx.Request(), &req); err != nil {
		return httpx.ToKratosError(s.log, err)
	}
	leave, err := s.uc.CreateLeave(ctx.Request().Context(), biz.LeaveInput{
		UserID: req.UserID, StartDate: req.StartDate, EndDate: req.EndDate,
		LeaveType: req.LeaveType, Reason: req.Reason, SubstituteTeacherID: req.SubstituteTeacherID,
	})
	if err != nil {
		return httpx.ToKratosError(s.log, err)
	}
	return httpx.WriteJSON(ctx, http.StatusCreated, leave)
}

func (s *Service) httpListLeaves(ctx khttp.Context) error {
	items, err := s.uc.ListLeaves(ctx.Request().Context(), ctx.Query().Get("status"))
	if err != nil {
		return httpx.ToKratosError(s.log, err)
	}
	return httpx.WriteJSON(ctx, http.StatusOK, itemsResponse[*biz.TeacherLeave]{Items: items})
}

func (s *Service) httpUpdateLeaveStatus(ctx khttp.Context) error {
	var req statusRequest
	if err := httpx.DecodeJSON(ctx.Request(), &req); err != nil {
		return httpx.ToKratosError(s.log, err)
	}
	leave, err := s.uc.UpdateLeaveStatus(ctx.Request().Context(), ctx.Vars().Get("id"), req.Status)
	if err != nil {
		return httpx.ToKratosError(s.log, err)
	}
	return httpx.WriteJSON(ctx, http.StatusOK, leave)
}

// --- Extracurriculars ---

type extracurricularRequest struct {
	Name        string `json:"name"`
	CoachUserID string `json:"coach_user_id"`
	Schedule    string `json:"schedule"`
	Description string `json:"description"`
}

func (s *Service) httpCreateExtracurricular(ctx khttp.Context) error {
	var req extracurricularRequest
	if err := httpx.DecodeJSON(ctx.Request(), &req); err != nil {
		return httpx.ToKratosError(s.log, err)
	}
	item, err := s.uc.CreateExtracurricular(ctx.Request().Context(), biz.ExtracurricularInput{
		Name: req.Name, CoachUserID: req.CoachUserID, Schedule: req.Schedule, Description: req.Description,
	})
	if err != nil {
		return httpx.ToKratosError(s.log, err)
	}
	return httpx.WriteJSON(ctx, http.StatusCreated, item)
}

func (s *Service) httpListExtracurriculars(ctx khttp.Context) error {
	items, err := s.uc.ListExtracurriculars(ctx.Request().Context())
	if err != nil {
		return httpx.ToKratosError(s.log, err)
	}
	return httpx.WriteJSON(ctx, http.StatusOK, itemsResponse[*biz.Extracurricular]{Items: items})
}

// --- Staff tasks ---

type taskRequest struct {
	Title          string `json:"title"`
	Description    string `json:"description"`
	TaskType       string `json:"task_type"`
	AssigneeUserID string `json:"assignee_user_id"`
	DueDate        string `json:"due_date"`
}

func (s *Service) httpCreateTask(ctx khttp.Context) error {
	var req taskRequest
	if err := httpx.DecodeJSON(ctx.Request(), &req); err != nil {
		return httpx.ToKratosError(s.log, err)
	}
	assignedBy := ""
	if identity, ok := authctx.FromContext(ctx.Request().Context()); ok {
		assignedBy = identity.UserID
	}
	task, err := s.uc.CreateTask(ctx.Request().Context(), biz.TaskInput{
		Title: req.Title, Description: req.Description, TaskType: req.TaskType,
		AssigneeUserID: req.AssigneeUserID, AssignedBy: assignedBy, DueDate: req.DueDate,
	})
	if err != nil {
		return httpx.ToKratosError(s.log, err)
	}
	return httpx.WriteJSON(ctx, http.StatusCreated, task)
}

func (s *Service) httpListTasks(ctx khttp.Context) error {
	items, err := s.uc.ListTasks(ctx.Request().Context(), biz.TaskFilter{
		Status: ctx.Query().Get("status"), AssigneeUserID: ctx.Query().Get("assignee_user_id"),
	})
	if err != nil {
		return httpx.ToKratosError(s.log, err)
	}
	return httpx.WriteJSON(ctx, http.StatusOK, itemsResponse[*biz.StaffTask]{Items: items})
}

func (s *Service) httpMyTasks(ctx khttp.Context) error {
	identity, ok := authctx.FromContext(ctx.Request().Context())
	if !ok {
		return httpx.ToKratosError(s.log, apperr.Unauthorized(""))
	}
	items, err := s.uc.ListTasks(ctx.Request().Context(), biz.TaskFilter{
		Status: ctx.Query().Get("status"), AssigneeUserID: identity.UserID,
	})
	if err != nil {
		return httpx.ToKratosError(s.log, err)
	}
	return httpx.WriteJSON(ctx, http.StatusOK, itemsResponse[*biz.StaffTask]{Items: items})
}

func (s *Service) httpUpdateTaskStatus(ctx khttp.Context) error {
	var req statusRequest
	if err := httpx.DecodeJSON(ctx.Request(), &req); err != nil {
		return httpx.ToKratosError(s.log, err)
	}
	task, err := s.uc.UpdateTaskStatus(ctx.Request().Context(), ctx.Vars().Get("id"), req.Status)
	if err != nil {
		return httpx.ToKratosError(s.log, err)
	}
	return httpx.WriteJSON(ctx, http.StatusOK, task)
}

func (s *Service) httpDeleteTask(ctx khttp.Context) error {
	if err := s.uc.DeleteTask(ctx.Request().Context(), ctx.Vars().Get("id")); err != nil {
		return httpx.ToKratosError(s.log, err)
	}
	return httpx.WriteJSON(ctx, http.StatusOK, map[string]bool{"ok": true})
}
