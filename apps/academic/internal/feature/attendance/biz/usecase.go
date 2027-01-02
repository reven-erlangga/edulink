package biz

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"path/filepath"
	"sort"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/edulink/academic/internal/conf"
	"github.com/edulink/academic/internal/integration"
	"github.com/edulink/academic/internal/shared/apperr"
	"github.com/edulink/academic/internal/shared/rbac"
	"github.com/edulink/academic/internal/shared/repoerr"
	"github.com/edulink/academic/internal/shared/scope"
	"github.com/edulink/academic/internal/shared/validate"
)

const (
	ModelSession    = "attendance_session"
	ModelRecord     = "attendance_record"
	ModelAttachment = "attendance_attachment"
)

// Settings carries public URL and default timezone context.
type Settings struct {
	PublicBaseURL string
	Timezone      string
}

// Usecase implements the attendance feature.
type Usecase struct {
	repo     Repository
	cfg      conf.AcademicConfig
	settings Settings
	platform integration.PlatformClient
	storage  integration.Storage
	notifier integration.Notifier
	now      func() time.Time
}

// NewUsecase builds the attendance usecase.
func NewUsecase(repo Repository, cfg conf.AcademicConfig, settings Settings, platform integration.PlatformClient, storage integration.Storage) *Usecase {
	return &Usecase{repo: repo, cfg: cfg, settings: settings, platform: platform, storage: storage, notifier: integration.NoopNotifier, now: time.Now}
}

// WithNotifier sets the messaging event sink (nil keeps the noop sink).
func (uc *Usecase) WithNotifier(notifier integration.Notifier) *Usecase {
	if notifier != nil {
		uc.notifier = notifier
	}
	return uc
}

// notifyLateOrAbsent best-effort notifies the student and linked guardian
// users on a new terlambat/alpa record.
func (uc *Usecase) notifyLateOrAbsent(ctx context.Context, session *Session, studentID, status string) {
	if session == nil || (status != "terlambat" && status != "alpa") {
		return
	}
	userIDs := integration.GuardianUserIDs(ctx, uc.platform, studentID)
	if roster, err := uc.repo.FindRosterStudent(ctx, session.OrgID, session.ClassID, studentID); err == nil && roster != nil {
		userIDs = append([]string{roster.UserID}, userIDs...)
	}
	eventType, title := integration.EventAttendanceLate, "Terlambat hadir"
	if status == "alpa" {
		eventType, title = integration.EventAttendanceAbsent, "Tidak hadir (alpa)"
	}
	integration.NotifyUsers(ctx, uc.notifier, integration.Event{
		Type: eventType, SchoolID: session.SchoolID,
		Title: title, Body: "Presensi " + status + " pada " + session.SessionDate,
		Link: "/attendance/detail/" + session.ID,
	}, userIDs)
}

// classVisibleTo reports whether a student/parent caller belongs to the class
// (self / linked child on the roster read-model). Other roles return true and
// rely on their existing permission + school checks.
func (uc *Usecase) classVisibleTo(ctx context.Context, sc scope.Scope, orgID, classID string) (bool, error) {
	var studentIDs []string
	if hasRole(sc, "student") {
		if uc.platform == nil {
			return false, nil
		}
		st, err := uc.platform.GetStudentByUser(ctx, sc.UserID)
		if err != nil || st == nil || st.ID == "" {
			return false, nil
		}
		studentIDs = []string{st.ID}
	} else if hasRole(sc, "parent") {
		if uc.platform == nil {
			return false, nil
		}
		children, err := uc.platform.ListChildren(ctx, sc.UserID)
		if err != nil {
			return false, nil
		}
		studentIDs = children
	} else {
		return true, nil
	}
	for _, sid := range studentIDs {
		if _, err := uc.repo.FindRosterStudent(ctx, orgID, classID, sid); err == nil {
			return true, nil
		} else if !errors.Is(err, repoerr.ErrNotFound) {
			return false, err
		}
	}
	return false, nil
}

// teacherClassSet returns the caller's assigned class ids for teacher list
// narrowing, or nil when the caller keeps school-wide visibility.
func (uc *Usecase) teacherClassSet(ctx context.Context, sc scope.Scope, orgID string) (map[string]bool, error) {
	if rbac.HasOrgLevelRole(sc.Roles) || hasRole(sc, "principal") || !hasRole(sc, "teacher") {
		return nil, nil
	}
	ids, err := uc.repo.TeacherClassIDs(ctx, orgID, sc.UserID)
	if err != nil {
		return nil, err
	}
	out := map[string]bool{}
	for _, id := range ids {
		out[id] = true
	}
	return out, nil
}

// checkClassReadScope narrows single-class reads: teachers only for classes
// they teach/lead, student/parent only for roster classes. Other roles keep
// their permission + school checks.
func (uc *Usecase) checkClassReadScope(ctx context.Context, sc scope.Scope, orgID, classID string) error {
	if hasRole(sc, "teacher") && !rbac.HasOrgLevelRole(sc.Roles) && !hasRole(sc, "principal") {
		set, err := uc.teacherClassSet(ctx, sc, orgID)
		if err != nil {
			return err
		}
		if set != nil && !set[classID] {
			return apperr.PermissionDenied("Bukan guru kelas ini")
		}
	}
	if hasRole(sc, "student") || hasRole(sc, "parent") {
		visible, err := uc.classVisibleTo(ctx, sc, orgID, classID)
		if err != nil {
			return err
		}
		if !visible {
			return apperr.NotFound("kelas tidak ditemukan / di luar scope")
		}
	}
	return nil
}

// WithClock overrides the clock (tests).
func (uc *Usecase) WithClock(now func() time.Time) *Usecase {
	if now != nil {
		uc.now = now
	}
	return uc
}

func caller(ctx context.Context, permission string) (scope.Scope, string, error) {
	sc, err := scope.FromContext(ctx)
	if err != nil {
		return scope.Scope{}, "", err
	}
	orgID, err := sc.RequireOrg()
	if err != nil {
		return scope.Scope{}, "", err
	}
	if permission != "" {
		if err := rbac.Require(sc.Roles, permission); err != nil {
			return scope.Scope{}, "", err
		}
	}
	return sc, orgID, nil
}

func hasRole(sc scope.Scope, role string) bool {
	for _, r := range sc.Roles {
		if strings.EqualFold(strings.TrimSpace(r), role) {
			return true
		}
	}
	return false
}

func (uc *Usecase) location() *time.Location {
	if name := strings.TrimSpace(uc.settings.Timezone); name != "" {
		if loc, err := time.LoadLocation(name); err == nil {
			return loc
		}
	}
	return time.UTC
}

func mapRepoErr(err error, notFound string) error {
	if err == nil {
		return nil
	}
	if errors.Is(err, repoerr.ErrNotFound) {
		if notFound == "" {
			notFound = "data tidak ditemukan"
		}
		return apperr.NotFound(notFound)
	}
	if errors.Is(err, repoerr.ErrConflict) {
		return apperr.Conflict("data sudah ada")
	}
	return err
}

func ruleErr(err error) error {
	var re *RuleError
	if errors.As(err, &re) {
		status := http.StatusBadRequest
		switch re.Code {
		case "PRECONDITION_FAILED":
			status = http.StatusPreconditionFailed
		case "SESSION_CLOSED":
			status = http.StatusConflict
		case "REASON_REQUIRED":
			status = http.StatusBadRequest
		}
		return apperr.New(status, re.Code, re.Message)
	}
	return err
}

func (uc *Usecase) baseURL() string {
	base := strings.TrimRight(strings.TrimSpace(uc.settings.PublicBaseURL), "/")
	if base == "" {
		base = "http://localhost:8105"
	}
	return base
}

func (uc *Usecase) objectURL(key string) string {
	return uc.baseURL() + "/media/object/" + key
}

type attConfig struct {
	CheckinEnabled             bool
	PushCheckinEnabled         bool
	QRRotationSeconds          int
	QRTTLGraceBuckets          int
	CheckinWindowMinutes       int
	CheckinBeforeMinutes       int
	LateAfterMinutes           int
	GeofenceEnabled            bool
	GeofenceRadiusM            int
	GeofenceRequiredForCheckin bool
	GeofenceMaxAccuracyM       int
	AllowEmptySubmit           bool
	MaxUploadMB                int64
}

func settingBool(ctx context.Context, platform integration.PlatformClient, key string, fallback bool) bool {
	if platform == nil {
		return fallback
	}
	v, ok, err := platform.GetSetting(ctx, key)
	if err != nil || !ok {
		return fallback
	}
	switch x := v.(type) {
	case bool:
		return x
	case string:
		switch strings.ToLower(strings.TrimSpace(x)) {
		case "true", "1", "yes", "on":
			return true
		case "false", "0", "no", "off":
			return false
		}
	case float64:
		return x != 0
	case int:
		return x != 0
	case int64:
		return x != 0
	}
	return fallback
}

func settingInt(ctx context.Context, platform integration.PlatformClient, key string, fallback int) int {
	if platform == nil {
		return fallback
	}
	v, ok, err := platform.GetSetting(ctx, key)
	if err != nil || !ok {
		return fallback
	}
	switch x := v.(type) {
	case float64:
		return int(x)
	case int:
		return x
	case int64:
		return int(x)
	case json.Number:
		if n, err := x.Int64(); err == nil {
			return int(n)
		}
	case string:
		var n int
		if _, err := fmtSscan(strings.TrimSpace(x), &n); err == nil {
			return n
		}
	}
	return fallback
}

func fmtSscan(raw string, out *int) (int, error) {
	var n int
	for _, ch := range raw {
		if ch < '0' || ch > '9' {
			return 0, errors.New("invalid int")
		}
		n = n*10 + int(ch-'0')
	}
	*out = n
	return n, nil
}

func (uc *Usecase) resolveConfig(ctx context.Context, orgID string) attConfig {
	c := uc.cfg
	return attConfig{
		CheckinEnabled:             settingBool(ctx, uc.platform, "attendance.checkin_enabled", c.AttendanceCheckinEnabled),
		PushCheckinEnabled:         settingBool(ctx, uc.platform, "attendance.push_checkin_enabled", c.AttendancePushCheckinEnabled),
		QRRotationSeconds:          settingInt(ctx, uc.platform, "attendance.qr_rotation_seconds", c.AttendanceQRRotationSeconds),
		QRTTLGraceBuckets:          settingInt(ctx, uc.platform, "attendance.qr_ttl_grace_buckets", c.AttendanceQRTTLGraceBuckets),
		CheckinWindowMinutes:       settingInt(ctx, uc.platform, "attendance.checkin_window_minutes", c.AttendanceCheckinWindowMinutes),
		CheckinBeforeMinutes:       settingInt(ctx, uc.platform, "attendance.checkin_before_minutes", c.AttendanceCheckinBeforeMinutes),
		LateAfterMinutes:           settingInt(ctx, uc.platform, "attendance.late_after_minutes", c.AttendanceLateAfterMinutes),
		GeofenceEnabled:            settingBool(ctx, uc.platform, "attendance.geofence_enabled", c.AttendanceGeofenceEnabled),
		GeofenceRadiusM:            settingInt(ctx, uc.platform, "attendance.geofence_radius_m", c.AttendanceGeofenceRadiusM),
		GeofenceRequiredForCheckin: settingBool(ctx, uc.platform, "attendance.geofence_required_for_checkin", c.AttendanceGeofenceRequiredCheckin),
		GeofenceMaxAccuracyM:       settingInt(ctx, uc.platform, "attendance.geofence_max_accuracy_m", c.AttendanceGeofenceMaxAccuracyM),
		AllowEmptySubmit:           settingBool(ctx, uc.platform, "attendance.allow_empty_submit", c.AttendanceAllowEmptySubmit),
		MaxUploadMB:                int64(settingInt(ctx, uc.platform, "attendance.max_upload_mb", int(c.AttendanceMaxUploadMB))),
	}
}

func (uc *Usecase) requirePlatformStudentByUser(ctx context.Context, userID string) (*integration.Student, string, error) {
	if uc.platform == nil {
		return nil, "", apperr.PermissionDenied("Akun siswa tidak ditemukan")
	}
	st, err := uc.platform.GetStudentByUser(ctx, userID)
	if err != nil || st == nil || st.ID == "" {
		return nil, "", apperr.PermissionDenied("Akun siswa tidak ditemukan")
	}
	name := "Siswa"
	if st.UserID != "" {
		if user, err := uc.platform.GetUser(ctx, st.UserID); err == nil && user != nil && strings.TrimSpace(user.FullName) != "" {
			name = user.FullName
		}
	}
	return st, name, nil
}

func (uc *Usecase) allowStudentAccess(ctx context.Context, sc scope.Scope, studentID string) error {
	if hasRole(sc, "student") {
		if uc.platform == nil {
			return apperr.NotFound("siswa tidak ditemukan/out-of-scope")
		}
		st, err := uc.platform.GetStudentByUser(ctx, sc.UserID)
		if err != nil || st == nil || st.ID != studentID {
			return apperr.NotFound("siswa tidak ditemukan/out-of-scope")
		}
		return nil
	}
	if hasRole(sc, "parent") {
		allowed := false
		if uc.platform != nil {
			if children, err := uc.platform.ListChildren(ctx, sc.UserID); err == nil {
				for _, child := range children {
					if child == studentID {
						allowed = true
						break
					}
				}
			}
		}
		if !allowed {
			return apperr.NotFound("siswa tidak ditemukan/out-of-scope")
		}
	}
	return nil
}

func (uc *Usecase) loadClass(ctx context.Context, sc scope.Scope, orgID, classID string) (*ClassInfo, error) {
	classID = strings.TrimSpace(classID)
	if !validate.IsUUID(classID) {
		return nil, apperr.BadRequest("class_id tidak valid")
	}
	class, err := uc.repo.GetClassInfo(ctx, orgID, classID)
	if err != nil {
		if errors.Is(err, repoerr.ErrNotFound) {
			return nil, apperr.NotFound("Kelas tidak ditemukan / di luar scope")
		}
		return nil, err
	}
	if !sc.CanAccessSchool(class.SchoolID) {
		return nil, apperr.NotFound("Kelas tidak ditemukan / di luar scope")
	}
	return class, nil
}

func (uc *Usecase) requireClassAccess(ctx context.Context, sc scope.Scope, orgID, classID string) (*ClassInfo, error) {
	class, err := uc.loadClass(ctx, sc, orgID, classID)
	if err != nil {
		return nil, err
	}
	if !rbac.HasOrgLevelRole(sc.Roles) && !hasRole(sc, "principal") {
		assigned, err := uc.repo.ClassTeacherAssigned(ctx, orgID, class.ID, sc.UserID)
		if err != nil {
			return nil, err
		}
		if !assigned {
			return nil, apperr.PermissionDenied("Bukan guru kelas ini")
		}
	}
	return class, nil
}

func (uc *Usecase) loadSessionScoped(ctx context.Context, sc scope.Scope, orgID, sessionID string) (*Session, error) {
	sessionID = strings.TrimSpace(sessionID)
	if !validate.IsUUID(sessionID) {
		return nil, apperr.BadRequest("session_id tidak valid")
	}
	session, err := uc.repo.GetSession(ctx, orgID, sessionID)
	if err != nil {
		if errors.Is(err, repoerr.ErrNotFound) {
			return nil, apperr.NotFound("sesi tidak ditemukan")
		}
		return nil, err
	}
	if !sc.CanAccessSchool(session.SchoolID) {
		return nil, apperr.NotFound("sesi tidak ditemukan")
	}
	uc.hydrateSession(session, uc.now().UTC())
	return session, nil
}

func (uc *Usecase) loadSessionForWrite(ctx context.Context, sc scope.Scope, orgID, sessionID string) (*Session, error) {
	session, err := uc.loadSessionScoped(ctx, sc, orgID, sessionID)
	if err != nil {
		return nil, err
	}
	if _, err := uc.requireClassAccess(ctx, sc, orgID, session.ClassID); err != nil {
		return nil, err
	}
	return session, nil
}

func (uc *Usecase) hydrateSession(session *Session, now time.Time) {
	if session == nil {
		return
	}
	session.Phase = SessionPhase(now, session.PeriodStartAt, session.PeriodEndAt)
	session.EditRequiresReason = EditRequiresReason(now, session.PeriodEndAt, session.SubmittedAt)
	if session.CheckinMode == "" {
		session.CheckinMode = "manual"
	}
	if session.Status == "" {
		session.Status = "draft"
	}
}

func (uc *Usecase) resolveGeofence(ctx context.Context, class *ClassInfo, cfg attConfig) (*float64, *float64, *int) {
	lat, lng := class.Latitude, class.Longitude
	radius := class.RadiusM
	var platformSchool, platformClass *integration.GeofenceClass
	if (lat == nil || lng == nil) && uc.platform != nil {
		if geo, err := uc.platform.GetSchoolGeofence(ctx, class.SchoolID); err == nil && geo != nil {
			schoolLat, schoolLng, schoolRadius := geo.Latitude, geo.Longitude, geo.RadiusM
			platformSchool = &integration.GeofenceClass{Latitude: schoolLat, Longitude: schoolLng, RadiusM: schoolRadius}
			for i := range geo.Classes {
				if geo.Classes[i].ClassID == class.ID {
					platformClass = &geo.Classes[i]
					break
				}
			}
			if platformClass != nil && platformClass.Latitude != nil && platformClass.Longitude != nil {
				lat, lng = platformClass.Latitude, platformClass.Longitude
				if radius == nil {
					radius = platformClass.RadiusM
				}
			} else if platformSchool.Latitude != nil && platformSchool.Longitude != nil {
				lat, lng = platformSchool.Latitude, platformSchool.Longitude
			}
			if radius == nil && platformClass != nil && platformClass.RadiusM != nil {
				radius = platformClass.RadiusM
			}
			if radius == nil && platformSchool.RadiusM != nil {
				radius = platformSchool.RadiusM
			}
		}
	}
	if lat == nil || lng == nil {
		return nil, nil, nil
	}
	if radius == nil {
		r := cfg.GeofenceRadiusM
		if r <= 0 {
			r = 100
		}
		radius = &r
	}
	return lat, lng, radius
}

func (uc *Usecase) activateCheckin(ctx context.Context, sc scope.Scope, orgID string, session *Session, class *ClassInfo, mode string, now time.Time) error {
	if session.Status != "draft" {
		return apperr.PreconditionFailed("Sesi presensi sudah dikunci")
	}
	mode = strings.ToLower(strings.TrimSpace(mode))
	if mode == "" || mode == "manual" {
		mode = "qr"
	}
	if mode != "qr" && mode != "push" && mode != "both" {
		return apperr.BadRequest("mode check-in harus qr, push, atau both")
	}
	cfg := uc.resolveConfig(ctx, orgID)
	if !cfg.CheckinEnabled {
		return apperr.PreconditionFailed("Check-in siswa belum diaktifkan untuk sekolah ini")
	}
	if (mode == "push" || mode == "both") && !cfg.PushCheckinEnabled {
		return apperr.PreconditionFailed("Check-in push belum diaktifkan untuk sekolah ini")
	}
	geoLat, geoLng, geoRadius := uc.resolveGeofence(ctx, class, cfg)
	if cfg.GeofenceEnabled && cfg.GeofenceRequiredForCheckin && (geoLat == nil || geoLng == nil) {
		return apperr.PreconditionFailed("Titik lokasi sekolah/kelas belum diatur untuk geofence")
	}
	rotation := cfg.QRRotationSeconds
	if rotation <= 0 {
		rotation = 20
	}
	window := cfg.CheckinWindowMinutes
	if window <= 0 {
		window = 30
	}
	secret, err := NewQRSecret()
	if err != nil {
		return apperr.Internal("gagal membuat token QR")
	}
	deadline := now.Add(time.Duration(window) * time.Minute)
	if !cfg.GeofenceEnabled {
		geoLat, geoLng, geoRadius = nil, nil, nil
	}
	if err := uc.repo.UpdateSessionCheckin(ctx, session.ID, now, sc.UserID, deadline, secret, rotation, geoLat, geoLng, geoRadius, mode); err != nil {
		return err
	}
	session.OpenedAt = &now
	session.ClosedAt = nil
	session.CheckinEnabled = true
	session.CheckinDeadline = &deadline
	session.QRSecret = secret
	session.QRRotationSeconds = &rotation
	session.GeoLat, session.GeoLng, session.GeoRadiusM = geoLat, geoLng, geoRadius
	session.CheckinMode = mode
	return nil
}

// ReplaceRoster replaces the class roster read-model (synced from SIS/platform).
func (uc *Usecase) ReplaceRoster(ctx context.Context, classID string, inputs []RosterInput) ([]*RosterStudent, error) {
	sc, orgID, err := caller(ctx, rbac.AttendanceWrite)
	if err != nil {
		return nil, err
	}
	class, err := uc.requireClassAccess(ctx, sc, orgID, classID)
	if err != nil {
		return nil, err
	}
	seen := map[string]bool{}
	students := make([]*RosterStudent, 0, len(inputs))
	now := uc.now().UTC()
	for _, in := range inputs {
		sid := strings.TrimSpace(in.StudentID)
		if !validate.IsUUID(sid) {
			return nil, apperr.BadRequest("student_id tidak valid")
		}
		if seen[sid] {
			return nil, apperr.BadRequest("student_id duplikat")
		}
		seen[sid] = true
		uid := strings.TrimSpace(in.UserID)
		if uid != "" && !validate.IsUUID(uid) {
			return nil, apperr.BadRequest("user_id tidak valid")
		}
		nama, ok := validate.OptionalText(in.FullName, 200)
		if !ok {
			return nil, apperr.BadRequest("full_name maksimal 200 karakter")
		}
		if nama == "" {
			nama = "Siswa"
		}
		students = append(students, &RosterStudent{
			ID: uuidNew(), OrgID: orgID, SchoolID: class.SchoolID, ClassID: class.ID,
			StudentID: sid, NIS: strings.TrimSpace(in.NIS), FullName: nama, UserID: uid, UpdatedAt: now,
		})
	}
	if err := uc.repo.ReplaceRoster(ctx, orgID, class.SchoolID, class.ID, students); err != nil {
		return nil, err
	}
	return uc.repo.ListRoster(ctx, orgID, class.ID)
}

// GetRoster returns the class roster.
func (uc *Usecase) GetRoster(ctx context.Context, classID string) ([]*RosterStudent, error) {
	sc, orgID, err := caller(ctx, rbac.AttendanceRead)
	if err != nil {
		return nil, err
	}
	class, err := uc.loadClass(ctx, sc, orgID, classID)
	if err != nil {
		return nil, err
	}
	if err := uc.checkClassReadScope(ctx, sc, orgID, class.ID); err != nil {
		return nil, err
	}
	return uc.repo.ListRoster(ctx, orgID, class.ID)
}

func validateGeofenceInput(lat, lng *float64, radius *int) error {
	if (lat == nil) != (lng == nil) {
		return apperr.BadRequest("latitude dan longitude harus diisi bersamaan atau dikosongkan")
	}
	if lat != nil && !ValidCoordinates(lat, lng) {
		return apperr.BadRequest("Koordinat tidak valid")
	}
	if radius != nil && (*radius < 10 || *radius > 5000) {
		return apperr.BadRequest("radius_m harus 10–5000")
	}
	return nil
}

// SetClassGeofence updates the attendance class geofence override.
func (uc *Usecase) SetClassGeofence(ctx context.Context, classID, roomName string, lat, lng *float64, radius *int) (*ClassGeo, error) {
	sc, orgID, err := caller(ctx, rbac.ClassManage)
	if err != nil {
		return nil, err
	}
	class, err := uc.loadClass(ctx, sc, orgID, classID)
	if err != nil {
		return nil, err
	}
	if err := uc.checkClassReadScope(ctx, sc, orgID, class.ID); err != nil {
		return nil, err
	}
	if err := validateGeofenceInput(lat, lng, radius); err != nil {
		return nil, err
	}
	room, ok := validate.OptionalText(roomName, 120)
	if !ok {
		return nil, apperr.BadRequest("room_name maksimal 120 karakter")
	}
	if err := uc.repo.UpdateClassGeofence(ctx, orgID, class.ID, room, lat, lng, radius); err != nil {
		return nil, mapRepoErr(err, "kelas tidak ditemukan")
	}
	return &ClassGeo{ClassID: class.ID, OrgID: orgID, SchoolID: class.SchoolID, RoomName: room, Latitude: lat, Longitude: lng, RadiusM: radius}, nil
}

// ListSessions lists attendance sessions in scope.
func (uc *Usecase) ListSessions(ctx context.Context, classID string) ([]*Session, error) {
	sc, orgID, err := caller(ctx, rbac.AttendanceRead)
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(classID) != "" {
		class, err := uc.loadClass(ctx, sc, orgID, classID)
		if err != nil {
			return nil, err
		}
		if err := uc.checkClassReadScope(ctx, sc, orgID, class.ID); err != nil {
			return nil, err
		}
	}
	rows, err := uc.repo.ListSessions(ctx, orgID, strings.TrimSpace(classID))
	if err != nil {
		return nil, err
	}
	teacherSet, err := uc.teacherClassSet(ctx, sc, orgID)
	if err != nil {
		return nil, err
	}
	visibleCache := map[string]bool{}
	now := uc.now().UTC()
	out := make([]*Session, 0, len(rows))
	for _, row := range rows {
		if !sc.CanAccessSchool(row.SchoolID) {
			continue
		}
		if teacherSet != nil && !teacherSet[row.ClassID] {
			continue
		}
		if hasRole(sc, "student") || hasRole(sc, "parent") {
			visible, ok := visibleCache[row.ClassID]
			if !ok {
				visible, err = uc.classVisibleTo(ctx, sc, orgID, row.ClassID)
				if err != nil {
					return nil, err
				}
				visibleCache[row.ClassID] = visible
			}
			if !visible {
				continue
			}
		}
		uc.hydrateSession(row, now)
		out = append(out, row)
	}
	return out, nil
}

// GetSession returns one session in scope.
func (uc *Usecase) GetSession(ctx context.Context, sessionID string) (*Session, error) {
	sc, orgID, err := caller(ctx, rbac.AttendanceRead)
	if err != nil {
		return nil, err
	}
	session, err := uc.loadSessionScoped(ctx, sc, orgID, sessionID)
	if err != nil {
		return nil, err
	}
	if err := uc.checkClassReadScope(ctx, sc, orgID, session.ClassID); err != nil {
		return nil, err
	}
	return session, nil
}

// CreateSession get-or-creates a session, binding timetable slot bounds.
func (uc *Usecase) CreateSession(ctx context.Context, in CreateSessionInput) (*Session, error) {
	sc, orgID, err := caller(ctx, rbac.AttendanceWrite)
	if err != nil {
		return nil, err
	}
	class, err := uc.requireClassAccess(ctx, sc, orgID, in.ClassID)
	if err != nil {
		return nil, err
	}
	sessionDate := strings.TrimSpace(in.SessionDate)
	day, err := time.Parse("2006-01-02", sessionDate)
	if err != nil {
		return nil, apperr.BadRequest("session_date harus YYYY-MM-DD")
	}
	subjectID := strings.TrimSpace(in.SubjectID)
	if subjectID != "" && !validate.IsUUID(subjectID) {
		return nil, apperr.BadRequest("subject_id tidak valid")
	}
	var slot *SlotInfo
	slotID := strings.TrimSpace(in.TimetableSlotID)
	if slotID != "" {
		if !validate.IsUUID(slotID) {
			return nil, apperr.BadRequest("timetable_slot_id tidak valid")
		}
		slot, err = uc.repo.GetSlot(ctx, orgID, slotID)
		if err != nil {
			if errors.Is(err, repoerr.ErrNotFound) {
				return nil, apperr.BadRequest("slot jadwal tidak ditemukan di kelas ini")
			}
			return nil, err
		}
		if slot.ClassID != class.ID {
			return nil, apperr.BadRequest("slot jadwal tidak ditemukan di kelas ini")
		}
		if !rbac.HasOrgLevelRole(sc.Roles) && !hasRole(sc, "principal") {
			if slot.TeacherID != "" && slot.TeacherID != sc.UserID {
				return nil, apperr.PermissionDenied("Bukan guru pada slot jadwal ini")
			}
		}
	} else {
		weekday := (int(day.Weekday()) + 6) % 7
		candidates, err := uc.repo.ListClassDaySlots(ctx, orgID, class.ID, weekday)
		if err != nil {
			return nil, err
		}
		if subjectID != "" {
			filtered := make([]*SlotInfo, 0, len(candidates))
			for _, c := range candidates {
				if c.SubjectID == subjectID {
					filtered = append(filtered, c)
				}
			}
			candidates = filtered
		}
		if !rbac.HasOrgLevelRole(sc.Roles) && !hasRole(sc, "principal") {
			mine := make([]*SlotInfo, 0, len(candidates))
			for _, c := range candidates {
				if c.TeacherID == sc.UserID {
					mine = append(mine, c)
				}
			}
			if len(mine) > 0 {
				candidates = mine
			}
		}
		if len(candidates) == 1 {
			slot = candidates[0]
		}
	}
	if slot != nil && subjectID == "" {
		subjectID = slot.SubjectID
	}
	var periodStart, periodEnd *time.Time
	if slot != nil {
		start, end, err := LessonPeriodBounds(sessionDate, slot.StartTime, slot.EndTime, uc.settings.Timezone)
		if err != nil {
			return nil, ruleErr(err)
		}
		periodStart, periodEnd = &start, &end
	}
	slotID = ""
	if slot != nil {
		slotID = slot.ID
	}
	existing, err := uc.repo.FindSessionByIdentity(ctx, orgID, class.ID, sessionDate, subjectID, slotID)
	if err != nil && !errors.Is(err, repoerr.ErrNotFound) {
		return nil, err
	}
	now := uc.now().UTC()
	var session *Session
	if existing != nil {
		session = existing
		if slot != nil && session.PeriodEndAt == nil {
			if err := uc.repo.UpdateSessionSchedule(ctx, orgID, session.ID, slot.ID, periodStart, periodEnd); err != nil {
				return nil, err
			}
			session.TimetableSlotID, session.PeriodStartAt, session.PeriodEndAt = slot.ID, periodStart, periodEnd
		}
	} else {
		session = &Session{
			ID: uuidNew(), OrgID: orgID, SchoolID: class.SchoolID, ClassID: class.ID,
			SubjectID: subjectID, SessionDate: sessionDate, Status: "draft",
			CheckinMode: "manual", RecordedBy: sc.UserID, TimetableSlotID: slotID,
			PeriodStartAt: periodStart, PeriodEndAt: periodEnd, ClassName: class.Name,
			CreatedAt: now, UpdatedAt: now,
		}
		if err := uc.repo.CreateSession(ctx, session); err != nil {
			if errors.Is(err, repoerr.ErrConflict) {
				existing, findErr := uc.repo.FindSessionByIdentity(ctx, orgID, class.ID, sessionDate, subjectID, slotID)
				if findErr != nil {
					return nil, findErr
				}
				session = existing
			} else {
				return nil, mapRepoErr(err, "sesi tidak ditemukan")
			}
		} else {
			_ = uc.addHistory(ctx, orgID, class.SchoolID, ModelSession, session.ID, "created", map[string]any{
				"after": map[string]any{
					"classId": class.ID, "subjectId": subjectID, "sessionDate": sessionDate,
					"timetableSlotId": slotID,
				},
			}, nil, sc.UserID)
		}
	}
	if in.CheckinEnabled {
		reloaded, err := uc.repo.GetSession(ctx, orgID, session.ID)
		if err != nil {
			return nil, err
		}
		if err := uc.activateCheckin(ctx, sc, orgID, reloaded, class, in.CheckinMode, now); err != nil {
			return nil, err
		}
		session = reloaded
	}
	// Refresh hydrated details.
	final, err := uc.repo.GetSession(ctx, orgID, session.ID)
	if err != nil {
		return nil, err
	}
	uc.hydrateSession(final, uc.now().UTC())
	return final, nil
}

// StartCheckin opens/extends the check-in window for a draft session.
func (uc *Usecase) StartCheckin(ctx context.Context, sessionID, mode string) (*Session, error) {
	sc, orgID, err := caller(ctx, rbac.AttendanceWrite)
	if err != nil {
		return nil, err
	}
	session, err := uc.loadSessionScoped(ctx, sc, orgID, sessionID)
	if err != nil {
		return nil, err
	}
	class, err := uc.requireClassAccess(ctx, sc, orgID, session.ClassID)
	if err != nil {
		return nil, err
	}
	if err := uc.activateCheckin(ctx, sc, orgID, session, class, mode, uc.now().UTC()); err != nil {
		return nil, err
	}
	final, err := uc.repo.GetSession(ctx, orgID, session.ID)
	if err != nil {
		return nil, err
	}
	uc.hydrateSession(final, uc.now().UTC())
	return final, nil
}

// GetSessionQRToken issues a dynamic HMAC QR token for a teacher/admin.
func (uc *Usecase) GetSessionQRToken(ctx context.Context, sessionID string) (*QrToken, error) {
	sc, orgID, err := caller(ctx, rbac.AttendanceWrite)
	if err != nil {
		return nil, err
	}
	session, err := uc.loadSessionForWrite(ctx, sc, orgID, sessionID)
	if err != nil {
		return nil, err
	}
	if session.Status != "draft" {
		return nil, apperr.PreconditionFailed("Sesi presensi sudah dikunci")
	}
	if !session.CheckinEnabled || session.OpenedAt == nil || session.CheckinDeadline == nil {
		return nil, apperr.PreconditionFailed("Check-in belum dibuka")
	}
	if session.CheckinMode != "qr" && session.CheckinMode != "both" {
		return nil, apperr.PreconditionFailed("Sesi ini tidak memakai QR")
	}
	now := uc.now().UTC()
	if !now.Before(*session.CheckinDeadline) {
		return nil, apperr.New(http.StatusConflict, "SESSION_CLOSED", "Jendela check-in sudah berakhir")
	}
	if session.QRSecret == "" {
		return nil, apperr.PreconditionFailed("Check-in belum dibuka")
	}
	rotation := 20
	if session.QRRotationSeconds != nil && *session.QRRotationSeconds > 0 {
		rotation = *session.QRRotationSeconds
	}
	cfg := uc.resolveConfig(ctx, orgID)
	bucket, err := BucketFor(now, rotation)
	if err != nil {
		return nil, apperr.BadRequest("rotation_seconds tidak valid")
	}
	token := MakeQRToken(session.ID, session.QRSecret, bucket)
	expires := TokenExpiresAt(now, rotation, cfg.QRTTLGraceBuckets)
	return &QrToken{
		Token: token, ExpiresAt: expires.Format(time.RFC3339),
		RotationSeconds: rotation, CheckinDeadline: session.CheckinDeadline.UTC().Format(time.RFC3339),
	}, nil
}

func (uc *Usecase) addHistory(ctx context.Context, orgID, schoolID, modelType, modelID, action string, changes map[string]any, meta map[string]any, actorID string) error {
	if changes == nil {
		changes = map[string]any{}
	}
	if meta == nil {
		meta = map[string]any{}
	}
	changesRaw, _ := json.Marshal(changes)
	metaRaw, _ := json.Marshal(meta)
	reason, _ := meta["reason"].(string)
	h := &History{
		ID: uuidNew(), OrgID: orgID, SchoolID: schoolID, ModelType: modelType, ModelID: modelID,
		Action: action, ChangesJSON: string(changesRaw), MetaJSON: string(metaRaw), Reason: reason,
		ActorUserID: actorID, CreatedAt: uc.now().UTC(),
	}
	return uc.repo.AddHistory(ctx, h)
}

func metaReason(reason string) map[string]any {
	if strings.TrimSpace(reason) != "" {
		return map[string]any{"reason": strings.TrimSpace(reason)}
	}
	return map[string]any{}
}

func (uc *Usecase) hydrateAttachments(ctx context.Context, orgID string, records []*Record) error {
	if len(records) == 0 {
		return nil
	}
	ids := make([]string, 0, len(records))
	for _, rec := range records {
		ids = append(ids, rec.ID)
	}
	atts, err := uc.repo.ListAttachments(ctx, orgID, ids)
	if err != nil {
		return err
	}
	byRecord := map[string][]*Attachment{}
	for _, att := range atts {
		att.URL = uc.objectURL(att.StorageKey)
		byRecord[att.RecordID] = append(byRecord[att.RecordID], att)
	}
	hist, err := uc.repo.ListHistories(ctx, orgID, ModelRecord, ids)
	if err != nil {
		return err
	}
	byHistory := map[string][]*History{}
	for _, h := range hist {
		byHistory[h.ModelID] = append(byHistory[h.ModelID], h)
	}
	for _, rec := range records {
		rec.Attachments = byRecord[rec.ID]
		if rec.Attachments == nil {
			rec.Attachments = []*Attachment{}
		}
		rec.History = byHistory[rec.ID]
		if rec.History == nil {
			rec.History = []*History{}
		}
	}
	return nil
}

// ListRecords lists attendance records in a session (student/parent restricted).
func (uc *Usecase) ListRecords(ctx context.Context, sessionID string) ([]*Record, error) {
	sc, orgID, err := caller(ctx, rbac.AttendanceRead)
	if err != nil {
		return nil, err
	}
	session, err := uc.loadSessionScoped(ctx, sc, orgID, sessionID)
	if err != nil {
		return nil, err
	}
	var allowed []string
	if hasRole(sc, "student") || hasRole(sc, "parent") {
		if hasRole(sc, "student") {
			if uc.platform != nil {
				if st, err := uc.platform.GetStudentByUser(ctx, sc.UserID); err == nil && st != nil {
					allowed = []string{st.ID}
				}
			}
		} else if uc.platform != nil {
			if children, err := uc.platform.ListChildren(ctx, sc.UserID); err == nil {
				allowed = children
			}
		}
		if allowed == nil {
			allowed = []string{}
		}
	}
	rows, err := uc.repo.ListRecords(ctx, orgID, session.ID, allowed)
	if err != nil {
		return nil, err
	}
	if err := uc.hydrateAttachments(ctx, orgID, rows); err != nil {
		return nil, err
	}
	return rows, nil
}

// GetRecordHistory returns the change history for one attendance record.
func (uc *Usecase) GetRecordHistory(ctx context.Context, recordID string) ([]*History, error) {
	sc, orgID, err := caller(ctx, rbac.AttendanceRead)
	if err != nil {
		return nil, err
	}
	if !validate.IsUUID(recordID) {
		return nil, apperr.BadRequest("record_id tidak valid")
	}
	record, err := uc.repo.GetRecord(ctx, orgID, recordID)
	if err != nil {
		if errors.Is(err, repoerr.ErrNotFound) {
			return nil, apperr.NotFound("record tidak ditemukan")
		}
		return nil, err
	}
	session, err := uc.loadSessionScoped(ctx, sc, orgID, record.SessionID)
	if err != nil {
		return nil, err
	}
	if hasRole(sc, "student") || hasRole(sc, "parent") {
		if err := uc.allowStudentAccess(ctx, sc, record.StudentID); err != nil {
			return nil, apperr.NotFound("record tidak ditemukan")
		}
	} else if _, err := uc.requireClassAccess(ctx, sc, orgID, session.ClassID); err != nil {
		return nil, err
	}
	rows, err := uc.repo.ListHistories(ctx, orgID, ModelRecord, []string{record.ID})
	if err != nil {
		return nil, err
	}
	if rows == nil {
		rows = []*History{}
	}
	return rows, nil
}

// SubmitAttendance submits a bulk attendance grid with edit-reason history.
func (uc *Usecase) SubmitAttendance(ctx context.Context, sessionID string, items []AttendanceItemInput, source, reason string) error {
	sc, orgID, err := caller(ctx, rbac.AttendanceWrite)
	if err != nil {
		return err
	}
	source = strings.ToLower(strings.TrimSpace(source))
	if source == "" {
		source = "manual"
	}
	if !ValidSource(source) {
		return apperr.BadRequest("source tidak valid")
	}
	validatedItems := make([]AttendanceItemInput, 0, len(items))
	for _, it := range items {
		it.StudentID = strings.TrimSpace(it.StudentID)
		if !validate.IsUUID(it.StudentID) {
			return apperr.BadRequest("student_id tidak valid")
		}
		if err := ValidateStatusAndNote(it.Status, it.Note); err != nil {
			return apperr.BadRequest(err.Error())
		}
		if strings.TrimSpace(it.Source) != "" {
			src := strings.ToLower(strings.TrimSpace(it.Source))
			if !ValidSource(src) {
				return apperr.BadRequest("source item tidak valid")
			}
			it.Source = src
		}
		if strings.TrimSpace(it.ArrivedAt) != "" {
			if _, err := ParseArrivedAt(it.ArrivedAt); err != nil {
				return ruleErr(err)
			}
		}
		validatedItems = append(validatedItems, it)
	}
	session, err := uc.loadSessionForWrite(ctx, sc, orgID, sessionID)
	if err != nil {
		return err
	}
	now := uc.now().UTC()
	requiresReason := EditRequiresReason(now, session.PeriodEndAt, session.SubmittedAt)
	cleanReason, err := ResolveEditReason(requiresReason, reason)
	if err != nil {
		return ruleErr(err)
	}
	if len(validatedItems) == 0 {
		cfg := uc.resolveConfig(ctx, orgID)
		if !cfg.AllowEmptySubmit {
			return apperr.BadRequest("empty submit not allowed")
		}
	}
	existing, err := uc.repo.ListRecords(ctx, orgID, session.ID, nil)
	if err != nil {
		return err
	}
	existingMap := map[string]*Record{}
	for _, r := range existing {
		existingMap[r.StudentID] = r
	}
	for _, it := range validatedItems {
		before := existingMap[it.StudentID]
		provided, _ := ParseArrivedAt(it.ArrivedAt)
		arrivedAt := ResolveArrivedAt(it.Status, provided, now)
		itemSource := source
		if it.Source != "" {
			itemSource = it.Source
		}
		recordID := uuidNew()
		src := itemSource
		if before != nil {
			recordID = before.ID
			if before.Status == it.Status && before.Note == it.Note &&
				(before.Source == "qr" || before.Source == "push" || before.Source == "system" || before.Source == "voice") {
				src = before.Source
			}
		}
		rec := &Record{
			ID: recordID, OrgID: orgID, SchoolID: session.SchoolID, SessionID: session.ID,
			StudentID: it.StudentID, Status: it.Status, Note: strings.TrimSpace(it.Note),
			Source: src, ArrivedAt: arrivedAt, EditedBy: sc.UserID, EditedAt: &now,
			CreatedAt: now, UpdatedAt: now,
		}
		if before != nil {
			rec.CreatedAt = before.CreatedAt
		}
		if err := uc.repo.UpsertRecord(ctx, rec); err != nil {
			return mapRepoErr(err, "record tidak ditemukan")
		}
		if before == nil || before.Status != it.Status {
			uc.notifyLateOrAbsent(ctx, session, it.StudentID, it.Status)
		}
		beforeState := map[string]any(nil)
		if before != nil {
			beforeState = map[string]any{
				"status": before.Status, "note": before.Note, "source": before.Source,
				"arrivedAt": formatTimePtr(before.ArrivedAt),
			}
		}
		afterState := map[string]any{
			"status": it.Status, "note": strings.TrimSpace(it.Note), "source": src,
			"arrivedAt": formatTimePtr(arrivedAt),
		}
		changed := before == nil || beforeState["status"] != afterState["status"] ||
			beforeState["note"] != afterState["note"] || beforeState["source"] != afterState["source"] ||
			beforeState["arrivedAt"] != afterState["arrivedAt"]
		if changed || cleanReason != "" {
			changes := map[string]any{"after": afterState}
			if before != nil {
				changes["before"] = beforeState
			}
			meta := metaReason(cleanReason)
			meta["sessionId"] = session.ID
			meta["studentId"] = it.StudentID
			meta["source"] = src
			action := "created"
			if before != nil {
				action = "updated"
			}
			if err := uc.addHistory(ctx, orgID, session.SchoolID, ModelRecord, recordID, action, changes, meta, sc.UserID); err != nil {
				return err
			}
		}
	}
	if err := uc.repo.MarkSessionSubmitted(ctx, orgID, session.ID, now); err != nil {
		return err
	}
	if session.Status == "submitted" || cleanReason != "" {
		meta := metaReason(cleanReason)
		meta["source"] = source
		meta["count"] = len(validatedItems)
		_ = uc.addHistory(ctx, orgID, session.SchoolID, ModelSession, session.ID, "updated",
			map[string]any{"before": map[string]any{"status": session.Status}, "after": map[string]any{"status": "submitted"}},
			meta, sc.UserID)
	}
	return nil
}

// RecordAttendance upserts one attendance record.
func (uc *Usecase) RecordAttendance(ctx context.Context, sessionID, studentID, status, note, arrivedAt, reason string) error {
	sc, orgID, err := caller(ctx, rbac.AttendanceWrite)
	if err != nil {
		return err
	}
	if !validate.IsUUID(studentID) {
		return apperr.BadRequest("student_id tidak valid")
	}
	if err := ValidateStatusAndNote(status, note); err != nil {
		return apperr.BadRequest(err.Error())
	}
	session, err := uc.loadSessionForWrite(ctx, sc, orgID, sessionID)
	if err != nil {
		return err
	}
	now := uc.now().UTC()
	requiresReason := EditRequiresReason(now, session.PeriodEndAt, session.SubmittedAt)
	cleanReason, err := ResolveEditReason(requiresReason, reason)
	if err != nil {
		return ruleErr(err)
	}
	provided, err := ParseArrivedAt(arrivedAt)
	if err != nil {
		return ruleErr(err)
	}
	arrival := ResolveArrivedAt(status, provided, now)
	before, err := uc.repo.GetRecordBySessionStudent(ctx, orgID, session.ID, studentID)
	if err != nil && !errors.Is(err, repoerr.ErrNotFound) {
		return err
	}
	recordID := uuidNew()
	createdAt := now
	if before != nil {
		recordID = before.ID
		createdAt = before.CreatedAt
	}
	rec := &Record{
		ID: recordID, OrgID: orgID, SchoolID: session.SchoolID, SessionID: session.ID,
		StudentID: studentID, Status: status, Note: strings.TrimSpace(note), Source: "manual",
		ArrivedAt: arrival, EditedBy: sc.UserID, EditedAt: &now, CreatedAt: createdAt, UpdatedAt: now,
	}
	if before != nil && before.Source != "" {
		rec.Source = before.Source
	}
	if err := uc.repo.UpsertRecord(ctx, rec); err != nil {
		return mapRepoErr(err, "record tidak ditemukan")
	}
	if before == nil || before.Status != status {
		uc.notifyLateOrAbsent(ctx, session, studentID, status)
	}
	afterState := map[string]any{"status": status, "note": strings.TrimSpace(note), "arrivedAt": formatTimePtr(arrival)}
	changes := map[string]any{"after": afterState}
	action := "created"
	if before != nil {
		action = "updated"
		changes["before"] = map[string]any{
			"status": before.Status, "note": before.Note, "arrivedAt": formatTimePtr(before.ArrivedAt),
		}
	}
	meta := metaReason(cleanReason)
	meta["sessionId"] = session.ID
	meta["studentId"] = studentID
	if before == nil || cleanReason != "" || before.Status != status || before.Note != note ||
		formatTimePtr(before.ArrivedAt) != formatTimePtr(arrival) {
		if err := uc.addHistory(ctx, orgID, session.SchoolID, ModelRecord, recordID, action, changes, meta, sc.UserID); err != nil {
			return err
		}
	}
	return nil
}

// SubmitExcuse files an izin/sakit request for one session. A pending request
// from the same student/session is updated in place instead of duplicated.
func (uc *Usecase) SubmitExcuse(ctx context.Context, sessionID, studentID, status, note string) (*Excuse, error) {
	sc, orgID, err := caller(ctx, "")
	if err != nil {
		return nil, err
	}
	if status != "izin" && status != "sakit" {
		return nil, apperr.BadRequest("status excuse harus izin atau sakit")
	}
	note, ok := validate.OptionalText(note, 500)
	if !ok || note == "" {
		return nil, apperr.BadRequest("keterangan excuse wajib diisi (maks 500 karakter)")
	}
	studentID = strings.TrimSpace(studentID)
	if hasRole(sc, "student") {
		st, _, err := uc.requirePlatformStudentByUser(ctx, sc.UserID)
		if err != nil {
			return nil, err
		}
		if studentID != "" && studentID != st.ID {
			return nil, apperr.NotFound("siswa tidak ditemukan/out-of-scope")
		}
		studentID = st.ID
	} else if hasRole(sc, "parent") {
		if studentID == "" || !validate.IsUUID(studentID) {
			return nil, apperr.BadRequest("student_id wajib diisi")
		}
		if err := uc.allowStudentAccess(ctx, sc, studentID); err != nil {
			return nil, err
		}
	} else {
		return nil, apperr.PermissionDenied("hanya siswa/orang tua yang dapat mengajukan excuse")
	}
	session, err := uc.loadSessionScoped(ctx, sc, orgID, sessionID)
	if err != nil {
		return nil, err
	}
	if _, err := uc.repo.FindRosterStudent(ctx, orgID, session.ClassID, studentID); err != nil {
		if errors.Is(err, repoerr.ErrNotFound) {
			return nil, apperr.PermissionDenied("tidak terdaftar di kelas ini")
		}
		return nil, err
	}
	now := uc.now().UTC()
	existing, err := uc.repo.FindPendingExcuse(ctx, orgID, session.ID, studentID)
	if err != nil && !errors.Is(err, repoerr.ErrNotFound) {
		return nil, err
	}
	var excuse *Excuse
	if existing != nil {
		existing.Status, existing.Note, existing.SubmittedBy, existing.UpdatedAt = status, note, sc.UserID, now
		if err := uc.repo.UpdateExcuse(ctx, existing); err != nil {
			return nil, err
		}
		excuse = existing
	} else {
		excuse = &Excuse{
			ID: uuidNew(), OrgID: orgID, SchoolID: session.SchoolID, SessionID: session.ID,
			ClassID: session.ClassID, StudentID: studentID, Status: status, Note: note,
			State: "pending", SubmittedBy: sc.UserID, CreatedAt: now, UpdatedAt: now,
		}
		if err := uc.repo.CreateExcuse(ctx, excuse); err != nil {
			return nil, err
		}
	}
	uc.notifyExcuseSubmitted(ctx, excuse)
	return excuse, nil
}

func (uc *Usecase) notifyExcuseSubmitted(ctx context.Context, excuse *Excuse) {
	teacherIDs, err := uc.repo.ClassTeacherUserIDs(ctx, excuse.OrgID, excuse.ClassID)
	if err != nil {
		return
	}
	for _, uid := range teacherIDs {
		// shortcut: best-effort fan-out, no retry/outbox yet (see README).
		_ = uc.notifier.Notify(ctx, integration.Event{
			Type: integration.EventAttendanceExcuseSubmit, UserID: uid, SchoolID: excuse.SchoolID,
			Title: "Pengajuan izin/sakit siswa", Body: excuse.Note,
			Link: "/attendance?classId=" + excuse.ClassID,
		})
	}
}

// ListExcuses lists excuses for a class (teacher/admin view).
func (uc *Usecase) ListExcuses(ctx context.Context, classID, state string) ([]*Excuse, error) {
	sc, orgID, err := caller(ctx, rbac.AttendanceRead)
	if err != nil {
		return nil, err
	}
	if hasRole(sc, "student") || hasRole(sc, "parent") {
		return nil, apperr.PermissionDenied("daftar excuse hanya untuk guru/admin")
	}
	class, err := uc.loadClass(ctx, sc, orgID, classID)
	if err != nil {
		return nil, err
	}
	if err := uc.checkClassReadScope(ctx, sc, orgID, class.ID); err != nil {
		return nil, err
	}
	return uc.repo.ListExcuses(ctx, orgID, class.ID, strings.ToLower(strings.TrimSpace(state)))
}

// DecideExcuse approves/rejects a pending excuse. Approval upserts the
// attendance record with the requested izin/sakit status.
func (uc *Usecase) DecideExcuse(ctx context.Context, excuseID, decision string) (*Excuse, error) {
	sc, orgID, err := caller(ctx, rbac.AttendanceWrite)
	if err != nil {
		return nil, err
	}
	if decision != "approved" && decision != "rejected" {
		return nil, apperr.BadRequest("decision harus approved atau rejected")
	}
	if !validate.IsUUID(excuseID) {
		return nil, apperr.BadRequest("excuse_id tidak valid")
	}
	excuse, err := uc.repo.GetExcuse(ctx, orgID, excuseID)
	if err != nil {
		if errors.Is(err, repoerr.ErrNotFound) {
			return nil, apperr.NotFound("excuse tidak ditemukan")
		}
		return nil, err
	}
	if !sc.CanAccessSchool(excuse.SchoolID) {
		return nil, apperr.NotFound("excuse tidak ditemukan")
	}
	if err := uc.checkClassReadScope(ctx, sc, orgID, excuse.ClassID); err != nil {
		return nil, err
	}
	if excuse.State != "pending" {
		return nil, apperr.Conflict("excuse sudah diputuskan")
	}
	if decision == "approved" {
		if err := uc.RecordAttendance(ctx, excuse.SessionID, excuse.StudentID, excuse.Status, excuse.Note, "", "pengajuan izin/sakit disetujui"); err != nil {
			return nil, err
		}
	}
	now := uc.now().UTC()
	excuse.State, excuse.DecidedBy, excuse.DecidedAt, excuse.UpdatedAt = decision, sc.UserID, &now, now
	if err := uc.repo.UpdateExcuse(ctx, excuse); err != nil {
		return nil, err
	}
	return excuse, nil
}

// GetLive returns live check-in + record state for the teacher monitor.
func (uc *Usecase) GetLive(ctx context.Context, sessionID string) (*Live, error) {
	sc, orgID, err := caller(ctx, "")
	if err != nil {
		return nil, err
	}
	if !rbac.Has(sc.Roles, rbac.AttendanceWrite) && !rbac.Has(sc.Roles, rbac.AttendanceOverride) {
		return nil, apperr.PermissionDenied("Tidak boleh melihat daftar live presensi")
	}
	session, err := uc.loadSessionForWrite(ctx, sc, orgID, sessionID)
	if err != nil {
		return nil, err
	}
	roster, err := uc.repo.ListRoster(ctx, orgID, session.ClassID)
	if err != nil {
		return nil, err
	}
	records, err := uc.repo.ListRecords(ctx, orgID, session.ID, nil)
	if err != nil {
		return nil, err
	}
	checkins, err := uc.repo.ListCheckins(ctx, orgID, session.ID)
	if err != nil {
		return nil, err
	}
	recByStudent := map[string]*Record{}
	for _, r := range records {
		recByStudent[r.StudentID] = r
	}
	chkByStudent := map[string]*Checkin{}
	for _, c := range checkins {
		chkByStudent[c.StudentID] = c
	}
	students := make([]LiveStudent, 0, len(roster))
	for _, st := range roster {
		rec := recByStudent[st.StudentID]
		chk := chkByStudent[st.StudentID]
		item := LiveStudent{StudentID: st.StudentID, StudentName: st.FullName, NIS: st.NIS}
		if rec != nil {
			item.Status, item.Note, item.Source = rec.Status, rec.Note, rec.Source
		} else if chk != nil {
			item.Status, item.Source = chk.Status, chk.Method
		}
		if chk != nil && rec == nil {
			item.Source = chk.Method
		}
		if rec != nil && chk != nil {
			item.Source = rec.Source
		}
		if chk != nil {
			ts := chk.CheckedInAt.UTC().Format(time.RFC3339)
			item.CheckedInAt = &ts
			item.CheckinMethod = chk.Method
		}
		students = append(students, item)
	}
	return &Live{Session: session, Students: students, CheckinCount: session.CheckinCount}, nil
}

// GetRecap returns monthly per-student attendance counts.
func (uc *Usecase) GetRecap(ctx context.Context, classID string, year, month int) ([]*RecapRow, error) {
	sc, orgID, err := caller(ctx, rbac.AttendanceRead)
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(classID) != "" {
		class, err := uc.loadClass(ctx, sc, orgID, classID)
		if err != nil {
			return nil, err
		}
		if err := uc.checkClassReadScope(ctx, sc, orgID, class.ID); err != nil {
			return nil, err
		}
	} else {
		classID = ""
	}
	now := uc.now().In(uc.location())
	if year <= 0 {
		year = now.Year()
	}
	if month <= 0 {
		month = int(now.Month())
	}
	if month < 1 || month > 12 || year < 2000 || year > 2200 {
		return nil, apperr.BadRequest("year/month tidak valid")
	}
	schoolIDs, wildcard := sc.AllowedSchools()
	if !wildcard && len(schoolIDs) == 0 {
		return []*RecapRow{}, nil
	}
	rows, err := uc.repo.RecapRows(ctx, orgID, year, month, classID, schoolIDs)
	if err != nil {
		return nil, err
	}
	teacherSet, err := uc.teacherClassSet(ctx, sc, orgID)
	if err != nil {
		return nil, err
	}
	var allowedStudents map[string]bool
	if hasRole(sc, "student") || hasRole(sc, "parent") {
		allowedStudents = map[string]bool{}
		if hasRole(sc, "student") && uc.platform != nil {
			if st, err := uc.platform.GetStudentByUser(ctx, sc.UserID); err == nil && st != nil {
				allowedStudents[st.ID] = true
			}
		} else if uc.platform != nil {
			if children, err := uc.platform.ListChildren(ctx, sc.UserID); err == nil {
				for _, cid := range children {
					allowedStudents[cid] = true
				}
			}
		}
	}
	filtered := make([]*RecapRow, 0, len(rows))
	for _, row := range rows {
		if teacherSet != nil && !teacherSet[row.ClassID] {
			continue
		}
		if allowedStudents != nil && !allowedStudents[row.StudentID] {
			continue
		}
		filtered = append(filtered, row)
	}
	rows = filtered
	if rows == nil {
		rows = []*RecapRow{}
	}
	sort.SliceStable(rows, func(i, j int) bool { return rows[i].NIS < rows[j].NIS })
	return rows, nil
}

func sanitizeFileName(name string) string {
	base := filepath.Base(strings.TrimSpace(name))
	if base == "" || base == "." || base == "/" {
		return "lampiran"
	}
	if utf8.RuneCountInString(base) > 180 {
		base = string([]rune(base)[:180])
	}
	return base
}

func extensionOf(name string) string {
	ext := strings.TrimPrefix(strings.ToLower(filepath.Ext(name)), ".")
	if len(ext) == 0 || len(ext) > 8 {
		return "bin"
	}
	for _, ch := range ext {
		if (ch < 'a' || ch > 'z') && (ch < '0' || ch > '9') {
			return "bin"
		}
	}
	return ext
}

func randomHex(n int) (string, error) {
	buf := make([]byte, n)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return hex.EncodeToString(buf), nil
}

// UploadAttachment stores an evidence file in academic storage.
func (uc *Usecase) UploadAttachment(ctx context.Context, fileName, contentType string, data []byte) (*UploadResult, error) {
	sc, orgID, err := caller(ctx, rbac.AttendanceWrite)
	if err != nil {
		return nil, err
	}
	_ = sc
	_ = orgID
	if len(data) == 0 {
		return nil, apperr.BadRequest("file lampiran kosong")
	}
	cfg := uc.resolveConfig(ctx, orgID)
	maxMB := cfg.MaxUploadMB
	if maxMB <= 0 {
		maxMB = 5
	}
	if int64(len(data)) > maxMB*1024*1024 {
		return nil, apperr.New(http.StatusRequestEntityTooLarge, "PAYLOAD_TOO_LARGE", "ukuran lampiran melebihi batas")
	}
	name := sanitizeFileName(fileName)
	randPart, err := randomHex(16)
	if err != nil {
		return nil, apperr.Internal("gagal membuat nama file")
	}
	key := "attendance/" + randPart + "." + extensionOf(name)
	mime := strings.ToLower(strings.TrimSpace(strings.Split(contentType, ";")[0]))
	if mime == "" {
		mime = "application/octet-stream"
	}
	if uc.storage != nil {
		if err := uc.storage.Put(ctx, key, data, mime); err != nil {
			return nil, apperr.Internal("gagal menyimpan lampiran")
		}
	}
	return &UploadResult{
		StorageKey: key, URL: uc.objectURL(key), FileName: name,
		MimeType: mime, SizeBytes: int64(len(data)),
	}, nil
}

// AddAttachment attaches an uploaded evidence file to a record.
func (uc *Usecase) AddAttachment(ctx context.Context, recordID string, in AttachmentInput, reason string) (*Attachment, error) {
	sc, orgID, err := caller(ctx, rbac.AttendanceWrite)
	if err != nil {
		return nil, err
	}
	if !validate.IsUUID(recordID) {
		return nil, apperr.BadRequest("record_id tidak valid")
	}
	key := strings.TrimSpace(in.StorageKey)
	if key == "" || strings.Contains(key, "..") || !strings.HasPrefix(key, "attendance/") || len(key) > 300 {
		return nil, apperr.BadRequest("storage_key tidak valid (harus hasil unggahan attendance/)")
	}
	if uc.storage != nil {
		exists, err := uc.storage.Exists(ctx, key)
		if err != nil || !exists {
			return nil, apperr.BadRequest("File lampiran tidak ditemukan")
		}
	}
	record, err := uc.repo.GetRecord(ctx, orgID, recordID)
	if err != nil {
		if errors.Is(err, repoerr.ErrNotFound) {
			return nil, apperr.NotFound("record tidak ditemukan")
		}
		return nil, err
	}
	session, err := uc.loadSessionForWrite(ctx, sc, orgID, record.SessionID)
	if err != nil {
		return nil, err
	}
	now := uc.now().UTC()
	requiresReason := EditRequiresReason(now, session.PeriodEndAt, session.SubmittedAt)
	cleanReason, err := ResolveEditReason(requiresReason, reason)
	if err != nil {
		return nil, ruleErr(err)
	}
	name := sanitizeFileName(in.FileName)
	mime := strings.ToLower(strings.TrimSpace(in.MimeType))
	if mime == "" {
		mime = "application/octet-stream"
	}
	if len(mime) > 120 {
		mime = mime[:120]
	}
	att := &Attachment{
		ID: uuidNew(), OrgID: orgID, SchoolID: record.SchoolID, RecordID: record.ID,
		StorageKey: key, URL: uc.objectURL(key), FileName: name, MimeType: mime,
		SizeBytes: in.SizeBytes, UploadedBy: sc.UserID, CreatedAt: now,
	}
	if err := uc.repo.CreateAttachment(ctx, att); err != nil {
		return nil, mapRepoErr(err, "record tidak ditemukan")
	}
	meta := metaReason(cleanReason)
	meta["recordId"] = record.ID
	_ = uc.addHistory(ctx, orgID, record.SchoolID, ModelAttachment, att.ID, "created",
		map[string]any{"after": map[string]any{"recordId": record.ID, "storageKey": key, "fileName": name}},
		meta, sc.UserID)
	meta2 := metaReason(cleanReason)
	meta2["sessionId"] = session.ID
	_ = uc.addHistory(ctx, orgID, record.SchoolID, ModelRecord, record.ID, "updated",
		map[string]any{"after": map[string]any{"attachmentId": att.ID, "fileName": name, "storageKey": key}},
		meta2, sc.UserID)
	return att, nil
}

// DeleteAttachment soft-deletes an attendance attachment with history.
func (uc *Usecase) DeleteAttachment(ctx context.Context, attachmentID, reason string) error {
	sc, orgID, err := caller(ctx, rbac.AttendanceWrite)
	if err != nil {
		return err
	}
	if !validate.IsUUID(attachmentID) {
		return apperr.BadRequest("attachment_id tidak valid")
	}
	att, err := uc.repo.GetAttachment(ctx, orgID, attachmentID)
	if err != nil {
		if errors.Is(err, repoerr.ErrNotFound) {
			return apperr.NotFound("lampiran tidak ditemukan")
		}
		return err
	}
	record, err := uc.repo.GetRecord(ctx, orgID, att.RecordID)
	if err != nil {
		return mapRepoErr(err, "record tidak ditemukan")
	}
	session, err := uc.loadSessionForWrite(ctx, sc, orgID, record.SessionID)
	if err != nil {
		return err
	}
	now := uc.now().UTC()
	requiresReason := EditRequiresReason(now, session.PeriodEndAt, session.SubmittedAt)
	cleanReason, err := ResolveEditReason(requiresReason, reason)
	if err != nil {
		return ruleErr(err)
	}
	if err := uc.repo.SoftDeleteAttachment(ctx, orgID, att.ID, now); err != nil {
		return mapRepoErr(err, "lampiran tidak ditemukan")
	}
	meta := metaReason(cleanReason)
	meta["recordId"] = att.RecordID
	_ = uc.addHistory(ctx, orgID, att.SchoolID, ModelAttachment, att.ID, "deleted",
		map[string]any{"before": map[string]any{"recordId": att.RecordID, "storageKey": att.StorageKey}},
		meta, sc.UserID)
	meta2 := metaReason(cleanReason)
	meta2["sessionId"] = session.ID
	_ = uc.addHistory(ctx, orgID, att.SchoolID, ModelRecord, record.ID, "updated",
		map[string]any{"before": map[string]any{"attachmentId": att.ID, "storageKey": att.StorageKey}},
		meta2, sc.UserID)
	return nil
}

// SyncAttendance reconciles offline attendance with last-write-wins conflicts.
func (uc *Usecase) SyncAttendance(ctx context.Context, schoolID, sessionID, idempotencyKey string, items []OfflineItem) (*SyncResult, error) {
	sc, orgID, err := caller(ctx, rbac.AttendanceWrite)
	if err != nil {
		return nil, err
	}
	key := strings.TrimSpace(idempotencyKey)
	if key == "" || len(key) > 120 {
		return nil, apperr.BadRequest("idempotency_key wajib diisi (maks 120)")
	}
	session, err := uc.loadSessionForWrite(ctx, sc, orgID, sessionID)
	if err != nil {
		return nil, err
	}
	schoolID = strings.TrimSpace(schoolID)
	if schoolID == "" {
		schoolID = session.SchoolID
	}
	if !validate.IsUUID(schoolID) {
		return nil, apperr.BadRequest("school_id tidak valid")
	}
	if schoolID != session.SchoolID || !sc.CanAccessSchool(schoolID) {
		return nil, apperr.PermissionDenied("sekolah di luar scope")
	}
	if dup, err := uc.repo.GetSyncLog(ctx, key); err == nil && dup != nil {
		return &SyncResult{
			IdempotencyKey: key, Status: "duplicate_ignored",
			SyncedCount: dup.SyncedCount, ConflictCount: dup.ConflictCount, ConflictsJSON: "[]",
		}, nil
	}
	for _, item := range items {
		if !ValidStatus(item.Status) {
			return nil, apperr.BadRequest("status tidak valid")
		}
		if !validate.IsUUID(item.StudentID) {
			return nil, apperr.BadRequest("student_id tidak valid")
		}
		if item.RecordedAt.IsZero() {
			return nil, apperr.BadRequest("recorded_at wajib diisi")
		}
	}
	existingRows, err := uc.repo.ListRecords(ctx, orgID, session.ID, nil)
	if err != nil {
		return nil, err
	}
	existingMap := map[string]ExistingState{}
	existingByStudent := map[string]*Record{}
	for _, r := range existingRows {
		at := r.UpdatedAt
		if at.IsZero() {
			at = r.CreatedAt
		}
		existingMap[r.StudentID] = ExistingState{Status: r.Status, At: at}
		existingByStudent[r.StudentID] = r
	}
	applied, conflicts := ReconcileOffline(items, existingMap)
	now := uc.now().UTC()
	for _, item := range applied {
		before := existingByStudent[item.StudentID]
		rec := &Record{
			ID: uuidNew(), OrgID: orgID, SchoolID: session.SchoolID, SessionID: session.ID,
			StudentID: item.StudentID, Status: item.Status, Note: item.Notes, Source: "manual",
			CreatedAt: now, UpdatedAt: now,
		}
		if before != nil {
			rec.ID = before.ID
			rec.CreatedAt = before.CreatedAt
			rec.Source = before.Source
			rec.ArrivedAt = before.ArrivedAt
		}
		if err := uc.repo.UpsertRecord(ctx, rec); err != nil {
			return nil, mapRepoErr(err, "record tidak ditemukan")
		}
		if before == nil || before.Status != item.Status {
			uc.notifyLateOrAbsent(ctx, session, item.StudentID, item.Status)
		}
	}
	conflictsRaw, _ := json.Marshal(conflicts)
	log := &SyncLog{
		ID: uuidNew(), OrgID: orgID, SchoolID: schoolID, IdempotencyKey: key, UserID: sc.UserID,
		Status: "applied", SyncedCount: len(applied), ConflictCount: len(conflicts), CreatedAt: now,
	}
	if err := uc.repo.CreateSyncLog(ctx, log); err != nil {
		if errors.Is(err, repoerr.ErrConflict) {
			dup, getErr := uc.repo.GetSyncLog(ctx, key)
			if getErr == nil && dup != nil {
				return &SyncResult{
					IdempotencyKey: key, Status: "duplicate_ignored",
					SyncedCount: dup.SyncedCount, ConflictCount: dup.ConflictCount, ConflictsJSON: "[]",
				}, nil
			}
		}
		return nil, err
	}
	return &SyncResult{
		IdempotencyKey: key, Status: "applied", SyncedCount: len(applied),
		ConflictCount: len(conflicts), ConflictsJSON: string(conflictsRaw),
	}, nil
}

func (uc *Usecase) hydrateStudentRows(ctx context.Context, orgID string, rows []*StudentAttendanceRow) ([]*StudentAttendanceSession, error) {
	if len(rows) == 0 {
		return []*StudentAttendanceSession{}, nil
	}
	recordIDs := make([]string, 0, len(rows))
	for _, r := range rows {
		if r.RecordID != "" {
			recordIDs = append(recordIDs, r.RecordID)
		}
	}
	atts, err := uc.repo.ListAttachments(ctx, orgID, recordIDs)
	if err != nil {
		return nil, err
	}
	attMap := map[string][]*Attachment{}
	for _, a := range atts {
		a.URL = uc.objectURL(a.StorageKey)
		attMap[a.RecordID] = append(attMap[a.RecordID], a)
	}
	hist, err := uc.repo.ListHistories(ctx, orgID, ModelRecord, recordIDs)
	if err != nil {
		return nil, err
	}
	histMap := map[string][]*History{}
	for _, h := range hist {
		histMap[h.ModelID] = append(histMap[h.ModelID], h)
	}
	out := make([]*StudentAttendanceSession, 0, len(rows))
	for _, r := range rows {
		status := r.Status
		source := r.Source
		if status == "" && r.CheckedInAt != nil && r.CheckinMethod != "" {
			status = "hadir"
			source = r.CheckinMethod
		}
		arrived := r.ArrivedAt
		if arrived == nil {
			arrived = r.CheckedInAt
		}
		item := &StudentAttendanceSession{
			SessionID: r.SessionID, RecordID: r.RecordID, SessionDate: r.SessionDate,
			ClassID: r.ClassID, ClassName: r.ClassName, SubjectID: r.SubjectID,
			SubjectName: r.SubjectName, StartTime: r.StartTime, EndTime: r.EndTime,
			Room: r.Room, TeacherName: r.TeacherName, PeriodStartAt: r.PeriodStartAt,
			PeriodEndAt: r.PeriodEndAt, Status: status, Note: r.Note, Source: source,
			ArrivedAt: arrived, CheckedInAt: r.CheckedInAt, CheckinMethod: r.CheckinMethod,
			Attachments: attMap[r.RecordID], History: histMap[r.RecordID],
		}
		if item.Attachments == nil {
			item.Attachments = []*Attachment{}
		}
		if item.History == nil {
			item.History = []*History{}
		}
		out = append(out, item)
	}
	return out, nil
}

// StudentAttendance lists a student's attendance sessions (student/parent view).
func (uc *Usecase) StudentAttendance(ctx context.Context, studentID, fromDate, toDate string) ([]*StudentAttendanceSession, error) {
	sc, orgID, err := caller(ctx, rbac.AttendanceRead)
	if err != nil {
		return nil, err
	}
	studentID = strings.TrimSpace(studentID)
	if studentID == "" && hasRole(sc, "student") {
		if st, _, err := uc.requirePlatformStudentByUser(ctx, sc.UserID); err == nil {
			studentID = st.ID
		} else {
			return nil, err
		}
	}
	if studentID == "" {
		return nil, apperr.BadRequest("studentId wajib diisi")
	}
	if !validate.IsUUID(studentID) {
		return nil, apperr.BadRequest("student_id tidak valid")
	}
	if _, ok := validate.Date(fromDate); !ok {
		return nil, apperr.BadRequest("from_date harus YYYY-MM-DD")
	}
	if _, ok := validate.Date(toDate); !ok {
		return nil, apperr.BadRequest("to_date harus YYYY-MM-DD")
	}
	if err := uc.allowStudentAccess(ctx, sc, studentID); err != nil {
		return nil, err
	}
	rows, err := uc.repo.ListStudentAttendanceRows(ctx, orgID, studentID, strings.TrimSpace(fromDate), strings.TrimSpace(toDate), "")
	if err != nil {
		return nil, err
	}
	filtered := make([]*StudentAttendanceRow, 0, len(rows))
	for _, row := range rows {
		if sc.CanAccessSchool(row.SchoolID) {
			filtered = append(filtered, row)
		}
	}
	return uc.hydrateStudentRows(ctx, orgID, filtered)
}

// StudentAttendanceDetail returns one student's attendance session detail.
func (uc *Usecase) StudentAttendanceDetail(ctx context.Context, studentID, sessionID string) (*StudentAttendanceSession, error) {
	sc, orgID, err := caller(ctx, rbac.AttendanceRead)
	if err != nil {
		return nil, err
	}
	sessionID = strings.TrimSpace(sessionID)
	if !validate.IsUUID(sessionID) {
		return nil, apperr.BadRequest("session_id tidak valid")
	}
	studentID = strings.TrimSpace(studentID)
	candidates := make([]string, 0)
	if studentID != "" {
		if !validate.IsUUID(studentID) {
			return nil, apperr.BadRequest("student_id tidak valid")
		}
		candidates = []string{studentID}
	} else if hasRole(sc, "student") {
		st, _, err := uc.requirePlatformStudentByUser(ctx, sc.UserID)
		if err != nil {
			return nil, err
		}
		candidates = []string{st.ID}
	} else if hasRole(sc, "parent") && uc.platform != nil {
		if children, err := uc.platform.ListChildren(ctx, sc.UserID); err == nil {
			candidates = children
		}
	}
	if len(candidates) == 0 {
		return nil, apperr.BadRequest("studentId wajib diisi")
	}
	for _, cid := range candidates {
		if hasRole(sc, "student") || hasRole(sc, "parent") {
			if err := uc.allowStudentAccess(ctx, sc, cid); err != nil {
				continue
			}
		}
		rows, err := uc.repo.ListStudentAttendanceRows(ctx, orgID, cid, "", "", sessionID)
		if err != nil {
			return nil, err
		}
		filtered := make([]*StudentAttendanceRow, 0, len(rows))
		for _, row := range rows {
			if sc.CanAccessSchool(row.SchoolID) {
				filtered = append(filtered, row)
			}
		}
		if len(filtered) > 0 {
			hydrated, err := uc.hydrateStudentRows(ctx, orgID, filtered)
			if err != nil {
				return nil, err
			}
			if len(hydrated) > 0 {
				return hydrated[0], nil
			}
		}
	}
	return nil, apperr.NotFound("presensi tidak ditemukan")
}

// GetCheckinInfo returns the student check-in screen info.
func (uc *Usecase) GetCheckinInfo(ctx context.Context, sessionID string) (*CheckinInfo, error) {
	sc, orgID, err := caller(ctx, "")
	if err != nil {
		return nil, err
	}
	if !hasRole(sc, "student") {
		return nil, apperr.PermissionDenied("Hanya siswa yang dapat melihat sesi check-in")
	}
	student, studentName, err := uc.requirePlatformStudentByUser(ctx, sc.UserID)
	if err != nil {
		return nil, err
	}
	session, err := uc.loadSessionScoped(ctx, sc, orgID, sessionID)
	if err != nil {
		return nil, err
	}
	if _, err := uc.repo.FindRosterStudent(ctx, orgID, session.ClassID, student.ID); err != nil {
		if errors.Is(err, repoerr.ErrNotFound) {
			return nil, apperr.PermissionDenied("Tidak terdaftar di kelas ini")
		}
		return nil, err
	}
	now := uc.now().UTC()
	active := session.Status == "draft" && session.ClosedAt == nil && session.CheckinEnabled &&
		session.CheckinDeadline != nil && now.Before(*session.CheckinDeadline)
	chk, _ := uc.repo.GetCheckin(ctx, orgID, session.ID, student.ID)
	rec, _ := uc.repo.GetRecordBySessionStudent(ctx, orgID, session.ID, student.ID)
	info := &CheckinInfo{
		SessionID: session.ID, ClassName: session.ClassName, StudentName: studentName,
		SessionDate: session.SessionDate, CheckinMode: session.CheckinMode,
		CheckinActive: active,
	}
	if session.CheckinDeadline != nil {
		info.CheckinDeadline = session.CheckinDeadline.UTC().Format(time.RFC3339)
	}
	if chk != nil {
		info.AlreadyCheckedIn = true
		info.MyStatus = chk.Status
		info.MyCheckedInAt = chk.CheckedInAt.UTC().Format(time.RFC3339)
	} else if rec != nil {
		info.AlreadyCheckedIn = rec.Status == "hadir" || rec.Status == "terlambat"
		info.MyStatus = rec.Status
	}
	return info, nil
}

func geofenceErrorMessage(reason string) string {
	switch reason {
	case "LOCATION_REQUIRED":
		return "Lokasi diperlukan untuk check-in. Aktifkan izin lokasi lalu coba lagi."
	case "LOCATION_INACCURATE":
		return "Akurasi lokasi kurang bagus. Coba lagi di tempat terbuka."
	case "OUTSIDE_GEOFENCE":
		return "Anda berada di luar area sekolah/kelas."
	default:
		return "Lokasi tidak valid untuk check-in."
	}
}

// Checkin performs a student QR/push check-in with server-side geofence.
func (uc *Usecase) Checkin(ctx context.Context, sessionID, method, token string, latitude, longitude, accuracy *float64) (*CheckinResult, error) {
	sc, orgID, err := caller(ctx, "")
	if err != nil {
		return nil, err
	}
	if !hasRole(sc, "student") {
		return nil, apperr.PermissionDenied("Hanya siswa yang dapat check-in")
	}
	method = strings.ToLower(strings.TrimSpace(method))
	if method == "" {
		method = "qr"
	}
	if method != "qr" && method != "push" {
		return nil, apperr.BadRequest("method check-in tidak dikenal")
	}
	student, studentName, err := uc.requirePlatformStudentByUser(ctx, sc.UserID)
	if err != nil {
		return nil, err
	}
	session, err := uc.loadSessionScoped(ctx, sc, orgID, sessionID)
	if err != nil {
		return nil, err
	}
	if _, err := uc.repo.FindRosterStudent(ctx, orgID, session.ClassID, student.ID); err != nil {
		if errors.Is(err, repoerr.ErrNotFound) {
			return nil, apperr.PermissionDenied("Tidak terdaftar di kelas ini")
		}
		return nil, err
	}
	if session.Status != "draft" || session.ClosedAt != nil {
		return nil, apperr.New(http.StatusConflict, "SESSION_CLOSED", "Sesi check-in sudah ditutup")
	}
	if !session.CheckinEnabled || session.OpenedAt == nil || session.CheckinDeadline == nil {
		return nil, apperr.New(http.StatusPreconditionFailed, "CHECKIN_NOT_ACTIVE", "Check-in belum dibuka oleh guru")
	}
	now := uc.now().UTC()
	if !now.Before(*session.CheckinDeadline) {
		return nil, apperr.New(http.StatusConflict, "SESSION_CLOSED", "Sesi check-in sudah ditutup")
	}
	cfg := uc.resolveConfig(ctx, orgID)
	if method == "qr" {
		if session.CheckinMode != "qr" && session.CheckinMode != "both" {
			return nil, apperr.PreconditionFailed("Sesi ini tidak memakai QR")
		}
		rotation := 20
		if session.QRRotationSeconds != nil && *session.QRRotationSeconds > 0 {
			rotation = *session.QRRotationSeconds
		}
		ok, reason := VerifyQRToken(token, session.ID, session.QRSecret, now, rotation, cfg.QRTTLGraceBuckets)
		if !ok {
			if reason == "QR_EXPIRED" {
				return nil, apperr.New(http.StatusBadRequest, "QR_EXPIRED", "QR sudah kedaluwarsa — scan QR terbaru dari guru")
			}
			return nil, apperr.New(http.StatusBadRequest, "QR_INVALID", "QR tidak valid")
		}
	} else {
		if session.CheckinMode != "push" && session.CheckinMode != "both" {
			return nil, apperr.PreconditionFailed("Check-in push tidak aktif untuk sesi ini")
		}
	}
	var distanceM *int
	if session.GeoLat != nil && session.GeoLng != nil && session.GeoRadiusM != nil {
		gc := CheckGeofence(session.GeoLat, session.GeoLng, session.GeoRadiusM,
			latitude, longitude, accuracy, cfg.GeofenceMaxAccuracyM)
		if !gc.OK {
			reason := gc.Reason
			if reason == "" {
				reason = "LOCATION_REQUIRED"
			}
			return nil, apperr.New(http.StatusBadRequest, reason, geofenceErrorMessage(reason))
		}
		distanceM = gc.DistanceM
	}
	if existing, err := uc.repo.GetCheckin(ctx, orgID, session.ID, student.ID); err == nil && existing != nil {
		return &CheckinResult{
			Status: existing.Status, Message: "Anda sudah check-in",
			StudentID: student.ID, StudentName: studentName,
			CheckedInAt: existing.CheckedInAt.UTC().Format(time.RFC3339),
			DistanceM:   existing.DistanceM, AlreadyCheckedIn: true,
		}, nil
	}
	if rec, _ := uc.repo.GetRecordBySessionStudent(ctx, orgID, session.ID, student.ID); rec != nil &&
		(rec.Source == "manual" || rec.Source == "voice") {
		return &CheckinResult{
			Status: rec.Status, Message: "Presensi sudah diisi guru",
			StudentID: student.ID, StudentName: studentName,
			CheckedInAt: now.Format(time.RFC3339), DistanceM: distanceM, AlreadyCheckedIn: true,
		}, nil
	}
	lateAfter := cfg.LateAfterMinutes
	if lateAfter < 0 {
		lateAfter = 0
	}
	status := "hadir"
	if now.After(session.OpenedAt.Add(time.Duration(lateAfter) * time.Minute)) {
		status = "terlambat"
	}
	var accuracyInt *int
	if accuracy != nil {
		v := int(*accuracy + 0.5)
		accuracyInt = &v
	}
	chk := &Checkin{
		ID: uuidNew(), OrgID: orgID, SchoolID: session.SchoolID, SessionID: session.ID,
		StudentID: student.ID, Method: method, Status: status, GeoOK: true,
		DistanceM: distanceM, AccuracyM: accuracyInt, CheckedInAt: now,
	}
	inserted, err := uc.repo.CreateCheckinIfAbsent(ctx, chk)
	if err != nil {
		return nil, err
	}
	if !inserted {
		existing, getErr := uc.repo.GetCheckin(ctx, orgID, session.ID, student.ID)
		if getErr != nil || existing == nil {
			return nil, apperr.Internal("gagal membaca check-in")
		}
		return &CheckinResult{
			Status: existing.Status, Message: "Anda sudah check-in",
			StudentID: student.ID, StudentName: studentName,
			CheckedInAt: existing.CheckedInAt.UTC().Format(time.RFC3339),
			DistanceM:   existing.DistanceM, AlreadyCheckedIn: true,
		}, nil
	}
	rec := &Record{
		ID: uuidNew(), OrgID: orgID, SchoolID: session.SchoolID, SessionID: session.ID,
		StudentID: student.ID, Status: status, Source: method, ArrivedAt: &now,
		CreatedAt: now, UpdatedAt: now,
	}
	if err := uc.repo.UpsertRecord(ctx, rec); err != nil {
		return nil, err
	}
	uc.notifyLateOrAbsent(ctx, session, student.ID, status)
	msg := "Hadir — tercatat"
	if status == "terlambat" {
		msg = "Terlambat — tercatat"
	}
	return &CheckinResult{
		Status: status, Message: msg, StudentID: student.ID, StudentName: studentName,
		CheckedInAt: now.Format(time.RFC3339), DistanceM: distanceM, AlreadyCheckedIn: false,
	}, nil
}

func formatTimePtr(t *time.Time) string {
	if t == nil {
		return ""
	}
	return t.UTC().Format(time.RFC3339)
}

func uuidNew() string {
	buf := make([]byte, 16)
	if _, err := rand.Read(buf); err != nil {
		return "00000000-0000-4000-8000-000000000000"
	}
	buf[6] = (buf[6] & 0x0f) | 0x40
	buf[8] = (buf[8] & 0x3f) | 0x80
	return hex.EncodeToString(buf[0:4]) + "-" + hex.EncodeToString(buf[4:6]) + "-" +
		hex.EncodeToString(buf[6:8]) + "-" + hex.EncodeToString(buf[8:10]) + "-" + hex.EncodeToString(buf[10:16])
}
