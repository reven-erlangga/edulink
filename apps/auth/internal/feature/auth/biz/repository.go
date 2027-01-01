package biz

import (
	"context"
	"time"
)

// UserRepository finds identity users for authentication.
type UserRepository interface {
	FindByIdentifier(ctx context.Context, tenant, identifier string) (*User, error)
}

// PasswordResetRepository persists single-use password reset tokens and
// applies password changes atomically. IssueResetToken returns false when the
// per-user cooldown is still active. ConsumeResetToken returns
// ErrResetTokenInvalid for unknown, expired, already consumed, or inactive
// user tokens.
type PasswordResetRepository interface {
	IssueResetToken(ctx context.Context, userID, tokenHash string, now, expiresAt time.Time, cooldown time.Duration) (bool, error)
	ConsumeResetToken(ctx context.Context, tokenHash string, now time.Time, passwordHash string) (*User, error)
}

// PasswordResetMailer delivers password reset emails. Implementations must not
// log the reset URL or any token.
type PasswordResetMailer interface {
	SendPasswordReset(ctx context.Context, email PasswordResetEmail) error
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
}
