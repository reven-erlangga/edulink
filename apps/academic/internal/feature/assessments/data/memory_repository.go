// Package data contains memory and PostgreSQL repositories for the assessments feature.
package data

import (
	"context"
	"sort"
	"strings"
	"time"

	"github.com/edulink/academic/internal/feature/assessments/biz"
	"github.com/edulink/academic/internal/shared/memdb"
	"github.com/edulink/academic/internal/shared/repoerr"
)

// MemoryRepository is an in-memory assessments repository sharing a memdb.Store.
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

func (r *MemoryRepository) GetYear(_ context.Context, orgID, id string) (*biz.AcademicYearRef, error) {
	r.store.Mu.RLock()
	defer r.store.Mu.RUnlock()
	y, ok := r.store.Years[id]
	if !ok || y.OrgID != orgID {
		return nil, repoerr.ErrNotFound
	}
	return &biz.AcademicYearRef{
		ID: y.ID, OrgID: y.OrgID, SchoolID: y.SchoolID, Name: y.Name,
		StartDate: y.StartDate, EndDate: y.EndDate, IsActive: y.IsActive,
	}, nil
}

func (r *MemoryRepository) GetClass(_ context.Context, orgID, id string) (*biz.ClassRef, error) {
	r.store.Mu.RLock()
	defer r.store.Mu.RUnlock()
	c, ok := r.store.Classes[id]
	if !ok || c.OrgID != orgID {
		return nil, repoerr.ErrNotFound
	}
	return &biz.ClassRef{
		ID: c.ID, OrgID: c.OrgID, SchoolID: c.SchoolID, AcademicYearID: c.AcademicYearID, Name: c.Name,
	}, nil
}

func (r *MemoryRepository) SubjectExists(_ context.Context, orgID, id string) (bool, error) {
	r.store.Mu.RLock()
	defer r.store.Mu.RUnlock()
	s, ok := r.store.Subjects[id]
	return ok && s.OrgID == orgID, nil
}

// StudentClassIDs derives a student's classes from recorded grades because this
// service does not own enrollment data.
func (r *MemoryRepository) StudentClassIDs(_ context.Context, orgID, studentID, academicYearID string) ([]string, error) {
	r.store.Mu.RLock()
	defer r.store.Mu.RUnlock()
	seen := map[string]bool{}
	out := make([]string, 0)
	for _, g := range r.store.Grades {
		if g.OrgID != orgID || g.StudentID != studentID {
			continue
		}
		a, ok := r.store.Assessments[g.AssessmentID]
		if !ok || a.OrgID != orgID {
			continue
		}
		c, ok := r.store.Classes[a.ClassID]
		if !ok || c.OrgID != orgID {
			continue
		}
		if academicYearID != "" && c.AcademicYearID != academicYearID {
			continue
		}
		if !seen[c.ID] {
			seen[c.ID] = true
			out = append(out, c.ID)
		}
	}
	sort.Strings(out)
	return out, nil
}

func (r *MemoryRepository) SubjectCountForStudent(_ context.Context, orgID, studentID, academicYearID string) (int, error) {
	r.store.Mu.RLock()
	defer r.store.Mu.RUnlock()
	classSet := map[string]bool{}
	for _, g := range r.store.Grades {
		if g.OrgID != orgID || g.StudentID != studentID {
			continue
		}
		a, ok := r.store.Assessments[g.AssessmentID]
		if !ok || a.OrgID != orgID {
			continue
		}
		c, ok := r.store.Classes[a.ClassID]
		if !ok || c.OrgID != orgID || c.AcademicYearID != academicYearID {
			continue
		}
		classSet[c.ID] = true
	}
	subjects := map[string]bool{}
	for _, cs := range r.store.ClassSubjects {
		if cs.OrgID == orgID && classSet[cs.ClassID] {
			subjects[cs.SubjectID] = true
		}
	}
	return len(subjects), nil
}

func (r *MemoryRepository) PeerAverages(_ context.Context, orgID, classID string) ([]biz.PeerAverage, error) {
	r.store.Mu.RLock()
	defer r.store.Mu.RUnlock()
	sums := map[string]float64{}
	counts := map[string]int{}
	for _, a := range r.store.Assessments {
		if a.OrgID != orgID || a.ClassID != classID {
			continue
		}
		for _, g := range r.store.Grades {
			if g.OrgID != orgID || g.AssessmentID != a.ID {
				continue
			}
			sums[g.StudentID] += g.Score
			counts[g.StudentID]++
		}
	}
	out := make([]biz.PeerAverage, 0, len(sums))
	for sid, sum := range sums {
		if counts[sid] > 0 {
			out = append(out, biz.PeerAverage{StudentID: sid, Average: sum / float64(counts[sid])})
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].StudentID < out[j].StudentID })
	return out, nil
}

func (r *MemoryRepository) ExportClasses(_ context.Context, orgID, schoolID string) ([]biz.ExportClass, error) {
	r.store.Mu.RLock()
	defer r.store.Mu.RUnlock()
	out := make([]biz.ExportClass, 0)
	for _, c := range r.store.Classes {
		if c.OrgID == orgID && c.SchoolID == schoolID {
			out = append(out, biz.ExportClass{ID: c.ID, Name: c.Name})
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out, nil
}

func (r *MemoryRepository) ListAssessments(_ context.Context, orgID string, in biz.ListAssessmentsInput) ([]*biz.Assessment, error) {
	r.store.Mu.RLock()
	defer r.store.Mu.RUnlock()
	out := make([]*biz.Assessment, 0)
	for _, a := range r.store.Assessments {
		if a.OrgID != orgID {
			continue
		}
		if in.ClassID != "" && a.ClassID != in.ClassID {
			continue
		}
		if in.AcademicYearID != "" {
			c, ok := r.store.Classes[a.ClassID]
			if !ok || c.AcademicYearID != in.AcademicYearID {
				continue
			}
		}
		cp := *a
		out = append(out, &cp)
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].CreatedAt.Equal(out[j].CreatedAt) {
			return out[i].ID < out[j].ID
		}
		return out[i].CreatedAt.After(out[j].CreatedAt)
	})
	return out, nil
}

func (r *MemoryRepository) GetAssessment(_ context.Context, orgID, id string) (*biz.Assessment, error) {
	r.store.Mu.RLock()
	defer r.store.Mu.RUnlock()
	a, ok := r.store.Assessments[id]
	if !ok || a.OrgID != orgID {
		return nil, repoerr.ErrNotFound
	}
	cp := *a
	return &cp, nil
}

func (r *MemoryRepository) RemedialExists(_ context.Context, orgID, assessmentID string) (bool, error) {
	r.store.Mu.RLock()
	defer r.store.Mu.RUnlock()
	for _, a := range r.store.Assessments {
		if a.OrgID == orgID && a.ParentAssessmentID == assessmentID {
			return true, nil
		}
	}
	return false, nil
}

func (r *MemoryRepository) CountSubjectRemedials(_ context.Context, orgID, classID, subjectID string) (int, error) {
	r.store.Mu.RLock()
	defer r.store.Mu.RUnlock()
	count := 0
	for _, a := range r.store.Assessments {
		if a.OrgID == orgID && a.Category == "remedial" && a.ClassID == classID && a.SubjectID == subjectID {
			count++
		}
	}
	return count, nil
}

func (r *MemoryRepository) CreateAssessment(_ context.Context, assessment *biz.Assessment) error {
	r.store.Mu.Lock()
	defer r.store.Mu.Unlock()
	if _, exists := r.store.Assessments[assessment.ID]; exists {
		return repoerr.ErrConflict
	}
	cp := *assessment
	r.store.Assessments[assessment.ID] = &cp
	return nil
}

func (r *MemoryRepository) ListGrades(_ context.Context, orgID, assessmentID string) ([]*biz.Grade, error) {
	r.store.Mu.RLock()
	defer r.store.Mu.RUnlock()
	out := make([]*biz.Grade, 0)
	for _, g := range r.store.Grades {
		if g.OrgID == orgID && g.AssessmentID == assessmentID {
			cp := *g
			out = append(out, &cp)
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].StudentID < out[j].StudentID })
	return out, nil
}

func (r *MemoryRepository) UpsertGrade(_ context.Context, grade *biz.Grade) error {
	r.store.Mu.Lock()
	defer r.store.Mu.Unlock()
	for id, existing := range r.store.Grades {
		if existing.OrgID == grade.OrgID && existing.AssessmentID == grade.AssessmentID && existing.StudentID == grade.StudentID {
			cp := *grade
			cp.ID = id
			cp.CreatedAt = existing.CreatedAt
			r.store.Grades[id] = &cp
			return nil
		}
	}
	if _, exists := r.store.Grades[grade.ID]; exists {
		return repoerr.ErrConflict
	}
	cp := *grade
	r.store.Grades[grade.ID] = &cp
	return nil
}

func (r *MemoryRepository) StudentGradeRows(_ context.Context, orgID, studentID string) ([]biz.GradeRow, error) {
	r.store.Mu.RLock()
	defer r.store.Mu.RUnlock()
	out := make([]biz.GradeRow, 0)
	for _, g := range r.store.Grades {
		if g.OrgID != orgID || g.StudentID != studentID {
			continue
		}
		a, ok := r.store.Assessments[g.AssessmentID]
		if !ok || a.OrgID != orgID {
			continue
		}
		subjectID := a.SubjectID
		subjectName := "Mapel"
		if subjectID != "" {
			if s, ok := r.store.Subjects[subjectID]; ok && s.OrgID == orgID {
				subjectName = s.Name
			}
		}
		category := a.Category
		if category == "" {
			category = "daily"
		}
		out = append(out, biz.GradeRow{
			SubjectID: subjectID, SubjectName: subjectName, Category: category, Score: g.Score,
		})
	}
	return out, nil
}

func (r *MemoryRepository) StudentGradeAverages(_ context.Context, orgID, studentID string) ([]biz.GradeAverage, error) {
	r.store.Mu.RLock()
	defer r.store.Mu.RUnlock()
	type bucket struct {
		sum   float64
		count int
		last  time.Time
	}
	buckets := map[string]*bucket{}
	for _, g := range r.store.Grades {
		if g.OrgID != orgID || g.StudentID != studentID {
			continue
		}
		a, ok := r.store.Assessments[g.AssessmentID]
		if !ok || a.OrgID != orgID {
			continue
		}
		label := a.Title
		if a.SubjectID != "" {
			if s, ok := r.store.Subjects[a.SubjectID]; ok && s.OrgID == orgID {
				label = s.Name
			}
		}
		b, ok := buckets[label]
		if !ok {
			b = &bucket{}
			buckets[label] = b
		}
		b.sum += g.Score
		b.count++
		if g.UpdatedAt.After(b.last) {
			b.last = g.UpdatedAt
		}
	}
	type pair struct {
		label string
		value float64
		last  time.Time
	}
	pairs := make([]pair, 0, len(buckets))
	for label, b := range buckets {
		if b.count > 0 {
			pairs = append(pairs, pair{label: label, value: b.sum / float64(b.count), last: b.last})
		}
	}
	sort.SliceStable(pairs, func(i, j int) bool {
		if pairs[i].last.Equal(pairs[j].last) {
			return pairs[i].label < pairs[j].label
		}
		return pairs[i].last.After(pairs[j].last)
	})
	if len(pairs) > 6 {
		pairs = pairs[:6]
	}
	out := make([]biz.GradeAverage, 0, len(pairs))
	for _, p := range pairs {
		out = append(out, biz.GradeAverage{Label: p.label, Value: p.value})
	}
	return out, nil
}

func (r *MemoryRepository) ListReportCards(_ context.Context, orgID, studentID, academicYearID string) ([]*biz.ReportCard, error) {
	r.store.Mu.RLock()
	defer r.store.Mu.RUnlock()
	out := make([]*biz.ReportCard, 0)
	for _, rc := range r.store.ReportCards {
		if rc.OrgID != orgID {
			continue
		}
		if studentID != "" && rc.StudentID != studentID {
			continue
		}
		if academicYearID != "" && rc.AcademicYearID != academicYearID {
			continue
		}
		cp := *rc
		out = append(out, &cp)
	}
	return out, nil
}

func (r *MemoryRepository) GetReportCard(_ context.Context, orgID, id string) (*biz.ReportCard, error) {
	r.store.Mu.RLock()
	defer r.store.Mu.RUnlock()
	rc, ok := r.store.ReportCards[id]
	if !ok || rc.OrgID != orgID {
		return nil, repoerr.ErrNotFound
	}
	cp := *rc
	return &cp, nil
}

func (r *MemoryRepository) CreateReportCard(_ context.Context, reportCard *biz.ReportCard) error {
	r.store.Mu.Lock()
	defer r.store.Mu.Unlock()
	if _, exists := r.store.ReportCards[reportCard.ID]; exists {
		return repoerr.ErrConflict
	}
	cp := *reportCard
	r.store.ReportCards[reportCard.ID] = &cp
	return nil
}

func (r *MemoryRepository) PublishReportCard(_ context.Context, orgID, id, userID, publishedAt, updatedAt string) (*biz.ReportCard, error) {
	r.store.Mu.Lock()
	defer r.store.Mu.Unlock()
	rc, ok := r.store.ReportCards[id]
	if !ok || rc.OrgID != orgID {
		return nil, repoerr.ErrNotFound
	}
	rc.Status = "published"
	rc.PublishedAt = publishedAt
	rc.PublishedBy = userID
	if t, err := time.Parse(time.RFC3339, updatedAt); err == nil {
		rc.UpdatedAt = t
	}
	cp := *rc
	return &cp, nil
}

var _ = strings.TrimSpace
