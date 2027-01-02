package data

import (
	"context"
	"sort"
	"strings"
	"sync"

	"github.com/edulink/platform/internal/feature/users/biz"
	"github.com/edulink/platform/internal/shared/repoerr"
)

// MemoryRepository is an in-memory users repository for tests and dev.
type MemoryRepository struct {
	mu    sync.RWMutex
	users map[string]*biz.User
}

// NewMemoryRepository builds an in-memory repository from optional seed users.
func NewMemoryRepository(seed ...*biz.User) *MemoryRepository {
	repo := &MemoryRepository{users: map[string]*biz.User{}}
	for _, user := range seed {
		if user != nil {
			repo.users[user.ID] = cloneUser(user)
		}
	}
	return repo
}

func (r *MemoryRepository) Create(_ context.Context, user *biz.User) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, existing := range r.users {
		if existing.ID == user.ID || strings.EqualFold(existing.Email, user.Email) {
			return repoerr.ErrConflict
		}
	}
	r.users[user.ID] = cloneUser(user)
	return nil
}

func (r *MemoryRepository) GetByID(_ context.Context, id string) (*biz.User, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	user, ok := r.users[id]
	if !ok {
		return nil, repoerr.ErrNotFound
	}
	return cloneUser(user), nil
}

func (r *MemoryRepository) GetByEmail(_ context.Context, email string) (*biz.User, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	for _, user := range r.users {
		if strings.EqualFold(user.Email, email) {
			return cloneUser(user), nil
		}
	}
	return nil, repoerr.ErrNotFound
}

func (r *MemoryRepository) Exists(_ context.Context, id string) (bool, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	_, ok := r.users[id]
	return ok, nil
}

func (r *MemoryRepository) List(_ context.Context, filter biz.ListFilter) ([]*biz.User, int64, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	search := strings.ToLower(strings.TrimSpace(filter.Search))
	matched := make([]*biz.User, 0, len(r.users))
	for _, user := range r.users {
		if search == "" ||
			strings.Contains(strings.ToLower(user.Email), search) ||
			strings.Contains(strings.ToLower(user.FullName), search) {
			matched = append(matched, cloneUser(user))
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
		return []*biz.User{}, total, nil
	}
	end := start + filter.PageSize
	if end > len(matched) {
		end = len(matched)
	}
	return matched[start:end], total, nil
}

func (r *MemoryRepository) Update(_ context.Context, user *biz.User) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, ok := r.users[user.ID]; !ok {
		return repoerr.ErrNotFound
	}
	for id, existing := range r.users {
		if id != user.ID && strings.EqualFold(existing.Email, user.Email) {
			return repoerr.ErrConflict
		}
	}
	r.users[user.ID] = cloneUser(user)
	return nil
}

func (r *MemoryRepository) Delete(_ context.Context, id string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, ok := r.users[id]; !ok {
		return repoerr.ErrNotFound
	}
	delete(r.users, id)
	return nil
}

func cloneUser(user *biz.User) *biz.User {
	clone := *user
	clone.Roles = append([]string(nil), user.Roles...)
	if user.LastLoginAt != nil {
		at := *user.LastLoginAt
		clone.LastLoginAt = &at
	}
	return &clone
}
