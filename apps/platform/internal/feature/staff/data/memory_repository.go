package data

import (
	"context"
	"sort"
	"strings"
	"sync"

	"github.com/edulink/platform/internal/feature/staff/biz"
	"github.com/edulink/platform/internal/shared/repoerr"
)

// MemoryRepository is an in-memory staff repository for tests and dev.
type MemoryRepository struct {
	mu    sync.RWMutex
	items map[string]*biz.Staff
}

// NewMemoryRepository builds an in-memory staff repository.
func NewMemoryRepository() *MemoryRepository {
	return &MemoryRepository{items: map[string]*biz.Staff{}}
}

func (r *MemoryRepository) Create(_ context.Context, staff *biz.Staff) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, existing := range r.items {
		if existing.UserID == staff.UserID || (staff.NIP != "" && existing.NIP == staff.NIP) {
			return repoerr.ErrConflict
		}
	}
	r.items[staff.ID] = cloneStaff(staff)
	return nil
}

func (r *MemoryRepository) GetByID(_ context.Context, id string) (*biz.Staff, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	staff, ok := r.items[id]
	if !ok {
		return nil, repoerr.ErrNotFound
	}
	return cloneStaff(staff), nil
}

func (r *MemoryRepository) GetByUserID(_ context.Context, userID string) (*biz.Staff, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	for _, staff := range r.items {
		if staff.UserID == userID {
			return cloneStaff(staff), nil
		}
	}
	return nil, repoerr.ErrNotFound
}

func (r *MemoryRepository) List(_ context.Context, filter biz.ListFilter) ([]*biz.Staff, int64, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	search := strings.ToLower(strings.TrimSpace(filter.Search))
	matched := make([]*biz.Staff, 0, len(r.items))
	for _, staff := range r.items {
		if search == "" ||
			strings.Contains(strings.ToLower(staff.NIP), search) ||
			strings.Contains(strings.ToLower(staff.Position), search) ||
			strings.Contains(strings.ToLower(staff.Department), search) {
			matched = append(matched, cloneStaff(staff))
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
		return []*biz.Staff{}, total, nil
	}
	end := start + filter.PageSize
	if end > len(matched) {
		end = len(matched)
	}
	return matched[start:end], total, nil
}

func (r *MemoryRepository) Update(_ context.Context, staff *biz.Staff) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, ok := r.items[staff.ID]; !ok {
		return repoerr.ErrNotFound
	}
	for id, existing := range r.items {
		if id != staff.ID && staff.NIP != "" && existing.NIP == staff.NIP {
			return repoerr.ErrConflict
		}
	}
	r.items[staff.ID] = cloneStaff(staff)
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

func cloneStaff(staff *biz.Staff) *biz.Staff {
	clone := *staff
	return &clone
}
