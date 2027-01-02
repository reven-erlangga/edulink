package data

import (
	"context"
	"sort"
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

// MemoryUserRepository is an in-memory identity store used by tests and dev.
// It implements every auth repository interface (users, resets, sessions,
// invitations, activation codes, audit).
type MemoryUserRepository struct {
	mu              sync.RWMutex
	users           []biz.User
	resetTokens     map[string]*memoryResetToken
	sessions        map[string]*biz.Session
	invitations     map[string]*biz.Invitation
	activationCodes map[string]*biz.ActivationCode
	auditEvents     []biz.AuditEvent
	mfaByUser       map[string]*biz.UserMfa
	mfaChallenges   map[string]*biz.MfaLoginChallenge
	emailVerifs     map[string]*biz.EmailVerification
}

// NewMemoryUserRepository builds a memory repository from seed users.
func NewMemoryUserRepository(users []biz.User) *MemoryUserRepository {
	copied := make([]biz.User, len(users))
	copy(copied, users)
	return &MemoryUserRepository{
		users:           copied,
		resetTokens:     map[string]*memoryResetToken{},
		sessions:        map[string]*biz.Session{},
		invitations:     map[string]*biz.Invitation{},
		activationCodes: map[string]*biz.ActivationCode{},
		mfaByUser:       map[string]*biz.UserMfa{},
		mfaChallenges:   map[string]*biz.MfaLoginChallenge{},
		emailVerifs:     map[string]*biz.EmailVerification{},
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

// FindByID returns a user by id.
func (r *MemoryUserRepository) FindByID(_ context.Context, id string) (*biz.User, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	idx := r.userIndexLocked(id)
	if idx < 0 {
		return nil, biz.ErrUserNotFound
	}
	return cloneUser(r.users[idx]), nil
}

// FindByEmail returns a user by tenant + case-insensitive email.
func (r *MemoryUserRepository) FindByEmail(_ context.Context, tenant, email string) (*biz.User, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	tenant = strings.ToLower(strings.TrimSpace(tenant))
	email = biz.NormalizeEmail(email)
	for i := range r.users {
		u := r.users[i]
		if strings.ToLower(u.Tenant) == tenant && biz.NormalizeEmail(u.Email) == email {
			return cloneUser(u), nil
		}
	}
	return nil, biz.ErrUserNotFound
}

// CreateUser inserts a new user, rejecting duplicate tenant/email pairs.
func (r *MemoryUserRepository) CreateUser(_ context.Context, user *biz.User) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if user == nil {
		return biz.ErrUserNotFound
	}
	for i := range r.users {
		u := r.users[i]
		if strings.EqualFold(u.Tenant, user.Tenant) && biz.NormalizeEmail(u.Email) == biz.NormalizeEmail(user.Email) {
			return biz.ErrEmailTaken
		}
	}
	now := time.Now().UTC()
	clone := cloneUser(*user)
	if clone.CreatedAt.IsZero() {
		clone.CreatedAt = now
	}
	if clone.UpdatedAt.IsZero() {
		clone.UpdatedAt = now
	}
	clone.Roles = nonNil(clone.Roles)
	clone.Schools = nonNil(clone.Schools)
	clone.Classes = nonNil(clone.Classes)
	r.users = append(r.users, *clone)
	return nil
}

// UpdateUser replaces an existing user identity record.
func (r *MemoryUserRepository) UpdateUser(_ context.Context, user *biz.User) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if user == nil {
		return biz.ErrUserNotFound
	}
	idx := r.userIndexLocked(user.ID)
	if idx < 0 {
		return biz.ErrUserNotFound
	}
	for i := range r.users {
		if i == idx {
			continue
		}
		u := r.users[i]
		if strings.EqualFold(u.Tenant, user.Tenant) && biz.NormalizeEmail(u.Email) == biz.NormalizeEmail(user.Email) {
			return biz.ErrEmailTaken
		}
	}
	existing := r.users[idx]
	if !equalStrings(existing.Roles, user.Roles) || !equalStrings(existing.Schools, user.Schools) || !equalStrings(existing.Classes, user.Classes) {
		user.TokenVersion = existing.TokenVersion + 1
	} else {
		user.TokenVersion = existing.TokenVersion
	}
	r.users[idx] = *cloneUser(*user)
	return nil
}

// UpdatePassword updates the password hash and clears lockout state.
func (r *MemoryUserRepository) UpdatePassword(_ context.Context, userID, passwordHash string, now time.Time) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	idx := r.userIndexLocked(userID)
	if idx < 0 {
		return biz.ErrUserNotFound
	}
	r.users[idx].PasswordHash = passwordHash
	r.users[idx].FailedAttempts = 0
	r.users[idx].LockedUntil = nil
	r.users[idx].UpdatedAt = now
	return nil
}

// RecordFailedLogin increments failed attempts and locks at maxAttempts.
func (r *MemoryUserRepository) RecordFailedLogin(_ context.Context, userID string, now time.Time, maxAttempts int, lockDuration time.Duration) (int, *time.Time, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	idx := r.userIndexLocked(userID)
	if idx < 0 {
		return 0, nil, biz.ErrUserNotFound
	}
	r.users[idx].FailedAttempts++
	if maxAttempts > 0 && r.users[idx].FailedAttempts >= maxAttempts {
		until := now.Add(lockDuration)
		r.users[idx].LockedUntil = &until
	}
	r.users[idx].UpdatedAt = now
	var locked *time.Time
	if r.users[idx].LockedUntil != nil {
		copy := *r.users[idx].LockedUntil
		locked = &copy
	}
	return r.users[idx].FailedAttempts, locked, nil
}

// ResetLoginState clears failed attempts/lockout and records last login.
func (r *MemoryUserRepository) ResetLoginState(_ context.Context, userID string, now time.Time) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	idx := r.userIndexLocked(userID)
	if idx < 0 {
		return biz.ErrUserNotFound
	}
	r.users[idx].FailedAttempts = 0
	r.users[idx].LockedUntil = nil
	at := now
	r.users[idx].LastLoginAt = &at
	r.users[idx].UpdatedAt = now
	return nil
}

// UpdateRoles replaces role/school/class claims for a user.
func (r *MemoryUserRepository) UpdateRoles(_ context.Context, userID string, roles, schools, classes []string, now time.Time) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	idx := r.userIndexLocked(userID)
	if idx < 0 {
		return biz.ErrUserNotFound
	}
	nextRoles := nonNil(biz.NormalizeRoles(roles))
	nextSchools := nonNil(biz.NormalizeIDs(schools))
	nextClasses := nonNil(biz.NormalizeIDs(classes))
	if !equalStrings(r.users[idx].Roles, nextRoles) || !equalStrings(r.users[idx].Schools, nextSchools) || !equalStrings(r.users[idx].Classes, nextClasses) {
		r.users[idx].TokenVersion++
	}
	r.users[idx].Roles = nextRoles
	r.users[idx].Schools = nextSchools
	r.users[idx].Classes = nextClasses
	r.users[idx].UpdatedAt = now
	return nil
}

// SetActive toggles is_active.
func (r *MemoryUserRepository) SetActive(_ context.Context, userID string, active bool, now time.Time) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	idx := r.userIndexLocked(userID)
	if idx < 0 {
		return biz.ErrUserNotFound
	}
	r.users[idx].IsActive = active
	r.users[idx].TokenVersion++
	r.users[idx].UpdatedAt = now
	return nil
}

// ListUsers lists users in a tenant with optional search.
func (r *MemoryUserRepository) ListUsers(_ context.Context, tenant, search string, limit, offset int) ([]biz.User, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	tenant = strings.ToLower(strings.TrimSpace(tenant))
	search = strings.ToLower(strings.TrimSpace(search))
	matched := make([]biz.User, 0, len(r.users))
	for i := range r.users {
		u := r.users[i]
		if tenant != "" && strings.ToLower(u.Tenant) != tenant {
			continue
		}
		if search != "" &&
			!strings.Contains(strings.ToLower(u.Email), search) &&
			!strings.Contains(strings.ToLower(u.FullName), search) {
			continue
		}
		matched = append(matched, *cloneUser(u))
	}
	sort.Slice(matched, func(i, j int) bool {
		if matched[i].CreatedAt.Equal(matched[j].CreatedAt) {
			return matched[i].Email < matched[j].Email
		}
		return matched[i].CreatedAt.After(matched[j].CreatedAt)
	})
	total := len(matched)
	if offset < 0 {
		offset = 0
	}
	if offset >= total {
		return []biz.User{}, nil
	}
	end := offset + limit
	if limit <= 0 || end > total {
		end = total
	}
	return matched[offset:end], nil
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

// PeekResetToken returns the token owner without consuming the token.
func (r *MemoryUserRepository) PeekResetToken(_ context.Context, tokenHash string, now time.Time) (*biz.User, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	token, ok := r.resetTokens[tokenHash]
	if !ok || token.consumedAt != nil || !token.expiresAt.After(now) {
		return nil, biz.ErrResetTokenInvalid
	}
	userIndex := r.userIndexLocked(token.userID)
	if userIndex < 0 || !r.users[userIndex].IsActive {
		return nil, biz.ErrResetTokenInvalid
	}
	return cloneUser(r.users[userIndex]), nil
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
	r.users[userIndex].FailedAttempts = 0
	r.users[userIndex].LockedUntil = nil
	r.users[userIndex].TokenVersion++
	r.users[userIndex].UpdatedAt = now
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
	clone.Schools = append([]string(nil), u.Schools...)
	clone.Classes = append([]string(nil), u.Classes...)
	if u.LockedUntil != nil {
		at := *u.LockedUntil
		clone.LockedUntil = &at
	}
	if u.LastLoginAt != nil {
		at := *u.LastLoginAt
		clone.LastLoginAt = &at
	}
	if u.EmailVerifiedAt != nil {
		at := *u.EmailVerifiedAt
		clone.EmailVerifiedAt = &at
	}
	return &clone
}

func nonNil(items []string) []string {
	if items == nil {
		return []string{}
	}
	return items
}

func equalStrings(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// Add appends a user at runtime (tests).
func (r *MemoryUserRepository) Add(u biz.User) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.users = append(r.users, u)
}

// --- Sessions ---------------------------------------------------------------

// CreateSession stores a login session.
func (r *MemoryUserRepository) CreateSession(_ context.Context, session *biz.Session) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.sessions == nil {
		r.sessions = map[string]*biz.Session{}
	}
	clone := *session
	if strings.TrimSpace(clone.Source) == "" {
		clone.Source = biz.SessionSourceLegacy
	}
	r.sessions[session.ID] = &clone
	return nil
}

// GetSession returns a session by id.
func (r *MemoryUserRepository) GetSession(_ context.Context, id string) (*biz.Session, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	session, ok := r.sessions[id]
	if !ok {
		return nil, biz.ErrSessionNotFound
	}
	clone := *session
	return &clone, nil
}

// ListSessions returns all sessions for a user (active or not).
func (r *MemoryUserRepository) ListSessions(_ context.Context, userID string) ([]biz.Session, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	out := make([]biz.Session, 0)
	for _, session := range r.sessions {
		if session.UserID == userID {
			out = append(out, *session)
		}
	}
	return out, nil
}

// RevokeSession revokes one session owned by userID.
func (r *MemoryUserRepository) RevokeSession(_ context.Context, userID, sessionID string, now time.Time) (bool, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	session, ok := r.sessions[sessionID]
	if !ok || session.UserID != userID {
		return false, nil
	}
	if session.RevokedAt == nil {
		at := now
		session.RevokedAt = &at
	}
	return true, nil
}

// RevokeAllSessions revokes all sessions for a user except keepSessionID.
func (r *MemoryUserRepository) RevokeAllSessions(_ context.Context, userID, keepSessionID string, now time.Time) (int, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	count := 0
	for _, session := range r.sessions {
		if session.UserID != userID || session.ID == keepSessionID || session.RevokedAt != nil {
			continue
		}
		at := now
		session.RevokedAt = &at
		count++
	}
	return count, nil
}

// TouchSession updates last_seen_at.
func (r *MemoryUserRepository) TouchSession(_ context.Context, id string, now time.Time) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if session, ok := r.sessions[id]; ok {
		session.LastSeenAt = now
	}
	return nil
}

// --- Invitations ------------------------------------------------------------

// CreateInvitation stores a pending invitation.
func (r *MemoryUserRepository) CreateInvitation(_ context.Context, inv *biz.Invitation) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.invitations == nil {
		r.invitations = map[string]*biz.Invitation{}
	}
	clone := *inv
	r.invitations[inv.ID] = &clone
	return nil
}

// ListInvitations lists invitations for an organization.
func (r *MemoryUserRepository) ListInvitations(_ context.Context, organizationID, status string) ([]biz.Invitation, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	out := make([]biz.Invitation, 0)
	for _, inv := range r.invitations {
		if inv.OrganizationID != organizationID {
			continue
		}
		if status != "" && inv.Status != status {
			continue
		}
		out = append(out, *inv)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].CreatedAt.After(out[j].CreatedAt) })
	return out, nil
}

// FindInvitationByID returns an invitation by id.
func (r *MemoryUserRepository) FindInvitationByID(_ context.Context, id string) (*biz.Invitation, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	inv, ok := r.invitations[id]
	if !ok {
		return nil, biz.ErrInvitationNotFound
	}
	clone := *inv
	return &clone, nil
}

// FindInvitationByTokenHash returns an invitation by token hash.
func (r *MemoryUserRepository) FindInvitationByTokenHash(_ context.Context, tokenHash string) (*biz.Invitation, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	for _, inv := range r.invitations {
		if inv.TokenHash == tokenHash {
			clone := *inv
			return &clone, nil
		}
	}
	return nil, biz.ErrInvitationNotFound
}

// UpdateInvitationToken rotates an invitation token and expiry.
func (r *MemoryUserRepository) UpdateInvitationToken(_ context.Context, id, tokenHash string, expiresAt, now time.Time) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	inv, ok := r.invitations[id]
	if !ok {
		return biz.ErrInvitationNotFound
	}
	inv.TokenHash = tokenHash
	inv.ExpiresAt = expiresAt
	inv.Status = "pending"
	inv.UsedAt = nil
	inv.CancelledAt = nil
	return nil
}

// CancelInvitation marks a pending invitation cancelled.
func (r *MemoryUserRepository) CancelInvitation(_ context.Context, id string, now time.Time) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	inv, ok := r.invitations[id]
	if !ok {
		return biz.ErrInvitationNotFound
	}
	at := now
	inv.Status = "cancelled"
	inv.CancelledAt = &at
	return nil
}

// AcceptInvitation atomically validates the token, creates the user, and marks
// the invitation used.
func (r *MemoryUserRepository) AcceptInvitation(_ context.Context, tokenHash string, now time.Time, user *biz.User, passwordHash string) (*biz.User, *biz.Invitation, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	var inv *biz.Invitation
	for _, item := range r.invitations {
		if item.TokenHash == tokenHash {
			inv = item
			break
		}
	}
	if inv == nil {
		return nil, nil, biz.ErrInvitationNotFound
	}
	if inv.Status != "pending" {
		return nil, nil, biz.ErrInvitationNotPending
	}
	if !inv.ExpiresAt.After(now) {
		return nil, nil, biz.ErrInvitationExpired
	}
	for i := range r.users {
		u := r.users[i]
		if strings.EqualFold(u.Tenant, user.Tenant) && biz.NormalizeEmail(u.Email) == biz.NormalizeEmail(user.Email) {
			return nil, nil, biz.ErrEmailTaken
		}
	}
	clone := cloneUser(*user)
	clone.PasswordHash = passwordHash
	clone.Roles = nonNil(clone.Roles)
	clone.Schools = nonNil(clone.Schools)
	clone.Classes = nonNil(clone.Classes)
	r.users = append(r.users, *clone)
	at := now
	inv.Status = "used"
	inv.UsedAt = &at
	inv.CreatedUserID = clone.ID
	invCopy := *inv
	return cloneUser(*clone), &invCopy, nil
}

// --- Activation codes -------------------------------------------------------

// IssueActivationCode stores a new activation code.
func (r *MemoryUserRepository) IssueActivationCode(_ context.Context, code *biz.ActivationCode) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.activationCodes == nil {
		r.activationCodes = map[string]*biz.ActivationCode{}
	}
	key := strings.ToUpper(code.Code)
	if _, exists := r.activationCodes[key]; exists {
		return biz.ErrActivationInvalid
	}
	clone := *code
	r.activationCodes[key] = &clone
	return nil
}

// FindActivationCode returns a code by its canonical uppercase value.
func (r *MemoryUserRepository) FindActivationCode(_ context.Context, code string) (*biz.ActivationCode, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	item, ok := r.activationCodes[strings.ToUpper(strings.TrimSpace(code))]
	if !ok {
		return nil, biz.ErrActivationInvalid
	}
	clone := *item
	if item.ExpiresAt != nil {
		exp := *item.ExpiresAt
		clone.ExpiresAt = &exp
	}
	if item.UsedAt != nil {
		at := *item.UsedAt
		clone.UsedAt = &at
	}
	return &clone, nil
}

// ConsumeActivationCode atomically validates the code, creates the user, and
// marks the code used.
func (r *MemoryUserRepository) ConsumeActivationCode(_ context.Context, code string, now time.Time, user *biz.User, passwordHash string) (*biz.User, *biz.ActivationCode, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	key := strings.ToUpper(strings.TrimSpace(code))
	item, ok := r.activationCodes[key]
	if !ok {
		return nil, nil, biz.ErrActivationInvalid
	}
	if item.Status != "unused" {
		return nil, nil, biz.ErrActivationUsed
	}
	if item.ExpiresAt != nil && !item.ExpiresAt.After(now) {
		return nil, nil, biz.ErrActivationExpired
	}
	for i := range r.users {
		u := r.users[i]
		if strings.EqualFold(u.Tenant, user.Tenant) && biz.NormalizeEmail(u.Email) == biz.NormalizeEmail(user.Email) {
			return nil, nil, biz.ErrEmailTaken
		}
	}
	clone := cloneUser(*user)
	clone.PasswordHash = passwordHash
	clone.Roles = nonNil(clone.Roles)
	clone.Schools = nonNil(clone.Schools)
	clone.Classes = nonNil(clone.Classes)
	r.users = append(r.users, *clone)
	at := now
	item.Status = "used"
	item.UsedAt = &at
	item.UserID = clone.ID
	itemCopy := *item
	if item.ExpiresAt != nil {
		exp := *item.ExpiresAt
		itemCopy.ExpiresAt = &exp
	}
	return cloneUser(*clone), &itemCopy, nil
}

// --- Audit ------------------------------------------------------------------

// WriteAudit appends an audit event.
func (r *MemoryUserRepository) WriteAudit(_ context.Context, event *biz.AuditEvent) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if event == nil {
		return nil
	}
	r.auditEvents = append(r.auditEvents, *event)
	return nil
}

// --- MFA / email verification (in-memory) ---

func (r *MemoryUserRepository) GetUserMfa(_ context.Context, userID string) (*biz.UserMfa, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	rec, ok := r.mfaByUser[userID]
	if !ok {
		return nil, nil
	}
	clone := *rec
	if rec.EnrolledAt != nil {
		at := *rec.EnrolledAt
		clone.EnrolledAt = &at
	}
	return &clone, nil
}

func (r *MemoryUserRepository) UpsertUserMfa(_ context.Context, rec *biz.UserMfa) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	clone := *rec
	r.mfaByUser[rec.UserID] = &clone
	return nil
}

func (r *MemoryUserRepository) DeleteUserMfa(_ context.Context, userID string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	delete(r.mfaByUser, userID)
	return nil
}

func (r *MemoryUserRepository) CreateMfaChallenge(_ context.Context, challenge *biz.MfaLoginChallenge) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	clone := *challenge
	r.mfaChallenges[challenge.TokenHash] = &clone
	return nil
}

func (r *MemoryUserRepository) GetMfaChallengeByTokenHash(_ context.Context, tokenHash string) (*biz.MfaLoginChallenge, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	challenge, ok := r.mfaChallenges[tokenHash]
	if !ok {
		return nil, nil
	}
	clone := *challenge
	if challenge.ConsumedAt != nil {
		at := *challenge.ConsumedAt
		clone.ConsumedAt = &at
	}
	return &clone, nil
}

func (r *MemoryUserRepository) ConsumeMfaChallenge(_ context.Context, tokenHash string, now time.Time) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if challenge, ok := r.mfaChallenges[tokenHash]; ok {
		at := now
		challenge.ConsumedAt = &at
	}
	return nil
}

func (r *MemoryUserRepository) RecordMfaChallengeAttempt(_ context.Context, tokenHash string, _ time.Time) (int, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if challenge, ok := r.mfaChallenges[tokenHash]; ok {
		challenge.Attempts++
		return challenge.Attempts, nil
	}
	return 0, nil
}

func (r *MemoryUserRepository) IssueEmailVerification(_ context.Context, rec *biz.EmailVerification) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	clone := *rec
	r.emailVerifs[rec.UserID] = &clone
	return nil
}

func (r *MemoryUserRepository) GetEmailVerification(_ context.Context, userID string) (*biz.EmailVerification, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	rec, ok := r.emailVerifs[userID]
	if !ok {
		return nil, nil
	}
	clone := *rec
	if rec.ConsumedAt != nil {
		at := *rec.ConsumedAt
		clone.ConsumedAt = &at
	}
	return &clone, nil
}

func (r *MemoryUserRepository) ConsumeEmailVerification(_ context.Context, userID string, now time.Time) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if rec, ok := r.emailVerifs[userID]; ok {
		at := now
		rec.ConsumedAt = &at
	}
	return nil
}

func (r *MemoryUserRepository) RecordEmailVerificationAttempt(_ context.Context, userID string, _ time.Time) (int, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if rec, ok := r.emailVerifs[userID]; ok {
		rec.Attempts++
		return rec.Attempts, nil
	}
	return 0, nil
}

func (r *MemoryUserRepository) SetEmailVerified(_ context.Context, userID string, now time.Time) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	for i := range r.users {
		if r.users[i].ID == userID {
			at := now
			r.users[i].EmailVerifiedAt = &at
			return nil
		}
	}
	return biz.ErrUserNotFound
}

// AuditEvents returns recorded audit events (tests/debug).
func (r *MemoryUserRepository) AuditEvents() []biz.AuditEvent {
	r.mu.RLock()
	defer r.mu.RUnlock()
	out := make([]biz.AuditEvent, len(r.auditEvents))
	copy(out, r.auditEvents)
	return out
}
