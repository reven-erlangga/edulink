package biz

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/mail"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/edulink/auth/internal/shared/apperr"
	"github.com/edulink/auth/internal/shared/password"
)

// ForgotPasswordMessage is the enumeration-safe response message.
const ForgotPasswordMessage = "Jika email terdaftar, tautan reset password telah dikirim"

// UsecaseOption customizes auth usecase dependencies.
type UsecaseOption func(*Usecase)

// WithPasswordReset enables forgot/reset password orchestration.
func WithPasswordReset(repo PasswordResetRepository, mailer PasswordResetMailer, policy PasswordResetPolicy) UsecaseOption {
	return func(uc *Usecase) {
		if policy.IPMaxRequests <= 0 {
			policy.IPMaxRequests = 20
		}
		if policy.AccountMaxRequests <= 0 {
			policy.AccountMaxRequests = 5
		}
		if policy.RateWindow <= 0 {
			policy.RateWindow = 15 * time.Minute
		}
		if policy.TokenTTL <= 0 {
			policy.TokenTTL = 30 * time.Minute
		}
		policy.ResetURL = strings.TrimSpace(policy.ResetURL)
		policy.ResetURLTemplate = strings.TrimSpace(policy.ResetURLTemplate)
		uc.resets = repo
		uc.mailer = mailer
		uc.resetPolicy = policy
		if uc.resetIPLimiter != nil {
			uc.resetIPLimiter.max = policy.IPMaxRequests
			uc.resetIPLimiter.window = policy.RateWindow
		}
		if uc.resetAccountLimiter != nil {
			uc.resetAccountLimiter.max = policy.AccountMaxRequests
			uc.resetAccountLimiter.window = policy.RateWindow
		}
	}
}

// WithPasswordPolicy configures password strength rules enforced by reset,
// change-password, invitation and activation flows.
func WithPasswordPolicy(policy PasswordPolicy) UsecaseOption {
	return func(uc *Usecase) {
		defaults := DefaultPasswordPolicy()
		if policy.MinLength <= 0 {
			policy.MinLength = defaults.MinLength
		}
		if policy.MaxLength <= 0 {
			policy.MaxLength = defaults.MaxLength
		}
		if policy.MaxLength < policy.MinLength {
			policy.MaxLength = policy.MinLength
		}
		uc.passwordPolicy = policy
		uc.passwordPolicySet = true
	}
}

// WithInvitationMailer enables invitation email delivery.
func WithInvitationMailer(mailer InvitationMailer) UsecaseOption {
	return func(uc *Usecase) {
		uc.invitationMailer = mailer
	}
}

// WithPolicy configures lockout, throttle, session, and invitation rules.
func WithPolicy(policy SecurityPolicy) UsecaseOption {
	return func(uc *Usecase) {
		defaults := DefaultSecurityPolicy()
		if policy.LoginMaxAttempts <= 0 {
			policy.LoginMaxAttempts = defaults.LoginMaxAttempts
		}
		if policy.LoginLockDuration <= 0 {
			policy.LoginLockDuration = defaults.LoginLockDuration
		}
		if policy.IPMaxAttempts <= 0 {
			policy.IPMaxAttempts = defaults.IPMaxAttempts
		}
		if policy.IPWindow <= 0 {
			policy.IPWindow = defaults.IPWindow
		}
		if policy.SessionTTL <= 0 {
			policy.SessionTTL = defaults.SessionTTL
		}
		if policy.InvitationTTL <= 0 {
			policy.InvitationTTL = defaults.InvitationTTL
		}
		if strings.TrimSpace(policy.InvitationURL) == "" {
			policy.InvitationURL = defaults.InvitationURL
		}
		if policy.ActivationTTL <= 0 {
			policy.ActivationTTL = defaults.ActivationTTL
		}
		if policy.MinPasswordLength <= 0 {
			policy.MinPasswordLength = defaults.MinPasswordLength
		}
		if policy.IntrospectionTTL <= 0 {
			policy.IntrospectionTTL = defaults.IntrospectionTTL
		}
		if policy.IntrospectionCacheMax <= 0 {
			policy.IntrospectionCacheMax = defaults.IntrospectionCacheMax
		}
		if policy.MFAPendingTTLMinutes <= 0 {
			policy.MFAPendingTTLMinutes = defaults.MFAPendingTTLMinutes
		}
		if policy.MFATotpPeriodSeconds <= 0 {
			policy.MFATotpPeriodSeconds = defaults.MFATotpPeriodSeconds
		}
		if policy.MFATotpDigits <= 0 {
			policy.MFATotpDigits = defaults.MFATotpDigits
		}
		if policy.MFAMaxAttempts <= 0 {
			policy.MFAMaxAttempts = defaults.MFAMaxAttempts
		}
		if policy.EmailVerificationTTLMinutes <= 0 {
			policy.EmailVerificationTTLMinutes = defaults.EmailVerificationTTLMinutes
		}
		uc.policy = policy
		uc.policySet = true
		if uc.limiter != nil {
			uc.limiter.max = policy.IPMaxAttempts
			uc.limiter.window = policy.IPWindow
		}
		if uc.cache != nil {
			uc.cache.ttl = policy.IntrospectionTTL
			uc.cache.maxEntries = policy.IntrospectionCacheMax
		}
	}
}

// WithLegacyJWT enables dual-mode verification of legacy HS256 access tokens.
func WithLegacyJWT(secret, issuer string) UsecaseOption {
	return func(uc *Usecase) {
		uc.legacySecret = strings.TrimSpace(secret)
		if strings.TrimSpace(issuer) == "" {
			uc.legacyIssuer = "edulink"
		} else {
			uc.legacyIssuer = strings.TrimSpace(issuer)
		}
	}
}

// WithAuditSink attaches an external audit sink (for example the JSONL file
// consumed by Fluent Bit) alongside the repository audit store.
func WithAuditSink(sink AuditSink) UsecaseOption {
	return func(uc *Usecase) {
		uc.auditSink = sink
	}
}

// WithSecurityNotifier attaches the security-notification mailer (new login,
// password changed, email verified, MFA enabled/disabled, OTP codes).
// Notifications are best-effort: failures are audited, never fail the
// triggering security event.
func WithSecurityNotifier(notifier SecurityNotifier) UsecaseOption {
	return func(uc *Usecase) {
		uc.notifier = notifier
	}
}

// DefaultRefreshGraceWindow is how long a just-rotated refresh token still
// resolves to its replacement (see Refresh). Parallel callers that raced the
// rotation must not look like token reuse to Hydra.
const DefaultRefreshGraceWindow = 10 * time.Second

// WithRefreshGraceWindow sets the post-rotation grace window for Refresh.
// Zero restores the default; a negative duration disables the grace cache
// (single-flight de-duplication of concurrent calls still applies).
func WithRefreshGraceWindow(d time.Duration) UsecaseOption {
	return func(uc *Usecase) {
		if d == 0 {
			uc.refreshGrace = DefaultRefreshGraceWindow
			return
		}
		uc.refreshGrace = d
	}
}

// WithMetrics attaches the auth security counter recorder.
func WithMetrics(recorder MetricsRecorder) UsecaseOption {
	return func(uc *Usecase) {
		if recorder != nil {
			uc.metrics = recorder
		}
	}
}

// WithEnvironment records the deployment environment (development/test/
// production) used for tenant-resolution policy.
func WithEnvironment(environment string) UsecaseOption {
	return func(uc *Usecase) {
		uc.environment = strings.ToLower(strings.TrimSpace(environment))
	}
}

func (uc *Usecase) isProduction() bool {
	return strings.EqualFold(uc.environment, "production")
}

// WithClock overrides the clock used for timestamps (tests).
func WithClock(now func() time.Time) UsecaseOption {
	return func(uc *Usecase) {
		if now != nil {
			uc.now = now
		}
	}
}

// WithTokenGenerator overrides reset/invitation token generation (tests).
func WithTokenGenerator(gen func() (string, error)) UsecaseOption {
	return func(uc *Usecase) {
		if gen != nil {
			uc.newToken = gen
		}
	}
}

// Usecase implements login, refresh, logout, introspection, sessions,
// invitations, activation, admin user operations, and password reset.
type Usecase struct {
	users               UserRepository
	hydra               HydraClient
	sessions            SessionRepository
	invitations         InvitationRepository
	activations         ActivationRepository
	audit               AuditRepository
	auditSink           AuditSink
	metrics             MetricsRecorder
	publicURL           string
	resets              PasswordResetRepository
	mailer              PasswordResetMailer
	invitationMailer    InvitationMailer
	resetPolicy         PasswordResetPolicy
	passwordPolicy      PasswordPolicy
	passwordPolicySet   bool
	policy              SecurityPolicy
	policySet           bool
	policyResolver      AuthPolicyResolver
	now                 func() time.Time
	newToken            func() (string, error)
	legacySecret        string
	legacyIssuer        string
	limiter             *ipLimiter
	resetIPLimiter      *ipLimiter
	resetAccountLimiter *ipLimiter
	cache               *introspectionCache
	sessionSvc          *SessionService
	mfaRepo             MfaRepository
	notifier            SecurityNotifier
	environment         string

	refreshGrace    time.Duration
	refreshMu       sync.Mutex
	refreshInFlight map[string]*refreshCall
	refreshGraceMap map[string]refreshGraceEntry
}

// refreshCall is one in-flight upstream rotation shared by concurrent callers.
type refreshCall struct {
	done   chan struct{}
	tokens TokenSet
	err    error
}

// refreshGraceEntry remembers the replacement pair for a just-rotated token
// until the grace window expires. Keyed by sha256 of the old token: raw
// refresh tokens are never retained as map keys beyond the upstream call.
type refreshGraceEntry struct {
	tokens    TokenSet
	expiresAt time.Time
}

const maxRefreshGraceEntries = 1024

// NewUsecase builds an auth usecase. publicURL is the browser-facing Hydra URL.
func NewUsecase(users UserRepository, hydra HydraClient, publicURL string, opts ...UsecaseOption) *Usecase {
	uc := &Usecase{
		users:           users,
		hydra:           hydra,
		publicURL:       strings.TrimRight(publicURL, "/"),
		now:             time.Now,
		newToken:        generateResetToken,
		legacyIssuer:    "edulink",
		refreshGrace:    DefaultRefreshGraceWindow,
		refreshInFlight: make(map[string]*refreshCall),
		refreshGraceMap: make(map[string]refreshGraceEntry),
		metrics:         noopMetrics{},
	}
	if store, ok := users.(SessionRepository); ok {
		uc.sessions = store
	}
	if store, ok := users.(InvitationRepository); ok {
		uc.invitations = store
	}
	if store, ok := users.(ActivationRepository); ok {
		uc.activations = store
	}
	if store, ok := users.(AuditRepository); ok {
		uc.audit = store
	}
	if store, ok := users.(MfaRepository); ok {
		uc.mfaRepo = store
	}
	policy := DefaultSecurityPolicy()
	uc.policy = policy
	uc.limiter = newIPLimiter(policy.IPMaxAttempts, policy.IPWindow)
	uc.resetIPLimiter = newIPLimiter(20, 15*time.Minute)
	uc.resetAccountLimiter = newIPLimiter(5, 15*time.Minute)
	uc.cache = newIntrospectionCache(policy.IntrospectionTTL, policy.IntrospectionCacheMax)
	for _, opt := range opts {
		opt(uc)
	}
	uc.sessionSvc = newSessionService(uc.sessions, uc.hydra, uc.cache)
	return uc
}

func (uc *Usecase) minPasswordLength() int {
	if uc.passwordPolicySet && uc.passwordPolicy.MinLength > 0 {
		return uc.passwordPolicy.MinLength
	}
	if uc.resetPolicy.MinPasswordLength > 0 {
		return uc.resetPolicy.MinPasswordLength
	}
	if uc.policySet && uc.policy.MinPasswordLength > 0 {
		return uc.policy.MinPasswordLength
	}
	if uc.policy.MinPasswordLength > 0 {
		return uc.policy.MinPasswordLength
	}
	return 8
}

// effectivePasswordPolicy resolves the active password policy, keeping
// backwards compatibility for callers that only set min_password_length.
func (uc *Usecase) effectivePasswordPolicy() PasswordPolicy {
	defaults := DefaultPasswordPolicy()
	if uc.passwordPolicySet {
		policy := uc.passwordPolicy
		if policy.MinLength <= 0 {
			policy.MinLength = uc.minPasswordLength()
		}
		if policy.MaxLength <= 0 {
			policy.MaxLength = defaults.MaxLength
		}
		if policy.MaxLength < policy.MinLength {
			policy.MaxLength = policy.MinLength
		}
		return policy
	}
	policy := defaults
	policy.MinLength = uc.minPasswordLength()
	return policy
}

// ValidatePasswordPolicy checks a raw password against the configured policy.
func ValidatePasswordPolicy(raw string, policy PasswordPolicy) error {
	if policy.MinLength <= 0 {
		policy.MinLength = DefaultPasswordPolicy().MinLength
	}
	if policy.MaxLength <= 0 {
		policy.MaxLength = DefaultPasswordPolicy().MaxLength
	}
	length := utf8.RuneCountInString(raw)
	if length < policy.MinLength {
		return apperr.Validation(fmt.Sprintf("password minimal %d karakter", policy.MinLength))
	}
	if policy.MaxLength > 0 && length > policy.MaxLength {
		return apperr.Validation(fmt.Sprintf("password maksimal %d karakter", policy.MaxLength))
	}
	var hasUpper, hasLower, hasDigit, hasSymbol bool
	for _, r := range raw {
		switch {
		case unicode.IsUpper(r):
			hasUpper = true
		case unicode.IsLower(r):
			hasLower = true
		case unicode.IsDigit(r):
			hasDigit = true
		case !unicode.IsSpace(r):
			hasSymbol = true
		}
	}
	if policy.RequireUppercase && !hasUpper {
		return apperr.Validation("password harus mengandung huruf besar")
	}
	if policy.RequireLowercase && !hasLower {
		return apperr.Validation("password harus mengandung huruf kecil")
	}
	if policy.RequireDigit && !hasDigit {
		return apperr.Validation("password harus mengandung angka")
	}
	if policy.RequireSymbol && !hasSymbol {
		return apperr.Validation("password harus mengandung simbol")
	}
	return nil
}

func (uc *Usecase) validatePassword(raw string) error {
	return ValidatePasswordPolicy(raw, uc.effectivePasswordPolicy())
}

// PasswordPolicy returns the effective password policy for clients.
func (uc *Usecase) PasswordPolicy() PasswordPolicy {
	return uc.effectivePasswordPolicy()
}

// Login verifies credentials and completes a Hydra authorization-code + PKCE
// flow on behalf of the authenticated identity.
func (uc *Usecase) Login(ctx context.Context, in LoginInput) (*LoginOutput, error) {
	tenant, err := ResolveTenant(in.Host, in.ForwardedHost, in.Tenant, uc.isProduction())
	if err != nil {
		return nil, err
	}
	identifier := NormalizeEmail(in.Identifier)
	if tenant == "" || identifier == "" || in.Password == "" {
		return nil, apperr.Validation("tenant, identifier, dan password wajib diisi")
	}
	now := uc.now().UTC()
	ipKey := ipRateKey(in.IP, identifier)

	// Resolve the organization policy from the account record when it exists;
	// unknown identifiers keep the local fallback limits so the response
	// stays enumeration-safe.
	user, lookupErr := uc.users.FindByIdentifier(ctx, tenant, identifier)
	orgID := ""
	if user != nil {
		orgID = user.OrganizationID
	}
	policy := uc.effectivePolicy(ctx, orgID)
	if uc.limiter != nil && uc.limiter.exceededWith(ipKey, now, policy.ipMaxAttempts, policy.ipWindow) {
		uc.metrics.LoginFailed("rate_limited")
		uc.metrics.RateLimited("login")
		uc.writeAudit(ctx, AuditEvent{
			Action: "login.failed", Tenant: tenant, IP: in.IP, UserAgent: in.UserAgent,
			Meta: map[string]any{"reason": "rate_limited", "identifier_kind": "email"},
		})
		return nil, apperr.RateLimited()
	}

	if lookupErr != nil {
		var appErr *apperr.Error
		if errors.As(lookupErr, &appErr) {
			return nil, lookupErr
		}
		// Do not leak whether the account exists.
		if uc.limiter != nil {
			uc.limiter.record(ipKey, now)
		}
		uc.metrics.LoginFailed("bad_credentials")
		uc.writeAudit(ctx, AuditEvent{
			Action: "login.failed", Tenant: tenant, IP: in.IP, UserAgent: in.UserAgent,
			Meta: map[string]any{"reason": "bad_credentials"},
		})
		return nil, apperr.BadCredentials()
	}
	if user == nil {
		if uc.limiter != nil {
			uc.limiter.record(ipKey, now)
		}
		uc.metrics.LoginFailed("bad_credentials")
		uc.writeAudit(ctx, AuditEvent{
			Action: "login.failed", Tenant: tenant, IP: in.IP, UserAgent: in.UserAgent,
			Meta: map[string]any{"reason": "bad_credentials"},
		})
		return nil, apperr.BadCredentials()
	}
	if !user.IsActive {
		uc.metrics.LoginFailed("account_disabled")
		uc.writeAudit(ctx, AuditEvent{
			Action: "login.failed", ActorUserID: user.ID, TargetUserID: user.ID,
			OrganizationID: user.OrganizationID, Tenant: user.Tenant, IP: in.IP, UserAgent: in.UserAgent,
			Meta: map[string]any{"reason": "account_disabled"},
		})
		return nil, apperr.AccountDisabled()
	}
	if user.IsLocked(now) {
		uc.metrics.LoginFailed("account_locked")
		uc.writeAudit(ctx, AuditEvent{
			Action: "login.failed", ActorUserID: user.ID, TargetUserID: user.ID,
			OrganizationID: user.OrganizationID, Tenant: user.Tenant, IP: in.IP, UserAgent: in.UserAgent,
			Meta: map[string]any{"reason": "account_locked", "locked_until": user.LockedUntil},
		})
		return nil, apperr.AccountLocked()
	}
	ok, err := password.Compare(in.Password, user.PasswordHash)
	if err != nil || !ok {
		failedAttempts := 0
		var lockedUntil *time.Time
		if uc.users != nil {
			failedAttempts, lockedUntil, _ = uc.users.RecordFailedLogin(ctx, user.ID, now, policy.loginMaxAttempts, policy.loginLockDuration)
		}
		if uc.limiter != nil {
			uc.limiter.record(ipKey, now)
		}
		uc.metrics.LoginFailed("bad_credentials")
		uc.writeAudit(ctx, AuditEvent{
			Action: "login.failed", ActorUserID: user.ID, TargetUserID: user.ID,
			OrganizationID: user.OrganizationID, Tenant: user.Tenant, IP: in.IP, UserAgent: in.UserAgent,
			Meta: map[string]any{"reason": "bad_credentials", "failed_attempts": failedAttempts},
		})
		if lockedUntil != nil {
			uc.metrics.Lockout()
			uc.writeAudit(ctx, AuditEvent{
				Action: AuditLockout, ActorUserID: user.ID, TargetUserID: user.ID,
				OrganizationID: user.OrganizationID, Tenant: user.Tenant, IP: in.IP, UserAgent: in.UserAgent,
				Meta: map[string]any{
					"reason":          "max_failed_attempts",
					"failed_attempts": failedAttempts,
					"locked_until":    lockedUntil.UTC(),
				},
			})
		}
		return nil, apperr.BadCredentials()
	}
	role, ok := user.SelectRole(in.Role)
	if !ok || role == "" {
		uc.metrics.LoginFailed("role_not_allowed")
		uc.writeAudit(ctx, AuditEvent{
			Action: "login.failed", ActorUserID: user.ID, TargetUserID: user.ID,
			OrganizationID: user.OrganizationID, Tenant: user.Tenant, IP: in.IP, UserAgent: in.UserAgent,
			Meta: map[string]any{"reason": "role_not_allowed", "requested_role": in.Role},
		})
		return nil, apperr.RoleNotAllowed()
	}

	// MFA second step: the password is accepted, but no Hydra session or
	// tokens exist yet when the account has MFA active (or its role must
	// enroll first). Completion happens in VerifyMFA/ConfirmMfaEnrollment.
	if out, handled, err := uc.mfaLoginGate(ctx, user, role, in, now, policy); handled {
		return out, err
	}
	return uc.finishLogin(ctx, user, role, in, ipKey, now, policy)
}

// finishLogin completes a fully authenticated login: Hydra authorization
// flow, tracked session, login-state reset, success audit, and a
// new-device security notification. Called directly by Login, or after
// MFA verification completes the second step.
func (uc *Usecase) finishLogin(ctx context.Context, user *User, role string, in LoginInput, ipKey string, now time.Time, policy effectiveAuthPolicy) (*LoginOutput, error) {
	tenant := strings.ToLower(firstNonEmpty(user.Tenant, in.Tenant))
	sessionID := ""
	if uc.sessions != nil {
		sessionID = newUUID()
	}
	start, err := uc.hydra.BeginAuthorization(ctx, tenant)
	if err != nil {
		uc.metrics.LoginFailed("hydra_unavailable")
		uc.writeAudit(ctx, AuditEvent{
			Action: "login.failed", ActorUserID: user.ID, TargetUserID: user.ID,
			OrganizationID: user.OrganizationID, Tenant: user.Tenant, IP: in.IP, UserAgent: in.UserAgent,
			Meta: map[string]any{"reason": "hydra_unavailable"},
		})
		return nil, mapHydraError(err, "gagal memulai alur SSO Hydra")
	}
	claims := BuildSessionClaims(user, role, sessionID)
	redirectTo, err := uc.hydra.AcceptLogin(ctx, start, user.ID, claims)
	if err != nil {
		return nil, mapHydraError(err, "gagal menerima login challenge Hydra")
	}
	redirectTo, err = uc.hydra.AcceptConsentIfNeeded(ctx, start, redirectTo, claims)
	if err != nil {
		return nil, mapHydraError(err, "gagal menerima consent Hydra")
	}
	code, state, err := extractCallback(redirectTo)
	if err != nil {
		return nil, apperr.HydraUnavailable("Hydra tidak mengembalikan authorization code yang valid")
	}
	if state != start.State {
		return nil, apperr.HydraUnavailable("state OAuth2 tidak cocok")
	}
	tokens, err := uc.hydra.ExchangeCode(ctx, start, code)
	if err != nil {
		return nil, mapHydraError(err, "gagal menukar authorization code dengan token Hydra")
	}
	if tokens.AccessToken == "" {
		return nil, apperr.HydraUnavailable("Hydra tidak mengembalikan access token")
	}
	if tokens.TokenType == "" {
		tokens.TokenType = "bearer"
	}
	isNewLoginDevice := false
	if uc.sessions != nil {
		if prior, err := uc.sessions.ListSessions(ctx, user.ID); err == nil && len(prior) > 0 {
			device := strings.TrimSpace(in.Device)
			if device == "" && strings.TrimSpace(in.UserAgent) != "" {
				device = shortDevice(in.UserAgent)
			}
			isNewLoginDevice = true
			for _, priorSession := range prior {
				if priorSession.Device == device && priorSession.IP == in.IP {
					isNewLoginDevice = false
					break
				}
			}
		}
	}
	if uc.sessions != nil && sessionID != "" {
		device := strings.TrimSpace(in.Device)
		if device == "" && strings.TrimSpace(in.UserAgent) != "" {
			device = shortDevice(in.UserAgent)
		}
		session := &Session{
			ID:             sessionID,
			UserID:         user.ID,
			OrganizationID: user.OrganizationID,
			Tenant:         user.Tenant,
			Device:         device,
			IP:             in.IP,
			UserAgent:      in.UserAgent,
			Source:         SessionSourceHydra,
			HydraSessionID: hydraSessionIDFromIDToken(tokens.IDToken),
			CreatedAt:      now,
			LastSeenAt:     now,
			ExpiresAt:      now.Add(policy.sessionTTL),
		}
		if err := uc.sessions.CreateSession(ctx, session); err != nil {
			return nil, fmt.Errorf("create auth session: %w", err)
		}
	}
	if uc.users != nil {
		_ = uc.users.ResetLoginState(ctx, user.ID, now)
	}
	if uc.limiter != nil {
		uc.limiter.clear(ipKey)
	}
	uc.writeAudit(ctx, AuditEvent{
		Action: "login.success", ActorUserID: user.ID, TargetUserID: user.ID,
		OrganizationID: user.OrganizationID, Tenant: user.Tenant, IP: in.IP, UserAgent: in.UserAgent,
		After: map[string]any{"role": role, "session_id": sessionID},
		Meta:  map[string]any{"device": in.Device, "new_device": isNewLoginDevice},
	})
	if isNewLoginDevice {
		uc.notifySecurity(ctx, user, NotificationNewLogin, in.Device, in.IP, "")
	}
	return &LoginOutput{Tokens: tokens, User: *user, Role: role, SessionID: sessionID}, nil
}

// Refresh exchanges a refresh token for a fresh token set via Hydra.
//
// Concurrency safety (same mechanism as the BFF flight in
// frontend/client/src/lib/refresh-flight.ts):
//   - Concurrent calls with the same token share one upstream rotation
//     (single-flight, keyed by sha256(token)).
//   - A call arriving within the grace window after a successful rotation
//     returns the replacement pair without calling Hydra again, so racing
//     clients are not mistaken for token reuse (which makes Hydra revoke
//     the whole token family).
//   - After the grace window the entry is gone and the token is presented
//     to Hydra again: genuine reuse is still detected and rejected there.
//   - Failures are never grace-cached, and a non-rotating response
//     (same refresh token returned) is not cached either.
func (uc *Usecase) Refresh(ctx context.Context, in RefreshInput) (TokenSet, error) {
	refresh := strings.TrimSpace(in.RefreshToken)
	if refresh == "" {
		return TokenSet{}, apperr.Validation("refresh_token wajib diisi")
	}
	keySum := sha256.Sum256([]byte(refresh))
	key := hex.EncodeToString(keySum[:])

	uc.refreshMu.Lock()
	uc.pruneRefreshGraceLocked()
	if entry, ok := uc.refreshGraceMap[key]; ok {
		uc.refreshMu.Unlock()
		return entry.tokens, nil
	}
	if call, ok := uc.refreshInFlight[key]; ok {
		uc.refreshMu.Unlock()
		select {
		case <-call.done:
			return call.tokens, call.err
		case <-ctx.Done():
			return TokenSet{}, ctx.Err()
		}
	}
	call := &refreshCall{done: make(chan struct{})}
	uc.refreshInFlight[key] = call
	uc.refreshMu.Unlock()

	tokens, err := uc.refreshViaHydra(ctx, refresh)

	uc.refreshMu.Lock()
	call.tokens, call.err = tokens, err
	if err == nil && uc.refreshGrace > 0 && tokens.RefreshToken != refresh {
		uc.pruneRefreshGraceLocked()
		uc.refreshGraceMap[key] = refreshGraceEntry{
			tokens:    tokens,
			expiresAt: uc.now().Add(uc.refreshGrace),
		}
		for len(uc.refreshGraceMap) > maxRefreshGraceEntries {
			for oldest := range uc.refreshGraceMap {
				delete(uc.refreshGraceMap, oldest)
				break
			}
		}
	}
	delete(uc.refreshInFlight, key)
	close(call.done)
	uc.refreshMu.Unlock()
	return tokens, err
}

func (uc *Usecase) pruneRefreshGraceLocked() {
	now := uc.now()
	for key, entry := range uc.refreshGraceMap {
		if !entry.expiresAt.After(now) {
			delete(uc.refreshGraceMap, key)
		}
	}
}

func (uc *Usecase) refreshViaHydra(ctx context.Context, refresh string) (TokenSet, error) {
	tokens, err := uc.hydra.RefreshToken(ctx, refresh)
	if err != nil {
		return TokenSet{}, mapHydraError(err, "gagal memperbarui token di Hydra")
	}
	if tokens.AccessToken == "" {
		return TokenSet{}, apperr.HydraUnavailable("Hydra tidak mengembalikan access token")
	}
	if tokens.RefreshToken == "" {
		tokens.RefreshToken = refresh
	}
	if tokens.TokenType == "" {
		tokens.TokenType = "bearer"
	}
	return tokens, nil
}

// Logout revokes refresh/access tokens and removes the Hydra login session.
func (uc *Usecase) Logout(ctx context.Context, in LogoutInput) (*LogoutOutput, error) {
	access := strings.TrimSpace(in.AccessToken)
	refresh := strings.TrimSpace(in.RefreshToken)
	subject := strings.TrimSpace(in.Subject)
	if access == "" && refresh == "" && subject == "" {
		return nil, apperr.Validation("access_token, refresh_token, atau subject wajib diisi")
	}

	if subject == "" && access != "" {
		if intro, err := uc.hydra.Introspect(ctx, access); err == nil && intro.Active && intro.Sub != "" {
			subject = intro.Sub
		}
	}
	if subject == "" && refresh != "" {
		if intro, err := uc.hydra.Introspect(ctx, refresh); err == nil && intro.Active && intro.Sub != "" {
			subject = intro.Sub
		}
	}

	var errs []string
	if refresh != "" {
		if err := uc.hydra.RevokeToken(ctx, refresh, "refresh_token"); err != nil {
			errs = append(errs, "refresh_token")
		}
	}
	if access != "" {
		if err := uc.hydra.RevokeToken(ctx, access, "access_token"); err != nil {
			errs = append(errs, "access_token")
		}
	}
	if subject != "" {
		if _, err := uc.sessionSvc.RevokeAll(ctx, subject, "", uc.now().UTC()); err != nil {
			errs = append(errs, "sessions")
		}
	}
	if len(errs) > 0 {
		return nil, apperr.LogoutFailed("gagal logout pada: " + strings.Join(errs, ", "))
	}
	uc.writeAudit(ctx, AuditEvent{
		Action: "logout", ActorUserID: subject, TargetUserID: subject, IP: in.IP, UserAgent: in.UserAgent,
	})
	out := &LogoutOutput{Subject: subject}
	if strings.TrimSpace(in.IDTokenHint) != "" && strings.TrimSpace(in.PostLogoutRedirectURI) != "" {
		q := url.Values{}
		q.Set("id_token_hint", in.IDTokenHint)
		q.Set("post_logout_redirect_uri", in.PostLogoutRedirectURI)
		out.LogoutURL = uc.publicURL + "/oauth2/sessions/logout?" + q.Encode()
	}
	return out, nil
}

// NormalizeTenant canonicalizes a tenant slug.
func NormalizeTenant(raw string) string {
	return strings.ToLower(strings.TrimSpace(raw))
}

// ValidTenantSlug reports whether slug is a safe tenant subdomain label.
func ValidTenantSlug(slug string) bool {
	if len(slug) == 0 || len(slug) > 63 {
		return false
	}
	for i, r := range slug {
		if r >= 'a' && r <= 'z' || r >= '0' && r <= '9' || r == '-' {
			if i == 0 && r == '-' {
				return false
			}
			continue
		}
		return false
	}
	return true
}

// TenantFromHost derives the tenant slug from a server-validated host header.
// Supports <slug>.localhost, <slug>.edulink.id, guru.<slug>.localhost and
// belajar.<slug>.edulink.id. Non-tenant hosts (bare localhost, login.*) return "".
func TenantFromHost(rawHost string) string {
	host := strings.ToLower(strings.TrimSpace(rawHost))
	if host == "" {
		return ""
	}
	if strings.HasPrefix(host, "[") {
		if end := strings.Index(host, "]"); end > 0 {
			host = host[1:end]
		}
	} else if i := strings.Index(host, ":"); i >= 0 {
		host = host[:i]
	}
	host = strings.TrimSuffix(host, ".")
	if host == "localhost" || host == "127.0.0.1" || host == "::1" {
		return ""
	}
	parts := strings.Split(host, ".")
	if len(parts) < 2 {
		return ""
	}
	first := parts[0]
	// Surface hosts: guru.<tenant>.localhost (3 labels) or
	// guru.<tenant>.<domain> (4+ labels). guru.<domain> (3 labels,
	// non-localhost) carries no tenant label and resolves to "".
	if first == "guru" || first == "belajar" {
		if len(parts) >= 4 || (len(parts) == 3 && strings.HasSuffix(host, ".localhost")) {
			candidate := parts[1]
			if ValidTenantSlug(candidate) && candidate != "www" && candidate != "admin" && candidate != "login" {
				return candidate
			}
		}
		return ""
	}
	if first == "www" || first == "admin" || first == "login" || first == "auth" {
		return ""
	}
	if strings.HasSuffix(host, ".localhost") {
		if ValidTenantSlug(first) {
			return first
		}
		return ""
	}
	if len(parts) >= 3 && ValidTenantSlug(first) {
		return first
	}
	return ""
}

// ResolveTenant resolves the effective tenant slug for a credential-facing
// mutation. Priority: server-validated Host, then X-Forwarded-Host (set by
// the BFF/gateway from its own server-validated host; this service is
// internal-only, never the public edge), then — dev/test only — the body
// tenant for direct internal calls. A body tenant that conflicts with a
// host-derived tenant is a spoof attempt and is rejected. The custom
// X-Tenant-Host header is never trusted here. In production the body alone
// is not accepted: tenant must arrive via Host/X-Forwarded-Host.
func ResolveTenant(host, forwardedHost, bodyTenant string, production bool) (string, error) {
	body := NormalizeTenant(bodyTenant)
	if ht := TenantFromHost(host); ht != "" {
		if body != "" && body != ht {
			return "", apperr.Validation("tenant tidak cocok dengan host server")
		}
		return ht, nil
	}
	if ft := TenantFromHost(forwardedHost); ft != "" {
		if body != "" && body != ft {
			return "", apperr.Validation("tenant tidak cocok dengan host server")
		}
		return ft, nil
	}
	if production {
		return "", apperr.Validation("tenant wajib berasal dari host server")
	}
	if body != "" && !ValidTenantSlug(body) {
		return "", apperr.Validation("tenant tidak valid")
	}
	return body, nil
}

// ForgotPassword issues a single-use reset token and sends the reset link when
// the account exists and is active. Unknown/inactive accounts, cooldown
// suppression, and non-email identifiers are silent no-ops so the HTTP
// response cannot enumerate users. IP and per-account rate limits are checked
// before lookup so existing and unknown identifiers behave identically.
func (uc *Usecase) ForgotPassword(ctx context.Context, in ForgotPasswordInput) error {
	tenant, err := ResolveTenant(in.Host, in.ForwardedHost, in.Tenant, uc.isProduction())
	if err != nil {
		return err
	}
	email := NormalizeEmail(in.Email)
	if tenant == "" || email == "" {
		return apperr.Validation("tenant dan identifier wajib diisi")
	}
	if !ValidTenantSlug(tenant) {
		return apperr.Validation("tenant tidak valid")
	}
	if uc.resets == nil || uc.mailer == nil {
		return apperr.PasswordResetUnavailable("layanan reset password belum dikonfigurasi")
	}

	now := uc.now().UTC()
	ipKey := "reset:ip:" + firstNonEmpty(in.IP, "unknown")
	accountKey := "reset:account:" + tenant + ":" + email

	// Look up the account first so its organization policy can be resolved.
	// Unknown and non-email identifiers fall back to the local limits, and
	// every failure below keeps the same enumeration-safe response.
	var user *User
	if plausibleEmail(email) {
		found, err := uc.users.FindByIdentifier(ctx, tenant, email)
		if err != nil {
			return err
		}
		user = found
	}
	orgID := ""
	if user != nil {
		orgID = user.OrganizationID
	}
	policy := uc.effectivePolicy(ctx, orgID)
	if uc.resetIPLimiter != nil && uc.resetIPLimiter.exceededWith(ipKey, now, policy.resetIPMaxRequests, policy.resetRateWindow) {
		uc.metrics.RateLimited("password_reset_ip")
		uc.writeAudit(ctx, AuditEvent{
			Action: "password.reset.rate_limited", Tenant: tenant, IP: in.IP, UserAgent: in.UserAgent,
			Meta: map[string]any{"scope": "ip"},
		})
		return apperr.ResetRateLimited()
	}
	if uc.resetAccountLimiter != nil && uc.resetAccountLimiter.exceededWith(accountKey, now, policy.resetAccountMaxReq, policy.resetRateWindow) {
		uc.metrics.RateLimited("password_reset_account")
		uc.writeAudit(ctx, AuditEvent{
			Action: "password.reset.rate_limited", Tenant: tenant, IP: in.IP, UserAgent: in.UserAgent,
			Meta: map[string]any{"scope": "account"},
		})
		return apperr.ResetRateLimited()
	}
	if uc.resetIPLimiter != nil {
		uc.resetIPLimiter.record(ipKey, now)
	}
	if uc.resetAccountLimiter != nil {
		uc.resetAccountLimiter.record(accountKey, now)
	}

	// Non-email identifiers (NIS/phone) cannot match the identity store; keep
	// the response identical by silently doing nothing.
	if !plausibleEmail(email) || user == nil || !user.IsActive {
		return nil
	}

	token, err := uc.newToken()
	if err != nil {
		return fmt.Errorf("generate password reset token: %w", err)
	}
	ttl := policy.resetTTL
	issued, err := uc.resets.IssueResetToken(ctx, user.ID, hashResetToken(token), now, now.Add(ttl), policy.resetCooldown)
	if err != nil {
		return err
	}
	if !issued {
		return nil
	}

	resetURL, err := buildResetURLForTenant(uc.resetPolicy.ResetURLTemplate, uc.resetPolicy.ResetURL, user.Tenant, token)
	if err != nil {
		return err
	}
	expiresMinutes := int(ttl / time.Minute)
	if expiresMinutes < 1 {
		expiresMinutes = 1
	}
	if err := uc.mailer.SendPasswordReset(ctx, PasswordResetEmail{
		ToEmail:        user.Email,
		ToName:         user.FullName,
		Tenant:         user.Tenant,
		ResetURL:       resetURL,
		LoginURL:       deriveLoginURL(resetURL),
		ExpiresMinutes: expiresMinutes,
	}); err != nil {
		return err
	}
	uc.writeAudit(ctx, AuditEvent{
		Action: "password.reset.requested", ActorUserID: user.ID, TargetUserID: user.ID,
		OrganizationID: user.OrganizationID, Tenant: user.Tenant, IP: in.IP, UserAgent: in.UserAgent,
	})
	return nil
}

// ResetPassword validates a single-use reset token, replaces the password hash,
// and consumes every outstanding token for the user. The token is peeked first
// (without consuming it) so the organization password policy and the reuse
// rules can be checked before the atomic consume; a weak or reused password
// therefore never burns the token. Tracked/Hydra sessions are revoked
// immediately only when the effective policy asks for it
// (security.revoke_other_sessions_on_reset); the introspection cache is
// always purged so stale claims cannot survive the token_version bump.
func (uc *Usecase) ResetPassword(ctx context.Context, in ResetPasswordInput) error {
	token := strings.TrimSpace(in.Token)
	if token == "" {
		return apperr.Validation("token reset password wajib diisi")
	}
	if uc.resets == nil {
		return apperr.PasswordResetUnavailable("layanan reset password belum dikonfigurasi")
	}
	now := uc.now().UTC()
	tokenHash := hashResetToken(token)
	peeked, err := uc.resets.PeekResetToken(ctx, tokenHash, now)
	if err != nil {
		if errors.Is(err, ErrResetTokenInvalid) {
			// Preserve the historical error precedence: a password that
			// fails even the local policy reports VALIDATION_FAILED, while
			// an otherwise-valid password reports the invalid token.
			if localErr := ValidatePasswordPolicy(in.Password, uc.effectivePasswordPolicy()); localErr != nil {
				return localErr
			}
			return apperr.ResetTokenInvalid()
		}
		return err
	}
	if peeked == nil {
		return apperr.ResetTokenInvalid()
	}
	policy := uc.effectivePolicy(ctx, peeked.OrganizationID)
	if err := validatePasswordValue(in.Password, policy.passwordPolicy, peeked.PasswordHash, peeked.Email); err != nil {
		return err
	}

	hash, err := password.Hash(in.Password, password.DefaultParams)
	if err != nil {
		return fmt.Errorf("hash new password: %w", err)
	}
	user, err := uc.resets.ConsumeResetToken(ctx, tokenHash, now, hash)
	if err != nil {
		if errors.Is(err, ErrResetTokenInvalid) {
			return apperr.ResetTokenInvalid()
		}
		return err
	}
	if user != nil && user.ID != "" {
		if policy.revokeOnReset && (uc.sessions != nil || uc.hydra != nil) {
			// Best-effort: password is already changed, so session cleanup must
			// not turn a successful reset into an error.
			_, _ = uc.sessionSvc.RevokeAll(ctx, user.ID, "", now)
		}
		uc.purgeCacheUser(user.ID, "")
		uc.writeAudit(ctx, AuditEvent{
			Action: "password.reset.completed", ActorUserID: user.ID, TargetUserID: user.ID,
			OrganizationID: user.OrganizationID, Tenant: user.Tenant, IP: in.IP,
			Meta: map[string]any{"revoke_other_sessions": policy.revokeOnReset},
		})
		uc.notifySecurity(ctx, user, NotificationPasswordChanged, "", in.IP, "")
	}
	return nil
}

// Introspect verifies a token (Hydra opaque/JWT or legacy HS256 when enabled)
// and returns normalized claims cached for up to IntrospectionTTL.
func (uc *Usecase) Introspect(ctx context.Context, token string) (NormalizedClaims, error) {
	token = strings.TrimSpace(token)
	if token == "" {
		return NormalizedClaims{}, apperr.Validation("token wajib diisi")
	}
	now := uc.now().UTC()
	if cached, ok := uc.cache.get(token, now); ok {
		return cached, nil
	}
	if uc.legacySecret != "" && looksLikeHS256(token) {
		claims, err := uc.verifyLegacyHS256(token, now)
		if err != nil {
			return NormalizedClaims{Active: false}, nil
		}
		if err := uc.enrichClaims(ctx, &claims, now); err != nil {
			return NormalizedClaims{}, err
		}
		if claims.Active {
			uc.cacheClaims(ctx, token, claims, now)
		}
		return claims, nil
	}

	intro, err := uc.hydra.Introspect(ctx, token)
	if err != nil {
		return NormalizedClaims{}, mapHydraError(err, "gagal memverifikasi token di Hydra")
	}
	if !intro.Active {
		return inactiveClaims(), nil
	}
	if intro.Exp > 0 && intro.Exp <= now.Unix() {
		return inactiveClaims(), nil
	}
	claims := normalizeIntrospection(intro)
	if claims.Sub == "" {
		return inactiveClaims(), nil
	}
	if err := uc.enrichClaims(ctx, &claims, now); err != nil {
		return NormalizedClaims{}, err
	}
	if !claims.Active {
		return inactiveClaims(), nil
	}
	uc.cacheClaims(ctx, token, claims, now)
	return claims, nil
}

// cacheClaims stores introspection claims using the organization's effective
// introspection TTL (platform policy or local fallback).
func (uc *Usecase) cacheClaims(ctx context.Context, token string, claims NormalizedClaims, now time.Time) {
	orgID := firstNonEmpty(claims.OrgID, claims.Org, claims.OrganizationID)
	policy := uc.effectivePolicy(ctx, orgID)
	uc.cache.setWithTTL(token, claims, now, policy.introspectionTTL)
}

func (uc *Usecase) enrichClaims(ctx context.Context, claims *NormalizedClaims, now time.Time) error {
	if claims.SessionID != "" && uc.sessions != nil {
		session, err := uc.sessions.GetSession(ctx, claims.SessionID)
		if err != nil {
			if errors.Is(err, ErrSessionNotFound) {
				claims.Active = false
				return nil
			}
			return err
		}
		if session == nil || !session.Active(now) {
			claims.Active = false
			return nil
		}
		if claims.UserID != "" && session.UserID != "" && session.UserID != claims.UserID {
			claims.Active = false
			return nil
		}
		_ = uc.sessions.TouchSession(ctx, session.ID, now)
	}
	if uc.users != nil && claims.UserID != "" {
		user, err := uc.users.FindByID(ctx, claims.UserID)
		if err == nil && user != nil {
			if !user.IsActive {
				claims.Active = false
				return nil
			}
			if claims.TokenVersion != user.TokenVersion {
				claims.Active = false
				return nil
			}
			if user.Email != "" {
				claims.Email = user.Email
			}
			if user.FullName != "" {
				claims.Name = user.FullName
			}
			if user.Tenant != "" {
				claims.Tenant = user.Tenant
			}
			if user.OrganizationID != "" {
				claims.Org = user.OrganizationID
				claims.OrgID = user.OrganizationID
				claims.OrganizationID = user.OrganizationID
			}
			if len(user.Roles) > 0 {
				roles := NormalizeRoles(user.Roles)
				claims.Roles = roles
				kept := ""
				if claims.Role != "" {
					for _, r := range roles {
						if r == claims.Role {
							kept = r
							break
						}
					}
				}
				if kept == "" && len(roles) > 0 {
					kept = roles[0]
				}
				claims.Role = kept
			}
			claims.Schools = nonNilStrings(NormalizeIDs(user.Schools))
			claims.AccessibleSchools = append([]string(nil), claims.Schools...)
			claims.Classes = nonNilStrings(NormalizeIDs(user.Classes))
		} else if err != nil && !errors.Is(err, ErrUserNotFound) {
			// Repository error: do not silently grant a token; surface as
			// unavailable rather than as invalid.
			return err
		}
	}
	claims.Roles = nonNilStrings(claims.Roles)
	claims.Schools = nonNilStrings(claims.Schools)
	claims.AccessibleSchools = nonNilStrings(claims.AccessibleSchools)
	claims.Classes = nonNilStrings(claims.Classes)
	if len(claims.Roles) == 0 && claims.Role != "" {
		claims.Roles = []string{claims.Role}
	}
	if claims.Role == "" && len(claims.Roles) > 0 {
		claims.Role = claims.Roles[0]
	}
	return nil
}

// Authenticate resolves a bearer token into the authenticated principal.
func (uc *Usecase) Authenticate(ctx context.Context, token string) (*Principal, NormalizedClaims, error) {
	claims, err := uc.Introspect(ctx, token)
	if err != nil {
		var appErr *apperr.Error
		if errors.As(err, &appErr) {
			return nil, claims, err
		}
		return nil, claims, err
	}
	if !claims.Active || claims.Sub == "" {
		return nil, claims, apperr.TokenInvalid()
	}
	principal := &Principal{
		UserID:         claims.Sub,
		OrganizationID: firstNonEmpty(claims.OrgID, claims.Org, claims.OrganizationID),
		Tenant:         claims.Tenant,
		Email:          claims.Email,
		Name:           claims.Name,
		Role:           claims.Role,
		Roles:          nonNilStrings(claims.Roles),
		Schools:        nonNilStrings(claims.Schools),
		Classes:        nonNilStrings(claims.Classes),
		SessionID:      claims.SessionID,
		Scope:          claims.Scope,
		Exp:            claims.Exp,
	}
	return principal, claims, nil
}

// Me returns the current identity profile, roles, permissions, and schools.
func (uc *Usecase) Me(ctx context.Context, token string) (*MeOutput, error) {
	principal, claims, err := uc.Authenticate(ctx, token)
	if err != nil {
		return nil, err
	}
	var user *User
	if uc.users != nil {
		user, err = uc.users.FindByID(ctx, principal.UserID)
		if err != nil && !errors.Is(err, ErrUserNotFound) {
			return nil, err
		}
	}
	if user == nil {
		user = &User{
			ID:             principal.UserID,
			OrganizationID: principal.OrganizationID,
			Tenant:         principal.Tenant,
			Email:          principal.Email,
			FullName:       principal.Name,
			Roles:          principal.Roles,
			Schools:        principal.Schools,
			Classes:        principal.Classes,
			IsActive:       true,
		}
	}
	roles := NormalizeRoles(user.Roles)
	role, ok := user.SelectRole(principal.Role)
	selected := principal.Role
	if ok && role != "" {
		selected = role
	} else if len(roles) > 0 {
		selected = roles[0]
	}
	if selected == "" && len(roles) > 0 {
		selected = roles[0]
	}
	schools := nonNilStrings(NormalizeIDs(user.Schools))
	if len(schools) == 0 && len(principal.Schools) > 0 {
		schools = nonNilStrings(NormalizeIDs(principal.Schools))
	}
	classes := nonNilStrings(NormalizeIDs(user.Classes))
	if len(classes) == 0 && len(principal.Classes) > 0 {
		classes = nonNilStrings(NormalizeIDs(principal.Classes))
	}
	out := &MeOutput{
		User:                *user,
		UserID:              user.ID,
		Name:                user.FullName,
		Org:                 user.OrganizationID,
		OrgID:               user.OrganizationID,
		Role:                selected,
		Permissions:         PermissionsForRoles(roles),
		Schools:             schools,
		AccessibleSchools:   append([]string(nil), schools...),
		AccessibleSchoolIDs: append([]string(nil), schools...),
		Classes:             classes,
	}
	out.User.Roles = roles
	out.User.Schools = schools
	out.User.Classes = classes
	if out.User.FullName == "" {
		out.User.FullName = claims.Name
		out.Name = claims.Name
	}
	return out, nil
}

// ChangePassword verifies the old password, stores a new hash, and revokes all
// other tracked sessions.
func (uc *Usecase) ChangePassword(ctx context.Context, token string, in ChangePasswordInput) error {
	principal, _, err := uc.Authenticate(ctx, token)
	if err != nil {
		return err
	}
	in.UserID = principal.UserID
	in.CurrentSessID = principal.SessionID
	if strings.TrimSpace(in.OldPassword) == "" || strings.TrimSpace(in.NewPassword) == "" {
		return apperr.Validation("password lama dan password baru wajib diisi")
	}
	user, err := uc.users.FindByID(ctx, in.UserID)
	if err != nil {
		if errors.Is(err, ErrUserNotFound) {
			return apperr.NotFound("pengguna tidak ditemukan")
		}
		return err
	}
	if user == nil {
		return apperr.NotFound("pengguna tidak ditemukan")
	}
	ok, err := password.Compare(in.OldPassword, user.PasswordHash)
	if err != nil || !ok {
		uc.writeAudit(ctx, AuditEvent{
			Action: "password.change.failed", ActorUserID: user.ID, TargetUserID: user.ID,
			OrganizationID: user.OrganizationID, Tenant: user.Tenant, IP: in.IP, UserAgent: in.UserAgent,
			Meta: map[string]any{"reason": "bad_credentials"},
		})
		return apperr.New(401, "BAD_CREDENTIALS", "password lama salah")
	}
	orgID := firstNonEmpty(user.OrganizationID, principal.OrganizationID)
	policy := uc.effectivePolicy(ctx, orgID)
	if err := validatePasswordValue(in.NewPassword, policy.passwordPolicy, user.PasswordHash, user.Email, principal.Email); err != nil {
		return err
	}
	hash, err := password.Hash(in.NewPassword, password.DefaultParams)
	if err != nil {
		return fmt.Errorf("hash new password: %w", err)
	}
	now := uc.now().UTC()
	if err := uc.users.UpdatePassword(ctx, user.ID, hash, now); err != nil {
		return err
	}
	if uc.sessions != nil || uc.hydra != nil {
		_, _ = uc.sessionSvc.RevokeAll(ctx, user.ID, in.CurrentSessID, now)
	}
	uc.purgeCacheUser(user.ID, in.CurrentSessID)
	uc.writeAudit(ctx, AuditEvent{
		Action: "password.change", ActorUserID: user.ID, TargetUserID: user.ID,
		OrganizationID: user.OrganizationID, Tenant: user.Tenant, IP: in.IP, UserAgent: in.UserAgent,
		Meta: map[string]any{"sessions_revoked": "others"},
	})
	uc.notifySecurity(ctx, user, NotificationPasswordChanged, "", in.IP, "")
	return nil
}

// ListSessions returns active sessions for the authenticated caller.
func (uc *Usecase) ListSessions(ctx context.Context, token string) ([]Session, error) {
	principal, _, err := uc.Authenticate(ctx, token)
	if err != nil {
		return nil, err
	}
	return uc.sessionSvc.List(ctx, principal.UserID, principal.SessionID, uc.now().UTC())
}

// RevokeSession revokes one session belonging to the authenticated caller.
func (uc *Usecase) RevokeSession(ctx context.Context, token, sessionID string) (bool, error) {
	principal, _, err := uc.Authenticate(ctx, token)
	if err != nil {
		return false, err
	}
	sessionID = strings.TrimSpace(sessionID)
	if sessionID == "" {
		return false, apperr.Validation("session id wajib diisi")
	}
	if uc.sessionSvc == nil {
		return false, apperr.NotFound("sesi tidak ditemukan")
	}
	now := uc.now().UTC()
	revoked, err := uc.sessionSvc.RevokeOne(ctx, principal.UserID, sessionID, now)
	if err != nil {
		if errors.Is(err, ErrSessionNotFound) {
			return false, apperr.NotFound("sesi tidak ditemukan")
		}
		return false, err
	}
	if !revoked {
		return false, apperr.NotFound("sesi tidak ditemukan")
	}
	uc.writeAudit(ctx, AuditEvent{
		Action: "session.revoke", ActorUserID: principal.UserID, TargetUserID: principal.UserID,
		OrganizationID: principal.OrganizationID, Tenant: principal.Tenant,
		After: map[string]any{"session_id": sessionID, "current": sessionID == principal.SessionID},
	})
	return true, nil
}

// RevokeAllSessions revokes all sessions for the authenticated caller. When
// keepCurrent is true, the current session remains active.
func (uc *Usecase) RevokeAllSessions(ctx context.Context, token string, keepCurrent bool) (int, error) {
	principal, _, err := uc.Authenticate(ctx, token)
	if err != nil {
		return 0, err
	}
	now := uc.now().UTC()
	keep := ""
	if keepCurrent {
		keep = principal.SessionID
	}
	count := 0
	if uc.sessionSvc != nil {
		n, err := uc.sessionSvc.RevokeAll(ctx, principal.UserID, keep, now)
		if err != nil {
			return n, err
		}
		count = n
	}
	uc.writeAudit(ctx, AuditEvent{
		Action: "session.revoke_all", ActorUserID: principal.UserID, TargetUserID: principal.UserID,
		OrganizationID: principal.OrganizationID, Tenant: principal.Tenant,
		After: map[string]any{"revoked": count, "keep_current": keepCurrent},
	})
	return count, nil
}

// CreateInvitation creates an invitation and optionally sends its email.
func (uc *Usecase) CreateInvitation(ctx context.Context, token string, in CreateInvitationInput) (*Invitation, error) {
	principal, _, err := uc.Authenticate(ctx, token)
	if err != nil {
		return nil, err
	}
	if !HasPermission(principal.Roles, "user.create") {
		return nil, apperr.PermissionDenied("anda tidak memiliki izin mengundang pengguna")
	}
	if uc.invitations == nil {
		return nil, apperr.New(503, "INVITATIONS_UNAVAILABLE", "layanan undangan belum dikonfigurasi")
	}
	email := NormalizeEmail(in.Email)
	if !plausibleEmail(email) {
		return nil, apperr.Validation("format email tidak valid")
	}
	fullName := strings.TrimSpace(in.FullName)
	if fullName == "" {
		return nil, apperr.Validation("nama lengkap wajib diisi")
	}
	role := strings.ToLower(strings.TrimSpace(in.Role))
	if !IsSupportedRole(role) {
		return nil, apperr.Validation("role tidak dikenal")
	}
	schoolID := strings.TrimSpace(in.SchoolID)
	if IsOrgLevelRole(role) {
		if schoolID != "" {
			return nil, apperr.Validation("role org-level tidak boleh terikat sekolah")
		}
	} else {
		if schoolID == "" {
			return nil, apperr.Validation("school_id wajib untuk role school-level")
		}
		if len(principal.Schools) > 0 && !containsString(principal.Schools, schoolID) {
			return nil, apperr.PermissionDenied("sekolah di luar scope")
		}
	}
	if existing, err := uc.users.FindByEmail(ctx, principal.Tenant, email); err != nil {
		if !errors.Is(err, ErrUserNotFound) {
			return nil, err
		}
	} else if existing != nil {
		return nil, apperr.Conflict("email sudah terdaftar")
	}
	if pending, err := uc.invitations.ListInvitations(ctx, principal.OrganizationID, "pending"); err == nil {
		for _, item := range pending {
			if strings.EqualFold(item.Email, email) {
				return nil, apperr.Conflict("undangan pending untuk email ini sudah ada")
			}
		}
	}
	rawToken, err := uc.newToken()
	if err != nil {
		return nil, fmt.Errorf("generate invitation token: %w", err)
	}
	now := uc.now().UTC()
	inv := &Invitation{
		ID:             newUUID(),
		OrganizationID: principal.OrganizationID,
		Tenant:         principal.Tenant,
		SchoolID:       schoolID,
		FullName:       fullName,
		Email:          email,
		Phone:          strings.TrimSpace(in.Phone),
		Role:           role,
		TokenHash:      hashResetToken(rawToken),
		Token:          rawToken,
		Status:         "pending",
		ExpiresAt:      now.Add(uc.effectivePolicy(ctx, principal.OrganizationID).invitationTTL),
		InvitedBy:      principal.UserID,
		CreatedAt:      now,
	}
	if err := uc.invitations.CreateInvitation(ctx, inv); err != nil {
		if errors.Is(err, ErrEmailTaken) {
			return nil, apperr.Conflict("email sudah terdaftar")
		}
		return nil, err
	}
	uc.sendInvitationEmail(ctx, inv, rawToken)
	uc.writeAudit(ctx, AuditEvent{
		Action: "invitation.create", ActorUserID: principal.UserID, TargetUserID: "",
		OrganizationID: principal.OrganizationID, Tenant: principal.Tenant, SchoolID: schoolID,
		After: map[string]any{"invitation_id": inv.ID, "email": inv.Email, "role": inv.Role},
		Meta:  map[string]any{"ip": in.IP, "user_agent": in.UserAgent},
	})
	return inv, nil
}

// ListInvitations lists invitations for the caller's organization.
func (uc *Usecase) ListInvitations(ctx context.Context, token, status string) ([]Invitation, error) {
	principal, _, err := uc.Authenticate(ctx, token)
	if err != nil {
		return nil, err
	}
	if !HasPermission(principal.Roles, "user.read") && !HasPermission(principal.Roles, "user.create") {
		return nil, apperr.PermissionDenied("anda tidak memiliki izin melihat undangan")
	}
	if uc.invitations == nil {
		return []Invitation{}, nil
	}
	items, err := uc.invitations.ListInvitations(ctx, principal.OrganizationID, strings.TrimSpace(status))
	if err != nil {
		return nil, err
	}
	if items == nil {
		items = []Invitation{}
	}
	for i := range items {
		items[i].TokenHash = ""
	}
	return items, nil
}

// ResendInvitation rotates the token and re-sends an invitation email.
func (uc *Usecase) ResendInvitation(ctx context.Context, token, invitationID string) (*Invitation, error) {
	principal, _, err := uc.Authenticate(ctx, token)
	if err != nil {
		return nil, err
	}
	if !HasPermission(principal.Roles, "user.create") {
		return nil, apperr.PermissionDenied("anda tidak memiliki izin mengirim ulang undangan")
	}
	if uc.invitations == nil {
		return nil, apperr.NotFound("undangan tidak ditemukan")
	}
	inv, err := uc.invitations.FindInvitationByID(ctx, strings.TrimSpace(invitationID))
	if err != nil {
		if errors.Is(err, ErrInvitationNotFound) {
			return nil, apperr.NotFound("undangan tidak ditemukan")
		}
		return nil, err
	}
	if inv == nil || inv.OrganizationID != principal.OrganizationID {
		return nil, apperr.NotFound("undangan tidak ditemukan")
	}
	if inv.Status != "pending" {
		return nil, apperr.Conflict("undangan sudah dipakai/dibatalkan")
	}
	rawToken, err := uc.newToken()
	if err != nil {
		return nil, fmt.Errorf("generate invitation token: %w", err)
	}
	now := uc.now().UTC()
	expires := now.Add(uc.effectivePolicy(ctx, inv.OrganizationID).invitationTTL)
	if err := uc.invitations.UpdateInvitationToken(ctx, inv.ID, hashResetToken(rawToken), expires, now); err != nil {
		return nil, err
	}
	inv.TokenHash = hashResetToken(rawToken)
	inv.Token = rawToken
	inv.ExpiresAt = expires
	inv.Status = "pending"
	uc.sendInvitationEmail(ctx, inv, rawToken)
	uc.writeAudit(ctx, AuditEvent{
		Action: "invitation.resend", ActorUserID: principal.UserID,
		OrganizationID: principal.OrganizationID, Tenant: principal.Tenant, SchoolID: inv.SchoolID,
		After: map[string]any{"invitation_id": inv.ID},
	})
	return inv, nil
}

// CancelInvitation cancels a pending invitation.
func (uc *Usecase) CancelInvitation(ctx context.Context, token, invitationID string) error {
	principal, _, err := uc.Authenticate(ctx, token)
	if err != nil {
		return err
	}
	if !HasPermission(principal.Roles, "user.create") {
		return apperr.PermissionDenied("anda tidak memiliki izin membatalkan undangan")
	}
	if uc.invitations == nil {
		return apperr.NotFound("undangan tidak ditemukan")
	}
	inv, err := uc.invitations.FindInvitationByID(ctx, strings.TrimSpace(invitationID))
	if err != nil {
		if errors.Is(err, ErrInvitationNotFound) {
			return apperr.NotFound("undangan tidak ditemukan")
		}
		return err
	}
	if inv == nil || inv.OrganizationID != principal.OrganizationID {
		return apperr.NotFound("undangan tidak ditemukan")
	}
	if inv.Status == "used" {
		return apperr.Conflict("undangan sudah dipakai")
	}
	if err := uc.invitations.CancelInvitation(ctx, inv.ID, uc.now().UTC()); err != nil {
		return err
	}
	uc.writeAudit(ctx, AuditEvent{
		Action: "invitation.cancel", ActorUserID: principal.UserID,
		OrganizationID: principal.OrganizationID, Tenant: principal.Tenant, SchoolID: inv.SchoolID,
		After: map[string]any{"invitation_id": inv.ID},
	})
	return nil
}

// AcceptInvitation creates/activates a user from an invitation token.
func (uc *Usecase) AcceptInvitation(ctx context.Context, in AcceptInvitationInput) (*User, *Invitation, error) {
	rawToken := strings.TrimSpace(in.Token)
	if rawToken == "" {
		return nil, nil, apperr.Validation("token undangan wajib diisi")
	}
	if uc.invitations == nil || uc.users == nil {
		return nil, nil, apperr.NotFound("undangan tidak ditemukan")
	}
	tokenHash := hashResetToken(rawToken)
	now := uc.now().UTC()
	inv, err := uc.invitations.FindInvitationByTokenHash(ctx, tokenHash)
	if err != nil {
		if errors.Is(err, ErrInvitationNotFound) {
			return nil, nil, apperr.InvalidInvitation("undangan tidak valid")
		}
		return nil, nil, err
	}
	if inv == nil {
		return nil, nil, apperr.InvalidInvitation("undangan tidak valid")
	}
	if inv.Status != "pending" {
		return nil, nil, apperr.Conflict("undangan sudah dipakai/dibatalkan")
	}
	if !inv.ExpiresAt.After(now) {
		return nil, nil, apperr.InvalidInvitation("undangan kedaluwarsa")
	}
	email := NormalizeEmail(firstNonEmpty(in.Email, inv.Email))
	if !plausibleEmail(email) {
		return nil, nil, apperr.Validation("format email tidak valid")
	}
	if err := uc.validatePasswordForOrg(ctx, inv.OrganizationID, in.Password, "", email, inv.Email); err != nil {
		return nil, nil, err
	}
	fullName := strings.TrimSpace(firstNonEmpty(in.FullName, inv.FullName))
	if fullName == "" {
		fullName = "Pengguna"
	}
	phone := strings.TrimSpace(firstNonEmpty(in.Phone, inv.Phone))
	hash, err := password.Hash(in.Password, password.DefaultParams)
	if err != nil {
		return nil, nil, fmt.Errorf("hash password: %w", err)
	}
	schools := []string{}
	if inv.SchoolID != "" {
		schools = []string{inv.SchoolID}
	}
	user := &User{
		ID:             newUUID(),
		OrganizationID: inv.OrganizationID,
		Tenant:         inv.Tenant,
		Email:          email,
		FullName:       fullName,
		Phone:          phone,
		PasswordHash:   hash,
		Roles:          []string{inv.Role},
		Schools:        schools,
		Classes:        []string{},
		IsActive:       true,
		CreatedAt:      now,
		UpdatedAt:      now,
	}
	created, accepted, err := uc.invitations.AcceptInvitation(ctx, tokenHash, now, user, hash)
	if err != nil {
		return nil, nil, mapInvitationError(err)
	}
	uc.purgeCacheUser(created.ID, "")
	uc.writeAudit(ctx, AuditEvent{
		Action: "invitation.accept", ActorUserID: created.ID, TargetUserID: created.ID,
		OrganizationID: created.OrganizationID, Tenant: created.Tenant, SchoolID: accepted.SchoolID,
		After: map[string]any{"invitation_id": accepted.ID, "role": accepted.Role, "email": created.Email},
		Meta:  map[string]any{"ip": in.IP, "user_agent": in.UserAgent},
	})
	return created, accepted, nil
}

// IssueActivationCode creates a student/guardian activation code.
func (uc *Usecase) IssueActivationCode(ctx context.Context, token string, in IssueActivationInput) (*ActivationCode, error) {
	principal, _, err := uc.Authenticate(ctx, token)
	if err != nil {
		return nil, err
	}
	if !HasPermission(principal.Roles, "user.create") {
		return nil, apperr.PermissionDenied("anda tidak memiliki izin membuat kode aktivasi")
	}
	if uc.activations == nil {
		return nil, apperr.New(503, "ACTIVATION_UNAVAILABLE", "layanan aktivasi belum dikonfigurasi")
	}
	role := strings.ToLower(strings.TrimSpace(in.Role))
	if role != "student" && role != "parent" {
		return nil, apperr.Validation("role aktivasi harus student atau parent")
	}
	schoolID := strings.TrimSpace(in.SchoolID)
	if schoolID == "" {
		return nil, apperr.Validation("school_id wajib diisi")
	}
	if len(principal.Schools) > 0 && !containsString(principal.Schools, schoolID) {
		return nil, apperr.PermissionDenied("sekolah di luar scope")
	}
	codeValue, err := generateActivationCode()
	if err != nil {
		return nil, fmt.Errorf("generate activation code: %w", err)
	}
	now := uc.now().UTC()
	ttl := in.ExpiresIn
	if ttl <= 0 {
		ttl = uc.effectivePolicy(ctx, principal.OrganizationID).activationTTL
	}
	expires := now.Add(ttl)
	code := &ActivationCode{
		ID:             newUUID(),
		OrganizationID: principal.OrganizationID,
		Tenant:         principal.Tenant,
		SchoolID:       schoolID,
		Code:           codeValue,
		Role:           role,
		TargetID:       strings.TrimSpace(in.TargetID),
		FullName:       strings.TrimSpace(in.FullName),
		Email:          NormalizeEmail(in.Email),
		Status:         "unused",
		ExpiresAt:      &expires,
		CreatedAt:      now,
	}
	if code.Email != "" && !plausibleEmail(code.Email) {
		return nil, apperr.Validation("format email tidak valid")
	}
	if err := uc.activations.IssueActivationCode(ctx, code); err != nil {
		if errors.Is(err, ErrEmailTaken) {
			return nil, apperr.Conflict("email sudah terdaftar")
		}
		return nil, err
	}
	uc.writeAudit(ctx, AuditEvent{
		Action: "activation.issue", ActorUserID: principal.UserID,
		OrganizationID: principal.OrganizationID, Tenant: principal.Tenant, SchoolID: schoolID,
		After: map[string]any{"code": code.Code, "role": role, "target_id": code.TargetID},
		Meta:  map[string]any{"ip": in.IP, "user_agent": in.UserAgent},
	})
	return code, nil
}

// AcceptActivation consumes a student/guardian activation code.
func (uc *Usecase) AcceptActivation(ctx context.Context, in AcceptActivationInput) (*User, *ActivationCode, error) {
	codeValue := strings.ToUpper(strings.TrimSpace(in.Code))
	if codeValue == "" {
		return nil, nil, apperr.Validation("kode aktivasi wajib diisi")
	}
	if uc.activations == nil {
		return nil, nil, apperr.InvalidActivation("kode aktivasi tidak valid")
	}
	now := uc.now().UTC()
	code, err := uc.activations.FindActivationCode(ctx, codeValue)
	if err != nil {
		if errors.Is(err, ErrActivationInvalid) {
			return nil, nil, apperr.InvalidActivation("kode aktivasi tidak valid")
		}
		return nil, nil, err
	}
	if code == nil {
		return nil, nil, apperr.InvalidActivation("kode aktivasi tidak valid")
	}
	if code.Status != "unused" {
		return nil, nil, apperr.Conflict("kode aktivasi sudah digunakan")
	}
	if code.ExpiresAt != nil && !code.ExpiresAt.After(now) {
		return nil, nil, apperr.InvalidActivation("kode aktivasi kedaluwarsa")
	}
	// The activation code carries its own tenant (server-issued). A tenant
	// resolved from Host/X-Forwarded-Host/body must match it exactly.
	resolvedTenant, err := ResolveTenant(in.Host, in.ForwardedHost, in.Tenant, false)
	if err != nil {
		return nil, nil, err
	}
	codeTenant := NormalizeTenant(code.Tenant)
	if resolvedTenant != "" && codeTenant != "" && resolvedTenant != codeTenant {
		return nil, nil, apperr.Validation("tenant tidak cocok dengan kode aktivasi")
	}
	tenant := firstNonEmpty(resolvedTenant, codeTenant)
	if tenant == "" {
		return nil, nil, apperr.Validation("tenant wajib diisi")
	}
	email := NormalizeEmail(firstNonEmpty(in.Email, code.Email))
	if email == "" {
		email = fmt.Sprintf("%s-%s@%s.edulink.local", code.Role, strings.ToLower(code.Code), tenant)
	}
	if !plausibleEmail(email) {
		return nil, nil, apperr.Validation("format email tidak valid")
	}
	if err := uc.validatePasswordForOrg(ctx, code.OrganizationID, in.Password, "", email, code.Email); err != nil {
		return nil, nil, err
	}
	fullName := strings.TrimSpace(firstNonEmpty(in.FullName, code.FullName))
	if fullName == "" {
		fullName = "Pengguna"
	}
	hash, err := password.Hash(in.Password, password.DefaultParams)
	if err != nil {
		return nil, nil, fmt.Errorf("hash password: %w", err)
	}
	schools := []string{}
	if code.SchoolID != "" {
		schools = []string{code.SchoolID}
	}
	user := &User{
		ID:             newUUID(),
		OrganizationID: code.OrganizationID,
		Tenant:         tenant,
		Email:          email,
		FullName:       fullName,
		PasswordHash:   hash,
		Roles:          []string{code.Role},
		Schools:        schools,
		Classes:        []string{},
		IsActive:       true,
		CreatedAt:      now,
		UpdatedAt:      now,
	}
	created, consumed, err := uc.activations.ConsumeActivationCode(ctx, codeValue, now, user, hash)
	if err != nil {
		return nil, nil, mapActivationError(err)
	}
	uc.purgeCacheUser(created.ID, "")
	uc.writeAudit(ctx, AuditEvent{
		Action: "activation.accept", ActorUserID: created.ID, TargetUserID: created.ID,
		OrganizationID: created.OrganizationID, Tenant: created.Tenant, SchoolID: consumed.SchoolID,
		After: map[string]any{"role": consumed.Role, "email": created.Email, "code": consumed.Code},
		Meta:  map[string]any{"ip": in.IP, "user_agent": in.UserAgent},
	})
	return created, consumed, nil
}

// UpdateUser applies admin identity updates.
func (uc *Usecase) UpdateUser(ctx context.Context, token, userID string, in AdminUpdateUserInput) (*User, error) {
	principal, _, err := uc.Authenticate(ctx, token)
	if err != nil {
		return nil, err
	}
	if !HasPermission(principal.Roles, "user.update") {
		return nil, apperr.PermissionDenied("anda tidak memiliki izin mengubah pengguna")
	}
	if strings.TrimSpace(userID) == "" {
		return nil, apperr.Validation("user id wajib diisi")
	}
	user, err := uc.findManagedUser(ctx, principal, userID)
	if err != nil {
		return nil, err
	}
	before := snapshotUser(user)
	rolesBefore := append([]string(nil), user.Roles...)
	schoolsBefore := append([]string(nil), user.Schools...)
	classesBefore := append([]string(nil), user.Classes...)
	if in.Email != nil {
		email := NormalizeEmail(*in.Email)
		if !plausibleEmail(email) {
			return nil, apperr.Validation("format email tidak valid")
		}
		if email != user.Email {
			existing, err := uc.users.FindByEmail(ctx, user.Tenant, email)
			if err != nil && !errors.Is(err, ErrUserNotFound) {
				return nil, err
			}
			if existing != nil && existing.ID != user.ID {
				return nil, apperr.Conflict("email sudah terdaftar")
			}
			user.Email = email
		}
	}
	if in.FullName != nil {
		name := strings.TrimSpace(*in.FullName)
		if name == "" {
			return nil, apperr.Validation("nama lengkap wajib diisi")
		}
		user.FullName = name
	}
	if in.Phone != nil {
		user.Phone = strings.TrimSpace(*in.Phone)
	}
	if in.PhotoURL != nil {
		user.PhotoURL = strings.TrimSpace(*in.PhotoURL)
	}
	if in.Roles != nil {
		roles := NormalizeRoles(*in.Roles)
		if len(roles) == 0 {
			return nil, apperr.Validation("roles tidak boleh kosong")
		}
		for _, role := range roles {
			if !IsSupportedRole(role) {
				return nil, apperr.Validation("role tidak dikenal: " + role)
			}
		}
		user.Roles = roles
	}
	if in.Schools != nil {
		user.Schools = nonNilStrings(NormalizeIDs(*in.Schools))
	}
	if in.Classes != nil {
		user.Classes = nonNilStrings(NormalizeIDs(*in.Classes))
	}
	now := uc.now().UTC()
	user.UpdatedAt = now
	if in.IsActive != nil {
		user.IsActive = *in.IsActive
	}
	if err := uc.users.UpdateUser(ctx, user); err != nil {
		if errors.Is(err, ErrEmailTaken) {
			return nil, apperr.Conflict("email sudah terdaftar")
		}
		if errors.Is(err, ErrUserNotFound) {
			return nil, apperr.NotFound("pengguna tidak ditemukan")
		}
		return nil, err
	}
	scopeChanged := !sameStrings(rolesBefore, user.Roles) || !sameStrings(schoolsBefore, user.Schools) || !sameStrings(classesBefore, user.Classes)
	if in.IsActive != nil && !*in.IsActive {
		_ = uc.revokeUserCompletely(ctx, user.ID, now)
	} else if in.IsActive != nil && *in.IsActive {
		_ = uc.users.ResetLoginState(ctx, user.ID, now)
	}
	if scopeChanged {
		// Role/scope changes invalidate every previously issued token.
		_ = uc.revokeUserCompletely(ctx, user.ID, now)
	}
	uc.purgeCacheUser(user.ID, "")
	uc.writeAudit(ctx, AuditEvent{
		Action: "user.update", ActorUserID: principal.UserID, TargetUserID: user.ID,
		OrganizationID: user.OrganizationID, Tenant: user.Tenant, IP: in.IP, UserAgent: in.UserAgent,
		Before: before, After: snapshotUser(user),
	})
	return user, nil
}

// RequestPasswordReset issues a single-use reset token for an admin-managed user.
func (uc *Usecase) RequestPasswordReset(ctx context.Context, token, userID string, ip string) (string, error) {
	principal, _, err := uc.Authenticate(ctx, token)
	if err != nil {
		return "", err
	}
	if !HasPermission(principal.Roles, "user.reset_password") {
		return "", apperr.PermissionDenied("anda tidak memiliki izin reset password pengguna")
	}
	if uc.resets == nil {
		return "", apperr.PasswordResetUnavailable("layanan reset password belum dikonfigurasi")
	}
	user, err := uc.findManagedUser(ctx, principal, userID)
	if err != nil {
		return "", err
	}
	if !user.IsActive {
		return "", apperr.NotFound("pengguna tidak ditemukan/nonaktif")
	}
	rawToken, err := uc.newToken()
	if err != nil {
		return "", fmt.Errorf("generate password reset token: %w", err)
	}
	now := uc.now().UTC()
	ttl := uc.effectivePolicy(ctx, user.OrganizationID).resetTTL
	issued, err := uc.resets.IssueResetToken(ctx, user.ID, hashResetToken(rawToken), now, now.Add(ttl), 0)
	if err != nil {
		return "", err
	}
	if !issued {
		return "", apperr.Conflict("reset password sedang dalam proses")
	}
	if uc.mailer != nil {
		if resetURL, err := buildResetURLForTenant(uc.resetPolicy.ResetURLTemplate, uc.resetPolicy.ResetURL, user.Tenant, rawToken); err == nil {
			expiresMinutes := int(ttl / time.Minute)
			if expiresMinutes < 1 {
				expiresMinutes = 1
			}
			_ = uc.mailer.SendPasswordReset(ctx, PasswordResetEmail{
				ToEmail: user.Email, ToName: user.FullName, Tenant: user.Tenant,
				ResetURL: resetURL, LoginURL: deriveLoginURL(resetURL), ExpiresMinutes: expiresMinutes,
			})
		}
	}
	uc.writeAudit(ctx, AuditEvent{
		Action: "password.reset.requested", ActorUserID: principal.UserID, TargetUserID: user.ID,
		OrganizationID: user.OrganizationID, Tenant: user.Tenant, IP: ip,
	})
	return rawToken, nil
}

// DeactivateUser disables a user and revokes all sessions/tokens.
func (uc *Usecase) DeactivateUser(ctx context.Context, token, userID string, ip, userAgent string) error {
	principal, _, err := uc.Authenticate(ctx, token)
	if err != nil {
		return err
	}
	if !HasPermission(principal.Roles, "user.delete") {
		return apperr.PermissionDenied("anda tidak memiliki izin menonaktifkan pengguna")
	}
	if userID == principal.UserID {
		return apperr.Validation("tidak bisa menonaktifkan diri sendiri")
	}
	user, err := uc.findManagedUser(ctx, principal, userID)
	if err != nil {
		return err
	}
	now := uc.now().UTC()
	if err := uc.users.SetActive(ctx, user.ID, false, now); err != nil {
		if errors.Is(err, ErrUserNotFound) {
			return apperr.NotFound("pengguna tidak ditemukan")
		}
		return err
	}
	_ = uc.revokeUserCompletely(ctx, user.ID, now)
	uc.writeAudit(ctx, AuditEvent{
		Action: "user.deactivate", ActorUserID: principal.UserID, TargetUserID: user.ID,
		OrganizationID: user.OrganizationID, Tenant: user.Tenant, IP: ip, UserAgent: userAgent,
		After: map[string]any{"is_active": false},
	})
	return nil
}

// ReactivateUser re-enables a user and clears lockout state.
func (uc *Usecase) ReactivateUser(ctx context.Context, token, userID string, ip, userAgent string) (*User, error) {
	principal, _, err := uc.Authenticate(ctx, token)
	if err != nil {
		return nil, err
	}
	if !HasPermission(principal.Roles, "user.update") {
		return nil, apperr.PermissionDenied("anda tidak memiliki izin mengaktifkan pengguna")
	}
	user, err := uc.findManagedUser(ctx, principal, userID)
	if err != nil {
		return nil, err
	}
	now := uc.now().UTC()
	if err := uc.users.SetActive(ctx, user.ID, true, now); err != nil {
		if errors.Is(err, ErrUserNotFound) {
			return nil, apperr.NotFound("pengguna tidak ditemukan")
		}
		return nil, err
	}
	_ = uc.users.ResetLoginState(ctx, user.ID, now)
	user.IsActive = true
	user.LockedUntil = nil
	user.FailedAttempts = 0
	uc.writeAudit(ctx, AuditEvent{
		Action: "user.reactivate", ActorUserID: principal.UserID, TargetUserID: user.ID,
		OrganizationID: user.OrganizationID, Tenant: user.Tenant, IP: ip, UserAgent: userAgent,
		After: map[string]any{"is_active": true},
	})
	return user, nil
}

// ImportUsers creates auth identities in bulk, reporting per-row outcomes.
func (uc *Usecase) ImportUsers(ctx context.Context, token string, rows []ImportUserInput, ip, userAgent string) (*ImportUsersOutput, error) {
	principal, _, err := uc.Authenticate(ctx, token)
	if err != nil {
		return nil, err
	}
	if !HasPermission(principal.Roles, "user.create") {
		return nil, apperr.PermissionDenied("anda tidak memiliki izin mengimpor pengguna")
	}
	out := &ImportUsersOutput{Rows: make([]ImportRowResult, 0, len(rows))}
	now := uc.now().UTC()
	policy := uc.effectivePolicy(ctx, principal.OrganizationID)
	for _, row := range rows {
		result := ImportRowResult{Email: NormalizeEmail(row.Email)}
		email := NormalizeEmail(row.Email)
		if !plausibleEmail(email) {
			result.Status = "error"
			result.Error = "format email tidak valid"
			out.Failed++
			out.Rows = append(out.Rows, result)
			continue
		}
		fullName := strings.TrimSpace(row.FullName)
		if fullName == "" {
			result.Status = "error"
			result.Error = "nama lengkap wajib diisi"
			out.Failed++
			out.Rows = append(out.Rows, result)
			continue
		}
		roles := NormalizeRoles(row.Roles)
		if len(roles) == 0 && strings.TrimSpace(row.Role) != "" {
			roles = NormalizeRoles([]string{row.Role})
		}
		if len(roles) == 0 {
			result.Status = "error"
			result.Error = "role wajib diisi"
			out.Failed++
			out.Rows = append(out.Rows, result)
			continue
		}
		invalidRole := ""
		for _, role := range roles {
			if !IsSupportedRole(role) {
				invalidRole = role
				break
			}
		}
		if invalidRole != "" {
			result.Status = "error"
			result.Error = "role tidak dikenal: " + invalidRole
			out.Failed++
			out.Rows = append(out.Rows, result)
			continue
		}
		schools := NormalizeIDs(row.Schools)
		if strings.TrimSpace(row.SchoolID) != "" {
			schools = append([]string{strings.TrimSpace(row.SchoolID)}, schools...)
			schools = NormalizeIDs(schools)
		}
		if existing, err := uc.users.FindByEmail(ctx, principal.Tenant, email); err == nil && existing != nil {
			result.Status = "skipped"
			result.Error = "email sudah terdaftar"
			out.Failed++
			out.Rows = append(out.Rows, result)
			continue
		} else if err != nil && !errors.Is(err, ErrUserNotFound) {
			result.Status = "error"
			result.Error = "gagal memeriksa email"
			out.Failed++
			out.Rows = append(out.Rows, result)
			continue
		}
		rawPassword := row.Password
		if strings.TrimSpace(rawPassword) == "" {
			generated, err := uc.newToken()
			if err != nil {
				result.Status = "error"
				result.Error = "gagal membuat password sementara"
				out.Failed++
				out.Rows = append(out.Rows, result)
				continue
			}
			rawPassword = generated
		} else if err := validatePasswordValue(rawPassword, policy.passwordPolicy, "", email); err != nil {
			result.Status = "error"
			result.Error = err.Error()
			var appErr *apperr.Error
			if errors.As(err, &appErr) {
				result.Error = appErr.Message
			}
			out.Failed++
			out.Rows = append(out.Rows, result)
			continue
		}
		hash, err := password.Hash(rawPassword, password.DefaultParams)
		if err != nil {
			result.Status = "error"
			result.Error = "gagal memproses password"
			out.Failed++
			out.Rows = append(out.Rows, result)
			continue
		}
		active := true
		if row.IsActive != nil {
			active = *row.IsActive
		}
		user := &User{
			ID:             newUUID(),
			OrganizationID: principal.OrganizationID,
			Tenant:         principal.Tenant,
			Email:          email,
			FullName:       fullName,
			Phone:          strings.TrimSpace(row.Phone),
			PasswordHash:   hash,
			Roles:          roles,
			Schools:        nonNilStrings(schools),
			Classes:        nonNilStrings(NormalizeIDs(row.Classes)),
			IsActive:       active,
			CreatedAt:      now,
			UpdatedAt:      now,
		}
		if err := uc.users.CreateUser(ctx, user); err != nil {
			if errors.Is(err, ErrEmailTaken) {
				result.Status = "skipped"
				result.Error = "email sudah terdaftar"
			} else {
				result.Status = "error"
				result.Error = "gagal membuat pengguna"
			}
			out.Failed++
			out.Rows = append(out.Rows, result)
			continue
		}
		result.Status = "created"
		result.UserID = user.ID
		out.Created++
		out.Rows = append(out.Rows, result)
	}
	uc.writeAudit(ctx, AuditEvent{
		Action: "user.import", ActorUserID: principal.UserID,
		OrganizationID: principal.OrganizationID, Tenant: principal.Tenant,
		After: map[string]any{"created": out.Created, "failed": out.Failed, "total": len(rows)},
		Meta:  map[string]any{"ip": ip, "user_agent": userAgent},
	})
	return out, nil
}

// ListUsers lists identities in the caller's tenant.
func (uc *Usecase) ListUsers(ctx context.Context, token, search string, limit, offset int) ([]User, error) {
	principal, _, err := uc.Authenticate(ctx, token)
	if err != nil {
		return nil, err
	}
	if !HasPermission(principal.Roles, "user.read") {
		return nil, apperr.PermissionDenied("anda tidak memiliki izin melihat pengguna")
	}
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	if offset < 0 {
		offset = 0
	}
	users, err := uc.users.ListUsers(ctx, principal.Tenant, strings.TrimSpace(search), limit, offset)
	if err != nil {
		return nil, err
	}
	if users == nil {
		users = []User{}
	}
	for i := range users {
		users[i].PasswordHash = ""
	}
	return users, nil
}

// SyncRoles applies role/school/class updates from the access service or the
// backfill pipeline's internal contract.
func (uc *Usecase) SyncRoles(ctx context.Context, in RoleSyncInput) (*User, error) {
	userID := strings.TrimSpace(in.UserID)
	if userID == "" {
		return nil, apperr.Validation("user_id wajib diisi")
	}
	now := uc.now().UTC()
	user, err := uc.users.FindByID(ctx, userID)
	if err != nil && !errors.Is(err, ErrUserNotFound) {
		return nil, err
	}
	if user == nil {
		email := NormalizeEmail(in.Email)
		tenant := strings.ToLower(strings.TrimSpace(in.Tenant))
		if email == "" || tenant == "" || strings.TrimSpace(in.FullName) == "" || strings.TrimSpace(in.OrganizationID) == "" {
			return nil, apperr.NotFound("pengguna tidak ditemukan")
		}
		roles := []string{}
		if in.Roles != nil {
			roles = NormalizeRoles(*in.Roles)
		}
		schools := []string{}
		if in.Schools != nil {
			schools = NormalizeIDs(*in.Schools)
		}
		classes := []string{}
		if in.Classes != nil {
			classes = NormalizeIDs(*in.Classes)
		}
		user = &User{
			ID:             userID,
			OrganizationID: strings.TrimSpace(in.OrganizationID),
			Tenant:         tenant,
			Email:          email,
			FullName:       strings.TrimSpace(in.FullName),
			PasswordHash:   "!",
			Roles:          roles,
			Schools:        nonNilStrings(schools),
			Classes:        nonNilStrings(classes),
			IsActive:       true,
			CreatedAt:      now,
			UpdatedAt:      now,
		}
		if err := uc.users.CreateUser(ctx, user); err != nil {
			if errors.Is(err, ErrEmailTaken) {
				return nil, apperr.Conflict("email sudah terdaftar")
			}
			return nil, err
		}
	} else {
		if in.OrganizationID != "" && user.OrganizationID != "" && user.OrganizationID != in.OrganizationID {
			return nil, apperr.Validation("organization_id tidak cocok dengan pengguna")
		}
		rolesBefore := append([]string(nil), user.Roles...)
		schoolsBefore := append([]string(nil), user.Schools...)
		classesBefore := append([]string(nil), user.Classes...)
		if in.Roles != nil {
			user.Roles = NormalizeRoles(*in.Roles)
		}
		if in.Schools != nil {
			user.Schools = nonNilStrings(NormalizeIDs(*in.Schools))
		}
		if in.Classes != nil {
			user.Classes = nonNilStrings(NormalizeIDs(*in.Classes))
		}
		scopeChanged := !sameStrings(rolesBefore, user.Roles) || !sameStrings(schoolsBefore, user.Schools) || !sameStrings(classesBefore, user.Classes)
		changedProfile := false
		if email := NormalizeEmail(in.Email); email != "" && email != user.Email {
			if !plausibleEmail(email) {
				return nil, apperr.Validation("format email tidak valid")
			}
			user.Email = email
			changedProfile = true
		}
		if name := strings.TrimSpace(in.FullName); name != "" && name != user.FullName {
			user.FullName = name
			changedProfile = true
		}
		user.UpdatedAt = now
		if changedProfile {
			if err := uc.users.UpdateUser(ctx, user); err != nil {
				if errors.Is(err, ErrEmailTaken) {
					return nil, apperr.Conflict("email sudah terdaftar")
				}
				return nil, err
			}
		} else if in.Roles != nil || in.Schools != nil || in.Classes != nil {
			if err := uc.users.UpdateRoles(ctx, user.ID, user.Roles, user.Schools, user.Classes, now); err != nil {
				return nil, err
			}
		}
		if scopeChanged {
			// Revoke sessions and bump token version so old tokens cannot be
			// used with the previous role/school/class scope.
			_ = uc.revokeUserCompletely(ctx, user.ID, now)
		}
	}
	uc.purgeCacheUser(user.ID, "")
	uc.writeAudit(ctx, AuditEvent{
		Action: "role.sync", ActorUserID: in.ActorID, TargetUserID: user.ID,
		OrganizationID: user.OrganizationID, Tenant: user.Tenant, IP: in.IP,
		After: map[string]any{"roles": user.Roles, "schools": user.Schools, "classes": user.Classes},
	})
	return user, nil
}

func (uc *Usecase) findManagedUser(ctx context.Context, principal *Principal, userID string) (*User, error) {
	user, err := uc.users.FindByID(ctx, strings.TrimSpace(userID))
	if err != nil {
		if errors.Is(err, ErrUserNotFound) {
			return nil, apperr.NotFound("pengguna tidak ditemukan")
		}
		return nil, err
	}
	if user == nil {
		return nil, apperr.NotFound("pengguna tidak ditemukan")
	}
	if principal.OrganizationID != "" && user.OrganizationID != "" && user.OrganizationID != principal.OrganizationID {
		return nil, apperr.NotFound("pengguna tidak ditemukan")
	}
	return user, nil
}

func (uc *Usecase) revokeUserCompletely(ctx context.Context, userID string, now time.Time) error {
	if uc.sessionSvc != nil {
		_, _ = uc.sessionSvc.RevokeAll(ctx, userID, "", now)
	}
	uc.purgeCacheUser(userID, "")
	return nil
}

func (uc *Usecase) sendInvitationEmail(ctx context.Context, inv *Invitation, rawToken string) {
	if uc.invitationMailer == nil || inv == nil {
		return
	}
	base := strings.TrimSpace(uc.policy.InvitationURL)
	if base == "" {
		base = DefaultSecurityPolicy().InvitationURL
	}
	invURL, err := buildResetURL(base, rawToken)
	if err != nil {
		return
	}
	expiresMinutes := int(time.Until(inv.ExpiresAt).Minutes())
	if expiresMinutes < 1 {
		expiresMinutes = int(uc.effectivePolicy(ctx, inv.OrganizationID).invitationTTL / time.Minute)
	}
	_ = uc.invitationMailer.SendInvitation(ctx, InvitationEmail{
		ToEmail:        inv.Email,
		ToName:         inv.FullName,
		Tenant:         inv.Tenant,
		Role:           inv.Role,
		InvitationURL:  invURL,
		ExpiresMinutes: expiresMinutes,
	})
}

func (uc *Usecase) writeAudit(ctx context.Context, event AuditEvent) {
	if uc.audit == nil && uc.auditSink == nil {
		return
	}
	event = MaskAuditEvent(event)
	if event.ID == "" {
		event.ID = newUUID()
	}
	if event.CreatedAt.IsZero() {
		event.CreatedAt = uc.now().UTC()
	}
	if event.IP == "" {
		if raw, ok := event.Meta["ip"].(string); ok {
			event.IP = raw
		}
	}
	if uc.audit != nil {
		_ = uc.audit.WriteAudit(ctx, &event)
	}
	if uc.auditSink != nil {
		_ = uc.auditSink.WriteAudit(ctx, &event)
	}
}

func (uc *Usecase) purgeCacheUser(userID, keepSessionID string) {
	if uc.cache != nil {
		uc.cache.purgeUser(userID, keepSessionID)
	}
}

func (uc *Usecase) purgeCacheSession(sessionID string) {
	if uc.cache != nil {
		uc.cache.purgeSession(sessionID)
	}
}

// BuildSessionClaims returns the flattened claims persisted in Hydra session.
// Arrays are comma-separated because Hydra session claims are flat strings.
func BuildSessionClaims(user *User, role string, sessionID ...string) map[string]string {
	roles := NormalizeRoles(user.Roles)
	role = strings.ToLower(strings.TrimSpace(role))
	if role == "" && len(roles) > 0 {
		role = roles[0]
	}
	if role != "" && !containsString(roles, role) {
		roles = append(roles, role)
	}
	schools := nonNilStrings(NormalizeIDs(user.Schools))
	classes := nonNilStrings(NormalizeIDs(user.Classes))
	schoolCSV := strings.Join(schools, ",")
	claims := map[string]string{
		"tenant":             user.Tenant,
		"org_id":             user.OrganizationID,
		"org":                user.OrganizationID,
		"organization_id":    user.OrganizationID,
		"email":              user.Email,
		"role":               role,
		"roles":              strings.Join(roles, ","),
		"name":               user.FullName,
		"user_id":            user.ID,
		"schools":            schoolCSV,
		"accessible_schools": schoolCSV,
		"classes":            strings.Join(classes, ","),
	}
	if len(sessionID) > 0 && strings.TrimSpace(sessionID[0]) != "" {
		claims["sid"] = strings.TrimSpace(sessionID[0])
	}
	claims["token_version"] = strconv.FormatInt(user.TokenVersion, 10)
	return claims
}

// hydraSessionIDFromIDToken extracts the OIDC `sid` claim (Hydra login
// session id) from the ID token returned by the token exchange.
func hydraSessionIDFromIDToken(idToken string) string {
	parts := strings.Split(strings.TrimSpace(idToken), ".")
	if len(parts) < 2 {
		return ""
	}
	payload, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return ""
	}
	var claims map[string]any
	if err := json.Unmarshal(payload, &claims); err != nil {
		return ""
	}
	sid, _ := claims["sid"].(string)
	return strings.TrimSpace(sid)
}

func normalizeIntrospection(intro Introspection) NormalizedClaims {
	scopes := collectClaimScopes(intro)
	sub := strings.TrimSpace(intro.Sub)
	if sub == "" {
		sub = firstClaimString(scopes, "sub", "user_id")
	}
	org := firstClaimString(scopes, "org_id", "org", "organization_id", "edulink_org_id")
	if org == "" {
		org = firstClaimString(scopes, "organizationId")
	}
	tenant := firstClaimString(scopes, "tenant", "edulink_tenant")
	email := firstClaimString(scopes, "email", "username")
	if email == "" {
		email = strings.TrimSpace(intro.Username)
	}
	name := firstClaimString(scopes, "name", "full_name")
	roles := normalizeClaimRoles(firstClaimList(scopes, "roles", "role"))
	role := strings.ToLower(firstClaimString(scopes, "role"))
	if role == "" && len(roles) > 0 {
		role = roles[0]
	}
	if role != "" && !containsString(roles, role) {
		roles = append(roles, role)
	}
	schools := normalizeClaimIDs(firstClaimList(scopes, "schools", "accessible_schools", "school_ids"))
	accessible := normalizeClaimIDs(firstClaimList(scopes, "accessible_schools", "schools", "school_ids"))
	if len(schools) == 0 {
		schools = accessible
	}
	if len(accessible) == 0 {
		accessible = schools
	}
	classes := normalizeClaimIDs(firstClaimList(scopes, "classes", "class_ids", "taught_classes", "homeroom_classes"))
	sid := firstClaimString(scopes, "sid", "session_id")
	tokenVersion := claimInt64(scopes, "token_version")
	return NormalizedClaims{
		Active:            true,
		Sub:               sub,
		UserID:            sub,
		Org:               org,
		OrgID:             org,
		OrganizationID:    org,
		Tenant:            tenant,
		Email:             email,
		Name:              name,
		Role:              role,
		Roles:             nonNilStrings(roles),
		Schools:           nonNilStrings(schools),
		AccessibleSchools: nonNilStrings(accessible),
		Classes:           nonNilStrings(classes),
		SessionID:         sid,
		TokenVersion:      tokenVersion,
		Exp:               intro.Exp,
		Scope:             intro.Scope,
		Iss:               intro.Iss,
		Aud:               intro.Aud,
		TokenType:         intro.TokenType,
		ClientID:          intro.ClientID,
	}
}

func inactiveClaims() NormalizedClaims {
	return NormalizedClaims{
		Active:            false,
		Roles:             []string{},
		Schools:           []string{},
		AccessibleSchools: []string{},
		Classes:           []string{},
	}
}

func collectClaimScopes(intro Introspection) []map[string]any {
	scopes := []map[string]any{}
	top := map[string]any{
		"sub":        intro.Sub,
		"scope":      intro.Scope,
		"iss":        intro.Iss,
		"username":   intro.Username,
		"token_type": intro.TokenType,
		"client_id":  intro.ClientID,
	}
	scopes = append(scopes, top)
	add := func(m map[string]any) {
		if len(m) == 0 {
			return
		}
		scopes = append(scopes, m)
		for _, key := range []string{"access_token", "id_token"} {
			if nested, ok := m[key].(map[string]any); ok {
				scopes = append(scopes, nested)
			}
		}
	}
	add(intro.Ext)
	add(intro.Session)
	return scopes
}

func firstClaimString(scopes []map[string]any, keys ...string) string {
	for _, scope := range scopes {
		for _, key := range keys {
			raw, ok := scope[key]
			if !ok || raw == nil {
				continue
			}
			switch v := raw.(type) {
			case string:
				if s := strings.TrimSpace(v); s != "" {
					return s
				}
			case json.Number:
				if s := strings.TrimSpace(v.String()); s != "" {
					return s
				}
			case float64:
				if v != 0 {
					return fmt.Sprintf("%.0f", v)
				}
			}
		}
	}
	return ""
}

func claimInt64(scopes []map[string]any, key string) int64 {
	raw := firstClaimString(scopes, key)
	if raw == "" {
		return 0
	}
	n, err := strconv.ParseInt(raw, 10, 64)
	if err != nil {
		return 0
	}
	return n
}

func firstClaimList(scopes []map[string]any, keys ...string) []string {
	out := []string{}
	seen := map[string]bool{}
	var addValue func(raw any)
	addValue = func(raw any) {
		switch v := raw.(type) {
		case string:
			for _, part := range strings.Split(v, ",") {
				s := strings.TrimSpace(part)
				if s != "" && !seen[s] {
					seen[s] = true
					out = append(out, s)
				}
			}
		case []string:
			for _, item := range v {
				s := strings.TrimSpace(item)
				if s != "" && !seen[s] {
					seen[s] = true
					out = append(out, s)
				}
			}
		case []any:
			for _, item := range v {
				if s, ok := item.(string); ok {
					addValue(s)
				}
			}
		}
	}
	for _, scope := range scopes {
		for _, key := range keys {
			if raw, ok := scope[key]; ok && raw != nil {
				addValue(raw)
			}
		}
	}
	return out
}

func normalizeClaimRoles(items []string) []string {
	out := NormalizeRoles(items)
	return out
}

func normalizeClaimIDs(items []string) []string {
	out := NormalizeIDs(items)
	return out
}

func nonNilStrings(items []string) []string {
	if items == nil {
		return []string{}
	}
	return items
}

func (uc *Usecase) verifyLegacyHS256(token string, now time.Time) (NormalizedClaims, error) {
	parts := strings.Split(token, ".")
	if len(parts) != 3 {
		return NormalizedClaims{}, apperr.TokenInvalid()
	}
	headerBytes, err := base64.RawURLEncoding.DecodeString(parts[0])
	if err != nil {
		return NormalizedClaims{}, apperr.TokenInvalid()
	}
	var header struct {
		Alg string `json:"alg"`
	}
	if err := json.Unmarshal(headerBytes, &header); err != nil || header.Alg != "HS256" {
		return NormalizedClaims{}, apperr.TokenInvalid()
	}
	mac := hmac.New(sha256.New, []byte(uc.legacySecret))
	_, _ = mac.Write([]byte(parts[0] + "." + parts[1]))
	sig, err := base64.RawURLEncoding.DecodeString(parts[2])
	if err != nil || !hmac.Equal(sig, mac.Sum(nil)) {
		return NormalizedClaims{}, apperr.TokenInvalid()
	}
	payloadBytes, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return NormalizedClaims{}, apperr.TokenInvalid()
	}
	decoder := json.NewDecoder(strings.NewReader(string(payloadBytes)))
	decoder.UseNumber()
	var payload map[string]any
	if err := decoder.Decode(&payload); err != nil {
		return NormalizedClaims{}, apperr.TokenInvalid()
	}
	exp, ok := claimTimestamp(payload["exp"])
	if !ok || !now.Before(exp) {
		return inactiveClaims(), nil
	}
	if uc.legacyIssuer != "" {
		if iss, _ := payload["iss"].(string); iss != uc.legacyIssuer {
			return inactiveClaims(), nil
		}
	}
	if typ, _ := payload["typ"].(string); typ != "" && typ != "access" {
		return inactiveClaims(), nil
	}
	sub := firstClaimString([]map[string]any{payload}, "sub", "user_id")
	if sub == "" {
		return inactiveClaims(), nil
	}
	org := firstClaimString([]map[string]any{payload}, "org", "org_id", "organization_id")
	roles := NormalizeRoles(firstClaimList([]map[string]any{payload}, "roles", "role"))
	role := strings.ToLower(firstClaimString([]map[string]any{payload}, "role"))
	if role == "" && len(roles) > 0 {
		role = roles[0]
	}
	schools := NormalizeIDs(firstClaimList([]map[string]any{payload}, "schools", "accessible_schools", "school_ids"))
	classes := NormalizeIDs(firstClaimList([]map[string]any{payload}, "classes", "class_ids", "taught_classes", "homeroom_classes"))
	sid := firstClaimString([]map[string]any{payload}, "sid", "session_id")
	return NormalizedClaims{
		Active:            true,
		Sub:               sub,
		UserID:            sub,
		Org:               org,
		OrgID:             org,
		OrganizationID:    org,
		Tenant:            firstClaimString([]map[string]any{payload}, "tenant"),
		Email:             firstClaimString([]map[string]any{payload}, "email"),
		Name:              firstClaimString([]map[string]any{payload}, "name", "full_name"),
		Role:              role,
		Roles:             nonNilStrings(roles),
		Schools:           nonNilStrings(schools),
		AccessibleSchools: nonNilStrings(schools),
		Classes:           nonNilStrings(classes),
		SessionID:         sid,
		TokenVersion:      claimInt64([]map[string]any{payload}, "token_version"),
		Exp:               exp.Unix(),
	}, nil
}

func looksLikeHS256(token string) bool {
	parts := strings.Split(token, ".")
	if len(parts) != 3 {
		return false
	}
	raw, err := base64.RawURLEncoding.DecodeString(parts[0])
	if err != nil {
		return false
	}
	var header struct {
		Alg string `json:"alg"`
	}
	return json.Unmarshal(raw, &header) == nil && header.Alg == "HS256"
}

func claimTimestamp(raw any) (time.Time, bool) {
	switch v := raw.(type) {
	case json.Number:
		n, err := v.Int64()
		if err != nil {
			f, ferr := v.Float64()
			if ferr != nil {
				return time.Time{}, false
			}
			return time.Unix(int64(f), 0).UTC(), true
		}
		return time.Unix(n, 0).UTC(), true
	case float64:
		return time.Unix(int64(v), 0).UTC(), true
	case string:
		var n int64
		if _, err := fmt.Sscan(v, &n); err != nil {
			return time.Time{}, false
		}
		return time.Unix(n, 0).UTC(), true
	default:
		return time.Time{}, false
	}
}

func mapInvitationError(err error) error {
	switch {
	case errors.Is(err, ErrInvitationNotFound):
		return apperr.InvalidInvitation("undangan tidak valid")
	case errors.Is(err, ErrInvitationInvalid):
		return apperr.InvalidInvitation("undangan tidak valid")
	case errors.Is(err, ErrInvitationExpired):
		return apperr.InvalidInvitation("undangan kedaluwarsa")
	case errors.Is(err, ErrInvitationNotPending):
		return apperr.Conflict("undangan sudah dipakai/dibatalkan")
	case errors.Is(err, ErrEmailTaken):
		return apperr.Conflict("email sudah terdaftar")
	case errors.Is(err, ErrUserNotFound):
		return apperr.NotFound("pengguna tidak ditemukan")
	default:
		return err
	}
}

func mapActivationError(err error) error {
	switch {
	case errors.Is(err, ErrActivationInvalid):
		return apperr.InvalidActivation("kode aktivasi tidak valid")
	case errors.Is(err, ErrActivationExpired):
		return apperr.InvalidActivation("kode aktivasi kedaluwarsa")
	case errors.Is(err, ErrActivationUsed):
		return apperr.Conflict("kode aktivasi sudah digunakan")
	case errors.Is(err, ErrEmailTaken):
		return apperr.Conflict("email sudah terdaftar")
	case errors.Is(err, ErrUserNotFound):
		return apperr.NotFound("pengguna tidak ditemukan")
	default:
		return err
	}
}

func snapshotUser(user *User) map[string]any {
	if user == nil {
		return nil
	}
	return map[string]any{
		"email":     user.Email,
		"full_name": user.FullName,
		"phone":     user.Phone,
		"photo_url": user.PhotoURL,
		"roles":     append([]string(nil), user.Roles...),
		"schools":   append([]string(nil), user.Schools...),
		"classes":   append([]string(nil), user.Classes...),
		"is_active": user.IsActive,
	}
}

func plausibleEmail(email string) bool {
	addr, err := mail.ParseAddress(email)
	return err == nil && addr.Address == email && strings.Contains(email, "@")
}

func generateResetToken() (string, error) {
	buf := make([]byte, 32)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(buf), nil
}

func hashResetToken(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

func buildResetURL(base, token string) (string, error) {
	if strings.TrimSpace(base) == "" {
		return "", fmt.Errorf("password reset URL is not configured")
	}
	u, err := url.Parse(base)
	if err != nil || u.Scheme == "" || u.Host == "" {
		return "", fmt.Errorf("password reset URL is invalid")
	}
	q := u.Query()
	q.Set("token", token)
	u.RawQuery = q.Encode()
	return u.String(), nil
}

// buildResetURLForTenant builds the reset link using the tenant host template
// (for example https://{tenant}.edulink.id/auth/forgot-password). When no
// template is configured it falls back to the fixed ResetURL.
func buildResetURLForTenant(template, fallback, tenant, token string) (string, error) {
	base := strings.TrimSpace(template)
	if base == "" {
		base = strings.TrimSpace(fallback)
	}
	if base == "" {
		return "", fmt.Errorf("password reset URL is not configured")
	}
	if strings.Contains(base, "{tenant}") {
		tenant = NormalizeTenant(tenant)
		if !ValidTenantSlug(tenant) {
			return "", fmt.Errorf("password reset URL tenant is invalid")
		}
		base = strings.ReplaceAll(base, "{tenant}", url.PathEscape(tenant))
	}
	return buildResetURL(base, token)
}

// deriveLoginURL builds the tenant login page URL from the reset link origin
// so the email footer can link back to the correct tenant host.
func deriveLoginURL(resetURL string) string {
	u, err := url.Parse(resetURL)
	if err != nil || u.Scheme == "" || u.Host == "" {
		return ""
	}
	u.Path = "/auth/login"
	u.RawQuery = ""
	u.Fragment = ""
	return u.String()
}

func extractCallback(raw string) (code, state string, err error) {
	u, err := url.Parse(raw)
	if err != nil {
		return "", "", err
	}
	code = u.Query().Get("code")
	state = u.Query().Get("state")
	if code == "" {
		return "", "", fmt.Errorf("missing code in %q", raw)
	}
	return code, state, nil
}

func mapHydraError(err error, fallback string) error {
	var appErr *apperr.Error
	if errors.As(err, &appErr) {
		return appErr
	}
	return apperr.HydraUnavailable(fallback)
}

func firstNonEmpty(values ...string) string {
	for _, v := range values {
		if strings.TrimSpace(v) != "" {
			return strings.TrimSpace(v)
		}
	}
	return ""
}

func sameStrings(a, b []string) bool {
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

func containsString(values []string, wanted string) bool {
	for _, v := range values {
		if v == wanted {
			return true
		}
	}
	return false
}

func shortDevice(userAgent string) string {
	ua := strings.TrimSpace(userAgent)
	if ua == "" {
		return ""
	}
	if len(ua) > 180 {
		return ua[:180]
	}
	return ua
}

func newUUID() string {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return fmt.Sprintf("%d", time.Now().UnixNano())
	}
	b[6] = (b[6] & 0x0f) | 0x40
	b[8] = (b[8] & 0x3f) | 0x80
	return fmt.Sprintf("%08x-%04x-%04x-%04x-%012x",
		b[0:4], b[4:6], b[6:8], b[8:10], b[10:16])
}

func generateActivationCode() (string, error) {
	const alphabet = "ABCDEFGHJKLMNPQRSTUVWXYZ23456789"
	buf := make([]byte, 6)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	var b strings.Builder
	b.WriteString("EDU")
	for _, v := range buf {
		b.WriteByte(alphabet[int(v)%len(alphabet)])
	}
	return b.String(), nil
}

// --- IP rate limiter --------------------------------------------------------

type ipLimiter struct {
	mu       sync.Mutex
	max      int
	window   time.Duration
	failures map[string][]time.Time
}

func newIPLimiter(max int, window time.Duration) *ipLimiter {
	return &ipLimiter{max: max, window: window, failures: map[string][]time.Time{}}
}

func (l *ipLimiter) exceeded(key string, now time.Time) bool {
	if l == nil {
		return false
	}
	return l.exceededWith(key, now, l.max, l.window)
}

// exceededWith evaluates the bucket with per-call limits so organizations
// resolved from the platform config engine never mutate shared limiter state.
func (l *ipLimiter) exceededWith(key string, now time.Time, max int, window time.Duration) bool {
	if l == nil || key == "" {
		return false
	}
	if max <= 0 {
		max = l.max
	}
	if window <= 0 {
		window = l.window
	}
	if max <= 0 {
		return false
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	cutoff := now.Add(-window)
	items := l.failures[key]
	filtered := items[:0]
	for _, at := range items {
		if at.After(cutoff) {
			filtered = append(filtered, at)
		}
	}
	if len(filtered) == 0 {
		delete(l.failures, key)
	} else {
		l.failures[key] = filtered
	}
	return len(filtered) >= max
}

func (l *ipLimiter) record(key string, now time.Time) {
	if l == nil || key == "" {
		return
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	l.failures[key] = append(l.failures[key], now)
}

func (l *ipLimiter) clear(key string) {
	if l == nil || key == "" {
		return
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	delete(l.failures, key)
}

func ipRateKey(ip, identifier string) string {
	ip = strings.TrimSpace(ip)
	if ip == "" {
		return ""
	}
	if i := strings.Index(ip, ","); i >= 0 {
		ip = strings.TrimSpace(ip[:i])
	}
	return ip + "|" + NormalizeEmail(identifier)
}

// --- Introspection cache ----------------------------------------------------

type cachedClaims struct {
	claims    NormalizedClaims
	expiresAt time.Time
	seq       uint64
	userID    string
	sessionID string
}

type introspectionCache struct {
	mu         sync.Mutex
	ttl        time.Duration
	maxEntries int
	nextSeq    uint64
	entries    map[string]cachedClaims
}

func newIntrospectionCache(ttl time.Duration, maxEntries int) *introspectionCache {
	if maxEntries <= 0 {
		maxEntries = DefaultSecurityPolicy().IntrospectionCacheMax
	}
	return &introspectionCache{ttl: ttl, maxEntries: maxEntries, entries: map[string]cachedClaims{}}
}

func cacheKey(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

func (c *introspectionCache) get(token string, now time.Time) (NormalizedClaims, bool) {
	if c == nil {
		return NormalizedClaims{}, false
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	entry, ok := c.entries[cacheKey(token)]
	if !ok {
		return NormalizedClaims{}, false
	}
	if !entry.expiresAt.After(now) {
		delete(c.entries, cacheKey(token))
		return NormalizedClaims{}, false
	}
	return entry.claims, true
}

func (c *introspectionCache) set(token string, claims NormalizedClaims, now time.Time) {
	c.setWithTTL(token, claims, now, 0)
}

// setWithTTL stores claims with a per-entry TTL (organization policy) instead
// of the shared cache TTL, preserving tenant isolation between orgs.
func (c *introspectionCache) setWithTTL(token string, claims NormalizedClaims, now time.Time, ttl time.Duration) {
	if c == nil || !claims.Active {
		return
	}
	if ttl <= 0 {
		ttl = c.ttl
	}
	if ttl <= 0 {
		return
	}
	expires := now.Add(ttl)
	if claims.Exp > 0 {
		tokenExp := time.Unix(claims.Exp, 0).UTC()
		if tokenExp.Before(expires) {
			expires = tokenExp
		}
	}
	if !expires.After(now) {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	key := cacheKey(token)
	if _, exists := c.entries[key]; !exists && c.maxEntries > 0 && len(c.entries) >= c.maxEntries {
		// Prefer removing already-expired entries, then evict the earliest
		// expiring/oldest entry so the cache stays bounded under token churn.
		for k, entry := range c.entries {
			if !entry.expiresAt.After(now) {
				delete(c.entries, k)
			}
		}
		if len(c.entries) >= c.maxEntries {
			var evictKey string
			var evictSeq uint64
			first := true
			for k, entry := range c.entries {
				if first || entry.seq < evictSeq {
					evictKey = k
					evictSeq = entry.seq
					first = false
				}
			}
			if evictKey != "" {
				delete(c.entries, evictKey)
			}
		}
	}
	c.nextSeq++
	c.entries[key] = cachedClaims{
		claims:    claims,
		expiresAt: expires,
		seq:       c.nextSeq,
		userID:    claims.UserID,
		sessionID: claims.SessionID,
	}
}

func (c *introspectionCache) purgeUser(userID, keepSessionID string) {
	if c == nil {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	for key, entry := range c.entries {
		if entry.userID != userID {
			continue
		}
		if keepSessionID != "" && entry.sessionID == keepSessionID {
			continue
		}
		delete(c.entries, key)
	}
}

func (c *introspectionCache) purgeSession(sessionID string) {
	if c == nil || sessionID == "" {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	for key, entry := range c.entries {
		if entry.sessionID == sessionID {
			delete(c.entries, key)
		}
	}
}

func (c *introspectionCache) clear() {
	if c == nil {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	c.entries = map[string]cachedClaims{}
}
