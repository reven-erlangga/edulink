package data

import (
	"context"
	"encoding/json"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/edulink/platform/internal/feature/schoolsettings/biz"
	"github.com/edulink/platform/internal/shared/repoerr"
)

// MemoryRepository is an in-memory school settings repository for dev/tests.
type MemoryRepository struct {
	mu        sync.RWMutex
	schools   map[string]*biz.School
	classes   map[string]*biz.Class
	registry  map[string]*biz.RegistryEntry
	overrides map[string]*biz.ConfigOverride
	consents  []*biz.Consent
	// studentSchool maps student id -> school id for consent resolution tests.
	studentSchool map[string]string
}

// NewMemoryRepository builds an in-memory repository seeded with the config
// registry defaults.
func NewMemoryRepository() *MemoryRepository {
	reg := make(map[string]*biz.RegistryEntry)
	for _, seed := range SeedRegistry() {
		reg[seed.Key] = &biz.RegistryEntry{
			Key: seed.Key, ValueType: seed.ValueType, DefaultValue: seed.DefaultValue,
			Label: seed.Label, Description: seed.Description, Group: seed.Group,
			SortOrder: seed.SortOrder, IsSensitive: seed.IsSensitive,
			Scopes: append([]string(nil), seed.Scopes...), AllowedValues: append([]string(nil), seed.AllowedValues...),
			MinValue: seed.MinValue, MaxValue: seed.MaxValue,
		}
	}
	return &MemoryRepository{
		schools:       map[string]*biz.School{},
		classes:       map[string]*biz.Class{},
		registry:      reg,
		overrides:     map[string]*biz.ConfigOverride{},
		consents:      []*biz.Consent{},
		studentSchool: map[string]string{},
	}
}

// SetStudentSchool links a student to a school (test helper for consent
// overview resolution, mirroring students.school_id in PostgreSQL).
func (r *MemoryRepository) SetStudentSchool(studentID, schoolID string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.studentSchool[studentID] = schoolID
}

func cloneSchool(s *biz.School) *biz.School {
	if s == nil {
		return nil
	}
	cp := *s
	if s.Latitude != nil {
		v := *s.Latitude
		cp.Latitude = &v
	}
	if s.Longitude != nil {
		v := *s.Longitude
		cp.Longitude = &v
	}
	if s.RadiusM != nil {
		v := *s.RadiusM
		cp.RadiusM = &v
	}
	return &cp
}

func cloneClass(c *biz.Class) *biz.Class {
	if c == nil {
		return nil
	}
	cp := *c
	if c.RoomName != nil {
		v := *c.RoomName
		cp.RoomName = &v
	}
	if c.HomeroomTeacherID != nil {
		v := *c.HomeroomTeacherID
		cp.HomeroomTeacherID = &v
	}
	if c.Latitude != nil {
		v := *c.Latitude
		cp.Latitude = &v
	}
	if c.Longitude != nil {
		v := *c.Longitude
		cp.Longitude = &v
	}
	if c.RadiusM != nil {
		v := *c.RadiusM
		cp.RadiusM = &v
	}
	return &cp
}

func cloneEntry(e *biz.RegistryEntry) *biz.RegistryEntry {
	if e == nil {
		return nil
	}
	cp := *e
	cp.DefaultValue = append(json.RawMessage(nil), e.DefaultValue...)
	cp.Scopes = append([]string(nil), e.Scopes...)
	cp.AllowedValues = append([]string(nil), e.AllowedValues...)
	if e.MinValue != nil {
		v := *e.MinValue
		cp.MinValue = &v
	}
	if e.MaxValue != nil {
		v := *e.MaxValue
		cp.MaxValue = &v
	}
	return &cp
}

func cloneOverride(o *biz.ConfigOverride) *biz.ConfigOverride {
	if o == nil {
		return nil
	}
	cp := *o
	cp.Value = append(json.RawMessage(nil), o.Value...)
	return &cp
}

func overrideKey(scope, key, orgID, schoolID string) string {
	return strings.ToLower(scope) + "|" + key + "|" + strings.ToLower(orgID) + "|" + strings.ToLower(schoolID)
}

func (r *MemoryRepository) CreateSchool(_ context.Context, school *biz.School) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, exists := r.schools[school.ID]; exists {
		return repoerr.ErrConflict
	}
	if school.Code != "" {
		for _, existing := range r.schools {
			if strings.EqualFold(existing.OrgID, school.OrgID) && strings.EqualFold(existing.Code, school.Code) {
				return repoerr.ErrConflict
			}
		}
	}
	r.schools[school.ID] = cloneSchool(school)
	return nil
}

func (r *MemoryRepository) GetSchool(_ context.Context, orgID, id string) (*biz.School, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	school, ok := r.schools[strings.ToLower(id)]
	if !ok || !strings.EqualFold(school.OrgID, orgID) {
		return nil, repoerr.ErrNotFound
	}
	return cloneSchool(school), nil
}

func (r *MemoryRepository) ListSchools(_ context.Context, orgID string) ([]*biz.School, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	out := make([]*biz.School, 0)
	for _, school := range r.schools {
		if strings.EqualFold(school.OrgID, orgID) {
			out = append(out, cloneSchool(school))
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return strings.ToLower(out[i].Name) < strings.ToLower(out[j].Name) })
	return out, nil
}

func (r *MemoryRepository) UpdateSchoolGeofence(_ context.Context, orgID, schoolID string, lat, lng *float64, radius *int) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	school, ok := r.schools[strings.ToLower(schoolID)]
	if !ok || !strings.EqualFold(school.OrgID, orgID) {
		return repoerr.ErrNotFound
	}
	school.Latitude, school.Longitude, school.RadiusM = lat, lng, radius
	school.UpdatedAt = time.Now().UTC()
	return nil
}

func (r *MemoryRepository) CreateClass(_ context.Context, class *biz.Class) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, exists := r.classes[class.ID]; exists {
		return repoerr.ErrConflict
	}
	r.classes[class.ID] = cloneClass(class)
	return nil
}

func (r *MemoryRepository) GetClass(_ context.Context, orgID, id string) (*biz.Class, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	cls, ok := r.classes[strings.ToLower(id)]
	if !ok || !strings.EqualFold(cls.OrgID, orgID) {
		return nil, repoerr.ErrNotFound
	}
	return cloneClass(cls), nil
}

func (r *MemoryRepository) ListClassesBySchool(_ context.Context, orgID, schoolID string) ([]*biz.Class, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	out := make([]*biz.Class, 0)
	for _, cls := range r.classes {
		if strings.EqualFold(cls.OrgID, orgID) && strings.EqualFold(cls.SchoolID, schoolID) {
			out = append(out, cloneClass(cls))
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return strings.ToLower(out[i].Name) < strings.ToLower(out[j].Name) })
	return out, nil
}

func (r *MemoryRepository) ListClassesByOrg(_ context.Context, orgID string) ([]*biz.Class, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	out := make([]*biz.Class, 0)
	for _, cls := range r.classes {
		if strings.EqualFold(cls.OrgID, orgID) {
			out = append(out, cloneClass(cls))
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return strings.ToLower(out[i].Name) < strings.ToLower(out[j].Name) })
	return out, nil
}

func (r *MemoryRepository) UpdateClassGeofence(_ context.Context, orgID, classID string, room *string, lat, lng *float64, radius *int) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	cls, ok := r.classes[strings.ToLower(classID)]
	if !ok || !strings.EqualFold(cls.OrgID, orgID) {
		return repoerr.ErrNotFound
	}
	cls.RoomName, cls.Latitude, cls.Longitude, cls.RadiusM = room, lat, lng, radius
	cls.UpdatedAt = time.Now().UTC()
	return nil
}

func (r *MemoryRepository) TeacherAssignedToSchool(_ context.Context, orgID, schoolID, userID string) (bool, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	for _, cls := range r.classes {
		if strings.EqualFold(cls.OrgID, orgID) && strings.EqualFold(cls.SchoolID, schoolID) &&
			cls.HomeroomTeacherID != nil && strings.EqualFold(*cls.HomeroomTeacherID, userID) {
			return true, nil
		}
	}
	return false, nil
}

func (r *MemoryRepository) TeacherAssignedToClass(_ context.Context, orgID, classID, userID string) (bool, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	cls, ok := r.classes[strings.ToLower(classID)]
	if !ok || !strings.EqualFold(cls.OrgID, orgID) || cls.HomeroomTeacherID == nil {
		return false, nil
	}
	return strings.EqualFold(*cls.HomeroomTeacherID, userID), nil
}

func (r *MemoryRepository) ListRegistry(_ context.Context) ([]*biz.RegistryEntry, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	out := make([]*biz.RegistryEntry, 0, len(r.registry))
	for _, entry := range r.registry {
		out = append(out, cloneEntry(entry))
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Group != out[j].Group {
			return strings.ToLower(out[i].Group) < strings.ToLower(out[j].Group)
		}
		if out[i].SortOrder != out[j].SortOrder {
			return out[i].SortOrder < out[j].SortOrder
		}
		return out[i].Key < out[j].Key
	})
	return out, nil
}

func (r *MemoryRepository) GetRegistry(_ context.Context, key string) (*biz.RegistryEntry, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	entry, ok := r.registry[key]
	if !ok {
		return nil, repoerr.ErrNotFound
	}
	return cloneEntry(entry), nil
}

func (r *MemoryRepository) ListOrgOverrides(_ context.Context, orgID string) ([]*biz.ConfigOverride, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	out := make([]*biz.ConfigOverride, 0)
	for _, ovr := range r.overrides {
		if ovr.Scope == "organization" && strings.EqualFold(ovr.OrgID, orgID) {
			out = append(out, cloneOverride(ovr))
		}
	}
	return out, nil
}

func (r *MemoryRepository) ListSchoolOverrides(_ context.Context, orgID, schoolID string) ([]*biz.ConfigOverride, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	out := make([]*biz.ConfigOverride, 0)
	for _, ovr := range r.overrides {
		if ovr.Scope == "school" && strings.EqualFold(ovr.OrgID, orgID) && strings.EqualFold(ovr.SchoolID, schoolID) {
			out = append(out, cloneOverride(ovr))
		}
	}
	return out, nil
}

func (r *MemoryRepository) UpsertOverride(_ context.Context, override *biz.ConfigOverride) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	key := overrideKey(override.Scope, override.Key, override.OrgID, override.SchoolID)
	if existing, ok := r.overrides[key]; ok {
		cp := cloneOverride(override)
		cp.ID = existing.ID
		r.overrides[key] = cp
		return nil
	}
	r.overrides[key] = cloneOverride(override)
	return nil
}

func (r *MemoryRepository) InsertConsent(_ context.Context, consent *biz.Consent) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	cp := *consent
	r.consents = append(r.consents, &cp)
	return nil
}

func (r *MemoryRepository) LatestVoiceConsent(_ context.Context, orgID, schoolID string) (*biz.Consent, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	var latest *biz.Consent
	for _, consent := range r.consents {
		if !strings.EqualFold(consent.OrgID, orgID) || !strings.EqualFold(consent.SchoolID, schoolID) ||
			consent.ConsentType != biz.ConsentVoicePolicy {
			continue
		}
		if latest == nil || consent.AcceptedAt.After(latest.AcceptedAt) {
			latest = consent
		}
	}
	if latest == nil {
		return nil, repoerr.ErrNotFound
	}
	cp := *latest
	return &cp, nil
}

func (r *MemoryRepository) ListConsentRows(_ context.Context, orgID, schoolID string, schoolIDs []string) ([]*biz.ConsentRow, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	schoolSet := map[string]struct{}{}
	if schoolID != "" {
		schoolSet[strings.ToLower(schoolID)] = struct{}{}
	} else {
		for _, id := range schoolIDs {
			schoolSet[strings.ToLower(id)] = struct{}{}
		}
	}
	if len(schoolSet) == 0 {
		return []*biz.ConsentRow{}, nil
	}
	rows := make([]*biz.ConsentRow, 0)
	for _, consent := range r.consents {
		if !strings.EqualFold(consent.OrgID, orgID) {
			continue
		}
		resolved := consent.SchoolID
		if resolved == "" && consent.StudentID != "" {
			resolved = r.studentSchool[strings.ToLower(consent.StudentID)]
		}
		match := false
		if resolved != "" {
			_, match = schoolSet[strings.ToLower(resolved)]
		} else if schoolID == "" && consent.SchoolID == "" && consent.StudentID == "" {
			match = true
		}
		if !match {
			continue
		}
		row := &biz.ConsentRow{
			ID: consent.ID, SchoolID: consent.SchoolID, ResolvedSchoolID: resolved,
			UserID: consent.UserID, StudentID: consent.StudentID,
			ConsentType: consent.ConsentType, PolicyVersion: consent.PolicyVersion,
			AcceptedAt: consent.AcceptedAt,
		}
		if resolved != "" {
			if school, ok := r.schools[strings.ToLower(resolved)]; ok {
				row.SchoolName = school.Name
			}
		}
		rows = append(rows, row)
	}
	sort.SliceStable(rows, func(i, j int) bool { return rows[i].AcceptedAt.After(rows[j].AcceptedAt) })
	if len(rows) > 200 {
		rows = rows[:200]
	}
	return rows, nil
}
