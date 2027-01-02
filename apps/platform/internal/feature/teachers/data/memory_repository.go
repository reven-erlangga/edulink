package data

import (
	"context"
	"sort"
	"strings"
	"sync"

	"github.com/edulink/platform/internal/feature/teachers/biz"
	"github.com/edulink/platform/internal/shared/repoerr"
)

// MemoryRepository is an in-memory teacher repository for tests and dev.
type MemoryRepository struct {
	mu    sync.RWMutex
	items map[string]*biz.Teacher
}

// NewMemoryRepository builds an in-memory teacher repository.
func NewMemoryRepository() *MemoryRepository {
	return &MemoryRepository{items: map[string]*biz.Teacher{}}
}

func (r *MemoryRepository) Create(_ context.Context, teacher *biz.Teacher) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, existing := range r.items {
		if existing.UserID == teacher.UserID ||
			(teacher.NIP != "" && existing.NIP == teacher.NIP) {
			return repoerr.ErrConflict
		}
	}
	copied := *teacher
	r.items[teacher.ID] = &copied
	return nil
}

func (r *MemoryRepository) GetByID(_ context.Context, id string) (*biz.Teacher, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	teacher, ok := r.items[id]
	if !ok {
		return nil, repoerr.ErrNotFound
	}
	copied := *teacher
	return &copied, nil
}

func (r *MemoryRepository) GetByUserID(_ context.Context, userID string) (*biz.Teacher, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	for _, teacher := range r.items {
		if teacher.UserID == userID {
			copied := *teacher
			return &copied, nil
		}
	}
	return nil, repoerr.ErrNotFound
}

func (r *MemoryRepository) List(_ context.Context, filter biz.ListFilter) ([]*biz.Teacher, int64, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	search := strings.ToLower(strings.TrimSpace(filter.Search))
	matched := make([]*biz.Teacher, 0, len(r.items))
	for _, teacher := range r.items {
		if search == "" || strings.Contains(strings.ToLower(teacher.NIP), search) ||
			strings.Contains(strings.ToLower(teacher.ID), search) ||
			strings.Contains(strings.ToLower(teacher.UserID), search) {
			copied := *teacher
			matched = append(matched, &copied)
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
		return []*biz.Teacher{}, total, nil
	}
	end := start + filter.PageSize
	if end > len(matched) {
		end = len(matched)
	}
	return matched[start:end], total, nil
}

func (r *MemoryRepository) Update(_ context.Context, teacher *biz.Teacher) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, ok := r.items[teacher.ID]; !ok {
		return repoerr.ErrNotFound
	}
	for id, existing := range r.items {
		if id != teacher.ID && teacher.NIP != "" && existing.NIP == teacher.NIP {
			return repoerr.ErrConflict
		}
	}
	copied := *teacher
	r.items[teacher.ID] = &copied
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
