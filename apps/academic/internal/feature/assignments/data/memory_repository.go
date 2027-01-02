// Package data contains memory and PostgreSQL repositories for the assignments feature.
package data

import (
	"context"
	"sort"
	"strings"
	"time"

	"github.com/edulink/academic/internal/feature/assignments/biz"
	"github.com/edulink/academic/internal/shared/memdb"
	"github.com/edulink/academic/internal/shared/repoerr"
)

// MemoryRepository is an in-memory assignments repository sharing a memdb.Store.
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

func (r *MemoryRepository) GetClass(_ context.Context, orgID, id string) (*biz.ClassRef, error) {
	r.store.Mu.RLock()
	defer r.store.Mu.RUnlock()
	c, ok := r.store.Classes[id]
	if !ok || c.OrgID != orgID {
		return nil, repoerr.ErrNotFound
	}
	return &biz.ClassRef{ID: c.ID, OrgID: c.OrgID, SchoolID: c.SchoolID, AcademicYearID: c.AcademicYearID, Name: c.Name}, nil
}

// StudentClassIDs derives class membership from academic grades since there is
// no enrollment table in this service.
func (r *MemoryRepository) StudentClassIDs(_ context.Context, orgID, studentID string) ([]string, error) {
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
		if !seen[c.ID] {
			seen[c.ID] = true
			out = append(out, c.ID)
		}
	}
	sort.Strings(out)
	return out, nil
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

func (r *MemoryRepository) ClassRosterStudents(_ context.Context, orgID, classID string) ([]*biz.RosterStudentRef, error) {
	r.store.Mu.RLock()
	defer r.store.Mu.RUnlock()
	out := make([]*biz.RosterStudentRef, 0)
	for _, row := range r.store.Roster {
		if row.OrgID == orgID && row.ClassID == classID {
			out = append(out, &biz.RosterStudentRef{StudentID: row.StudentID, UserID: row.UserID})
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].StudentID < out[j].StudentID })
	return out, nil
}

func (r *MemoryRepository) ListAssignments(_ context.Context, orgID string, in biz.ListAssignmentsInput) ([]*biz.Assignment, error) {
	r.store.Mu.RLock()
	defer r.store.Mu.RUnlock()
	limit := int(in.Limit)
	if limit <= 0 {
		limit = 100
	}
	if limit > 500 {
		limit = 500
	}
	offset := int(in.Offset)
	if offset < 0 {
		offset = 0
	}
	all := make([]*biz.Assignment, 0)
	for _, a := range r.store.Assignments {
		if a.OrgID != orgID {
			continue
		}
		if in.ClassID != "" && a.ClassID != in.ClassID {
			continue
		}
		cp := *a
		all = append(all, &cp)
	}
	sort.SliceStable(all, func(i, j int) bool {
		if all[i].CreatedAt.Equal(all[j].CreatedAt) {
			return all[i].ID < all[j].ID
		}
		return all[i].CreatedAt.After(all[j].CreatedAt)
	})
	if offset >= len(all) {
		return []*biz.Assignment{}, nil
	}
	end := offset + limit
	if end > len(all) {
		end = len(all)
	}
	return all[offset:end], nil
}

func (r *MemoryRepository) GetAssignment(_ context.Context, orgID, id string) (*biz.Assignment, error) {
	r.store.Mu.RLock()
	defer r.store.Mu.RUnlock()
	a, ok := r.store.Assignments[id]
	if !ok || a.OrgID != orgID {
		return nil, repoerr.ErrNotFound
	}
	cp := *a
	return &cp, nil
}

func (r *MemoryRepository) CreateAssignment(_ context.Context, assignment *biz.Assignment) error {
	r.store.Mu.Lock()
	defer r.store.Mu.Unlock()
	if _, exists := r.store.Assignments[assignment.ID]; exists {
		return repoerr.ErrConflict
	}
	cp := *assignment
	r.store.Assignments[assignment.ID] = &cp
	return nil
}

func (r *MemoryRepository) ListStudentAssignments(_ context.Context, orgID, studentID string, classIDs []string) ([]*biz.StudentAssignment, error) {
	r.store.Mu.RLock()
	defer r.store.Mu.RUnlock()
	classSet := map[string]bool{}
	for _, id := range classIDs {
		classSet[id] = true
	}
	out := make([]*biz.StudentAssignment, 0)
	for _, a := range r.store.Assignments {
		if a.OrgID != orgID || !classSet[a.ClassID] {
			continue
		}
		row := &biz.StudentAssignment{
			ID: a.ID, ClassID: a.ClassID, Title: a.Title, Description: a.Description,
			DueAt: a.DueAt, MaxScore: a.MaxScore, Status: a.Status, CreatedAt: a.CreatedAt,
		}
		for _, s := range r.store.Submissions {
			if s.OrgID == orgID && s.AssignmentID == a.ID && s.StudentID == studentID {
				row.Submitted = true
				if s.Score != nil {
					v := *s.Score
					row.Score = &v
				}
				row.Feedback = s.Feedback
				if !s.SubmittedAt.IsZero() {
					row.SubmittedAt = s.SubmittedAt.UTC().Format(time.RFC3339)
				}
				break
			}
		}
		out = append(out, row)
	}
	sort.SliceStable(out, func(i, j int) bool {
		di, dj := out[i].DueAt, out[j].DueAt
		if di == "" && dj != "" {
			return false
		}
		if di != "" && dj == "" {
			return true
		}
		if di != dj {
			return di > dj
		}
		if out[i].CreatedAt.Equal(out[j].CreatedAt) {
			return out[i].ID < out[j].ID
		}
		return out[i].CreatedAt.After(out[j].CreatedAt)
	})
	if len(out) > 100 {
		out = out[:100]
	}
	return out, nil
}

func (r *MemoryRepository) hydrateSubmission(_ context.Context, s *biz.Submission, withAssignee bool) *biz.Submission {
	cp := *s
	if a, ok := r.store.Assignments[s.AssignmentID]; ok {
		cp.AssignmentMaxScore = a.MaxScore
		if withAssignee && a.DueAt != "" {
			if t, err := time.Parse(time.RFC3339, a.DueAt); err == nil {
				tt := t.UTC()
				cp.DueAt = &tt
			}
		}
	}
	return &cp
}

func (r *MemoryRepository) ListSubmissions(_ context.Context, orgID, assignmentID, studentID string) ([]*biz.Submission, error) {
	r.store.Mu.RLock()
	defer r.store.Mu.RUnlock()
	out := make([]*biz.Submission, 0)
	for _, s := range r.store.Submissions {
		if s.OrgID != orgID || s.AssignmentID != assignmentID {
			continue
		}
		if studentID != "" && s.StudentID != studentID {
			continue
		}
		out = append(out, r.hydrateSubmission(context.Background(), s, true))
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].SubmittedAt.Equal(out[j].SubmittedAt) {
			return out[i].ID < out[j].ID
		}
		return out[i].SubmittedAt.Before(out[j].SubmittedAt)
	})
	return out, nil
}

func (r *MemoryRepository) GetSubmission(_ context.Context, orgID, id string) (*biz.Submission, error) {
	r.store.Mu.RLock()
	defer r.store.Mu.RUnlock()
	s, ok := r.store.Submissions[id]
	if !ok || s.OrgID != orgID {
		return nil, repoerr.ErrNotFound
	}
	return r.hydrateSubmission(context.Background(), s, true), nil
}

func (r *MemoryRepository) GetSubmissionByAssignmentStudent(_ context.Context, orgID, assignmentID, studentID string) (*biz.Submission, error) {
	r.store.Mu.RLock()
	defer r.store.Mu.RUnlock()
	for _, s := range r.store.Submissions {
		if s.OrgID == orgID && s.AssignmentID == assignmentID && s.StudentID == studentID {
			return r.hydrateSubmission(context.Background(), s, true), nil
		}
	}
	return nil, repoerr.ErrNotFound
}

func (r *MemoryRepository) CreateSubmission(_ context.Context, submission *biz.Submission) error {
	r.store.Mu.Lock()
	defer r.store.Mu.Unlock()
	if _, exists := r.store.Submissions[submission.ID]; exists {
		return repoerr.ErrConflict
	}
	for _, s := range r.store.Submissions {
		if s.OrgID == submission.OrgID && s.AssignmentID == submission.AssignmentID && s.StudentID == submission.StudentID {
			return repoerr.ErrConflict
		}
	}
	cp := *submission
	r.store.Submissions[cp.ID] = &cp
	return nil
}

func (r *MemoryRepository) UpdateSubmission(_ context.Context, orgID, id, content, attachmentURL string, submittedAt time.Time) error {
	r.store.Mu.Lock()
	defer r.store.Mu.Unlock()
	s, ok := r.store.Submissions[id]
	if !ok || s.OrgID != orgID {
		return repoerr.ErrNotFound
	}
	s.Content = content
	s.AttachmentURL = attachmentURL
	s.SubmittedAt = submittedAt
	s.UpdatedAt = submittedAt
	return nil
}

func (r *MemoryRepository) GradeSubmission(_ context.Context, orgID, id string, score float64, feedback string, gradedAt time.Time, gradedBy string) (*biz.Submission, error) {
	r.store.Mu.Lock()
	defer r.store.Mu.Unlock()
	s, ok := r.store.Submissions[id]
	if !ok || s.OrgID != orgID {
		return nil, repoerr.ErrNotFound
	}
	sc := score
	s.Score = &sc
	s.Feedback = feedback
	gt := gradedAt
	s.GradedAt = &gt
	s.GradedBy = gradedBy
	s.UpdatedAt = gradedAt
	return r.hydrateSubmission(context.Background(), s, true), nil
}

func (r *MemoryRepository) ListMySubmissions(_ context.Context, orgID, studentID, assignmentID string) ([]*biz.Submission, error) {
	r.store.Mu.RLock()
	defer r.store.Mu.RUnlock()
	out := make([]*biz.Submission, 0)
	for _, s := range r.store.Submissions {
		if s.OrgID != orgID || s.StudentID != studentID {
			continue
		}
		if assignmentID != "" && s.AssignmentID != assignmentID {
			continue
		}
		out = append(out, r.hydrateSubmission(context.Background(), s, true))
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].SubmittedAt.Equal(out[j].SubmittedAt) {
			return out[i].ID < out[j].ID
		}
		return out[i].SubmittedAt.After(out[j].SubmittedAt)
	})
	if len(out) > 100 {
		out = out[:100]
	}
	return out, nil
}

func (r *MemoryRepository) ListMaterials(_ context.Context, orgID, classID string) ([]*biz.Material, error) {
	r.store.Mu.RLock()
	defer r.store.Mu.RUnlock()
	out := make([]*biz.Material, 0)
	for _, m := range r.store.Materials {
		if m.OrgID != orgID {
			continue
		}
		if classID != "" && m.ClassID != classID {
			continue
		}
		cp := *m
		cp.Attachments = nil
		out = append(out, &cp)
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].CreatedAt.Equal(out[j].CreatedAt) {
			return out[i].ID < out[j].ID
		}
		return out[i].CreatedAt.After(out[j].CreatedAt)
	})
	if len(out) > 100 {
		out = out[:100]
	}
	return out, nil
}

func (r *MemoryRepository) GetMaterial(_ context.Context, orgID, id string) (*biz.Material, error) {
	r.store.Mu.RLock()
	defer r.store.Mu.RUnlock()
	m, ok := r.store.Materials[id]
	if !ok || m.OrgID != orgID {
		return nil, repoerr.ErrNotFound
	}
	cp := *m
	return &cp, nil
}

func (r *MemoryRepository) ListAttachments(_ context.Context, orgID string, materialIDs []string) ([]*biz.MaterialAttachment, error) {
	r.store.Mu.RLock()
	defer r.store.Mu.RUnlock()
	set := map[string]bool{}
	for _, id := range materialIDs {
		set[id] = true
	}
	out := make([]*biz.MaterialAttachment, 0)
	for _, a := range r.store.Attachments {
		if a.OrgID == orgID && set[a.MaterialID] {
			cp := *a
			cp.URL = ""
			out = append(out, &cp)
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

func (r *MemoryRepository) CreateMaterial(_ context.Context, material *biz.Material, attachments []*biz.MaterialAttachment) error {
	r.store.Mu.Lock()
	defer r.store.Mu.Unlock()
	if _, exists := r.store.Materials[material.ID]; exists {
		return repoerr.ErrConflict
	}
	cp := *material
	cp.Attachments = nil
	r.store.Materials[cp.ID] = &cp
	for _, a := range attachments {
		ac := *a
		ac.URL = ""
		r.store.Attachments[ac.ID] = &ac
	}
	return nil
}

func (r *MemoryRepository) DeleteMaterial(_ context.Context, orgID, id string) ([]string, error) {
	r.store.Mu.Lock()
	defer r.store.Mu.Unlock()
	keys := make([]string, 0)
	m, ok := r.store.Materials[id]
	if !ok || m.OrgID != orgID {
		return keys, nil
	}
	for aid, a := range r.store.Attachments {
		if a.OrgID == orgID && a.MaterialID == id {
			keys = append(keys, a.Key)
			delete(r.store.Attachments, aid)
		}
	}
	delete(r.store.Materials, id)
	return keys, nil
}

func (r *MemoryRepository) ListVideos(_ context.Context, orgID string, in biz.ListVideosInput) ([]*biz.LearningVideo, error) {
	r.store.Mu.RLock()
	defer r.store.Mu.RUnlock()
	status := strings.ToLower(strings.TrimSpace(in.Status))
	out := make([]*biz.LearningVideo, 0)
	for _, v := range r.store.Videos {
		if v.OrgID != orgID {
			continue
		}
		if in.ClassID != "" && v.ClassID != in.ClassID {
			continue
		}
		if status != "" && strings.ToLower(v.Status) != status {
			continue
		}
		cp := *v
		out = append(out, &cp)
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].CreatedAt.Equal(out[j].CreatedAt) {
			return out[i].ID < out[j].ID
		}
		return out[i].CreatedAt.After(out[j].CreatedAt)
	})
	if len(out) > 100 {
		out = out[:100]
	}
	return out, nil
}

func (r *MemoryRepository) GetVideo(_ context.Context, orgID, id string) (*biz.LearningVideo, error) {
	r.store.Mu.RLock()
	defer r.store.Mu.RUnlock()
	v, ok := r.store.Videos[id]
	if !ok || v.OrgID != orgID {
		return nil, repoerr.ErrNotFound
	}
	cp := *v
	return &cp, nil
}

func (r *MemoryRepository) UpdateVideo(_ context.Context, orgID, id, title, description string, updatedAt time.Time) (*biz.LearningVideo, error) {
	r.store.Mu.Lock()
	defer r.store.Mu.Unlock()
	v, ok := r.store.Videos[id]
	if !ok || v.OrgID != orgID {
		return nil, repoerr.ErrNotFound
	}
	v.Title = title
	v.Description = description
	v.UpdatedAt = updatedAt
	cp := *v
	return &cp, nil
}

func (r *MemoryRepository) DeleteVideo(_ context.Context, orgID, id string) (bool, error) {
	r.store.Mu.Lock()
	defer r.store.Mu.Unlock()
	v, ok := r.store.Videos[id]
	if !ok || v.OrgID != orgID {
		return false, nil
	}
	for _, m := range r.store.Materials {
		if m.OrgID == orgID && m.VideoID == id {
			m.VideoID = ""
		}
	}
	delete(r.store.Videos, id)
	return true, nil
}
