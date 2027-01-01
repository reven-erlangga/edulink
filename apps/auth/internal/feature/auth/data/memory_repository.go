package data

import (
	"context"
	"strings"
	"sync"

	"github.com/edulink/auth/internal/feature/auth/biz"
)

// MemoryUserRepository is an in-memory UserRepository for tests and dev.
type MemoryUserRepository struct {
	mu    sync.RWMutex
	users []biz.User
}

// NewMemoryUserRepository builds a memory repository from seed users.
func NewMemoryUserRepository(users []biz.User) *MemoryUserRepository {
	copied := make([]biz.User, len(users))
	copy(copied, users)
	return &MemoryUserRepository{users: copied}
}

// FindByIdentifier returns a matching user for tenant + normalized identifier.
func (r *MemoryUserRepository) FindByIdentifier(_ context.Context, tenant, identifier string) (*biz.User, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	tenant = strings.ToLower(strings.TrimSpace(tenant))
	identifier = biz.NormalizeEmail(identifier)
	for i := range r.users {
		u := r.users[i]
		if strings.ToLower(u.Tenant) == tenant && biz.NormalizeEmail(u.Email) == identifier {
			clone := u
			clone.Roles = append([]string(nil), u.Roles...)
			return &clone, nil
		}
	}
	return nil, nil
}

// Add appends a user at runtime (tests).
func (r *MemoryUserRepository) Add(u biz.User) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.users = append(r.users, u)
}
