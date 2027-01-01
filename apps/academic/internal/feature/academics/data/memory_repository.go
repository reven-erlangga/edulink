// Package data contains memory and PostgreSQL repositories for the academics feature.
package data

import (
	"context"
	"sort"
	"strings"

	"github.com/google/uuid"

	"github.com/edulink/academic/internal/feature/academics/biz"
	"github.com/edulink/academic/internal/shared/memdb"
	"github.com/edulink/academic/internal/shared/repoerr"
)

// MemoryRepository is an in-memory academics repository.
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

func (r *MemoryRepository) SeedCurricula(_ context.Context, rows []biz.Curriculum) error {
	r.store.Mu.Lock()
	defer r.store.Mu.Unlock()
	for i := range rows {
		row := rows[i]
		if _, exists := r.store.Curricula[row.Code]; !exists {
			cp := row
			r.store.Curricula[row.Code] = &cp
		}
	}
	return nil
}

func (r *MemoryRepository) ListCurricula(_ context.Context) ([]*biz.Curriculum, error) {
	r.store.Mu.RLock()
	defer r.store.Mu.RUnlock()
	out := make([]*biz.Curriculum, 0, len(r.store.Curricula))
	for _, row := range r.store.Curricula {
		cp := *row
		out = append(out, &cp)
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Code < out[j].Code })
	return out, nil
}

func (r *MemoryRepository) CurriculumActive(_ context.Context, code string) (bool, error) {
	r.store.Mu.RLock()
	defer r.store.Mu.RUnlock()
	row, ok := r.store.Curricula[strings.TrimSpace(code)]
	return ok && row.IsActive, nil
}

func (r *MemoryRepository) ListYears(_ context.Context, orgID, schoolID string) ([]*biz.AcademicYear, error) {
	r.store.Mu.RLock()
	defer r.store.Mu.RUnlock()
	out := make([]*biz.AcademicYear, 0)
	for _, row := range r.store.Years {
		if row.OrgID != orgID {
			continue
		}
		if schoolID != "" && row.SchoolID != schoolID {
			continue
		}
		cp := *row
		out = append(out, &cp)
	}
	return out, nil
}

func (r *MemoryRepository) GetYear(_ context.Context, orgID, id string) (*biz.AcademicYear, error) {
	r.store.Mu.RLock()
	defer r.store.Mu.RUnlock()
	row, ok := r.store.Years[id]
	if !ok || row.OrgID != orgID {
		return nil, repoerr.ErrNotFound
	}
	cp := *row
	return &cp, nil
}

func (r *MemoryRepository) YearNameExists(_ context.Context, orgID, schoolID, name string) (bool, error) {
	r.store.Mu.RLock()
	defer r.store.Mu.RUnlock()
	for _, row := range r.store.Years {
		if row.OrgID == orgID && row.SchoolID == schoolID && strings.EqualFold(strings.TrimSpace(row.Name), strings.TrimSpace(name)) {
			return true, nil
		}
	}
	return false, nil
}

func (r *MemoryRepository) OverlappingYear(_ context.Context, orgID, schoolID, start, end, excludeID string) (*biz.AcademicYear, error) {
	r.store.Mu.RLock()
	defer r.store.Mu.RUnlock()
	for _, row := range r.store.Years {
		if row.OrgID != orgID || row.SchoolID != schoolID || row.ID == excludeID {
			continue
		}
		if row.StartDate == "" || row.EndDate == "" {
			continue
		}
		if start <= row.EndDate && end >= row.StartDate {
			cp := *row
			return &cp, nil
		}
	}
	return nil, nil
}

func (r *MemoryRepository) CreateYear(_ context.Context, year *biz.AcademicYear) error {
	r.store.Mu.Lock()
	defer r.store.Mu.Unlock()
	if _, exists := r.store.Years[year.ID]; exists {
		return repoerr.ErrConflict
	}
	for _, row := range r.store.Years {
		if row.OrgID == year.OrgID && row.SchoolID == year.SchoolID && strings.EqualFold(row.Name, year.Name) {
			return repoerr.ErrConflict
		}
	}
	cp := *year
	r.store.Years[year.ID] = &cp
	return nil
}

func (r *MemoryRepository) CreatePeriod(_ context.Context, orgID, schoolID string, years []*biz.AcademicYear, semesters []*biz.Semester, deactivate bool) error {
	r.store.Mu.Lock()
	defer r.store.Mu.Unlock()
	if deactivate {
		for _, y := range r.store.Years {
			if y.OrgID == orgID && y.SchoolID == schoolID {
				y.IsActive = false
			}
		}
		for _, s := range r.store.Semesters {
			if s.OrgID == orgID {
				if y, ok := r.store.Years[s.AcademicYearID]; ok && y.SchoolID == schoolID {
					s.IsActive = false
				}
			}
		}
	}
	for _, y := range years {
		if _, exists := r.store.Years[y.ID]; exists {
			return repoerr.ErrConflict
		}
		for _, existing := range r.store.Years {
			if existing.OrgID == orgID && existing.SchoolID == schoolID && strings.EqualFold(existing.Name, y.Name) {
				return repoerr.ErrConflict
			}
		}
		if y.StartDate != "" && y.EndDate != "" {
			for _, existing := range r.store.Years {
				if existing.OrgID != orgID || existing.SchoolID != schoolID || existing.StartDate == "" || existing.EndDate == "" {
					continue
				}
				if y.StartDate <= existing.EndDate && y.EndDate >= existing.StartDate {
					return repoerr.ErrConflict
				}
			}
		}
	}
	for _, s := range semesters {
		if _, exists := r.store.Semesters[s.ID]; exists {
			return repoerr.ErrConflict
		}
	}
	for _, y := range years {
		cp := *y
		r.store.Years[y.ID] = &cp
	}
	for _, s := range semesters {
		cp := *s
		r.store.Semesters[s.ID] = &cp
	}
	return nil
}

func (r *MemoryRepository) UpdateYearPeriod(_ context.Context, year *biz.AcademicYear, semesters []*biz.Semester) error {
	r.store.Mu.Lock()
	defer r.store.Mu.Unlock()
	existing, ok := r.store.Years[year.ID]
	if !ok || existing.OrgID != year.OrgID {
		return repoerr.ErrNotFound
	}
	cp := *year
	r.store.Years[year.ID] = &cp
	for _, s := range semesters {
		found := false
		for _, cur := range r.store.Semesters {
			if cur.OrgID == year.OrgID && cur.AcademicYearID == year.ID && strings.EqualFold(cur.Name, s.Name) {
				cur.StartDate = s.StartDate
				cur.EndDate = s.EndDate
				cur.UpdatedAt = s.UpdatedAt
				found = true
			}
		}
		if !found {
			sc := *s
			if sc.ID == "" {
				sc.ID = uuid.NewString()
			}
			sc.AcademicYearID = year.ID
			r.store.Semesters[sc.ID] = &sc
		}
	}
	return nil
}

func (r *MemoryRepository) DeactivateYears(_ context.Context, orgID, schoolID string) error {
	r.store.Mu.Lock()
	defer r.store.Mu.Unlock()
	for _, y := range r.store.Years {
		if y.OrgID == orgID && y.SchoolID == schoolID {
			y.IsActive = false
		}
	}
	return nil
}

func (r *MemoryRepository) ActivateYear(_ context.Context, orgID, schoolID, yearID string) error {
	r.store.Mu.Lock()
	defer r.store.Mu.Unlock()
	row, ok := r.store.Years[yearID]
	if !ok || row.OrgID != orgID || row.SchoolID != schoolID {
		return repoerr.ErrNotFound
	}
	for _, y := range r.store.Years {
		if y.OrgID == orgID && y.SchoolID == schoolID {
			y.IsActive = y.ID == yearID
		}
	}
	return nil
}

func (r *MemoryRepository) ActiveYearForSchool(_ context.Context, orgID, schoolID string) (*biz.AcademicYear, error) {
	r.store.Mu.RLock()
	defer r.store.Mu.RUnlock()
	for _, y := range r.store.Years {
		if y.OrgID == orgID && y.SchoolID == schoolID && y.IsActive {
			cp := *y
			return &cp, nil
		}
	}
	return nil, repoerr.ErrNotFound
}

func (r *MemoryRepository) PeriodImpact(_ context.Context, orgID, yearID string) (int, int, error) {
	r.store.Mu.RLock()
	defer r.store.Mu.RUnlock()
	count := 0
	for _, c := range r.store.Classes {
		if c.OrgID == orgID && c.AcademicYearID == yearID {
			count++
		}
	}
	return 0, count, nil
}

func (r *MemoryRepository) ListSemesters(_ context.Context, orgID, yearID string) ([]*biz.Semester, error) {
	r.store.Mu.RLock()
	defer r.store.Mu.RUnlock()
	out := make([]*biz.Semester, 0)
	for _, s := range r.store.Semesters {
		if s.OrgID == orgID && s.AcademicYearID == yearID {
			cp := *s
			out = append(out, &cp)
		}
	}
	return out, nil
}

func (r *MemoryRepository) GetSemester(_ context.Context, orgID, id string) (*biz.Semester, error) {
	r.store.Mu.RLock()
	defer r.store.Mu.RUnlock()
	row, ok := r.store.Semesters[id]
	if !ok || row.OrgID != orgID {
		return nil, repoerr.ErrNotFound
	}
	cp := *row
	return &cp, nil
}

func (r *MemoryRepository) SemesterDuplicate(_ context.Context, orgID, yearID, nameLower string) (bool, error) {
	r.store.Mu.RLock()
	defer r.store.Mu.RUnlock()
	for _, s := range r.store.Semesters {
		if s.OrgID == orgID && s.AcademicYearID == yearID && strings.EqualFold(s.Name, strings.TrimSpace(nameLower)) {
			return true, nil
		}
	}
	return false, nil
}

func (r *MemoryRepository) CreateSemester(_ context.Context, semester *biz.Semester, deactivate bool) error {
	r.store.Mu.Lock()
	defer r.store.Mu.Unlock()
	if deactivate {
		for _, s := range r.store.Semesters {
			if s.OrgID == semester.OrgID && s.AcademicYearID == semester.AcademicYearID {
				s.IsActive = false
			}
		}
	}
	if _, exists := r.store.Semesters[semester.ID]; exists {
		return repoerr.ErrConflict
	}
	for _, s := range r.store.Semesters {
		if s.OrgID == semester.OrgID && s.AcademicYearID == semester.AcademicYearID && strings.EqualFold(s.Name, semester.Name) {
			return repoerr.ErrConflict
		}
	}
	cp := *semester
	r.store.Semesters[semester.ID] = &cp
	return nil
}

func (r *MemoryRepository) DeactivateSemesters(_ context.Context, orgID, yearID string) error {
	r.store.Mu.Lock()
	defer r.store.Mu.Unlock()
	for _, s := range r.store.Semesters {
		if s.OrgID == orgID && s.AcademicYearID == yearID {
			s.IsActive = false
		}
	}
	return nil
}

func (r *MemoryRepository) UpdateSemesterBounds(_ context.Context, orgID, yearID string, bounds []*biz.Semester) error {
	r.store.Mu.Lock()
	defer r.store.Mu.Unlock()
	for _, b := range bounds {
		for _, s := range r.store.Semesters {
			if s.OrgID == orgID && s.AcademicYearID == yearID && strings.EqualFold(s.Name, b.Name) {
				s.StartDate = b.StartDate
				s.EndDate = b.EndDate
				s.UpdatedAt = b.UpdatedAt
			}
		}
	}
	return nil
}

func (r *MemoryRepository) ListSubjects(_ context.Context, orgID string) ([]*biz.Subject, error) {
	r.store.Mu.RLock()
	defer r.store.Mu.RUnlock()
	out := make([]*biz.Subject, 0)
	for _, s := range r.store.Subjects {
		if s.OrgID == orgID {
			cp := *s
			out = append(out, &cp)
		}
	}
	return out, nil
}

func (r *MemoryRepository) GetSubject(_ context.Context, orgID, id string) (*biz.Subject, error) {
	r.store.Mu.RLock()
	defer r.store.Mu.RUnlock()
	row, ok := r.store.Subjects[id]
	if !ok || row.OrgID != orgID {
		return nil, repoerr.ErrNotFound
	}
	cp := *row
	return &cp, nil
}

func (r *MemoryRepository) CreateSubject(_ context.Context, subject *biz.Subject) error {
	r.store.Mu.Lock()
	defer r.store.Mu.Unlock()
	if _, exists := r.store.Subjects[subject.ID]; exists {
		return repoerr.ErrConflict
	}
	for _, s := range r.store.Subjects {
		if s.OrgID == subject.OrgID && strings.EqualFold(s.Code, subject.Code) {
			return repoerr.ErrConflict
		}
	}
	cp := *subject
	r.store.Subjects[subject.ID] = &cp
	return nil
}

func (r *MemoryRepository) UpdateSubject(_ context.Context, subject *biz.Subject) error {
	r.store.Mu.Lock()
	defer r.store.Mu.Unlock()
	row, ok := r.store.Subjects[subject.ID]
	if !ok || row.OrgID != subject.OrgID {
		return repoerr.ErrNotFound
	}
	cp := *subject
	r.store.Subjects[subject.ID] = &cp
	return nil
}

func (r *MemoryRepository) ListClasses(_ context.Context, orgID, academicYearID, schoolID string) ([]*biz.Class, error) {
	r.store.Mu.RLock()
	defer r.store.Mu.RUnlock()
	out := make([]*biz.Class, 0)
	for _, c := range r.store.Classes {
		if c.OrgID != orgID {
			continue
		}
		if academicYearID != "" && c.AcademicYearID != academicYearID {
			continue
		}
		if schoolID != "" && c.SchoolID != schoolID {
			continue
		}
		cp := *c
		out = append(out, &cp)
	}
	return out, nil
}

func (r *MemoryRepository) GetClass(_ context.Context, orgID, id string) (*biz.Class, error) {
	r.store.Mu.RLock()
	defer r.store.Mu.RUnlock()
	row, ok := r.store.Classes[id]
	if !ok || row.OrgID != orgID {
		return nil, repoerr.ErrNotFound
	}
	cp := *row
	return &cp, nil
}

func (r *MemoryRepository) ClassNameExists(_ context.Context, orgID, schoolID, academicYearID, name, excludeID string) (bool, error) {
	r.store.Mu.RLock()
	defer r.store.Mu.RUnlock()
	for _, c := range r.store.Classes {
		if c.OrgID == orgID && c.SchoolID == schoolID && c.AcademicYearID == academicYearID && c.ID != excludeID &&
			strings.EqualFold(c.Name, strings.TrimSpace(name)) {
			return true, nil
		}
	}
	return false, nil
}

func (r *MemoryRepository) CreateClass(_ context.Context, class *biz.Class) error {
	r.store.Mu.Lock()
	defer r.store.Mu.Unlock()
	if _, exists := r.store.Classes[class.ID]; exists {
		return repoerr.ErrConflict
	}
	for _, c := range r.store.Classes {
		if c.OrgID == class.OrgID && c.AcademicYearID == class.AcademicYearID && strings.EqualFold(c.Name, class.Name) {
			return repoerr.ErrConflict
		}
	}
	cp := *class
	r.store.Classes[class.ID] = &cp
	return nil
}

func (r *MemoryRepository) UpdateClass(_ context.Context, class *biz.Class) error {
	r.store.Mu.Lock()
	defer r.store.Mu.Unlock()
	row, ok := r.store.Classes[class.ID]
	if !ok || row.OrgID != class.OrgID {
		return repoerr.ErrNotFound
	}
	cp := *class
	r.store.Classes[class.ID] = &cp
	return nil
}

func (r *MemoryRepository) DeleteClass(_ context.Context, orgID, classID string) error {
	r.store.Mu.Lock()
	defer r.store.Mu.Unlock()
	row, ok := r.store.Classes[classID]
	if !ok || row.OrgID != orgID {
		return repoerr.ErrNotFound
	}
	delete(r.store.Classes, classID)
	for id, cs := range r.store.ClassSubjects {
		if cs.ClassID == classID {
			delete(r.store.ClassSubjects, id)
		}
	}
	for id, slot := range r.store.Slots {
		if slot.ClassID == classID {
			delete(r.store.Slots, id)
		}
	}
	for id, a := range r.store.Assessments {
		if a.ClassID == classID {
			delete(r.store.Assessments, id)
			for gid, g := range r.store.Grades {
				if g.AssessmentID == id {
					delete(r.store.Grades, gid)
				}
			}
		}
	}
	for id, a := range r.store.Assignments {
		if a.ClassID == classID {
			delete(r.store.Assignments, id)
			for sid, s := range r.store.Submissions {
				if s.AssignmentID == id {
					delete(r.store.Submissions, sid)
				}
			}
		}
	}
	for id, m := range r.store.Materials {
		if m.ClassID == classID {
			delete(r.store.Materials, id)
			for aid, att := range r.store.Attachments {
				if att.MaterialID == id {
					delete(r.store.Attachments, aid)
				}
			}
		}
	}
	for id, v := range r.store.Videos {
		if v.ClassID == classID {
			delete(r.store.Videos, id)
		}
	}
	return nil
}

func (r *MemoryRepository) CountClassSubjects(_ context.Context, orgID, classID string) (int, error) {
	r.store.Mu.RLock()
	defer r.store.Mu.RUnlock()
	count := 0
	for _, cs := range r.store.ClassSubjects {
		if cs.OrgID == orgID && cs.ClassID == classID {
			count++
		}
	}
	return count, nil
}

func (r *MemoryRepository) GetClassSubject(_ context.Context, orgID, classID, subjectID string) (*biz.ClassSubject, error) {
	r.store.Mu.RLock()
	defer r.store.Mu.RUnlock()
	for _, cs := range r.store.ClassSubjects {
		if cs.OrgID == orgID && cs.ClassID == classID && cs.SubjectID == subjectID {
			cp := *cs
			return &cp, nil
		}
	}
	return nil, repoerr.ErrNotFound
}

func (r *MemoryRepository) UpsertClassSubject(_ context.Context, cs *biz.ClassSubject) error {
	r.store.Mu.Lock()
	defer r.store.Mu.Unlock()
	for id, existing := range r.store.ClassSubjects {
		if existing.OrgID == cs.OrgID && existing.ClassID == cs.ClassID && existing.SubjectID == cs.SubjectID && id != cs.ID {
			delete(r.store.ClassSubjects, id)
		}
	}
	cp := *cs
	r.store.ClassSubjects[cs.ID] = &cp
	return nil
}

func (r *MemoryRepository) UpdateClassSubject(_ context.Context, cs *biz.ClassSubject) error {
	r.store.Mu.Lock()
	defer r.store.Mu.Unlock()
	row, ok := r.store.ClassSubjects[cs.ID]
	if !ok || row.OrgID != cs.OrgID {
		return repoerr.ErrNotFound
	}
	cp := *cs
	r.store.ClassSubjects[cs.ID] = &cp
	return nil
}

func (r *MemoryRepository) ListClassSubjects(_ context.Context, orgID, classID string) ([]*biz.ClassSubject, error) {
	r.store.Mu.RLock()
	defer r.store.Mu.RUnlock()
	out := make([]*biz.ClassSubject, 0)
	for _, cs := range r.store.ClassSubjects {
		if cs.OrgID == orgID && cs.ClassID == classID {
			cp := *cs
			out = append(out, &cp)
		}
	}
	return out, nil
}

func (r *MemoryRepository) ListTimetableSlots(_ context.Context, orgID string, in biz.ListSlotsInput) ([]*biz.TimetableSlot, error) {
	r.store.Mu.RLock()
	defer r.store.Mu.RUnlock()
	out := make([]*biz.TimetableSlot, 0)
	for _, slot := range r.store.Slots {
		if slot.OrgID != orgID {
			continue
		}
		if in.ClassID != "" && slot.ClassID != in.ClassID {
			continue
		}
		if in.SchoolID != "" && slot.SchoolID != in.SchoolID {
			continue
		}
		if in.SemesterID != "" && slot.SemesterID != in.SemesterID {
			continue
		}
		if in.TeacherID != "" && slot.TeacherID != in.TeacherID {
			continue
		}
		if in.AcademicYearID != "" {
			c, ok := r.store.Classes[slot.ClassID]
			if !ok || c.AcademicYearID != in.AcademicYearID {
				continue
			}
		}
		cp := *slot
		out = append(out, &cp)
	}
	return out, nil
}

func (r *MemoryRepository) GetTimetableSlot(_ context.Context, orgID, id string) (*biz.TimetableSlot, error) {
	r.store.Mu.RLock()
	defer r.store.Mu.RUnlock()
	row, ok := r.store.Slots[id]
	if !ok || row.OrgID != orgID {
		return nil, repoerr.ErrNotFound
	}
	cp := *row
	return &cp, nil
}

func (r *MemoryRepository) CreateTimetableSlot(_ context.Context, slot *biz.TimetableSlot) error {
	r.store.Mu.Lock()
	defer r.store.Mu.Unlock()
	if _, exists := r.store.Slots[slot.ID]; exists {
		return repoerr.ErrConflict
	}
	cp := *slot
	r.store.Slots[slot.ID] = &cp
	return nil
}

func (r *MemoryRepository) DeleteTimetableSlot(_ context.Context, orgID, id string) (bool, error) {
	r.store.Mu.Lock()
	defer r.store.Mu.Unlock()
	row, ok := r.store.Slots[id]
	if !ok || row.OrgID != orgID {
		return false, nil
	}
	delete(r.store.Slots, id)
	return true, nil
}

func overlaps(aStart, aEnd, bStart, bEnd string) bool {
	return aStart < bEnd && aEnd > bStart
}

func (r *MemoryRepository) TimetableConflict(_ context.Context, orgID string, day int32, classID, teacherID, room, start, end string) (string, error) {
	r.store.Mu.RLock()
	defer r.store.Mu.RUnlock()
	for _, slot := range r.store.Slots {
		if slot.OrgID != orgID || int32(slot.DayOfWeek) != day {
			continue
		}
		if !overlaps(start, end, slot.StartTime, slot.EndTime) {
			continue
		}
		if classID != "" && slot.ClassID == classID {
			return "kelas", nil
		}
		if teacherID != "" && slot.TeacherID == teacherID {
			return "guru", nil
		}
		if room != "" && strings.EqualFold(slot.Room, room) {
			return "ruang", nil
		}
	}
	return "", nil
}

func (r *MemoryRepository) TeacherTimetableCount(_ context.Context, orgID, teacherID string) (int, error) {
	r.store.Mu.RLock()
	defer r.store.Mu.RUnlock()
	count := 0
	for _, slot := range r.store.Slots {
		if slot.OrgID == orgID && slot.TeacherID == teacherID {
			count++
		}
	}
	return count, nil
}
