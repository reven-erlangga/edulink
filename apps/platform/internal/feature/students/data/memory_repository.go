package data

import (
	"context"
	"sort"
	"strings"
	"sync"

	"github.com/edulink/platform/internal/feature/students/biz"
	"github.com/edulink/platform/internal/shared/repoerr"
)

// MemoryRepository is an in-memory student repository for tests and dev.
type MemoryRepository struct {
	mu    sync.RWMutex
	items map[string]*biz.Student
}

// NewMemoryRepository builds an in-memory student repository.
func NewMemoryRepository() *MemoryRepository {
	return &MemoryRepository{items: map[string]*biz.Student{}}
}

func (r *MemoryRepository) Create(_ context.Context, student *biz.Student) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, existing := range r.items {
		if existing.UserID == student.UserID ||
			existing.NIS == student.NIS ||
			(student.NISN != "" && existing.NISN == student.NISN) {
			return repoerr.ErrConflict
		}
	}
	r.items[student.ID] = cloneStudent(student)
	return nil
}

func (r *MemoryRepository) GetByID(_ context.Context, id string) (*biz.Student, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	student, ok := r.items[id]
	if !ok {
		return nil, repoerr.ErrNotFound
	}
	return cloneStudent(student), nil
}

func (r *MemoryRepository) GetByUserID(_ context.Context, userID string) (*biz.Student, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	for _, student := range r.items {
		if student.UserID == userID {
			return cloneStudent(student), nil
		}
	}
	return nil, repoerr.ErrNotFound
}

func (r *MemoryRepository) List(_ context.Context, filter biz.ListFilter) ([]*biz.Student, int64, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	search := strings.ToLower(strings.TrimSpace(filter.Search))
	matched := make([]*biz.Student, 0, len(r.items))
	for _, student := range r.items {
		if search == "" ||
			strings.Contains(strings.ToLower(student.NIS), search) ||
			strings.Contains(strings.ToLower(student.NISN), search) ||
			strings.Contains(strings.ToLower(student.PreferredName), search) {
			matched = append(matched, cloneStudent(student))
		}
	}
	sort.Slice(matched, func(i, j int) bool {
		if matched[i].CreatedAt.Equal(matched[j].CreatedAt) {
			return matched[i].ID < matched[j].ID
		}
		return matched[i].CreatedAt.After(matched[j].CreatedAt)
	})
	total := int64(len(matched))
	start := (filter.Page - 1) * filter.PageSize
	if start >= len(matched) {
		return []*biz.Student{}, total, nil
	}
	end := start + filter.PageSize
	if end > len(matched) {
		end = len(matched)
	}
	return matched[start:end], total, nil
}

func (r *MemoryRepository) Update(_ context.Context, student *biz.Student) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, ok := r.items[student.ID]; !ok {
		return repoerr.ErrNotFound
	}
	for id, existing := range r.items {
		if id == student.ID {
			continue
		}
		if existing.NIS == student.NIS || (student.NISN != "" && existing.NISN == student.NISN) {
			return repoerr.ErrConflict
		}
	}
	r.items[student.ID] = cloneStudent(student)
	return nil
}

func (r *MemoryRepository) Delete(_ context.Context, id string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, ok := r.items[id]; !ok {
		return repoerr.ErrNotFound
	}
	delete(r.items, id)
	return nil
}

func cloneStudent(student *biz.Student) *biz.Student {
	clone := *student
	return &clone
}
