package data

import (
	"context"
	"sort"
	"strings"
	"sync"

	"github.com/edulink/platform/internal/feature/activation/biz"
	"github.com/edulink/platform/internal/shared/repoerr"
)

// MemoryRepository stores activation codes in memory for tests and dev.
type MemoryRepository struct {
	mu    sync.RWMutex
	items map[string]*biz.ActivationCode
}

// NewMemoryRepository builds an in-memory activation code repository.
func NewMemoryRepository() *MemoryRepository {
	return &MemoryRepository{items: map[string]*biz.ActivationCode{}}
}

func (r *MemoryRepository) Create(_ context.Context, code *biz.ActivationCode) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, existing := range r.items {
		if strings.EqualFold(existing.Code, code.Code) {
			return repoerr.ErrConflict
		}
	}
	copied := *code
	r.items[code.ID] = &copied
	return nil
}

func (r *MemoryRepository) GetByID(_ context.Context, id string) (*biz.ActivationCode, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	code, ok := r.items[id]
	if !ok {
		return nil, repoerr.ErrNotFound
	}
	copied := *code
	return &copied, nil
}

func (r *MemoryRepository) GetByCode(_ context.Context, codeValue string) (*biz.ActivationCode, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	for _, code := range r.items {
		if strings.EqualFold(code.Code, codeValue) {
			copied := *code
			return &copied, nil
		}
	}
	return nil, repoerr.ErrNotFound
}

func (r *MemoryRepository) List(_ context.Context, status string) ([]*biz.ActivationCode, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	out := make([]*biz.ActivationCode, 0)
	for _, code := range r.items {
		if status != "" && code.Status != status {
			continue
		}
		copied := *code
		out = append(out, &copied)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].CreatedAt.After(out[j].CreatedAt) })
	return out, nil
}

func (r *MemoryRepository) Update(_ context.Context, code *biz.ActivationCode) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, ok := r.items[code.ID]; !ok {
		return repoerr.ErrNotFound
	}
	copied := *code
	r.items[code.ID] = &copied
	return nil
}
