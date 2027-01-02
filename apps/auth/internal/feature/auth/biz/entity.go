// Package biz contains auth feature entities and usecases.
package biz

import (
	"context"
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

// OrgLevelRoles are roles whose authority spans the whole organization.
var OrgLevelRoles = map[string]bool{
	"owner":     true,
	"admin":     true,
	"treasurer": true,
}

// IsSupportedRole reports whether role is in the canonical role list.
func IsSupportedRole(role string) bool {
	role = strings.ToLower(strings.TrimSpace(role))
	for _, r := range SupportedRoles {
		if r == role {
			return true
		}
	}
	return false
}

// IsOrgLevelRole reports whether role is organization-wide.
func IsOrgLevelRole(role string) bool {
	return OrgLevelRoles[strings.ToLower(strings.TrimSpace(role))]
}

// User is an identity owned by the auth service.
type User struct {
	ID              string     `json:"id"`
	OrganizationID  string     `json:"organization_id"`
	Tenant          string     `json:"tenant"`
	Email           string     `json:"email"`
	FullName        string     `json:"full_name"`
	Phone           string     `json:"phone,omitempty"`
	PhotoURL        string     `json:"photo_url,omitempty"`
	PasswordHash    string     `json:"-"`
	Roles           []string   `json:"roles"`
	Schools         []string   `json:"schools"`
	Classes         []string   `json:"classes"`
	IsActive        bool       `json:"is_active"`
	TokenVersion    int64      `json:"token_version,omitempty"`
	FailedAttempts  int        `json:"failed_attempts,omitempty"`
	LockedUntil     *time.Time `json:"locked_until,omitempty"`
	LastLoginAt     *time.Time `json:"last_login_at,omitempty"`
	EmailVerifiedAt *time.Time `json:"email_verified_at,omitempty"`
	CreatedAt       time.Time  `json:"created_at,omitempty"`
	UpdatedAt       time.Time  `json:"updated_at,omitempty"`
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

// IsLocked reports whether the account is currently locked.
func (u *User) IsLocked(now time.Time) bool {
	return u.LockedUntil != nil && u.LockedUntil.After(now)
}

// NormalizeEmail normalizes login identifiers.
func NormalizeEmail(identifier string) string {
	return strings.ToLower(strings.TrimSpace(identifier))
}

// NormalizeRoles normalizes, de-duplicates, and orders roles.
func NormalizeRoles(raw []string) []string {
	seen := make(map[string]bool, len(raw))
	out := make([]string, 0, len(raw))
	for _, item := range raw {
		role := strings.ToLower(strings.TrimSpace(item))
		if role == "" || seen[role] {
			continue
		}
		seen[role] = true
		out = append(out, role)
	}
	return out
}

// NormalizeIDs normalizes, de-duplicates, and preserves ID order.
func NormalizeIDs(raw []string) []string {
	seen := make(map[string]bool, len(raw))
	out := make([]string, 0, len(raw))
	for _, item := range raw {
		id := strings.TrimSpace(item)
		if id == "" || seen[id] {
			continue
		}
		seen[id] = true
		out = append(out, id)
	}
	return out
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

// Introspection is the Hydra token introspection result used by auth.
type Introspection struct {
	Active    bool
	Sub       string
	Scope     string
	Exp       int64
	Iss       string
	Aud       []string
	Username  string
	TokenType string
	ClientID  string
	Session   map[string]any
	Ext       map[string]any
}

// NormalizedClaims is the contract returned by POST /api/v1/auth/introspect.
type NormalizedClaims struct {
	Active            bool     `json:"active"`
	Sub               string   `json:"sub,omitempty"`
	UserID            string   `json:"user_id,omitempty"`
	Org               string   `json:"org,omitempty"`
	OrgID             string   `json:"org_id,omitempty"`
	OrganizationID    string   `json:"organization_id,omitempty"`
	Tenant            string   `json:"tenant,omitempty"`
	Email             string   `json:"email,omitempty"`
	Name              string   `json:"name,omitempty"`
	Role              string   `json:"role,omitempty"`
	Roles             []string `json:"roles"`
	Schools           []string `json:"schools"`
	AccessibleSchools []string `json:"accessible_schools"`
	Classes           []string `json:"classes"`
	SessionID         string   `json:"sid,omitempty"`
	TokenVersion      int64    `json:"token_version,omitempty"`
	Exp               int64    `json:"exp,omitempty"`
	Scope             string   `json:"scope,omitempty"`
	Iss               string   `json:"iss,omitempty"`
	Aud               []string `json:"aud,omitempty"`
	TokenType         string   `json:"token_type,omitempty"`
	ClientID          string   `json:"client_id,omitempty"`
}

// LoginInput is the credential login request. Tenant is resolved from the
// server-validated Host (or trusted X-Forwarded-Host from the BFF/gateway);
// the body tenant is only a cross-check and a dev/test internal fallback.
type LoginInput struct {
	Tenant        string
	Host          string
	ForwardedHost string
	Identifier    string
	Password      string
	Role          string
	IP            string
	UserAgent     string
	Device        string
}

// LoginOutput includes tokens plus resolved identity metadata. When MFA
// step-up applies, Tokens is empty and MfaRequired is true: the caller must
// complete POST /api/v1/auth/mfa/verify (or enrollment when
// EnrollmentRequired) with MfaToken before any session exists.
type LoginOutput struct {
	Tokens    TokenSet
	User      User
	Role      string
	SessionID string

	MfaRequired        bool
	MfaToken           string
	EnrollmentRequired bool
	MfaExpiresIn       int
}

// MFA record statuses.
const (
	MfaStatusPending = "pending"
	MfaStatusActive  = "active"
)

// MFA login-challenge purposes.
const (
	MfaPurposeVerify = "verify"
	MfaPurposeEnroll = "enroll"
)

// UserMfa is the per-user TOTP enrollment. Secret is the base32 TOTP secret;
// it is never serialized over the wire except once at enrollment start.
type UserMfa struct {
	UserID     string     `json:"user_id"`
	Secret     string     `json:"-"`
	Status     string     `json:"status"`
	EnrolledAt *time.Time `json:"enrolled_at,omitempty"`
	CreatedAt  time.Time  `json:"created_at"`
	UpdatedAt  time.Time  `json:"updated_at"`
}

// MfaLoginChallenge is a short-lived second-step login record. Only the
// sha256 hash of the opaque token is persisted.
type MfaLoginChallenge struct {
	ID         string     `json:"id"`
	TokenHash  string     `json:"-"`
	UserID     string     `json:"user_id"`
	Role       string     `json:"role"`
	Purpose    string     `json:"purpose"`
	Tenant     string     `json:"tenant"`
	IP         string     `json:"ip,omitempty"`
	UserAgent  string     `json:"user_agent,omitempty"`
	Device     string     `json:"device,omitempty"`
	Attempts   int        `json:"attempts"`
	ExpiresAt  time.Time  `json:"expires_at"`
	ConsumedAt *time.Time `json:"consumed_at,omitempty"`
	CreatedAt  time.Time  `json:"created_at"`
}

// EmailVerification is a single-use OTP record for proving control of the
// account email address. Only the sha256 hash of the code is persisted.
type EmailVerification struct {
	UserID     string     `json:"user_id"`
	CodeHash   string     `json:"-"`
	Attempts   int        `json:"attempts"`
	ExpiresAt  time.Time  `json:"expires_at"`
	ConsumedAt *time.Time `json:"consumed_at,omitempty"`
	CreatedAt  time.Time  `json:"created_at"`
}

// SecurityNotification is one outbound security email (new login, password
// changed, email verified, MFA enabled/disabled).
type SecurityNotification struct {
	ToEmail string
	Kind    string
	Device  string
	IP      string
	At      time.Time
	Code    string // email-verification OTP only; never audited or logged
}

// Notification kinds.
const (
	NotificationNewLogin              = "security.new_login"
	NotificationPasswordChanged       = "security.password_changed"
	NotificationEmailVerified         = "security.email_verified"
	NotificationMfaEnabled            = "security.mfa_enabled"
	NotificationMfaDisabled           = "security.mfa_disabled"
	NotificationEmailVerificationCode = "security.email_verification_code"
)

// RefreshInput requests a new token pair from a refresh token.
type RefreshInput struct {
	RefreshToken string
	IP           string
	UserAgent    string
	Device       string
}

// LogoutInput revokes tokens and removes the Hydra login session.
type LogoutInput struct {
	AccessToken           string
	RefreshToken          string
	Subject               string
	IDTokenHint           string
	PostLogoutRedirectURI string
	IP                    string
	UserAgent             string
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

// Session source values.
const (
	SessionSourceLegacy = "legacy"
	SessionSourceHydra  = "hydra"
)

// Session is a tracked auth login session with device metadata.
type Session struct {
	ID             string     `json:"id"`
	UserID         string     `json:"user_id"`
	OrganizationID string     `json:"organization_id,omitempty"`
	Tenant         string     `json:"tenant,omitempty"`
	Device         string     `json:"device,omitempty"`
	IP             string     `json:"ip,omitempty"`
	UserAgent      string     `json:"user_agent,omitempty"`
	Source         string     `json:"source,omitempty"`
	HydraSessionID string     `json:"hydra_session_id,omitempty"`
	CreatedAt      time.Time  `json:"created_at"`
	LastSeenAt     time.Time  `json:"last_seen_at,omitempty"`
	ExpiresAt      time.Time  `json:"expires_at"`
	RevokedAt      *time.Time `json:"revoked_at,omitempty"`
	Current        bool       `json:"current,omitempty"`
}

// Active reports whether the session is still usable at now.
func (s *Session) Active(now time.Time) bool {
	return s != nil && s.RevokedAt == nil && s.ExpiresAt.After(now)
}

// ForgotPasswordInput requests a password reset email for a tenant account.
// Tenant is resolved from the server-validated Host (or trusted
// X-Forwarded-Host); the body tenant is only a cross-check / dev fallback.
type ForgotPasswordInput struct {
	Tenant        string
	Email         string
	IP            string
	UserAgent     string
	Host          string
	ForwardedHost string
	Scheme        string
}

// ResetPasswordInput completes a password reset with a single-use token.
type ResetPasswordInput struct {
	Token    string
	Password string
	IP       string
}

// ChangePasswordInput changes the authenticated user's password.
type ChangePasswordInput struct {
	UserID        string
	OldPassword   string
	NewPassword   string
	CurrentSessID string
	IP            string
	UserAgent     string
}

// PasswordResetPolicy carries configurable reset token, URL and rate limit rules.
type PasswordResetPolicy struct {
	ResetURL           string
	ResetURLTemplate   string
	TokenTTL           time.Duration
	Cooldown           time.Duration
	MinPasswordLength  int
	IPMaxRequests      int
	AccountMaxRequests int
	RateWindow         time.Duration
}

// PasswordPolicy defines the configurable password strength policy.
type PasswordPolicy struct {
	MinLength        int
	MaxLength        int
	RequireUppercase bool
	RequireLowercase bool
	RequireDigit     bool
	RequireSymbol    bool
}

// DefaultPasswordPolicy returns the safe default policy.
func DefaultPasswordPolicy() PasswordPolicy {
	return PasswordPolicy{MinLength: 8, MaxLength: 128}
}

// SecurityPolicy carries login throttling, lockout, session and invitation rules.
type SecurityPolicy struct {
	LoginMaxAttempts      int
	LoginLockDuration     time.Duration
	IPMaxAttempts         int
	IPWindow              time.Duration
	SessionTTL            time.Duration
	InvitationTTL         time.Duration
	InvitationURL         string
	ActivationTTL         time.Duration
	MinPasswordLength     int
	IntrospectionTTL      time.Duration
	IntrospectionCacheMax int
	// MFA local fallback (platform policy overrides per organization).
	MFAEnabled                  bool
	MFARequiredRoles            []string
	MFAPendingTTLMinutes        int
	MFATotpPeriodSeconds        int
	MFATotpDigits               int
	MFAMaxAttempts              int
	EmailVerificationTTLMinutes int
}

// DefaultSecurityPolicy returns development-safe defaults matching backend.
func DefaultSecurityPolicy() SecurityPolicy {
	return SecurityPolicy{
		LoginMaxAttempts:            5,
		LoginLockDuration:           15 * time.Minute,
		IPMaxAttempts:               5,
		IPWindow:                    15 * time.Minute,
		SessionTTL:                  30 * 24 * time.Hour,
		InvitationTTL:               7 * 24 * time.Hour,
		InvitationURL:               "http://localhost:4321/auth/invite",
		ActivationTTL:               7 * 24 * time.Hour,
		MinPasswordLength:           8,
		IntrospectionTTL:            30 * time.Second,
		IntrospectionCacheMax:       2048,
		MFAEnabled:                  true,
		MFAPendingTTLMinutes:        10,
		MFATotpPeriodSeconds:        30,
		MFATotpDigits:               6,
		MFAMaxAttempts:              5,
		EmailVerificationTTLMinutes: 15,
	}
}

// AuthPolicy is the flat auth/security policy resolved from the platform
// config engine (GET /api/v1/internal/auth-policy). Durations use the same
// integer units as the platform registry keys.
type AuthPolicy struct {
	OrganizationID              string `json:"org_id"`
	MaxFailedAttempts           int    `json:"max_failed_attempts"`
	LockMinutes                 int    `json:"lock_minutes"`
	IPMaxAttempts               int    `json:"ip_max_attempts"`
	IPWindowMinutes             int    `json:"ip_window_minutes"`
	PasswordMinLength           int    `json:"password_min_length"`
	PasswordMaxLength           int    `json:"password_max_length"`
	PasswordRequireUppercase    bool   `json:"password_require_uppercase"`
	PasswordRequireLowercase    bool   `json:"password_require_lowercase"`
	PasswordRequireDigit        bool   `json:"password_require_digit"`
	PasswordRequireSymbol       bool   `json:"password_require_symbol"`
	ResetTTLHours               int    `json:"reset_ttl_hours"`
	ResetCooldownSeconds        int    `json:"reset_cooldown_seconds"`
	ResetIPMaxRequests          int    `json:"reset_ip_max_requests"`
	ResetAccountMaxRequests     int    `json:"reset_account_max_requests"`
	ResetRateWindowMinutes      int    `json:"reset_rate_window_minutes"`
	InvitationTTLDays           int    `json:"invitation_ttl_days"`
	ActivationTTLDays           int    `json:"activation_ttl_days"`
	SessionTTLHours             int    `json:"session_ttl_hours"`
	IntrospectionCacheSeconds   int    `json:"introspection_cache_seconds"`
	RevokeOtherSessionsOnReset  bool   `json:"revoke_other_sessions_on_reset"`
	MfaEnabled                  bool   `json:"mfa_enabled"`
	MfaRequiredRoles            string `json:"mfa_required_roles"`
	MfaPendingTTLMinutes        int    `json:"mfa_pending_ttl_minutes"`
	MfaTotpPeriodSeconds        int    `json:"mfa_totp_period_seconds"`
	MfaTotpDigits               int    `json:"mfa_totp_digits"`
	MfaMaxAttempts              int    `json:"mfa_max_attempts"`
	EmailVerificationTTLMinutes int    `json:"email_verification_ttl_minutes"`
}

// AuthPolicyResolver resolves the effective auth policy for an organization
// from the platform config engine. Implementations must return an error (or
// an invalid policy) when the platform is unavailable so the usecase can fall
// back to local configuration.
type AuthPolicyResolver interface {
	ResolveAuthPolicy(ctx context.Context, organizationID string) (*AuthPolicy, error)
}

// PasswordResetEmail is the transient payload sent to the email provider.
type PasswordResetEmail struct {
	ToEmail        string
	ToName         string
	Tenant         string
	ResetURL       string
	LoginURL       string
	ExpiresMinutes int
}

// InvitationEmail is the transient payload for an invitation email.
type InvitationEmail struct {
	ToEmail        string
	ToName         string
	Tenant         string
	Role           string
	InvitationURL  string
	ExpiresMinutes int
}

// Invitation is a pending or resolved account invitation.
type Invitation struct {
	ID             string     `json:"id"`
	OrganizationID string     `json:"organization_id"`
	Tenant         string     `json:"tenant"`
	SchoolID       string     `json:"school_id,omitempty"`
	FullName       string     `json:"full_name"`
	Email          string     `json:"email"`
	Phone          string     `json:"phone,omitempty"`
	Role           string     `json:"role"`
	TokenHash      string     `json:"-"`
	Token          string     `json:"token,omitempty"`
	Status         string     `json:"status"`
	ExpiresAt      time.Time  `json:"expires_at"`
	InvitedBy      string     `json:"invited_by,omitempty"`
	CreatedUserID  string     `json:"created_user_id,omitempty"`
	CreatedAt      time.Time  `json:"created_at"`
	UsedAt         *time.Time `json:"used_at,omitempty"`
	CancelledAt    *time.Time `json:"cancelled_at,omitempty"`
}

// CreateInvitationInput creates a new invitation (admin authenticated).
type CreateInvitationInput struct {
	OrganizationID string
	Tenant         string
	SchoolID       string
	FullName       string
	Email          string
	Phone          string
	Role           string
	InvitedBy      string
	IP             string
	UserAgent      string
}

// AcceptInvitationInput accepts an invitation token and sets a password.
type AcceptInvitationInput struct {
	Token     string
	Password  string
	FullName  string
	Phone     string
	Email     string
	IP        string
	UserAgent string
}

// ActivationCode is a single-use student/guardian activation code.
type ActivationCode struct {
	ID             string     `json:"id,omitempty"`
	OrganizationID string     `json:"organization_id,omitempty"`
	Tenant         string     `json:"tenant,omitempty"`
	SchoolID       string     `json:"school_id,omitempty"`
	Code           string     `json:"code"`
	Role           string     `json:"role"`
	TargetID       string     `json:"target_id,omitempty"`
	FullName       string     `json:"full_name,omitempty"`
	Email          string     `json:"email,omitempty"`
	Status         string     `json:"status"`
	ExpiresAt      *time.Time `json:"expires_at,omitempty"`
	UserID         string     `json:"user_id,omitempty"`
	CreatedAt      time.Time  `json:"created_at,omitempty"`
	UsedAt         *time.Time `json:"used_at,omitempty"`
}

// IssueActivationInput creates an activation code.
type IssueActivationInput struct {
	OrganizationID string
	Tenant         string
	SchoolID       string
	Role           string
	TargetID       string
	FullName       string
	Email          string
	ExpiresIn      time.Duration
	IssuedBy       string
	IP             string
	UserAgent      string
}

// AcceptActivationInput consumes an activation code and creates/activates a user.
// Tenant from Host/X-Forwarded-Host (or body cross-check) must match the
// tenant stored on the activation code itself.
type AcceptActivationInput struct {
	Code          string
	Password      string
	Email         string
	FullName      string
	Tenant        string
	Host          string
	ForwardedHost string
	IP            string
	UserAgent     string
}

// AdminUpdateUserInput updates identity fields from an admin operation.
type AdminUpdateUserInput struct {
	UserID         string
	OrganizationID string
	Email          *string
	FullName       *string
	Phone          *string
	PhotoURL       *string
	Roles          *[]string
	Schools        *[]string
	Classes        *[]string
	IsActive       *bool
	ActorID        string
	IP             string
	UserAgent      string
}

// ImportUserInput is one row of the importUsers operation.
type ImportUserInput struct {
	Email    string   `json:"email"`
	FullName string   `json:"full_name"`
	Phone    string   `json:"phone,omitempty"`
	Role     string   `json:"role,omitempty"`
	Roles    []string `json:"roles,omitempty"`
	SchoolID string   `json:"school_id,omitempty"`
	Schools  []string `json:"schools,omitempty"`
	Classes  []string `json:"classes,omitempty"`
	Password string   `json:"password,omitempty"`
	IsActive *bool    `json:"is_active,omitempty"`
}

// ImportRowResult reports one imported user outcome.
type ImportRowResult struct {
	Email  string `json:"email"`
	Status string `json:"status"`
	UserID string `json:"user_id,omitempty"`
	Error  string `json:"error,omitempty"`
}

// ImportUsersOutput summarizes a batch import.
type ImportUsersOutput struct {
	Created int               `json:"created"`
	Failed  int               `json:"failed"`
	Rows    []ImportRowResult `json:"rows"`
}

// RoleSyncInput synchronizes role/school/class claims from an internal owner.
type RoleSyncInput struct {
	UserID         string
	OrganizationID string
	Tenant         string
	Email          string
	FullName       string
	Roles          *[]string
	Schools        *[]string
	Classes        *[]string
	ActorID        string
	IP             string
}

// AuditEvent is an immutable auth audit log entry.
type AuditEvent struct {
	ID             string
	Action         string
	ActorUserID    string
	TargetUserID   string
	OrganizationID string
	Tenant         string
	SchoolID       string
	IP             string
	UserAgent      string
	Before         map[string]any
	After          map[string]any
	Meta           map[string]any
	CreatedAt      time.Time
}

// Principal is the authenticated caller resolved from a verified token.
type Principal struct {
	UserID         string
	OrganizationID string
	Tenant         string
	Email          string
	Name           string
	Role           string
	Roles          []string
	Schools        []string
	Classes        []string
	SessionID      string
	Scope          string
	Exp            int64
}

// MeOutput is the GET /api/v1/auth/me response.
type MeOutput struct {
	User
	UserID              string   `json:"user_id"`
	Name                string   `json:"name"`
	Org                 string   `json:"org"`
	OrgID               string   `json:"org_id"`
	Role                string   `json:"role,omitempty"`
	Permissions         []string `json:"permissions"`
	Schools             []string `json:"schools"`
	AccessibleSchools   []string `json:"accessible_schools"`
	AccessibleSchoolIDs []string `json:"accessible_school_ids"`
	Classes             []string `json:"classes"`
}
