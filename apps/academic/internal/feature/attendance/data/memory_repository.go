// Package data contains memory and PostgreSQL repositories for attendance.
package data

import (
	"context"
	"encoding/json"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/edulink/academic/internal/feature/attendance/biz"
	"github.com/edulink/academic/internal/shared/memdb"
	"github.com/edulink/academic/internal/shared/repoerr"
)

// MemoryRepository is an in-memory attendance repository sharing memdb.Store.
type MemoryRepository struct {
	store *memdb.Store
}

// NewMemoryRepository creates a repository backed by a fresh shared store.
func NewMemoryRepository() *MemoryRepository {
	return NewMemoryRepositoryWithStore(memdb.NewStore())
}

// NewMemoryRepositoryWithStore creates a repository sharing store with other features.
func NewMemoryRepositoryWithStore(store *memdb.Store) *MemoryRepository {
	if store == nil {
		store = memdb.NewStore()
	}
	return &MemoryRepository{store: store}
}

func cloneTimePtr(t *time.Time) *time.Time {
	if t == nil {
		return nil
	}
	v := *t
	return &v
}

func cloneFloatPtr(v *float64) *float64 {
	if v == nil {
		return nil
	}
	x := *v
	return &x
}

func cloneIntPtr(v *int) *int {
	if v == nil {
		return nil
	}
	x := *v
	return &x
}

func cloneSession(s *biz.Session) *biz.Session {
	if s == nil {
		return nil
	}
	cp := *s
	cp.CheckinDeadline = cloneTimePtr(s.CheckinDeadline)
	cp.OpenedAt = cloneTimePtr(s.OpenedAt)
	cp.ClosedAt = cloneTimePtr(s.ClosedAt)
	cp.QRRotationSeconds = cloneIntPtr(s.QRRotationSeconds)
	cp.PeriodStartAt = cloneTimePtr(s.PeriodStartAt)
	cp.PeriodEndAt = cloneTimePtr(s.PeriodEndAt)
	cp.SubmittedAt = cloneTimePtr(s.SubmittedAt)
	cp.GeoLat = cloneFloatPtr(s.GeoLat)
	cp.GeoLng = cloneFloatPtr(s.GeoLng)
	cp.GeoRadiusM = cloneIntPtr(s.GeoRadiusM)
	return &cp
}

func cloneRecord(r *biz.Record) *biz.Record {
	if r == nil {
		return nil
	}
	cp := *r
	cp.ArrivedAt = cloneTimePtr(r.ArrivedAt)
	cp.EditedAt = cloneTimePtr(r.EditedAt)
	cp.Attachments = nil
	cp.History = nil
	return &cp
}

func cloneAttachment(a *biz.Attachment) *biz.Attachment {
	if a == nil {
		return nil
	}
	cp := *a
	cp.DeletedAt = cloneTimePtr(a.DeletedAt)
	return &cp
}

func cloneCheckin(c *biz.Checkin) *biz.Checkin {
	if c == nil {
		return nil
	}
	cp := *c
	cp.DistanceM = cloneIntPtr(c.DistanceM)
	cp.AccuracyM = cloneIntPtr(c.AccuracyM)
	return &cp
}

func cloneHistory(h *biz.History) *biz.History {
	if h == nil {
		return nil
	}
	cp := *h
	if cp.Reason == "" && cp.MetaJSON != "" {
		var meta map[string]any
		if err := json.Unmarshal([]byte(cp.MetaJSON), &meta); err == nil {
			if r, ok := meta["reason"].(string); ok {
				cp.Reason = r
			}
		}
	}
	return &cp
}

func rosterKey(classID, studentID string) string { return classID + ":" + studentID }

func (r *MemoryRepository) ReplaceRoster(_ context.Context, orgID, schoolID, classID string, students []*biz.RosterStudent) error {
	r.store.Mu.Lock()
	defer r.store.Mu.Unlock()
	for key, entry := range r.store.Roster {
		if entry.OrgID == orgID && entry.ClassID == classID {
			delete(r.store.Roster, key)
		}
	}
	for _, st := range students {
		cp := *st
		cp.OrgID = orgID
		cp.SchoolID = schoolID
		cp.ClassID = classID
		r.store.Roster[rosterKey(classID, st.StudentID)] = &cp
	}
	return nil
}

func (r *MemoryRepository) ListRoster(_ context.Context, orgID, classID string) ([]*biz.RosterStudent, error) {
	r.store.Mu.RLock()
	defer r.store.Mu.RUnlock()
	out := make([]*biz.RosterStudent, 0)
	for _, entry := range r.store.Roster {
		if entry.OrgID == orgID && entry.ClassID == classID {
			cp := *entry
			out = append(out, &cp)
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		if strings.EqualFold(out[i].FullName, out[j].FullName) {
			return out[i].StudentID < out[j].StudentID
		}
		return strings.ToLower(out[i].FullName) < strings.ToLower(out[j].FullName)
	})
	return out, nil
}

func (r *MemoryRepository) FindRosterStudent(_ context.Context, orgID, classID, studentID string) (*biz.RosterStudent, error) {
	r.store.Mu.RLock()
	defer r.store.Mu.RUnlock()
	entry, ok := r.store.Roster[rosterKey(classID, studentID)]
	if !ok || entry.OrgID != orgID {
		return nil, repoerr.ErrNotFound
	}
	cp := *entry
	return &cp, nil
}

func (r *MemoryRepository) GetClassInfo(_ context.Context, orgID, classID string) (*biz.ClassInfo, error) {
	r.store.Mu.RLock()
	defer r.store.Mu.RUnlock()
	cls, ok := r.store.Classes[classID]
	if !ok || cls.OrgID != orgID {
		return nil, repoerr.ErrNotFound
	}
	info := &biz.ClassInfo{
		ID: cls.ID, OrgID: cls.OrgID, SchoolID: cls.SchoolID, Name: cls.Name,
		HomeroomTeacherID: cls.HomeroomTeacherID,
	}
	if geo, ok := r.store.ClassGeo[classID]; ok {
		info.RoomName = geo.RoomName
		info.Latitude = cloneFloatPtr(geo.Latitude)
		info.Longitude = cloneFloatPtr(geo.Longitude)
		info.RadiusM = cloneIntPtr(geo.RadiusM)
	}
	return info, nil
}

func (r *MemoryRepository) ClassTeacherAssigned(_ context.Context, orgID, classID, userID string) (bool, error) {
	r.store.Mu.RLock()
	defer r.store.Mu.RUnlock()
	cls, ok := r.store.Classes[classID]
	if !ok || cls.OrgID != orgID {
		return false, nil
	}
	if cls.HomeroomTeacherID == userID {
		return true, nil
	}
	for _, teach := range r.store.ClassSubjects {
		if teach.OrgID == orgID && teach.ClassID == classID && teach.TeacherID == userID {
			return true, nil
		}
	}
	for _, slot := range r.store.Slots {
		if slot.OrgID == orgID && slot.ClassID == classID && slot.TeacherID == userID {
			return true, nil
		}
	}
	return false, nil
}

func (r *MemoryRepository) TeacherClassIDs(_ context.Context, orgID, userID string) ([]string, error) {
	r.store.Mu.RLock()
	defer r.store.Mu.RUnlock()
	seen := map[string]bool{}
	out := []string{}
	add := func(id string) {
		if id != "" && !seen[id] {
			seen[id] = true
			out = append(out, id)
		}
	}
	for _, cls := range r.store.Classes {
		if cls.OrgID == orgID && cls.HomeroomTeacherID == userID {
			add(cls.ID)
		}
	}
	for _, teach := range r.store.ClassSubjects {
		if teach.OrgID == orgID && teach.TeacherID == userID {
			add(teach.ClassID)
		}
	}
	for _, slot := range r.store.Slots {
		if slot.OrgID == orgID && slot.TeacherID == userID {
			add(slot.ClassID)
		}
	}
	sort.Strings(out)
	return out, nil
}

func (r *MemoryRepository) ClassTeacherUserIDs(_ context.Context, orgID, classID string) ([]string, error) {
	r.store.Mu.RLock()
	defer r.store.Mu.RUnlock()
	seen := map[string]bool{}
	out := []string{}
	add := func(id string) {
		if id != "" && !seen[id] {
			seen[id] = true
			out = append(out, id)
		}
	}
	if cls, ok := r.store.Classes[classID]; ok && cls.OrgID == orgID {
		add(cls.HomeroomTeacherID)
	}
	for _, teach := range r.store.ClassSubjects {
		if teach.OrgID == orgID && teach.ClassID == classID {
			add(teach.TeacherID)
		}
	}
	for _, slot := range r.store.Slots {
		if slot.OrgID == orgID && slot.ClassID == classID {
			add(slot.TeacherID)
		}
	}
	sort.Strings(out)
	return out, nil
}

func (r *MemoryRepository) CreateExcuse(_ context.Context, excuse *biz.Excuse) error {
	r.store.Mu.Lock()
	defer r.store.Mu.Unlock()
	cp := *excuse
	cp.DecidedAt = cloneTimePtr(excuse.DecidedAt)
	r.store.Excuses[excuse.ID] = &cp
	return nil
}

func (r *MemoryRepository) UpdateExcuse(_ context.Context, excuse *biz.Excuse) error {
	r.store.Mu.Lock()
	defer r.store.Mu.Unlock()
	if _, ok := r.store.Excuses[excuse.ID]; !ok {
		return repoerr.ErrNotFound
	}
	cp := *excuse
	cp.DecidedAt = cloneTimePtr(excuse.DecidedAt)
	r.store.Excuses[excuse.ID] = &cp
	return nil
}

func cloneExcuse(e *biz.Excuse) *biz.Excuse {
	if e == nil {
		return nil
	}
	cp := *e
	cp.DecidedAt = cloneTimePtr(e.DecidedAt)
	return &cp
}

func (r *MemoryRepository) GetExcuse(_ context.Context, orgID, id string) (*biz.Excuse, error) {
	r.store.Mu.RLock()
	defer r.store.Mu.RUnlock()
	e, ok := r.store.Excuses[id]
	if !ok || e.OrgID != orgID {
		return nil, repoerr.ErrNotFound
	}
	return cloneExcuse(e), nil
}

func (r *MemoryRepository) FindPendingExcuse(_ context.Context, orgID, sessionID, studentID string) (*biz.Excuse, error) {
	r.store.Mu.RLock()
	defer r.store.Mu.RUnlock()
	for _, e := range r.store.Excuses {
		if e.OrgID == orgID && e.SessionID == sessionID && e.StudentID == studentID && e.State == "pending" {
			return cloneExcuse(e), nil
		}
	}
	return nil, repoerr.ErrNotFound
}

func (r *MemoryRepository) ListExcuses(_ context.Context, orgID, classID, state string) ([]*biz.Excuse, error) {
	r.store.Mu.RLock()
	defer r.store.Mu.RUnlock()
	out := []*biz.Excuse{}
	for _, e := range r.store.Excuses {
		if e.OrgID != orgID {
			continue
		}
		if classID != "" && e.ClassID != classID {
			continue
		}
		if state != "" && e.State != state {
			continue
		}
		out = append(out, cloneExcuse(e))
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].CreatedAt.Equal(out[j].CreatedAt) {
			return out[i].ID < out[j].ID
		}
		return out[i].CreatedAt.Before(out[j].CreatedAt)
	})
	return out, nil
}

func (r *MemoryRepository) UpdateClassGeofence(_ context.Context, orgID, classID, roomName string, lat, lng *float64, radius *int) error {
	r.store.Mu.Lock()
	defer r.store.Mu.Unlock()
	cls, ok := r.store.Classes[classID]
	if !ok || cls.OrgID != orgID {
		return repoerr.ErrNotFound
	}
	r.store.ClassGeo[classID] = &biz.ClassGeo{
		ClassID: classID, OrgID: orgID, SchoolID: cls.SchoolID, RoomName: roomName,
		Latitude: cloneFloatPtr(lat), Longitude: cloneFloatPtr(lng), RadiusM: cloneIntPtr(radius),
	}
	return nil
}

func (r *MemoryRepository) GetSlot(_ context.Context, orgID, slotID string) (*biz.SlotInfo, error) {
	r.store.Mu.RLock()
	defer r.store.Mu.RUnlock()
	slot, ok := r.store.Slots[slotID]
	if !ok || slot.OrgID != orgID {
		return nil, repoerr.ErrNotFound
	}
	return &biz.SlotInfo{
		ID: slot.ID, SchoolID: slot.SchoolID, ClassID: slot.ClassID, SubjectID: slot.SubjectID,
		TeacherID: slot.TeacherID, DayOfWeek: slot.DayOfWeek, StartTime: slot.StartTime,
		EndTime: slot.EndTime, Room: slot.Room,
	}, nil
}

func (r *MemoryRepository) ListClassDaySlots(_ context.Context, orgID, classID string, day int) ([]*biz.SlotInfo, error) {
	r.store.Mu.RLock()
	defer r.store.Mu.RUnlock()
	out := make([]*biz.SlotInfo, 0)
	for _, slot := range r.store.Slots {
		if slot.OrgID == orgID && slot.ClassID == classID && slot.DayOfWeek == day {
			out = append(out, &biz.SlotInfo{
				ID: slot.ID, SchoolID: slot.SchoolID, ClassID: slot.ClassID, SubjectID: slot.SubjectID,
				TeacherID: slot.TeacherID, DayOfWeek: slot.DayOfWeek, StartTime: slot.StartTime,
				EndTime: slot.EndTime, Room: slot.Room,
			})
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].StartTime < out[j].StartTime })
	return out, nil
}

func (r *MemoryRepository) GetSubjectName(_ context.Context, orgID, subjectID string) (string, error) {
	r.store.Mu.RLock()
	defer r.store.Mu.RUnlock()
	subj, ok := r.store.Subjects[subjectID]
	if !ok || subj.OrgID != orgID {
		return "", repoerr.ErrNotFound
	}
	return subj.Name, nil
}

func (r *MemoryRepository) hydrateSessionLocked(s *biz.Session) *biz.Session {
	cp := cloneSession(s)
	if cls, ok := r.store.Classes[cp.ClassID]; ok && cls.OrgID == cp.OrgID {
		cp.ClassName = cls.Name
	}
	if cp.SubjectID != "" {
		if subj, ok := r.store.Subjects[cp.SubjectID]; ok && subj.OrgID == cp.OrgID {
			cp.SubjectName = subj.Name
		}
	}
	count := 0
	for _, c := range r.store.AttendanceCheckins {
		if c.OrgID == cp.OrgID && c.SessionID == cp.ID {
			count++
		}
	}
	cp.CheckinCount = count
	return cp
}

func (r *MemoryRepository) FindSessionByIdentity(_ context.Context, orgID, classID, sessionDate, subjectID, slotID string) (*biz.Session, error) {
	r.store.Mu.RLock()
	defer r.store.Mu.RUnlock()
	for _, s := range r.store.AttendanceSessions {
		if s.OrgID == orgID && s.ClassID == classID && s.SessionDate == sessionDate &&
			s.SubjectID == subjectID && s.TimetableSlotID == slotID {
			return r.hydrateSessionLocked(s), nil
		}
	}
	return nil, repoerr.ErrNotFound
}

func (r *MemoryRepository) GetSession(_ context.Context, orgID, id string) (*biz.Session, error) {
	r.store.Mu.RLock()
	defer r.store.Mu.RUnlock()
	s, ok := r.store.AttendanceSessions[id]
	if !ok || s.OrgID != orgID {
		return nil, repoerr.ErrNotFound
	}
	return r.hydrateSessionLocked(s), nil
}

func (r *MemoryRepository) ListSessions(_ context.Context, orgID, classID string) ([]*biz.Session, error) {
	r.store.Mu.RLock()
	defer r.store.Mu.RUnlock()
	out := make([]*biz.Session, 0)
	for _, s := range r.store.AttendanceSessions {
		if s.OrgID != orgID {
			continue
		}
		if classID != "" && s.ClassID != classID {
			continue
		}
		out = append(out, r.hydrateSessionLocked(s))
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].SessionDate != out[j].SessionDate {
			return out[i].SessionDate > out[j].SessionDate
		}
		return out[i].CreatedAt.After(out[j].CreatedAt)
	})
	if len(out) > 100 {
		out = out[:100]
	}
	return out, nil
}

func (r *MemoryRepository) CreateSession(_ context.Context, session *biz.Session) error {
	r.store.Mu.Lock()
	defer r.store.Mu.Unlock()
	if _, exists := r.store.AttendanceSessions[session.ID]; exists {
		return repoerr.ErrConflict
	}
	for _, s := range r.store.AttendanceSessions {
		if s.OrgID == session.OrgID && s.ClassID == session.ClassID && s.SessionDate == session.SessionDate &&
			s.SubjectID == session.SubjectID && s.TimetableSlotID == session.TimetableSlotID {
			return repoerr.ErrConflict
		}
	}
	cp := cloneSession(session)
	cp.ClassName, cp.SubjectName = "", ""
	r.store.AttendanceSessions[cp.ID] = cp
	return nil
}

func (r *MemoryRepository) UpdateSessionSchedule(_ context.Context, orgID, sessionID, slotID string, periodStart, periodEnd *time.Time) error {
	r.store.Mu.Lock()
	defer r.store.Mu.Unlock()
	s, ok := r.store.AttendanceSessions[sessionID]
	if !ok || s.OrgID != orgID {
		return repoerr.ErrNotFound
	}
	s.TimetableSlotID = slotID
	s.PeriodStartAt = cloneTimePtr(periodStart)
	s.PeriodEndAt = cloneTimePtr(periodEnd)
	s.UpdatedAt = time.Now().UTC()
	return nil
}

func (r *MemoryRepository) UpdateSessionCheckin(_ context.Context, sessionID string, now time.Time, userID string, deadline time.Time, secret string, rotation int, geoLat, geoLng *float64, geoRadiusM *int, mode string) error {
	r.store.Mu.Lock()
	defer r.store.Mu.Unlock()
	s, ok := r.store.AttendanceSessions[sessionID]
	if !ok {
		return repoerr.ErrNotFound
	}
	s.OpenedAt = &now
	s.OpenedBy = userID
	s.ClosedAt = nil
	s.CheckinEnabled = true
	s.CheckinDeadline = &deadline
	s.QRSecret = secret
	s.QRRotationSeconds = &rotation
	s.GeoLat = cloneFloatPtr(geoLat)
	s.GeoLng = cloneFloatPtr(geoLng)
	s.GeoRadiusM = cloneIntPtr(geoRadiusM)
	s.CheckinMode = mode
	s.UpdatedAt = now
	return nil
}

func (r *MemoryRepository) MarkSessionSubmitted(_ context.Context, orgID, sessionID string, now time.Time) error {
	r.store.Mu.Lock()
	defer r.store.Mu.Unlock()
	s, ok := r.store.AttendanceSessions[sessionID]
	if !ok || s.OrgID != orgID {
		return repoerr.ErrNotFound
	}
	s.Status = "submitted"
	s.SubmittedAt = &now
	if s.ClosedAt == nil {
		s.ClosedAt = &now
	}
	s.UpdatedAt = now
	return nil
}

func (r *MemoryRepository) ListRecords(_ context.Context, orgID, sessionID string, allowedStudentIDs []string) ([]*biz.Record, error) {
	r.store.Mu.RLock()
	defer r.store.Mu.RUnlock()
	if allowedStudentIDs != nil && len(allowedStudentIDs) == 0 {
		return []*biz.Record{}, nil
	}
	allowed := map[string]bool{}
	for _, id := range allowedStudentIDs {
		allowed[id] = true
	}
	out := make([]*biz.Record, 0)
	for _, rec := range r.store.AttendanceRecords {
		if rec.OrgID != orgID || rec.SessionID != sessionID {
			continue
		}
		if allowedStudentIDs != nil && !allowed[rec.StudentID] {
			continue
		}
		out = append(out, cloneRecord(rec))
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].CreatedAt.Equal(out[j].CreatedAt) {
			return out[i].ID < out[j].ID
		}
		return out[i].CreatedAt.Before(out[j].CreatedAt)
	})
	return out, nil
}

func (r *MemoryRepository) GetRecord(_ context.Context, orgID, recordID string) (*biz.Record, error) {
	r.store.Mu.RLock()
	defer r.store.Mu.RUnlock()
	rec, ok := r.store.AttendanceRecords[recordID]
	if !ok || rec.OrgID != orgID {
		return nil, repoerr.ErrNotFound
	}
	return cloneRecord(rec), nil
}

func (r *MemoryRepository) GetRecordBySessionStudent(_ context.Context, orgID, sessionID, studentID string) (*biz.Record, error) {
	r.store.Mu.RLock()
	defer r.store.Mu.RUnlock()
	for _, rec := range r.store.AttendanceRecords {
		if rec.OrgID == orgID && rec.SessionID == sessionID && rec.StudentID == studentID {
			return cloneRecord(rec), nil
		}
	}
	return nil, repoerr.ErrNotFound
}

func (r *MemoryRepository) UpsertRecord(_ context.Context, record *biz.Record) error {
	r.store.Mu.Lock()
	defer r.store.Mu.Unlock()
	for id, existing := range r.store.AttendanceRecords {
		if existing.OrgID == record.OrgID && existing.SessionID == record.SessionID && existing.StudentID == record.StudentID {
			if id != record.ID {
				delete(r.store.AttendanceRecords, id)
			}
			break
		}
	}
	cp := cloneRecord(record)
	r.store.AttendanceRecords[record.ID] = cp
	return nil
}

func (r *MemoryRepository) CreateCheckinIfAbsent(_ context.Context, checkin *biz.Checkin) (bool, error) {
	r.store.Mu.Lock()
	defer r.store.Mu.Unlock()
	for _, existing := range r.store.AttendanceCheckins {
		if existing.OrgID == checkin.OrgID && existing.SessionID == checkin.SessionID && existing.StudentID == checkin.StudentID {
			return false, nil
		}
	}
	r.store.AttendanceCheckins[checkin.ID] = cloneCheckin(checkin)
	return true, nil
}

func (r *MemoryRepository) GetCheckin(_ context.Context, orgID, sessionID, studentID string) (*biz.Checkin, error) {
	r.store.Mu.RLock()
	defer r.store.Mu.RUnlock()
	for _, c := range r.store.AttendanceCheckins {
		if c.OrgID == orgID && c.SessionID == sessionID && c.StudentID == studentID {
			return cloneCheckin(c), nil
		}
	}
	return nil, repoerr.ErrNotFound
}

func (r *MemoryRepository) ListCheckins(_ context.Context, orgID, sessionID string) ([]*biz.Checkin, error) {
	r.store.Mu.RLock()
	defer r.store.Mu.RUnlock()
	out := make([]*biz.Checkin, 0)
	for _, c := range r.store.AttendanceCheckins {
		if c.OrgID == orgID && c.SessionID == sessionID {
			out = append(out, cloneCheckin(c))
		}
	}
	return out, nil
}

func (r *MemoryRepository) CreateAttachment(_ context.Context, attachment *biz.Attachment) error {
	r.store.Mu.Lock()
	defer r.store.Mu.Unlock()
	if _, exists := r.store.AttendanceAttachments[attachment.ID]; exists {
		return repoerr.ErrConflict
	}
	cp := cloneAttachment(attachment)
	r.store.AttendanceAttachments[attachment.ID] = cp
	return nil
}

func (r *MemoryRepository) GetAttachment(_ context.Context, orgID, id string) (*biz.Attachment, error) {
	r.store.Mu.RLock()
	defer r.store.Mu.RUnlock()
	att, ok := r.store.AttendanceAttachments[id]
	if !ok || att.OrgID != orgID || att.DeletedAt != nil {
		return nil, repoerr.ErrNotFound
	}
	return cloneAttachment(att), nil
}

func (r *MemoryRepository) ListAttachments(_ context.Context, orgID string, recordIDs []string) ([]*biz.Attachment, error) {
	r.store.Mu.RLock()
	defer r.store.Mu.RUnlock()
	ids := map[string]bool{}
	for _, id := range recordIDs {
		ids[id] = true
	}
	out := make([]*biz.Attachment, 0)
	for _, att := range r.store.AttendanceAttachments {
		if att.OrgID == orgID && att.DeletedAt == nil && ids[att.RecordID] {
			out = append(out, cloneAttachment(att))
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].CreatedAt.Before(out[j].CreatedAt) })
	return out, nil
}

func (r *MemoryRepository) SoftDeleteAttachment(_ context.Context, orgID, id string, at time.Time) error {
	r.store.Mu.Lock()
	defer r.store.Mu.Unlock()
	att, ok := r.store.AttendanceAttachments[id]
	if !ok || att.OrgID != orgID || att.DeletedAt != nil {
		return repoerr.ErrNotFound
	}
	ts := at
	att.DeletedAt = &ts
	return nil
}

func (r *MemoryRepository) AddHistory(_ context.Context, history *biz.History) error {
	r.store.Mu.Lock()
	defer r.store.Mu.Unlock()
	cp := cloneHistory(history)
	r.store.AttendanceHistories[cp.ID] = cp
	return nil
}

func (r *MemoryRepository) ListHistories(_ context.Context, orgID, modelType string, modelIDs []string) ([]*biz.History, error) {
	r.store.Mu.RLock()
	defer r.store.Mu.RUnlock()
	ids := map[string]bool{}
	for _, id := range modelIDs {
		ids[id] = true
	}
	out := make([]*biz.History, 0)
	for _, h := range r.store.AttendanceHistories {
		if h.OrgID == orgID && h.ModelType == modelType && ids[h.ModelID] {
			out = append(out, cloneHistory(h))
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].CreatedAt.Equal(out[j].CreatedAt) {
			return out[i].ID < out[j].ID
		}
		return out[i].CreatedAt.Before(out[j].CreatedAt)
	})
	return out, nil
}

func (r *MemoryRepository) GetSyncLog(_ context.Context, idempotencyKey string) (*biz.SyncLog, error) {
	r.store.Mu.RLock()
	defer r.store.Mu.RUnlock()
	log, ok := r.store.AttendanceSync[idempotencyKey]
	if !ok {
		return nil, repoerr.ErrNotFound
	}
	cp := *log
	return &cp, nil
}

func (r *MemoryRepository) CreateSyncLog(_ context.Context, log *biz.SyncLog) error {
	r.store.Mu.Lock()
	defer r.store.Mu.Unlock()
	if _, exists := r.store.AttendanceSync[log.IdempotencyKey]; exists {
		return repoerr.ErrConflict
	}
	cp := *log
	r.store.AttendanceSync[log.IdempotencyKey] = &cp
	return nil
}

func (r *MemoryRepository) ListStudentAttendanceRows(_ context.Context, orgID, studentID, fromDate, toDate, sessionID string) ([]*biz.StudentAttendanceRow, error) {
	r.store.Mu.RLock()
	defer r.store.Mu.RUnlock()
	out := make([]*biz.StudentAttendanceRow, 0)
	for _, s := range r.store.AttendanceSessions {
		if s.OrgID != orgID {
			continue
		}
		if sessionID != "" && s.ID != sessionID {
			continue
		}
		if fromDate != "" && s.SessionDate < fromDate {
			continue
		}
		if toDate != "" && s.SessionDate > toDate {
			continue
		}
		if _, ok := r.store.Roster[rosterKey(s.ClassID, studentID)]; !ok {
			continue
		}
		row := &biz.StudentAttendanceRow{
			SchoolID: s.SchoolID, SessionID: s.ID, SessionDate: s.SessionDate, ClassID: s.ClassID,
			SubjectID: s.SubjectID, PeriodStartAt: cloneTimePtr(s.PeriodStartAt), PeriodEndAt: cloneTimePtr(s.PeriodEndAt),
		}
		if cls, ok := r.store.Classes[s.ClassID]; ok && cls.OrgID == orgID {
			row.ClassName = cls.Name
		}
		if s.SubjectID != "" {
			if subj, ok := r.store.Subjects[s.SubjectID]; ok && subj.OrgID == orgID {
				row.SubjectName = subj.Name
			}
		}
		if slot, ok := r.store.Slots[s.TimetableSlotID]; ok && slot.OrgID == orgID {
			row.StartTime, row.EndTime, row.Room = slot.StartTime, slot.EndTime, slot.Room
		}
		for _, rec := range r.store.AttendanceRecords {
			if rec.OrgID == orgID && rec.SessionID == s.ID && rec.StudentID == studentID {
				row.RecordID, row.Status, row.Note, row.Source = rec.ID, rec.Status, rec.Note, rec.Source
				row.ArrivedAt = cloneTimePtr(rec.ArrivedAt)
				break
			}
		}
		for _, c := range r.store.AttendanceCheckins {
			if c.OrgID == orgID && c.SessionID == s.ID && c.StudentID == studentID {
				ts := c.CheckedInAt
				row.CheckedInAt = &ts
				row.CheckinMethod = c.Method
				break
			}
		}
		out = append(out, row)
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].SessionDate != out[j].SessionDate {
			return out[i].SessionDate > out[j].SessionDate
		}
		return out[i].StartTime < out[j].StartTime
	})
	if len(out) > 200 {
		out = out[:200]
	}
	return out, nil
}

func (r *MemoryRepository) RecapRows(_ context.Context, orgID string, year, month int, classID string, schoolIDs []string) ([]*biz.RecapRow, error) {
	r.store.Mu.RLock()
	defer r.store.Mu.RUnlock()
	if schoolIDs != nil && len(schoolIDs) == 0 {
		return []*biz.RecapRow{}, nil
	}
	schoolSet := map[string]bool{}
	for _, id := range schoolIDs {
		schoolSet[id] = true
	}
	byStudent := map[string]*biz.RecapRow{}
	for _, s := range r.store.AttendanceSessions {
		if s.OrgID != orgID {
			continue
		}
		if year > 0 && len(s.SessionDate) >= 7 {
			y, errY := strconv.Atoi(s.SessionDate[0:4])
			m, errM := strconv.Atoi(s.SessionDate[5:7])
			if errY != nil || errM != nil {
				continue
			}
			if y != year || m != month {
				continue
			}
		}
		if classID != "" && s.ClassID != classID {
			continue
		}
		if schoolIDs != nil && !schoolSet[s.SchoolID] {
			continue
		}
		for _, rec := range r.store.AttendanceRecords {
			if rec.OrgID != orgID || rec.SessionID != s.ID {
				continue
			}
			roster := r.store.Roster[rosterKey(s.ClassID, rec.StudentID)]
			nis, name := "", "Siswa"
			if roster != nil {
				nis, name = roster.NIS, roster.FullName
			}
			key := s.ClassID + ":" + rec.StudentID
			row := byStudent[key]
			if row == nil {
				row = &biz.RecapRow{StudentID: rec.StudentID, ClassID: s.ClassID, NIS: nis, Name: name}
				byStudent[key] = row
			}
			switch rec.Status {
			case "hadir":
				row.Hadir++
			case "terlambat":
				row.Terlambat++
			case "sakit":
				row.Sakit++
			case "izin":
				row.Izin++
			case "alpa":
				row.Alpa++
			}
		}
	}
	out := make([]*biz.RecapRow, 0, len(byStudent))
	for _, row := range byStudent {
		out = append(out, row)
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].NIS < out[j].NIS })
	return out, nil
}
