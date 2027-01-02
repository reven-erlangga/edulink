package data

import (
	"context"
	"sort"
	"sync"
	"time"

	"github.com/edulink/messaging/internal/feature/notifications/biz"
)

type MemoryRepository struct {
	mu    sync.RWMutex
	items map[string]*biz.Notification
}

func NewMemoryRepository() *MemoryRepository {
	return &MemoryRepository{items: map[string]*biz.Notification{}}
}

func (r *MemoryRepository) List(_ context.Context, orgID, userID string, unreadOnly bool, limit int) ([]*biz.Notification, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	out := make([]*biz.Notification, 0)
	for _, n := range r.items {
		if n.OrgID != orgID || n.UserID != userID {
			continue
		}
		if unreadOnly && n.IsRead {
			continue
		}
		cp := *n
		out = append(out, &cp)
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].CreatedAt.Equal(out[j].CreatedAt) {
			return out[i].ID > out[j].ID
		}
		return out[i].CreatedAt.After(out[j].CreatedAt)
	})
	if limit > 0 && len(out) > limit {
		out = out[:limit]
	}
	return out, nil
}

func (r *MemoryRepository) CountUnread(_ context.Context, orgID, userID string) (int, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	count := 0
	for _, n := range r.items {
		if n.OrgID == orgID && n.UserID == userID && !n.IsRead {
			count++
		}
	}
	return count, nil
}

func (r *MemoryRepository) MarkRead(_ context.Context, orgID, userID, id string, now time.Time) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	n, ok := r.items[id]
	if !ok || n.OrgID != orgID || n.UserID != userID {
		return nil
	}
	n.IsRead = true
	t := now
	n.ReadAt = &t
	return nil
}

func (r *MemoryRepository) MarkAllRead(_ context.Context, orgID, userID string, now time.Time) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, n := range r.items {
		if n.OrgID == orgID && n.UserID == userID && !n.IsRead {
			n.IsRead = true
			t := now
			n.ReadAt = &t
		}
	}
	return nil
}

func (r *MemoryRepository) Create(_ context.Context, notifications []*biz.Notification) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, n := range notifications {
		cp := *n
		r.items[cp.ID] = &cp
	}
	return nil
}

func (r *MemoryRepository) Ping(_ context.Context) error { return nil }
