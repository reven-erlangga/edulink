package biz

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"math"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/edulink/platform/internal/shared/apperr"
	"github.com/edulink/platform/internal/shared/authctx"
	"github.com/edulink/platform/internal/shared/repoerr"
	"github.com/edulink/platform/internal/shared/validate"
)

const (
	ConsentVoicePolicy = "attendance_voice_policy"

	minGeoRadiusM = 10
	maxGeoRadiusM = 5000
)

// Usecase implements school settings orchestration.
type Usecase struct {
	repo Repository
	now  func() time.Time
}

// NewUsecase builds the school settings usecase.
func NewUsecase(repo Repository) *Usecase {
	return &Usecase{repo: repo, now: time.Now}
}

func (uc *Usecase) identityOrg(ctx context.Context) (authctx.Identity, string, error) {
	identity, ok := authctx.FromContext(ctx)
	if !ok {
		return authctx.Identity{}, "", apperr.Unauthorized("")
	}
	org := strings.ToLower(strings.TrimSpace(identity.OrganizationID))
	if org == "" || !validate.IsUUID(org) {
		return authctx.Identity{}, "", apperr.Forbidden("organization_id wajib ada di token")
	}
	return identity, org, nil
}

func containsFold(list []string, value string) bool {
	value = strings.ToLower(strings.TrimSpace(value))
	for _, item := range list {
		if strings.ToLower(strings.TrimSpace(item)) == value {
			return true
		}
	}
	return false
}

func (uc *Usecase) schoolAllowed(identity authctx.Identity, orgID string, school *School) error {
	if school == nil || !strings.EqualFold(school.OrgID, orgID) {
		return apperr.NotFound("sekolah tidak ditemukan")
	}
	if len(identity.Schools) > 0 {
		if !containsFold(identity.Schools, school.ID) {
			return apperr.Forbidden("sekolah di luar scope")
		}
		return nil
	}
	if !HasOrgLevelRole(identity.Roles) && !strings.EqualFold(identity.Role, "superadmin") {
		return apperr.Forbidden("sekolah di luar scope")
	}
	return nil
}

func (uc *Usecase) loadSchoolScoped(ctx context.Context, identity authctx.Identity, orgID, schoolID string) (*School, error) {
	schoolID = strings.ToLower(strings.TrimSpace(schoolID))
	if !validate.IsUUID(schoolID) {
		return nil, apperr.Validation("school_id tidak valid")
	}
	school, err := uc.repo.GetSchool(ctx, orgID, schoolID)
	if err != nil {
		return nil, mapRepoErr(err, "sekolah tidak ditemukan")
	}
	if err := uc.schoolAllowed(identity, orgID, school); err != nil {
		return nil, err
	}
	return school, nil
}

func (uc *Usecase) accessibleSchools(ctx context.Context, identity authctx.Identity, orgID string) ([]*School, error) {
	all, err := uc.repo.ListSchools(ctx, orgID)
	if err != nil {
		return nil, err
	}
	if len(identity.Schools) > 0 {
		out := make([]*School, 0, len(all))
		for _, school := range all {
			if containsFold(identity.Schools, school.ID) {
				out = append(out, school)
			}
		}
		return out, nil
	}
	if HasOrgLevelRole(identity.Roles) || strings.EqualFold(identity.Role, "superadmin") {
		return all, nil
	}
	return []*School{}, nil
}

func mapRepoErr(err error, notFound string) error {
	if err == nil {
		return nil
	}
	switch {
	case errors.Is(err, repoerr.ErrNotFound):
		return apperr.NotFound(notFound)
	case errors.Is(err, repoerr.ErrConflict):
		return apperr.Conflict("data sudah terdaftar")
	default:
		return err
	}
}

// CreateSchool creates a school in the caller organization.
func (uc *Usecase) CreateSchool(ctx context.Context, in CreateSchoolInput) (*School, error) {
	identity, orgID, err := uc.identityOrg(ctx)
	if err != nil {
		return nil, err
	}
	if err := RequirePermission(identity.Roles, PermOrgSchoolCreate, "Anda tidak memiliki izin membuat sekolah"); err != nil {
		return nil, err
	}
	name, ok := validate.RequiredText(in.Name, 200)
	if !ok {
		return nil, apperr.Validation("nama sekolah wajib diisi")
	}
	code, ok := validate.OptionalText(in.Code, 50)
	if !ok {
		return nil, apperr.Validation("kode sekolah maksimal 50 karakter")
	}
	now := uc.now().UTC()
	school := &School{
		ID: uuid.NewString(), OrgID: orgID, Name: name, Code: code,
		CreatedAt: now, UpdatedAt: now,
	}
	if err := uc.repo.CreateSchool(ctx, school); err != nil {
		return nil, mapRepoErr(err, "sekolah tidak ditemukan")
	}
	return school, nil
}

// ListSchools lists schools accessible to the caller.
func (uc *Usecase) ListSchools(ctx context.Context) ([]*School, error) {
	identity, orgID, err := uc.identityOrg(ctx)
	if err != nil {
		return nil, err
	}
	rows, err := uc.accessibleSchools(ctx, identity, orgID)
	if err != nil {
		return nil, err
	}
	sort.SliceStable(rows, func(i, j int) bool { return strings.ToLower(rows[i].Name) < strings.ToLower(rows[j].Name) })
	return rows, nil
}

// GetSchool returns one school in scope.
func (uc *Usecase) GetSchool(ctx context.Context, schoolID string) (*School, error) {
	identity, orgID, err := uc.identityOrg(ctx)
	if err != nil {
		return nil, err
	}
	return uc.loadSchoolScoped(ctx, identity, orgID, schoolID)
}

// CreateClass creates a class inside a school.
func (uc *Usecase) CreateClass(ctx context.Context, in CreateClassInput) (*Class, error) {
	identity, orgID, err := uc.identityOrg(ctx)
	if err != nil {
		return nil, err
	}
	if err := RequirePermission(identity.Roles, PermSchoolConfigUpdate, "Anda tidak memiliki izin membuat kelas"); err != nil {
		return nil, err
	}
	school, err := uc.loadSchoolScoped(ctx, identity, orgID, in.SchoolID)
	if err != nil {
		return nil, err
	}
	name, ok := validate.RequiredText(in.Name, 150)
	if !ok {
		return nil, apperr.Validation("nama kelas wajib diisi")
	}
	teacherID := strings.ToLower(strings.TrimSpace(in.HomeroomTeacherID))
	if teacherID != "" && !validate.IsUUID(teacherID) {
		return nil, apperr.Validation("homeroom_teacher_id tidak valid")
	}
	now := uc.now().UTC()
	cls := &Class{
		ID: uuid.NewString(), OrgID: orgID, SchoolID: school.ID, Name: name,
		CreatedAt: now, UpdatedAt: now,
	}
	if teacherID != "" {
		cls.HomeroomTeacherID = &teacherID
	}
	if err := uc.repo.CreateClass(ctx, cls); err != nil {
		return nil, mapRepoErr(err, "kelas tidak ditemukan")
	}
	return cls, nil
}

// ListClasses lists classes in accessible schools (optionally filtered by school).
func (uc *Usecase) ListClasses(ctx context.Context, schoolID string) ([]*Class, error) {
	identity, orgID, err := uc.identityOrg(ctx)
	if err != nil {
		return nil, err
	}
	var allowedIDs map[string]struct{}
	if strings.TrimSpace(schoolID) != "" {
		school, err := uc.loadSchoolScoped(ctx, identity, orgID, schoolID)
		if err != nil {
			return nil, err
		}
		rows, err := uc.repo.ListClassesBySchool(ctx, orgID, school.ID)
		if err != nil {
			return nil, err
		}
		return rows, nil
	}
	schools, err := uc.accessibleSchools(ctx, identity, orgID)
	if err != nil {
		return nil, err
	}
	allowedIDs = make(map[string]struct{}, len(schools))
	for _, school := range schools {
		allowedIDs[strings.ToLower(school.ID)] = struct{}{}
	}
	if len(allowedIDs) == 0 {
		return []*Class{}, nil
	}
	rows, err := uc.repo.ListClassesByOrg(ctx, orgID)
	if err != nil {
		return nil, err
	}
	out := make([]*Class, 0, len(rows))
	for _, row := range rows {
		if _, ok := allowedIDs[strings.ToLower(row.SchoolID)]; ok {
			out = append(out, row)
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return strings.ToLower(out[i].Name) < strings.ToLower(out[j].Name) })
	return out, nil
}

// GetClass returns one class in scope.
func (uc *Usecase) GetClass(ctx context.Context, classID string) (*Class, error) {
	identity, orgID, err := uc.identityOrg(ctx)
	if err != nil {
		return nil, err
	}
	cls, err := uc.loadClassScoped(ctx, identity, orgID, classID)
	if err != nil {
		return nil, err
	}
	return cls, nil
}

func (uc *Usecase) loadClassScoped(ctx context.Context, identity authctx.Identity, orgID, classID string) (*Class, error) {
	classID = strings.ToLower(strings.TrimSpace(classID))
	if !validate.IsUUID(classID) {
		return nil, apperr.Validation("class_id tidak valid")
	}
	cls, err := uc.repo.GetClass(ctx, orgID, classID)
	if err != nil {
		return nil, mapRepoErr(err, "kelas tidak ditemukan")
	}
	school, err := uc.repo.GetSchool(ctx, orgID, cls.SchoolID)
	if err != nil {
		return nil, mapRepoErr(err, "sekolah tidak ditemukan")
	}
	if err := uc.schoolAllowed(identity, orgID, school); err != nil {
		return nil, err
	}
	return cls, nil
}

func validateGeofence(lat, lng *float64, radius *int) error {
	if (lat == nil) != (lng == nil) {
		return apperr.BadRequest("latitude dan longitude harus diisi bersamaan atau dikosongkan")
	}
	if lat != nil && lng != nil {
		if math.IsNaN(*lat) || math.IsInf(*lat, 0) || math.IsNaN(*lng) || math.IsInf(*lng, 0) ||
			*lat < -90 || *lat > 90 || *lng < -180 || *lng > 180 {
			return apperr.BadRequest("Koordinat tidak valid")
		}
	}
	if radius != nil && (*radius < minGeoRadiusM || *radius > maxGeoRadiusM) {
		return apperr.BadRequest("radius_m harus 10–5000")
	}
	return nil
}

func (uc *Usecase) geofencePayload(ctx context.Context, school *School) (*AttendanceGeofence, error) {
	classes, err := uc.repo.ListClassesBySchool(ctx, school.OrgID, school.ID)
	if err != nil {
		return nil, err
	}
	out := &AttendanceGeofence{
		SchoolID: school.ID, SchoolName: school.Name,
		Latitude: school.Latitude, Longitude: school.Longitude, RadiusM: school.RadiusM,
		Classes: make([]GeofenceClass, 0, len(classes)),
	}
	for _, cls := range classes {
		out.Classes = append(out.Classes, GeofenceClass{
			ClassID: cls.ID, ClassName: cls.Name, RoomName: cls.RoomName,
			Latitude: cls.Latitude, Longitude: cls.Longitude, RadiusM: cls.RadiusM,
		})
	}
	return out, nil
}

// GetAttendanceGeofence returns school geofence plus class overrides.
func (uc *Usecase) GetAttendanceGeofence(ctx context.Context, schoolID string) (*AttendanceGeofence, error) {
	identity, orgID, err := uc.identityOrg(ctx)
	if err != nil {
		return nil, err
	}
	school, err := uc.loadSchoolScoped(ctx, identity, orgID, schoolID)
	if err != nil {
		return nil, err
	}
	if !HasPermission(identity.Roles, PermSchoolConfigUpdate) {
		assigned, err := uc.repo.TeacherAssignedToSchool(ctx, orgID, school.ID, identity.UserID)
		if err != nil {
			return nil, err
		}
		if !assigned {
			return nil, apperr.Forbidden("Hanya admin atau guru sekolah ini yang dapat melihat geofence")
		}
	}
	return uc.geofencePayload(ctx, school)
}

// SetSchoolGeofence updates a school's geofence point/radius.
func (uc *Usecase) SetSchoolGeofence(ctx context.Context, schoolID string, in GeofenceInput) (*AttendanceGeofence, error) {
	identity, orgID, err := uc.identityOrg(ctx)
	if err != nil {
		return nil, err
	}
	if err := RequirePermission(identity.Roles, PermSchoolConfigUpdate, "Anda tidak memiliki izin mengatur geofence"); err != nil {
		return nil, err
	}
	school, err := uc.loadSchoolScoped(ctx, identity, orgID, schoolID)
	if err != nil {
		return nil, err
	}
	if err := validateGeofence(in.Latitude, in.Longitude, in.RadiusM); err != nil {
		return nil, err
	}
	if err := uc.repo.UpdateSchoolGeofence(ctx, orgID, school.ID, in.Latitude, in.Longitude, in.RadiusM); err != nil {
		return nil, mapRepoErr(err, "sekolah tidak ditemukan")
	}
	school.Latitude, school.Longitude, school.RadiusM = in.Latitude, in.Longitude, in.RadiusM
	school.UpdatedAt = uc.now().UTC()
	return uc.geofencePayload(ctx, school)
}

// SetClassGeofence updates a class room/geofence override.
func (uc *Usecase) SetClassGeofence(ctx context.Context, classID string, in ClassGeofenceInput) (*GeofenceClass, error) {
	identity, orgID, err := uc.identityOrg(ctx)
	if err != nil {
		return nil, err
	}
	cls, err := uc.loadClassScoped(ctx, identity, orgID, classID)
	if err != nil {
		return nil, err
	}
	if !HasPermission(identity.Roles, PermSchoolConfigUpdate) {
		assigned, err := uc.repo.TeacherAssignedToClass(ctx, orgID, cls.ID, identity.UserID)
		if err != nil {
			return nil, err
		}
		if !assigned {
			return nil, apperr.Forbidden("Hanya admin atau guru kelas ini yang dapat mengatur geofence")
		}
	}
	if err := validateGeofence(in.Latitude, in.Longitude, in.RadiusM); err != nil {
		return nil, err
	}
	var room *string
	if in.RoomName != nil {
		cleaned, ok := validate.OptionalText(*in.RoomName, 120)
		if !ok {
			return nil, apperr.Validation("room_name maksimal 120 karakter")
		}
		if cleaned != "" {
			room = &cleaned
		}
	}
	if err := uc.repo.UpdateClassGeofence(ctx, orgID, cls.ID, room, in.Latitude, in.Longitude, in.RadiusM); err != nil {
		return nil, mapRepoErr(err, "kelas tidak ditemukan")
	}
	cls.RoomName, cls.Latitude, cls.Longitude, cls.RadiusM = room, in.Latitude, in.Longitude, in.RadiusM
	return &GeofenceClass{
		ClassID: cls.ID, ClassName: cls.Name, RoomName: cls.RoomName,
		Latitude: cls.Latitude, Longitude: cls.Longitude, RadiusM: cls.RadiusM,
	}, nil
}

// GetVoiceConsent returns the latest voice-policy consent for a school.
func (uc *Usecase) GetVoiceConsent(ctx context.Context, schoolID string) (*VoiceConsent, error) {
	identity, orgID, err := uc.identityOrg(ctx)
	if err != nil {
		return nil, err
	}
	school, err := uc.loadSchoolScoped(ctx, identity, orgID, schoolID)
	if err != nil {
		return nil, err
	}
	if !HasPermission(identity.Roles, PermSchoolConfigUpdate) {
		assigned, err := uc.repo.TeacherAssignedToSchool(ctx, orgID, school.ID, identity.UserID)
		if err != nil {
			return nil, err
		}
		if !assigned {
			return nil, apperr.Forbidden("Hanya admin atau guru sekolah ini yang dapat melihat status consent")
		}
	}
	consent, err := uc.repo.LatestVoiceConsent(ctx, orgID, school.ID)
	if err != nil && !errors.Is(err, repoerr.ErrNotFound) {
		return nil, err
	}
	out := &VoiceConsent{SchoolID: school.ID}
	if consent != nil {
		pv := consent.PolicyVersion
		accepted := formatTime(consent.AcceptedAt)
		out.Consented = true
		out.PolicyVersion = &pv
		out.AcceptedAt = &accepted
	}
	return out, nil
}

// RecordSchoolConsent records a school-level attendance voice policy consent.
func (uc *Usecase) RecordSchoolConsent(ctx context.Context, schoolID, policyVersion string) (*VoiceConsent, error) {
	identity, orgID, err := uc.identityOrg(ctx)
	if err != nil {
		return nil, err
	}
	school, err := uc.loadSchoolScoped(ctx, identity, orgID, schoolID)
	if err != nil {
		return nil, err
	}
	if !HasPermission(identity.Roles, PermSchoolConfigUpdate) {
		assigned, err := uc.repo.TeacherAssignedToSchool(ctx, orgID, school.ID, identity.UserID)
		if err != nil {
			return nil, err
		}
		if !assigned {
			return nil, apperr.Forbidden("Hanya admin atau guru sekolah ini yang dapat mencatat consent")
		}
	}
	pv, ok := validate.RequiredText(policyVersion, 30)
	if !ok {
		return nil, apperr.BadRequest("policy_version wajib diisi")
	}
	now := uc.now().UTC()
	consent := &Consent{
		ID: uuid.NewString(), OrgID: orgID, SchoolID: school.ID, UserID: identity.UserID,
		ConsentType: ConsentVoicePolicy, PolicyVersion: pv, AcceptedAt: now,
	}
	if err := uc.repo.InsertConsent(ctx, consent); err != nil {
		return nil, err
	}
	accepted := formatTime(now)
	return &VoiceConsent{
		SchoolID: school.ID, Consented: true, PolicyVersion: &pv, AcceptedAt: &accepted,
	}, nil
}

// RecordConsent records a generic user/guardian consent.
func (uc *Usecase) RecordConsent(ctx context.Context, consentType, policyVersion, studentID string) error {
	identity, orgID, err := uc.identityOrg(ctx)
	if err != nil {
		return err
	}
	ct, ok := validate.RequiredText(consentType, 60)
	if !ok {
		return apperr.BadRequest("consent_type wajib diisi")
	}
	pv, ok := validate.RequiredText(policyVersion, 30)
	if !ok {
		return apperr.BadRequest("policy_version wajib diisi")
	}
	sid := strings.ToLower(strings.TrimSpace(studentID))
	if sid != "" && !validate.IsUUID(sid) {
		return apperr.Validation("student_id tidak valid")
	}
	consent := &Consent{
		ID: uuid.NewString(), OrgID: orgID, UserID: identity.UserID, StudentID: sid,
		ConsentType: ct, PolicyVersion: pv, AcceptedAt: uc.now().UTC(),
	}
	return uc.repo.InsertConsent(ctx, consent)
}

// GetConsentOverview builds the admin consent dashboard (active policies,
// per-school status, and record history).
func (uc *Usecase) GetConsentOverview(ctx context.Context, schoolID string) (*ConsentOverview, error) {
	identity, orgID, err := uc.identityOrg(ctx)
	if err != nil {
		return nil, err
	}
	if err := RequirePermission(identity.Roles, PermSchoolConfigUpdate, "Anda tidak memiliki izin melihat consent"); err != nil {
		return nil, err
	}
	schoolID = strings.ToLower(strings.TrimSpace(schoolID))
	var schools []*School
	ids := make([]string, 0)
	if schoolID != "" {
		school, err := uc.loadSchoolScoped(ctx, identity, orgID, schoolID)
		if err != nil {
			return nil, err
		}
		schools = []*School{school}
		ids = []string{school.ID}
	} else {
		schools, err = uc.accessibleSchools(ctx, identity, orgID)
		if err != nil {
			return nil, err
		}
		for _, school := range schools {
			ids = append(ids, school.ID)
		}
	}
	rows, err := uc.repo.ListConsentRows(ctx, orgID, schoolID, ids)
	if err != nil {
		return nil, err
	}
	overview := &ConsentOverview{
		Records:        make([]ConsentRecord, 0, len(rows)),
		ActivePolicies: []ActivePolicy{},
		Schools:        make([]SchoolConsentStatus, 0, len(schools)),
		TotalRecords:   len(rows),
	}
	type policyAcc struct {
		version string
		count   int
		latest  string
	}
	byType := map[string]*policyAcc{}
	for _, row := range rows {
		record := ConsentRecord{
			ID: row.ID, UserID: row.UserID, ConsentType: row.ConsentType,
			PolicyVersion: row.PolicyVersion, AcceptedAt: formatTime(row.AcceptedAt),
		}
		if row.ResolvedSchoolID != "" {
			sid := row.ResolvedSchoolID
			record.SchoolID = &sid
		}
		if row.SchoolName != "" {
			name := row.SchoolName
			record.SchoolName = &name
		}
		if row.UserName != "" {
			name := row.UserName
			record.UserName = &name
		}
		if row.StudentID != "" {
			sid := row.StudentID
			record.StudentID = &sid
		}
		if row.StudentName != "" {
			name := row.StudentName
			record.StudentName = &name
		}
		overview.Records = append(overview.Records, record)
		acc, exists := byType[row.ConsentType]
		if !exists {
			acc = &policyAcc{version: row.PolicyVersion}
			byType[row.ConsentType] = acc
		}
		acc.count++
		if acc.latest == "" {
			acc.version = row.PolicyVersion
			acc.latest = formatTime(row.AcceptedAt)
		}
	}
	types := make([]string, 0, len(byType))
	for t := range byType {
		types = append(types, t)
	}
	sort.Strings(types)
	for _, t := range types {
		acc := byType[t]
		var latest *string
		if acc.latest != "" {
			value := acc.latest
			latest = &value
		}
		overview.ActivePolicies = append(overview.ActivePolicies, ActivePolicy{
			ConsentType: t, PolicyVersion: acc.version, RecordCount: acc.count, LatestAcceptedAt: latest,
		})
	}
	for _, school := range schools {
		status := SchoolConsentStatus{SchoolID: school.ID, SchoolName: school.Name}
		for _, row := range rows {
			if !strings.EqualFold(row.ResolvedSchoolID, school.ID) {
				continue
			}
			status.RecordCount++
			if row.ConsentType == ConsentVoicePolicy && !status.Consented {
				status.Consented = true
				version := row.PolicyVersion
				accepted := formatTime(row.AcceptedAt)
				status.PolicyVersion = &version
				status.AcceptedAt = &accepted
			}
		}
		overview.Schools = append(overview.Schools, status)
	}
	return overview, nil
}

// ListConfigSettings resolves all registry keys with effective values for the
// org or optional school context.
func (uc *Usecase) ListConfigSettings(ctx context.Context, schoolID string) ([]ConfigSetting, error) {
	identity, orgID, err := uc.identityOrg(ctx)
	if err != nil {
		return nil, err
	}
	schoolID = strings.ToLower(strings.TrimSpace(schoolID))
	if schoolID != "" {
		if _, err := uc.loadSchoolScoped(ctx, identity, orgID, schoolID); err != nil {
			return nil, err
		}
	}
	registry, err := uc.repo.ListRegistry(ctx)
	if err != nil {
		return nil, err
	}
	orgOverrides, err := uc.repo.ListOrgOverrides(ctx, orgID)
	if err != nil {
		return nil, err
	}
	orgMap := map[string]*ConfigOverride{}
	for _, ovr := range orgOverrides {
		orgMap[ovr.Key] = ovr
	}
	schoolMap := map[string]*ConfigOverride{}
	if schoolID != "" {
		schoolOverrides, err := uc.repo.ListSchoolOverrides(ctx, orgID, schoolID)
		if err != nil {
			return nil, err
		}
		for _, ovr := range schoolOverrides {
			schoolMap[ovr.Key] = ovr
		}
	}
	out := make([]ConfigSetting, 0, len(registry))
	for _, entry := range registry {
		setting := settingFromEntry(entry)
		if schoolID != "" {
			if ovr, ok := schoolMap[entry.Key]; ok {
				setting.Value = cloneRaw(ovr.Value)
				setting.Scope = "school"
				out = append(out, setting)
				continue
			}
		}
		if ovr, ok := orgMap[entry.Key]; ok {
			setting.Value = cloneRaw(ovr.Value)
			setting.Scope = "organization"
			out = append(out, setting)
			continue
		}
		setting.Value = cloneRaw(entry.DefaultValue)
		setting.Scope = "default"
		out = append(out, setting)
	}
	return out, nil
}

// SetConfigSetting validates and stores an organization/school override.
func (uc *Usecase) SetConfigSetting(ctx context.Context, in ConfigInput) (*ConfigSetting, error) {
	identity, orgID, err := uc.identityOrg(ctx)
	if err != nil {
		return nil, err
	}
	scope := strings.ToLower(strings.TrimSpace(in.Scope))
	if scope == "" {
		scope = "organization"
	}
	if scope != "organization" && scope != "school" {
		return nil, apperr.BadRequest("scope harus organization atau school")
	}
	permission := PermOrgConfigUpdate
	if scope == "school" {
		permission = PermSchoolConfigUpdate
	}
	if err := RequirePermission(identity.Roles, permission, "Anda tidak memiliki izin mengubah konfigurasi"); err != nil {
		return nil, err
	}
	var school *School
	if scope == "school" {
		schoolID := strings.TrimSpace(in.SchoolID)
		if schoolID == "" {
			return nil, apperr.BadRequest("school_id wajib untuk scope school")
		}
		school, err = uc.loadSchoolScoped(ctx, identity, orgID, schoolID)
		if err != nil {
			return nil, err
		}
	}
	key := strings.TrimSpace(in.Key)
	if key == "" || len(key) > 120 {
		return nil, apperr.Validation("key tidak valid")
	}
	entry, err := uc.repo.GetRegistry(ctx, key)
	if err != nil {
		if errors.Is(err, repoerr.ErrNotFound) {
			return nil, apperr.NotFound("key `" + key + "` tidak terdaftar")
		}
		return nil, err
	}
	if !containsFold(entry.Scopes, scope) {
		return nil, apperr.BadRequest("scope `" + scope + "` tidak mengizinkan key ini (scope: " + strings.Join(entry.Scopes, ", ") + ")")
	}
	raw := bytes.TrimSpace(in.Value)
	if len(raw) == 0 || bytes.Equal(raw, []byte("null")) {
		return nil, apperr.BadRequest("value wajib diisi")
	}
	normalized, err := coerceRaw(entry.ValueType, raw, entry.AllowedValues, entry.MinValue, entry.MaxValue)
	if err != nil {
		return nil, apperr.BadRequest(err.Error())
	}
	schoolID := ""
	if school != nil {
		schoolID = school.ID
	}
	if err := uc.validatePasswordLengthRelation(ctx, orgID, schoolID, scope, key, normalized); err != nil {
		return nil, err
	}
	now := uc.now().UTC()
	override := &ConfigOverride{
		ID: uuid.NewString(), Key: key, Scope: scope, OrgID: orgID,
		Value: normalized, SetBy: identity.UserID, SetAt: now,
	}
	if school != nil {
		override.SchoolID = school.ID
	}
	if err := uc.repo.UpsertOverride(ctx, override); err != nil {
		return nil, err
	}
	setting := settingFromEntry(entry)
	setting.Value = normalized
	setting.Scope = scope
	return &setting, nil
}

func settingFromEntry(entry *RegistryEntry) ConfigSetting {
	setting := ConfigSetting{
		Key:           entry.Key,
		Value:         cloneRaw(entry.DefaultValue),
		Scope:         "default",
		Label:         entry.Label,
		Group:         entry.Group,
		ValueType:     entry.ValueType,
		DefaultValue:  cloneRaw(entry.DefaultValue),
		AllowedValues: append([]string(nil), entry.AllowedValues...),
		MinValue:      entry.MinValue,
		MaxValue:      entry.MaxValue,
		Scopes:        append([]string(nil), entry.Scopes...),
	}
	if entry.Description != "" {
		desc := entry.Description
		setting.Description = &desc
	}
	if len(setting.Label) == 0 {
		setting.Label = entry.Key
	}
	if len(setting.Group) == 0 {
		setting.Group = "Umum"
	}
	if len(setting.Value) == 0 {
		setting.Value = json.RawMessage("null")
	}
	if len(setting.DefaultValue) == 0 {
		setting.DefaultValue = json.RawMessage("null")
	}
	return setting
}

func cloneRaw(raw json.RawMessage) json.RawMessage {
	if raw == nil {
		return json.RawMessage("null")
	}
	return append(json.RawMessage(nil), raw...)
}

func decodeAny(raw []byte) (any, error) {
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	var out any
	if err := dec.Decode(&out); err != nil {
		return nil, err
	}
	return out, nil
}

func coerceRaw(valueType string, raw json.RawMessage, allowed []string, minValue, maxValue *float64) (json.RawMessage, error) {
	value, err := decodeAny(raw)
	if err != nil {
		return nil, errors.New("value harus JSON yang valid")
	}
	switch strings.ToLower(valueType) {
	case "bool":
		switch v := value.(type) {
		case bool:
		case string:
			switch strings.ToLower(strings.TrimSpace(v)) {
			case "true", "1", "yes", "on":
				value = true
			case "false", "0", "no", "off":
				value = false
			default:
				return nil, errors.New("value harus boolean")
			}
		default:
			return nil, errors.New("value harus boolean")
		}
	case "int":
		number, err := coercionNumber(value)
		if err != nil || math.Trunc(number) != number {
			return nil, errors.New("value harus bilangan bulat")
		}
		value = int64(number)
		if err := checkRange(float64(number), minValue, maxValue); err != nil {
			return nil, err
		}
	case "float":
		number, err := coercionNumber(value)
		if err != nil {
			return nil, errors.New("value harus angka")
		}
		value = number
		if err := checkRange(number, minValue, maxValue); err != nil {
			return nil, err
		}
	case "enum":
		s, ok := value.(string)
		if !ok {
			return nil, errors.New("value harus teks")
		}
		if len(allowed) > 0 && !containsExact(allowed, s) {
			return nil, errors.New("value tidak termasuk allowed_values")
		}
		value = s
	case "jsonb":
		if s, ok := value.(string); ok {
			var parsed any
			if err := json.Unmarshal([]byte(s), &parsed); err != nil {
				return nil, errors.New("value jsonb tidak valid")
			}
			value = parsed
		}
		switch value.(type) {
		case map[string]any, []any:
		default:
			return nil, errors.New("value harus objek atau array JSON")
		}
	case "string", "text":
		s, ok := value.(string)
		if !ok {
			return nil, errors.New("value harus teks")
		}
		value = s
	default:
		return nil, errors.New("tipe config tidak dikenal")
	}
	encoded, err := json.Marshal(value)
	if err != nil {
		return nil, err
	}
	return json.RawMessage(encoded), nil
}

func coercionNumber(value any) (float64, error) {
	switch v := value.(type) {
	case json.Number:
		return v.Float64()
	case string:
		return strconv.ParseFloat(strings.TrimSpace(v), 64)
	case float64:
		return v, nil
	default:
		return 0, errors.New("bukan angka")
	}
}

func checkRange(value float64, minValue, maxValue *float64) error {
	if minValue != nil && value < *minValue {
		return errors.New("nilai di bawah minimum")
	}
	if maxValue != nil && value > *maxValue {
		return errors.New("nilai di atas maksimum")
	}
	return nil
}

func containsExact(list []string, value string) bool {
	for _, item := range list {
		if item == value {
			return true
		}
	}
	return false
}

func formatTime(t time.Time) string {
	return t.UTC().Format(time.RFC3339)
}
