package data

import (
	"context"
	"sort"
	"sync"

	"github.com/edulink/messaging/internal/feature/announcements/biz"
)

type MemoryRepository struct {
	mu    sync.RWMutex
	items map[string]*biz.Announcement
}

func NewMemoryRepository() *MemoryRepository {
	return &MemoryRepository{items: map[string]*biz.Announcement{}}
}

func (r *MemoryRepository) List(_ context.Context, orgID string, limit int) ([]*biz.Announcement, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	out := make([]*biz.Announcement, 0)
	for _, a := range r.items {
		if a.OrgID != orgID {
			continue
		}
		cp := *a
		out = append(out, &cp)
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].IsPinned != out[j].IsPinned {
			return out[i].IsPinned
		}
		if out[i].PublishedAt.Equal(out[j].PublishedAt) {
			return out[i].ID > out[j].ID
		}
		return out[i].PublishedAt.After(out[j].PublishedAt)
	})
	if limit > 0 && len(out) > limit {
		out = out[:limit]
	}
	return out, nil
}

func (r *MemoryRepository) Insert(_ context.Context, ann *biz.Announcement) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	cp := *ann
	r.items[cp.ID] = &cp
	return nil
}

func (r *MemoryRepository) Ping(_ context.Context) error { return nil }
