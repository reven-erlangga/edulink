// Package service exposes the attendance feature over Kratos HTTP/JSON:
// sessions, records, QR check-in, geofence, live monitoring, recap, offline
// sync, attachments/history, and student/parent views.
package service

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/go-kratos/kratos/v2/log"
	khttp "github.com/go-kratos/kratos/v2/transport/http"

	"github.com/edulink/academic/internal/feature/attendance/biz"
	"github.com/edulink/academic/internal/shared/apperr"
	"github.com/edulink/academic/internal/shared/httpx"
)

const maxBodyBytes = 1 << 20

// Service handles attendance HTTP routes.
type Service struct {
	uc  *biz.Usecase
	log *log.Helper
}

// New builds the attendance service.
func New(uc *biz.Usecase, logger log.Logger) *Service {
	if logger == nil {
		logger = log.DefaultLogger
	}
	return &Service{uc: uc, log: log.NewHelper(logger)}
}

// RegisterHTTP mounts attendance routes on the versioned API router.
func (s *Service) RegisterHTTP(r *khttp.Router) {
	r.PUT("/attendance/classes/{class_id}/roster", s.httpReplaceRoster)
	r.GET("/attendance/classes/{class_id}/roster", s.httpGetRoster)
	r.PUT("/attendance/classes/{class_id}/geofence", s.httpSetClassGeofence)
	r.GET("/attendance/sessions", s.httpListSessions)
	r.POST("/attendance/sessions", s.httpCreateSession)
	r.GET("/attendance/sessions/{session_id}", s.httpGetSession)
	r.POST("/attendance/sessions/{session_id}/start-checkin", s.httpStartCheckin)
	r.GET("/attendance/sessions/{session_id}/qr-token", s.httpQRToken)
	r.GET("/attendance/sessions/{session_id}/records", s.httpListRecords)
	r.POST("/attendance/sessions/{session_id}/submit", s.httpSubmitAttendance)
	r.POST("/attendance/sessions/{session_id}/records", s.httpRecordAttendance)
	r.GET("/attendance/sessions/{session_id}/live", s.httpLive)
	r.GET("/attendance/sessions/{session_id}/checkin-info", s.httpCheckinInfo)
	r.POST("/attendance/sessions/{session_id}/checkin", s.httpCheckin)
	r.GET("/attendance/recap", s.httpRecap)
	r.POST("/attendance/sync", s.httpSync)
	r.GET("/attendance/records/{record_id}/history", s.httpRecordHistory)
	r.POST("/attendance/uploads", s.httpUpload)
	r.POST("/attendance/records/{record_id}/attachments", s.httpAddAttachment)
	r.DELETE("/attendance/attachments/{attachment_id}", s.httpDeleteAttachment)
	r.GET("/attendance/students/{student_id}", s.httpStudentAttendance)
	r.GET("/attendance/students/{student_id}/sessions/{session_id}", s.httpStudentAttendanceDetail)
	r.POST("/attendance/sessions/{session_id}/excuse", s.httpSubmitExcuse)
	r.GET("/attendance/classes/{class_id}/excuses", s.httpListExcuses)
	r.POST("/attendance/excuses/{excuse_id}/decide", s.httpDecideExcuse)
}

func decodeJSON(r *http.Request, out any) error {
	if r == nil || r.Body == nil {
		return apperr.Validation("body JSON wajib diisi")
	}
	dec := json.NewDecoder(io.LimitReader(r.Body, maxBodyBytes+1))
	dec.UseNumber()
	if err := dec.Decode(out); err != nil {
		if errors.Is(err, io.EOF) {
			return apperr.Validation("body JSON wajib diisi")
		}
		return apperr.Validation("body JSON tidak valid")
	}
	return nil
}

func writeJSON(ctx khttp.Context, status int, payload any) error {
	body, err := json.Marshal(payload)
	if err != nil {
		return apperr.Internal("")
	}
	ctx.Response().Header().Set("Content-Type", "application/json; charset=utf-8")
	ctx.Response().WriteHeader(status)
	_, err = ctx.Response().Write(body)
	return err
}

func (s *Service) fail(ctx khttp.Context, err error) error {
	return httpx.ToKratosError(s.log, err)
}

type itemsResponse[T any] struct {
	Items []T `json:"items"`
}

type rosterRequest struct {
	Students []biz.RosterInput `json:"students"`
}

func (s *Service) httpReplaceRoster(ctx khttp.Context) error {
	var req rosterRequest
	if err := decodeJSON(ctx.Request(), &req); err != nil {
		return s.fail(ctx, err)
	}
	rows, err := s.uc.ReplaceRoster(ctx.Request().Context(), ctx.Vars().Get("class_id"), req.Students)
	if err != nil {
		return s.fail(ctx, err)
	}
	return writeJSON(ctx, http.StatusOK, itemsResponse[*biz.RosterStudent]{Items: rows})
}

func (s *Service) httpGetRoster(ctx khttp.Context) error {
	rows, err := s.uc.GetRoster(ctx.Request().Context(), ctx.Vars().Get("class_id"))
	if err != nil {
		return s.fail(ctx, err)
	}
	return writeJSON(ctx, http.StatusOK, itemsResponse[*biz.RosterStudent]{Items: rows})
}

type classGeofenceRequest struct {
	RoomName  string   `json:"room_name"`
	Latitude  *float64 `json:"latitude"`
	Longitude *float64 `json:"longitude"`
	RadiusM   *int     `json:"radius_m"`
}

func (s *Service) httpSetClassGeofence(ctx khttp.Context) error {
	var req classGeofenceRequest
	if err := decodeJSON(ctx.Request(), &req); err != nil {
		return s.fail(ctx, err)
	}
	out, err := s.uc.SetClassGeofence(ctx.Request().Context(), ctx.Vars().Get("class_id"), req.RoomName, req.Latitude, req.Longitude, req.RadiusM)
	if err != nil {
		return s.fail(ctx, err)
	}
	return writeJSON(ctx, http.StatusOK, out)
}

func (s *Service) httpListSessions(ctx khttp.Context) error {
	rows, err := s.uc.ListSessions(ctx.Request().Context(), ctx.Query().Get("class_id"))
	if err != nil {
		return s.fail(ctx, err)
	}
	return writeJSON(ctx, http.StatusOK, itemsResponse[*biz.Session]{Items: rows})
}

type createSessionRequest struct {
	ClassID         string `json:"class_id"`
	SessionDate     string `json:"session_date"`
	SubjectID       string `json:"subject_id"`
	CheckinEnabled  bool   `json:"checkin_enabled"`
	CheckinMode     string `json:"checkin_mode"`
	TimetableSlotID string `json:"timetable_slot_id"`
}

func (s *Service) httpCreateSession(ctx khttp.Context) error {
	var req createSessionRequest
	if err := decodeJSON(ctx.Request(), &req); err != nil {
		return s.fail(ctx, err)
	}
	out, err := s.uc.CreateSession(ctx.Request().Context(), biz.CreateSessionInput{
		ClassID: req.ClassID, SessionDate: req.SessionDate, SubjectID: req.SubjectID,
		CheckinEnabled: req.CheckinEnabled, CheckinMode: req.CheckinMode,
		TimetableSlotID: req.TimetableSlotID,
	})
	if err != nil {
		return s.fail(ctx, err)
	}
	return writeJSON(ctx, http.StatusCreated, out)
}

func (s *Service) httpGetSession(ctx khttp.Context) error {
	out, err := s.uc.GetSession(ctx.Request().Context(), ctx.Vars().Get("session_id"))
	if err != nil {
		return s.fail(ctx, err)
	}
	return writeJSON(ctx, http.StatusOK, out)
}

type startCheckinRequest struct {
	Mode string `json:"mode"`
}

func (s *Service) httpStartCheckin(ctx khttp.Context) error {
	var req startCheckinRequest
	if err := decodeJSON(ctx.Request(), &req); err != nil && !errors.Is(err, apperr.Validation("body JSON wajib diisi")) {
		// Body is optional; default mode qr when omitted.
		req = startCheckinRequest{}
	}
	if strings.TrimSpace(req.Mode) == "" {
		req.Mode = "qr"
	}
	out, err := s.uc.StartCheckin(ctx.Request().Context(), ctx.Vars().Get("session_id"), req.Mode)
	if err != nil {
		return s.fail(ctx, err)
	}
	return writeJSON(ctx, http.StatusOK, out)
}

func (s *Service) httpQRToken(ctx khttp.Context) error {
	out, err := s.uc.GetSessionQRToken(ctx.Request().Context(), ctx.Vars().Get("session_id"))
	if err != nil {
		return s.fail(ctx, err)
	}
	return writeJSON(ctx, http.StatusOK, out)
}

func (s *Service) httpListRecords(ctx khttp.Context) error {
	rows, err := s.uc.ListRecords(ctx.Request().Context(), ctx.Vars().Get("session_id"))
	if err != nil {
		return s.fail(ctx, err)
	}
	return writeJSON(ctx, http.StatusOK, itemsResponse[*biz.Record]{Items: rows})
}

type attendanceItemRequest struct {
	StudentID string `json:"student_id"`
	Status    string `json:"status"`
	Note      string `json:"note"`
	Source    string `json:"source"`
	ArrivedAt string `json:"arrived_at"`
}

type submitAttendanceRequest struct {
	Items  []attendanceItemRequest `json:"items"`
	Source string                  `json:"source"`
	Reason string                  `json:"reason"`
}

func (s *Service) httpSubmitAttendance(ctx khttp.Context) error {
	var req submitAttendanceRequest
	if err := decodeJSON(ctx.Request(), &req); err != nil {
		return s.fail(ctx, err)
	}
	items := make([]biz.AttendanceItemInput, 0, len(req.Items))
	for _, it := range req.Items {
		items = append(items, biz.AttendanceItemInput{
			StudentID: it.StudentID, Status: it.Status, Note: it.Note,
			Source: it.Source, ArrivedAt: it.ArrivedAt,
		})
	}
	if err := s.uc.SubmitAttendance(ctx.Request().Context(), ctx.Vars().Get("session_id"), items, req.Source, req.Reason); err != nil {
		return s.fail(ctx, err)
	}
	return writeJSON(ctx, http.StatusOK, map[string]bool{"ok": true})
}

type recordAttendanceRequest struct {
	StudentID string `json:"student_id"`
	Status    string `json:"status"`
	Note      string `json:"note"`
	ArrivedAt string `json:"arrived_at"`
	Reason    string `json:"reason"`
}

func (s *Service) httpRecordAttendance(ctx khttp.Context) error {
	var req recordAttendanceRequest
	if err := decodeJSON(ctx.Request(), &req); err != nil {
		return s.fail(ctx, err)
	}
	if err := s.uc.RecordAttendance(ctx.Request().Context(), ctx.Vars().Get("session_id"),
		req.StudentID, req.Status, req.Note, req.ArrivedAt, req.Reason); err != nil {
		return s.fail(ctx, err)
	}
	return writeJSON(ctx, http.StatusOK, map[string]bool{"ok": true})
}

func (s *Service) httpLive(ctx khttp.Context) error {
	out, err := s.uc.GetLive(ctx.Request().Context(), ctx.Vars().Get("session_id"))
	if err != nil {
		return s.fail(ctx, err)
	}
	return writeJSON(ctx, http.StatusOK, out)
}

func (s *Service) httpCheckinInfo(ctx khttp.Context) error {
	out, err := s.uc.GetCheckinInfo(ctx.Request().Context(), ctx.Vars().Get("session_id"))
	if err != nil {
		return s.fail(ctx, err)
	}
	return writeJSON(ctx, http.StatusOK, out)
}

type checkinRequest struct {
	Method    string   `json:"method"`
	Token     string   `json:"token"`
	Latitude  *float64 `json:"latitude"`
	Longitude *float64 `json:"longitude"`
	AccuracyM *float64 `json:"accuracy_m"`
}

func (s *Service) httpCheckin(ctx khttp.Context) error {
	var req checkinRequest
	if err := decodeJSON(ctx.Request(), &req); err != nil {
		return s.fail(ctx, err)
	}
	out, err := s.uc.Checkin(ctx.Request().Context(), ctx.Vars().Get("session_id"),
		req.Method, req.Token, req.Latitude, req.Longitude, req.AccuracyM)
	if err != nil {
		return s.fail(ctx, err)
	}
	return writeJSON(ctx, http.StatusOK, out)
}

func queryInt(ctx khttp.Context, key string) int {
	raw := strings.TrimSpace(ctx.Query().Get(key))
	if raw == "" {
		return 0
	}
	n, err := strconv.Atoi(raw)
	if err != nil {
		return 0
	}
	return n
}

func (s *Service) httpRecap(ctx khttp.Context) error {
	rows, err := s.uc.GetRecap(ctx.Request().Context(), ctx.Query().Get("class_id"),
		queryInt(ctx, "year"), queryInt(ctx, "month"))
	if err != nil {
		return s.fail(ctx, err)
	}
	return writeJSON(ctx, http.StatusOK, itemsResponse[*biz.RecapRow]{Items: rows})
}

type offlineItemRequest struct {
	StudentID  string `json:"student_id"`
	Status     string `json:"status"`
	RecordedAt string `json:"recorded_at"`
	Notes      string `json:"notes"`
}

type syncRequest struct {
	SchoolID       string               `json:"school_id"`
	SessionID      string               `json:"session_id"`
	IdempotencyKey string               `json:"idempotency_key"`
	Items          []offlineItemRequest `json:"items"`
}

func parseRecordedAt(raw string) (time.Time, error) {
	v := strings.TrimSpace(raw)
	if v == "" {
		return time.Time{}, errors.New("recorded_at wajib diisi")
	}
	for _, layout := range []string{time.RFC3339Nano, time.RFC3339, "2006-01-02T15:04:05"} {
		if t, err := time.Parse(layout, v); err == nil {
			return t.UTC(), nil
		}
	}
	return time.Time{}, errors.New("recorded_at harus ISO-8601")
}

func (s *Service) httpSync(ctx khttp.Context) error {
	var req syncRequest
	if err := decodeJSON(ctx.Request(), &req); err != nil {
		return s.fail(ctx, err)
	}
	items := make([]biz.OfflineItem, 0, len(req.Items))
	for _, it := range req.Items {
		recorded, err := parseRecordedAt(it.RecordedAt)
		if err != nil {
			return s.fail(ctx, apperr.BadRequest(err.Error()))
		}
		items = append(items, biz.OfflineItem{
			StudentID: it.StudentID, Status: it.Status, RecordedAt: recorded, Notes: it.Notes,
		})
	}
	out, err := s.uc.SyncAttendance(ctx.Request().Context(), req.SchoolID, req.SessionID, req.IdempotencyKey, items)
	if err != nil {
		return s.fail(ctx, err)
	}
	return writeJSON(ctx, http.StatusOK, out)
}

func (s *Service) httpRecordHistory(ctx khttp.Context) error {
	rows, err := s.uc.GetRecordHistory(ctx.Request().Context(), ctx.Vars().Get("record_id"))
	if err != nil {
		return s.fail(ctx, err)
	}
	return writeJSON(ctx, http.StatusOK, itemsResponse[*biz.History]{Items: rows})
}

func (s *Service) httpUpload(ctx khttp.Context) error {
	req := ctx.Request()
	if err := req.ParseMultipartForm(8 << 20); err != nil {
		return s.fail(ctx, apperr.BadRequest("multipart file wajib diisi"))
	}
	file, header, err := req.FormFile("file")
	if err != nil {
		return s.fail(ctx, apperr.BadRequest("file wajib diisi"))
	}
	defer file.Close()
	data, err := io.ReadAll(io.LimitReader(file, 20<<20))
	if err != nil {
		return s.fail(ctx, apperr.BadRequest("gagal membaca file"))
	}
	contentType := header.Header.Get("Content-Type")
	if contentType == "" {
		contentType = "application/octet-stream"
	}
	out, err := s.uc.UploadAttachment(ctx.Request().Context(), header.Filename, contentType, data)
	if err != nil {
		return s.fail(ctx, err)
	}
	return writeJSON(ctx, http.StatusCreated, out)
}

type attachmentRequest struct {
	StorageKey string `json:"storage_key"`
	FileName   string `json:"file_name"`
	MimeType   string `json:"mime_type"`
	SizeBytes  *int64 `json:"size_bytes"`
	Reason     string `json:"reason"`
}

func (s *Service) httpAddAttachment(ctx khttp.Context) error {
	var req attachmentRequest
	if err := decodeJSON(ctx.Request(), &req); err != nil {
		return s.fail(ctx, err)
	}
	out, err := s.uc.AddAttachment(ctx.Request().Context(), ctx.Vars().Get("record_id"), biz.AttachmentInput{
		StorageKey: req.StorageKey, FileName: req.FileName, MimeType: req.MimeType, SizeBytes: req.SizeBytes,
	}, req.Reason)
	if err != nil {
		return s.fail(ctx, err)
	}
	return writeJSON(ctx, http.StatusCreated, out)
}

func (s *Service) httpDeleteAttachment(ctx khttp.Context) error {
	reason := ctx.Request().URL.Query().Get("reason")
	if err := s.uc.DeleteAttachment(ctx.Request().Context(), ctx.Vars().Get("attachment_id"), reason); err != nil {
		return s.fail(ctx, err)
	}
	return writeJSON(ctx, http.StatusOK, map[string]bool{"ok": true})
}

func (s *Service) httpStudentAttendance(ctx khttp.Context) error {
	studentID := ctx.Vars().Get("student_id")
	if studentID == "me" {
		studentID = ""
	}
	rows, err := s.uc.StudentAttendance(ctx.Request().Context(), studentID,
		ctx.Query().Get("from_date"), ctx.Query().Get("to_date"))
	if err != nil {
		return s.fail(ctx, err)
	}
	return writeJSON(ctx, http.StatusOK, itemsResponse[*biz.StudentAttendanceSession]{Items: rows})
}

type excuseRequest struct {
	StudentID string `json:"student_id"`
	Status    string `json:"status"`
	Note      string `json:"note"`
}

func (s *Service) httpSubmitExcuse(ctx khttp.Context) error {
	var req excuseRequest
	if err := decodeJSON(ctx.Request(), &req); err != nil {
		return s.fail(ctx, err)
	}
	out, err := s.uc.SubmitExcuse(ctx.Request().Context(), ctx.Vars().Get("session_id"), req.StudentID, req.Status, req.Note)
	if err != nil {
		return s.fail(ctx, err)
	}
	return writeJSON(ctx, http.StatusCreated, out)
}

func (s *Service) httpListExcuses(ctx khttp.Context) error {
	rows, err := s.uc.ListExcuses(ctx.Request().Context(), ctx.Vars().Get("class_id"), ctx.Query().Get("state"))
	if err != nil {
		return s.fail(ctx, err)
	}
	return writeJSON(ctx, http.StatusOK, itemsResponse[*biz.Excuse]{Items: rows})
}

type decideExcuseRequest struct {
	Decision string `json:"decision"`
}

func (s *Service) httpDecideExcuse(ctx khttp.Context) error {
	var req decideExcuseRequest
	if err := decodeJSON(ctx.Request(), &req); err != nil {
		return s.fail(ctx, err)
	}
	out, err := s.uc.DecideExcuse(ctx.Request().Context(), ctx.Vars().Get("excuse_id"), req.Decision)
	if err != nil {
		return s.fail(ctx, err)
	}
	return writeJSON(ctx, http.StatusOK, out)
}

func (s *Service) httpStudentAttendanceDetail(ctx khttp.Context) error {
	studentID := ctx.Vars().Get("student_id")
	if studentID == "me" {
		studentID = ""
	}
	out, err := s.uc.StudentAttendanceDetail(ctx.Request().Context(), studentID, ctx.Vars().Get("session_id"))
	if err != nil {
		return s.fail(ctx, err)
	}
	return writeJSON(ctx, http.StatusOK, out)
}
