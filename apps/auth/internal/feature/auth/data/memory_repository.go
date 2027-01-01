package data

import (
	"context"
	"strings"
	"sync"
	"time"

	"github.com/edulink/auth/internal/feature/auth/biz"
)

type memoryResetToken struct {
	userID     string
	createdAt  time.Time
	expiresAt  time.Time
	consumedAt *time.Time
}

// MemoryUserRepository is an in-memory UserRepository and
// PasswordResetRepository for tests and dev.
type MemoryUserRepository struct {
	mu          sync.RWMutex
	users       []biz.User
	resetTokens map[string]*memoryResetToken
}

// NewMemoryUserRepository builds a memory repository from seed users.
func NewMemoryUserRepository(users []biz.User) *MemoryUserRepository {
	copied := make([]biz.User, len(users))
	copy(copied, users)
	return &MemoryUserRepository{
		users:       copied,
		resetTokens: map[string]*memoryResetToken{},
	}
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
			return cloneUser(u), nil
		}
	}
	return nil, nil
}

// IssueResetToken stores a hashed token unless the user's cooldown is active.
func (r *MemoryUserRepository) IssueResetToken(_ context.Context, userID, tokenHash string, now, expiresAt time.Time, cooldown time.Duration) (bool, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.resetTokens == nil {
		r.resetTokens = map[string]*memoryResetToken{}
	}
	userIndex := r.userIndexLocked(userID)
	if userIndex < 0 {
		return false, nil
	}
	cutoff := now.Add(-cooldown)
	for _, existing := range r.resetTokens {
		if existing.userID == userID && existing.createdAt.After(cutoff) {
			return false, nil
		}
	}
	r.resetTokens[tokenHash] = &memoryResetToken{
		userID:    userID,
		createdAt: now,
		expiresAt: expiresAt,
	}
	return true, nil
}

// ConsumeResetToken validates and consumes a token, updates the user's password
// hash, and consumes every other outstanding token for that user.
func (r *MemoryUserRepository) ConsumeResetToken(_ context.Context, tokenHash string, now time.Time, passwordHash string) (*biz.User, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	token, ok := r.resetTokens[tokenHash]
	if !ok || token.consumedAt != nil || !token.expiresAt.After(now) {
		return nil, biz.ErrResetTokenInvalid
	}
	userIndex := r.userIndexLocked(token.userID)
	if userIndex < 0 || !r.users[userIndex].IsActive {
		return nil, biz.ErrResetTokenInvalid
	}
	r.users[userIndex].PasswordHash = passwordHash
	consumedAt := now
	for _, other := range r.resetTokens {
		if other.userID == token.userID && other.consumedAt == nil {
			at := consumedAt
			other.consumedAt = &at
		}
	}
	return cloneUser(r.users[userIndex]), nil
}

func (r *MemoryUserRepository) userIndexLocked(userID string) int {
	for i := range r.users {
		if r.users[i].ID == userID {
			return i
		}
	}
	return -1
}

func cloneUser(u biz.User) *biz.User {
	clone := u
	clone.Roles = append([]string(nil), u.Roles...)
	return &clone
}

// Add appends a user at runtime (tests).
func (r *MemoryUserRepository) Add(u biz.User) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.users = append(r.users, u)
}
