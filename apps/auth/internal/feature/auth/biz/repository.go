package biz

import (
	"context"
	"errors"
	"time"
)

// Sentinel errors returned by repositories.
var (
	ErrResetTokenInvalid    = errors.New("password reset token invalid")
	ErrUserNotFound         = errors.New("user not found")
	ErrEmailTaken           = errors.New("email already registered")
	ErrInvitationNotFound   = errors.New("invitation not found")
	ErrInvitationInvalid    = errors.New("invitation invalid")
	ErrInvitationExpired    = errors.New("invitation expired")
	ErrInvitationNotPending = errors.New("invitation is not pending")
	ErrActivationInvalid    = errors.New("activation code invalid")
	ErrActivationExpired    = errors.New("activation code expired")
	ErrActivationUsed       = errors.New("activation code already used")
	ErrSessionNotFound      = errors.New("session not found")
	ErrMfaNotEnrolled       = errors.New("mfa not enrolled")
	ErrMfaChallengeInvalid  = errors.New("mfa login challenge invalid")
	ErrEmailVerification    = errors.New("email verification code invalid")
)

// MfaRepository persists TOTP enrollments, second-step login challenges,
// and email-verification OTP records. Challenge and verification tokens are
// looked up by sha256 hash only; raw tokens/codes never reach storage.
type MfaRepository interface {
	GetUserMfa(ctx context.Context, userID string) (*UserMfa, error)
	UpsertUserMfa(ctx context.Context, rec *UserMfa) error
	DeleteUserMfa(ctx context.Context, userID string) error
	CreateMfaChallenge(ctx context.Context, challenge *MfaLoginChallenge) error
	GetMfaChallengeByTokenHash(ctx context.Context, tokenHash string) (*MfaLoginChallenge, error)
	ConsumeMfaChallenge(ctx context.Context, tokenHash string, now time.Time) error
	RecordMfaChallengeAttempt(ctx context.Context, tokenHash string, now time.Time) (attempts int, err error)
	IssueEmailVerification(ctx context.Context, rec *EmailVerification) error
	GetEmailVerification(ctx context.Context, userID string) (*EmailVerification, error)
	ConsumeEmailVerification(ctx context.Context, userID string, now time.Time) error
	RecordEmailVerificationAttempt(ctx context.Context, userID string, now time.Time) (attempts int, err error)
	SetEmailVerified(ctx context.Context, userID string, now time.Time) error
}

// SecurityNotifier delivers security notification emails (new login,
// password changed, email verified, MFA enabled/disabled, OTP codes).
// Implementations must not log codes.
type SecurityNotifier interface {
	SendSecurityNotification(ctx context.Context, notification SecurityNotification) error
}

// UserRepository finds and mutates identity users.
type UserRepository interface {
	FindByIdentifier(ctx context.Context, tenant, identifier string) (*User, error)
	FindByID(ctx context.Context, id string) (*User, error)
	FindByEmail(ctx context.Context, tenant, email string) (*User, error)
	CreateUser(ctx context.Context, user *User) error
	UpdateUser(ctx context.Context, user *User) error
	UpdatePassword(ctx context.Context, userID, passwordHash string, now time.Time) error
	UpdateRoles(ctx context.Context, userID string, roles, schools, classes []string, now time.Time) error
	SetActive(ctx context.Context, userID string, active bool, now time.Time) error
	RecordFailedLogin(ctx context.Context, userID string, now time.Time, maxAttempts int, lockDuration time.Duration) (int, *time.Time, error)
	ResetLoginState(ctx context.Context, userID string, now time.Time) error
	ListUsers(ctx context.Context, tenant, search string, limit, offset int) ([]User, error)
}

// PasswordResetRepository persists single-use password reset tokens and
// applies password changes atomically. IssueResetToken returns false when the
// per-user cooldown is still active. ConsumeResetToken returns
// ErrResetTokenInvalid for unknown, expired, already consumed, or inactive
// user tokens.
type PasswordResetRepository interface {
	IssueResetToken(ctx context.Context, userID, tokenHash string, now, expiresAt time.Time, cooldown time.Duration) (bool, error)
	// PeekResetToken returns the token owner without consuming the token, so
	// callers can resolve organization policy and validate the new password
	// before the atomic single-use ConsumeResetToken.
	PeekResetToken(ctx context.Context, tokenHash string, now time.Time) (*User, error)
	ConsumeResetToken(ctx context.Context, tokenHash string, now time.Time, passwordHash string) (*User, error)
}

// PasswordResetMailer delivers password reset emails. Implementations must not
// log the reset URL or any token.
type PasswordResetMailer interface {
	SendPasswordReset(ctx context.Context, email PasswordResetEmail) error
}

// InvitationMailer delivers invitation emails.
type InvitationMailer interface {
	SendInvitation(ctx context.Context, email InvitationEmail) error
}

// SessionRepository persists auth login sessions with device metadata.
type SessionRepository interface {
	CreateSession(ctx context.Context, session *Session) error
	GetSession(ctx context.Context, id string) (*Session, error)
	ListSessions(ctx context.Context, userID string) ([]Session, error)
	RevokeSession(ctx context.Context, userID, sessionID string, now time.Time) (bool, error)
	RevokeAllSessions(ctx context.Context, userID, keepSessionID string, now time.Time) (int, error)
	TouchSession(ctx context.Context, id string, now time.Time) error
}

// InvitationRepository persists invitations and accepts them atomically.
type InvitationRepository interface {
	CreateInvitation(ctx context.Context, inv *Invitation) error
	ListInvitations(ctx context.Context, organizationID, status string) ([]Invitation, error)
	FindInvitationByID(ctx context.Context, id string) (*Invitation, error)
	FindInvitationByTokenHash(ctx context.Context, tokenHash string) (*Invitation, error)
	UpdateInvitationToken(ctx context.Context, id, tokenHash string, expiresAt, now time.Time) error
	CancelInvitation(ctx context.Context, id string, now time.Time) error
	AcceptInvitation(ctx context.Context, tokenHash string, now time.Time, user *User, passwordHash string) (*User, *Invitation, error)
}

// ActivationRepository persists student/guardian activation codes.
type ActivationRepository interface {
	IssueActivationCode(ctx context.Context, code *ActivationCode) error
	FindActivationCode(ctx context.Context, code string) (*ActivationCode, error)
	ConsumeActivationCode(ctx context.Context, code string, now time.Time, user *User, passwordHash string) (*User, *ActivationCode, error)
}

// AuditRepository appends auth audit events.
type AuditRepository interface {
	WriteAudit(ctx context.Context, event *AuditEvent) error
}

// AuditSink receives a copy of every audit event for external shipping
// (for example the structured JSONL file tailed by Fluent Bit).
type AuditSink interface {
	WriteAudit(ctx context.Context, event *AuditEvent) error
}

// HydraClient wraps Ory Hydra OAuth2/OIDC endpoints needed by auth usecases.
type HydraClient interface {
	BeginAuthorization(ctx context.Context, tenant string) (AuthSession, error)
	AcceptLogin(ctx context.Context, session AuthSession, subject string, claims map[string]string) (redirectTo string, err error)
	AcceptConsentIfNeeded(ctx context.Context, session AuthSession, redirectTo string, claims map[string]string) (string, error)
	ExchangeCode(ctx context.Context, session AuthSession, code string) (TokenSet, error)
	RefreshToken(ctx context.Context, refreshToken string) (TokenSet, error)
	RevokeToken(ctx context.Context, token, hint string) error
	Introspect(ctx context.Context, token string) (Introspection, error)
	DeleteLoginSessions(ctx context.Context, subject string) error
	DeleteLoginSessionByID(ctx context.Context, sid string) error
}

// ConsentSessionDeleter is an optional Hydra capability. Fakes that only
// implement HydraClient remain compatible; the real Hydra client implements it
// to revoke all consent sessions/tokens for a subject.
type ConsentSessionDeleter interface {
	DeleteConsentSessions(ctx context.Context, subject string) error
}
