package data

import (
	"context"
	"encoding/json"
	"sort"
	"strings"
	"sync"

	"github.com/edulink/platform/internal/feature/settings/biz"
	"github.com/edulink/platform/internal/shared/repoerr"
)

// MemoryRepository is an in-memory settings repository for tests and dev.
type MemoryRepository struct {
	mu    sync.RWMutex
	items map[string]*biz.Setting
}

// NewMemoryRepository builds an in-memory settings repository.
func NewMemoryRepository() *MemoryRepository {
	return &MemoryRepository{items: map[string]*biz.Setting{}}
}

func (r *MemoryRepository) Create(_ context.Context, setting *biz.Setting) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, exists := r.items[setting.Key]; exists {
		return repoerr.ErrConflict
	}
	for _, existing := range r.items {
		if existing.ID == setting.ID {
			return repoerr.ErrConflict
		}
	}
	r.items[setting.Key] = cloneSetting(setting)
	return nil
}

func (r *MemoryRepository) GetByKey(_ context.Context, key string) (*biz.Setting, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	setting, ok := r.items[key]
	if !ok {
		return nil, repoerr.ErrNotFound
	}
	return cloneSetting(setting), nil
}

func (r *MemoryRepository) List(_ context.Context, filter biz.ListFilter) ([]*biz.Setting, int64, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	search := strings.ToLower(strings.TrimSpace(filter.Search))
	matched := make([]*biz.Setting, 0, len(r.items))
	for _, setting := range r.items {
		if search == "" ||
			strings.Contains(strings.ToLower(setting.Key), search) ||
			strings.Contains(strings.ToLower(setting.Name), search) {
			matched = append(matched, cloneSetting(setting))
		}
	}
	sort.Slice(matched, func(i, j int) bool {
		if matched[i].CreatedAt.Equal(matched[j].CreatedAt) {
			return matched[i].Key < matched[j].Key
		}
		return matched[i].CreatedAt.After(matched[j].CreatedAt)
	})
	total := int64(len(matched))
	start := (filter.Page - 1) * filter.PageSize
	if start >= len(matched) {
		return []*biz.Setting{}, total, nil
	}
	end := start + filter.PageSize
	if end > len(matched) {
		end = len(matched)
	}
	return matched[start:end], total, nil
}

func (r *MemoryRepository) Update(_ context.Context, setting *biz.Setting) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, ok := r.items[setting.Key]; !ok {
		return repoerr.ErrNotFound
	}
	r.items[setting.Key] = cloneSetting(setting)
	return nil
}

func (r *MemoryRepository) Delete(_ context.Context, key string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, ok := r.items[key]; !ok {
		return repoerr.ErrNotFound
	}
	delete(r.items, key)
	return nil
}

func cloneSetting(setting *biz.Setting) *biz.Setting {
	clone := *setting
	if setting.Description != nil {
		clone.Description = make(map[string]string, len(setting.Description))
		for k, v := range setting.Description {
			clone.Description[k] = v
		}
	}
	if setting.Value != nil {
		clone.Value = append(json.RawMessage(nil), setting.Value...)
	}
	return &clone
}
