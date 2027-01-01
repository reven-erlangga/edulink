// Package biz contains auth feature entities and usecases.
package biz

import (
	"strings"
	"time"
)

// SupportedRoles lists all roles accepted by the auth service.
var SupportedRoles = []string{
	"owner",
	"admin",
	"principal",
	"treasurer",
	"finance",
	"librarian",
	"staff",
	"it",
	"teacher",
	"student",
	"parent",
}

// User is an identity owned by the auth service.
type User struct {
	ID             string
	OrganizationID string
	Tenant         string
	Email          string
	FullName       string
	PasswordHash   string
	Roles          []string
	IsActive       bool
}

// HasRole reports whether the user has the exact role.
func (u *User) HasRole(role string) bool {
	role = strings.ToLower(strings.TrimSpace(role))
	for _, r := range u.Roles {
		if strings.ToLower(r) == role {
			return true
		}
	}
	return false
}

// SelectRole chooses the requested role when provided, otherwise the first
// role assigned to the user.
func (u *User) SelectRole(requested string) (string, bool) {
	requested = strings.ToLower(strings.TrimSpace(requested))
	if requested != "" {
		if !u.HasRole(requested) {
			return "", false
		}
		return requested, true
	}
	if len(u.Roles) == 0 {
		return "", false
	}
	return strings.ToLower(u.Roles[0]), true
}

// NormalizeEmail normalizes login identifiers.
func NormalizeEmail(identifier string) string {
	return strings.ToLower(strings.TrimSpace(identifier))
}

// TokenSet is an OAuth2 token response from Hydra.
type TokenSet struct {
	AccessToken  string
	RefreshToken string
	IDToken      string
	TokenType    string
	Scope        string
	ExpiresIn    int
}

// Introspection is the subset of Hydra token introspection used by logout.
type Introspection struct {
	Active bool
	Sub    string
	Scope  string
	Exp    int64
}

// LoginInput is the credential login request.
type LoginInput struct {
	Tenant     string
	Identifier string
	Password   string
	Role       string
}

// LoginOutput includes tokens plus resolved identity metadata.
type LoginOutput struct {
	Tokens TokenSet
	User   User
	Role   string
}

// RefreshInput requests a new token pair from a refresh token.
type RefreshInput struct {
	RefreshToken string
}

// LogoutInput revokes tokens and removes the Hydra login session.
type LogoutInput struct {
	AccessToken           string
	RefreshToken          string
	Subject               string
	IDTokenHint           string
	PostLogoutRedirectURI string
}

// LogoutOutput reports the subject and optional RP-initiated logout URL.
type LogoutOutput struct {
	Subject   string
	LogoutURL string
}

// AuthSession captures the server-side PKCE/state context for a login.
type AuthSession struct {
	FlowID         string
	LoginChallenge string
	State          string
	CodeVerifier   string
	CreatedAt      time.Time
}

// ForgotPasswordInput requests a password reset email for a tenant account.
type ForgotPasswordInput struct {
	Tenant string
	Email  string
}

// ResetPasswordInput completes a password reset with a single-use token.
type ResetPasswordInput struct {
	Token    string
	Password string
}

// PasswordResetPolicy carries configurable reset token and password rules.
type PasswordResetPolicy struct {
	ResetURL          string
	TokenTTL          time.Duration
	Cooldown          time.Duration
	MinPasswordLength int
}

// PasswordResetEmail is the transient payload sent to the email provider.
type PasswordResetEmail struct {
	ToEmail        string
	ToName         string
	Tenant         string
	ResetURL       string
	ExpiresMinutes int
}
