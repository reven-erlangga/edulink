// Package service exposes the school settings feature over Kratos HTTP/JSON:
// schools/classes, config registry/overrides, attendance geofence, voice
// consent, and consent overview.
package service

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"

	"github.com/go-kratos/kratos/v2/log"
	khttp "github.com/go-kratos/kratos/v2/transport/http"

	"github.com/edulink/platform/internal/feature/schoolsettings/biz"
	"github.com/edulink/platform/internal/shared/apperr"
	"github.com/edulink/platform/internal/shared/httpx"
)

const maxBodyBytes = 1 << 20

// Service handles school settings HTTP requests.
type Service struct {
	uc  *biz.Usecase
	log *log.Helper
}

// New builds the school settings service.
func New(uc *biz.Usecase, logger log.Logger) *Service {
	if logger == nil {
		logger = log.DefaultLogger
	}
	return &Service{uc: uc, log: log.NewHelper(logger)}
}

// RegisterHTTP mounts school settings routes on the versioned API router.
func (s *Service) RegisterHTTP(r *khttp.Router) {
	r.POST("/schools", s.httpCreateSchool)
	r.GET("/schools", s.httpListSchools)
	r.GET("/schools/{id}", s.httpGetSchool)
	r.POST("/classes", s.httpCreateClass)
	r.GET("/classes", s.httpListClasses)
	r.GET("/classes/{id}", s.httpGetClass)
	r.GET("/school-settings/config", s.httpListConfig)
	r.PUT("/school-settings/config/{key}", s.httpSetConfig)
	r.GET("/school-settings/geofence/{school_id}", s.httpGetGeofence)
	r.PUT("/school-settings/geofence/{school_id}", s.httpSetGeofence)
	r.PUT("/school-settings/classes/{class_id}/geofence", s.httpSetClassGeofence)
	r.GET("/school-settings/voice-consent/{school_id}", s.httpGetVoiceConsent)
	r.POST("/school-settings/voice-consent/{school_id}", s.httpRecordSchoolConsent)
	r.GET("/school-settings/consent-overview", s.httpConsentOverview)
	r.POST("/school-settings/consents", s.httpRecordConsent)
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

type createSchoolRequest struct {
	Name string `json:"name"`
	Code string `json:"code"`
}

func (s *Service) httpCreateSchool(ctx khttp.Context) error {
	var req createSchoolRequest
	if err := decodeJSON(ctx.Request(), &req); err != nil {
		return s.fail(ctx, err)
	}
	school, err := s.uc.CreateSchool(ctx.Request().Context(), biz.CreateSchoolInput{Name: req.Name, Code: req.Code})
	if err != nil {
		return s.fail(ctx, err)
	}
	return writeJSON(ctx, http.StatusCreated, school)
}

func (s *Service) httpListSchools(ctx khttp.Context) error {
	rows, err := s.uc.ListSchools(ctx.Request().Context())
	if err != nil {
		return s.fail(ctx, err)
	}
	return writeJSON(ctx, http.StatusOK, itemsResponse[*biz.School]{Items: rows})
}

func (s *Service) httpGetSchool(ctx khttp.Context) error {
	school, err := s.uc.GetSchool(ctx.Request().Context(), ctx.Vars().Get("id"))
	if err != nil {
		return s.fail(ctx, err)
	}
	return writeJSON(ctx, http.StatusOK, school)
}

type createClassRequest struct {
	SchoolID          string `json:"school_id"`
	Name              string `json:"name"`
	HomeroomTeacherID string `json:"homeroom_teacher_id"`
}

func (s *Service) httpCreateClass(ctx khttp.Context) error {
	var req createClassRequest
	if err := decodeJSON(ctx.Request(), &req); err != nil {
		return s.fail(ctx, err)
	}
	cls, err := s.uc.CreateClass(ctx.Request().Context(), biz.CreateClassInput{
		SchoolID: req.SchoolID, Name: req.Name, HomeroomTeacherID: req.HomeroomTeacherID,
	})
	if err != nil {
		return s.fail(ctx, err)
	}
	return writeJSON(ctx, http.StatusCreated, cls)
}

func (s *Service) httpListClasses(ctx khttp.Context) error {
	rows, err := s.uc.ListClasses(ctx.Request().Context(), ctx.Query().Get("school_id"))
	if err != nil {
		return s.fail(ctx, err)
	}
	return writeJSON(ctx, http.StatusOK, itemsResponse[*biz.Class]{Items: rows})
}

func (s *Service) httpGetClass(ctx khttp.Context) error {
	cls, err := s.uc.GetClass(ctx.Request().Context(), ctx.Vars().Get("id"))
	if err != nil {
		return s.fail(ctx, err)
	}
	return writeJSON(ctx, http.StatusOK, cls)
}

type configRequest struct {
	Value    json.RawMessage `json:"value"`
	Scope    string          `json:"scope"`
	SchoolID string          `json:"school_id"`
}

func (s *Service) httpListConfig(ctx khttp.Context) error {
	rows, err := s.uc.ListConfigSettings(ctx.Request().Context(), ctx.Query().Get("school_id"))
	if err != nil {
		return s.fail(ctx, err)
	}
	return writeJSON(ctx, http.StatusOK, itemsResponse[biz.ConfigSetting]{Items: rows})
}

func (s *Service) httpSetConfig(ctx khttp.Context) error {
	var req configRequest
	if err := decodeJSON(ctx.Request(), &req); err != nil {
		return s.fail(ctx, err)
	}
	setting, err := s.uc.SetConfigSetting(ctx.Request().Context(), biz.ConfigInput{
		Key: ctx.Vars().Get("key"), Value: req.Value, Scope: req.Scope, SchoolID: req.SchoolID,
	})
	if err != nil {
		return s.fail(ctx, err)
	}
	return writeJSON(ctx, http.StatusOK, setting)
}

type geofenceRequest struct {
	Latitude  *float64 `json:"latitude"`
	Longitude *float64 `json:"longitude"`
	RadiusM   *int     `json:"radius_m"`
}

func (s *Service) httpGetGeofence(ctx khttp.Context) error {
	out, err := s.uc.GetAttendanceGeofence(ctx.Request().Context(), ctx.Vars().Get("school_id"))
	if err != nil {
		return s.fail(ctx, err)
	}
	return writeJSON(ctx, http.StatusOK, out)
}

func (s *Service) httpSetGeofence(ctx khttp.Context) error {
	var req geofenceRequest
	if err := decodeJSON(ctx.Request(), &req); err != nil {
		return s.fail(ctx, err)
	}
	out, err := s.uc.SetSchoolGeofence(ctx.Request().Context(), ctx.Vars().Get("school_id"), biz.GeofenceInput{
		Latitude: req.Latitude, Longitude: req.Longitude, RadiusM: req.RadiusM,
	})
	if err != nil {
		return s.fail(ctx, err)
	}
	return writeJSON(ctx, http.StatusOK, out)
}

type classGeofenceRequest struct {
	RoomName  *string  `json:"room_name"`
	Latitude  *float64 `json:"latitude"`
	Longitude *float64 `json:"longitude"`
	RadiusM   *int     `json:"radius_m"`
}

func (s *Service) httpSetClassGeofence(ctx khttp.Context) error {
	var req classGeofenceRequest
	if err := decodeJSON(ctx.Request(), &req); err != nil {
		return s.fail(ctx, err)
	}
	out, err := s.uc.SetClassGeofence(ctx.Request().Context(), ctx.Vars().Get("class_id"), biz.ClassGeofenceInput{
		RoomName: req.RoomName, Latitude: req.Latitude, Longitude: req.Longitude, RadiusM: req.RadiusM,
	})
	if err != nil {
		return s.fail(ctx, err)
	}
	return writeJSON(ctx, http.StatusOK, out)
}

func (s *Service) httpGetVoiceConsent(ctx khttp.Context) error {
	out, err := s.uc.GetVoiceConsent(ctx.Request().Context(), ctx.Vars().Get("school_id"))
	if err != nil {
		return s.fail(ctx, err)
	}
	return writeJSON(ctx, http.StatusOK, out)
}

type voiceConsentRequest struct {
	PolicyVersion string `json:"policy_version"`
}

func (s *Service) httpRecordSchoolConsent(ctx khttp.Context) error {
	var req voiceConsentRequest
	if err := decodeJSON(ctx.Request(), &req); err != nil {
		// Allow empty body with default policy version v1.
		req = voiceConsentRequest{}
	}
	if req.PolicyVersion == "" {
		req.PolicyVersion = "v1"
	}
	out, err := s.uc.RecordSchoolConsent(ctx.Request().Context(), ctx.Vars().Get("school_id"), req.PolicyVersion)
	if err != nil {
		return s.fail(ctx, err)
	}
	return writeJSON(ctx, http.StatusCreated, out)
}

func (s *Service) httpConsentOverview(ctx khttp.Context) error {
	out, err := s.uc.GetConsentOverview(ctx.Request().Context(), ctx.Query().Get("school_id"))
	if err != nil {
		return s.fail(ctx, err)
	}
	return writeJSON(ctx, http.StatusOK, out)
}

type consentRequest struct {
	ConsentType   string `json:"consent_type"`
	PolicyVersion string `json:"policy_version"`
	StudentID     string `json:"student_id"`
}

func (s *Service) httpRecordConsent(ctx khttp.Context) error {
	var req consentRequest
	if err := decodeJSON(ctx.Request(), &req); err != nil {
		return s.fail(ctx, err)
	}
	if err := s.uc.RecordConsent(ctx.Request().Context(), req.ConsentType, req.PolicyVersion, req.StudentID); err != nil {
		return s.fail(ctx, err)
	}
	return writeJSON(ctx, http.StatusOK, map[string]bool{"ok": true})
}
