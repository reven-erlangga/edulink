package data

import (
	"context"
	"sort"
	"sync"

	"github.com/edulink/platform/internal/feature/guardians/biz"
	"github.com/edulink/platform/internal/shared/repoerr"
)

// MemoryRepository stores guardian links in memory for tests and dev.
type MemoryRepository struct {
	mu    sync.RWMutex
	items map[string]*biz.GuardianLink
}

// NewMemoryRepository builds an in-memory guardian link repository.
func NewMemoryRepository() *MemoryRepository {
	return &MemoryRepository{items: map[string]*biz.GuardianLink{}}
}

func linkKey(studentID, guardianID string) string {
	return studentID + "|" + guardianID
}

func (r *MemoryRepository) Link(_ context.Context, link *biz.GuardianLink) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	key := linkKey(link.StudentID, link.GuardianID)
	if _, exists := r.items[key]; exists {
		return repoerr.ErrConflict
	}
	copied := *link
	r.items[key] = &copied
	return nil
}

func (r *MemoryRepository) Unlink(_ context.Context, studentID, guardianID string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	key := linkKey(studentID, guardianID)
	if _, exists := r.items[key]; !exists {
		return repoerr.ErrNotFound
	}
	delete(r.items, key)
	return nil
}

func (r *MemoryRepository) ListByStudent(_ context.Context, studentID string) ([]*biz.GuardianLink, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	out := make([]*biz.GuardianLink, 0)
	for _, link := range r.items {
		if link.StudentID == studentID {
			copied := *link
			out = append(out, &copied)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].GuardianID < out[j].GuardianID })
	return out, nil
}

func (r *MemoryRepository) ListByGuardian(_ context.Context, guardianID string) ([]*biz.GuardianLink, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	out := make([]*biz.GuardianLink, 0)
	for _, link := range r.items {
		if link.GuardianID == guardianID {
			copied := *link
			out = append(out, &copied)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].StudentID < out[j].StudentID })
	return out, nil
}
