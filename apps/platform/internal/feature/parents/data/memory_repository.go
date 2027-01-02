package data

import (
	"context"
	"sort"
	"strings"
	"sync"

	"github.com/edulink/platform/internal/feature/parents/biz"
	"github.com/edulink/platform/internal/shared/repoerr"
)

// MemoryRepository is an in-memory parent repository for tests and dev.
type MemoryRepository struct {
	mu    sync.RWMutex
	items map[string]*biz.Parent
}

// NewMemoryRepository builds an in-memory parent repository.
func NewMemoryRepository() *MemoryRepository {
	return &MemoryRepository{items: map[string]*biz.Parent{}}
}

func (r *MemoryRepository) Create(_ context.Context, parent *biz.Parent) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, existing := range r.items {
		if existing.UserID == parent.UserID {
			return repoerr.ErrConflict
		}
	}
	r.items[parent.ID] = cloneParent(parent)
	return nil
}

func (r *MemoryRepository) GetByID(_ context.Context, id string) (*biz.Parent, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	parent, ok := r.items[id]
	if !ok {
		return nil, repoerr.ErrNotFound
	}
	return cloneParent(parent), nil
}

func (r *MemoryRepository) GetByUserID(_ context.Context, userID string) (*biz.Parent, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	for _, parent := range r.items {
		if parent.UserID == userID {
			return cloneParent(parent), nil
		}
	}
	return nil, repoerr.ErrNotFound
}

func (r *MemoryRepository) List(_ context.Context, filter biz.ListFilter) ([]*biz.Parent, int64, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	search := strings.ToLower(strings.TrimSpace(filter.Search))
	matched := make([]*biz.Parent, 0, len(r.items))
	for _, parent := range r.items {
		if search == "" ||
			strings.Contains(strings.ToLower(parent.Relationship), search) ||
			strings.Contains(strings.ToLower(parent.Occupation), search) ||
			strings.Contains(strings.ToLower(parent.Phone), search) {
			matched = append(matched, cloneParent(parent))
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
		return []*biz.Parent{}, total, nil
	}
	end := start + filter.PageSize
	if end > len(matched) {
		end = len(matched)
	}
	return matched[start:end], total, nil
}

func (r *MemoryRepository) Update(_ context.Context, parent *biz.Parent) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, ok := r.items[parent.ID]; !ok {
		return repoerr.ErrNotFound
	}
	r.items[parent.ID] = cloneParent(parent)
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

func cloneParent(parent *biz.Parent) *biz.Parent {
	clone := *parent
	return &clone
}
