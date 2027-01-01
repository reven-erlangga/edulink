package biz

import "context"

// UserRepository finds identity users for authentication.
type UserRepository interface {
	FindByIdentifier(ctx context.Context, tenant, identifier string) (*User, error)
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
