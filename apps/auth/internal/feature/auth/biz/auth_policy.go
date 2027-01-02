package biz

import (
	"context"
	"strings"
	"time"

	"github.com/edulink/auth/internal/shared/apperr"
	"github.com/edulink/auth/internal/shared/password"
)

// WithPolicyResolver configures the platform config-engine resolver. When it
// is nil (the default) the local security/password/reset policies remain
// authoritative; when set, a valid platform policy for the organization
// overrides the local values and any resolver error falls back locally.
func WithPolicyResolver(resolver AuthPolicyResolver) UsecaseOption {
	return func(uc *Usecase) {
		uc.policyResolver = resolver
	}
}

// effectiveAuthPolicy is the merged per-organization policy used by every
// password/session/throttle code path.
type effectiveAuthPolicy struct {
	loginMaxAttempts   int
	loginLockDuration  time.Duration
	ipMaxAttempts      int
	ipWindow           time.Duration
	sessionTTL         time.Duration
	invitationTTL      time.Duration
	activationTTL      time.Duration
	introspectionTTL   time.Duration
	passwordPolicy     PasswordPolicy
	resetTTL           time.Duration
	resetCooldown      time.Duration
	resetIPMaxRequests int
	resetAccountMaxReq int
	resetRateWindow    time.Duration
	revokeOnReset      bool
	invitationURL      string
	mfaEnabled         bool
	mfaRequiredRoles   []string
	mfaPendingTTL      time.Duration
	mfaTotpPeriod      time.Duration
	mfaTotpDigits      int
	mfaMaxAttempts     int
	emailVerifyTTL     time.Duration
}

// localEffectivePolicy builds the policy purely from local configuration
// (the WithPolicy / WithPasswordPolicy / WithPasswordReset options and the
// built-in defaults). Reset session revocation defaults to immediate
// revocation locally; the platform registry default is false.
func (uc *Usecase) localEffectivePolicy() effectiveAuthPolicy {
	defaults := DefaultSecurityPolicy()
	policy := uc.policy

	loginMax := policy.LoginMaxAttempts
	if loginMax <= 0 {
		loginMax = defaults.LoginMaxAttempts
	}
	lockDuration := policy.LoginLockDuration
	if lockDuration <= 0 {
		lockDuration = defaults.LoginLockDuration
	}
	ipMax := policy.IPMaxAttempts
	if ipMax <= 0 {
		ipMax = defaults.IPMaxAttempts
	}
	ipWindow := policy.IPWindow
	if ipWindow <= 0 {
		ipWindow = defaults.IPWindow
	}
	sessionTTL := policy.SessionTTL
	if sessionTTL <= 0 {
		sessionTTL = defaults.SessionTTL
	}
	invitationTTL := policy.InvitationTTL
	if invitationTTL <= 0 {
		invitationTTL = defaults.InvitationTTL
	}
	activationTTL := policy.ActivationTTL
	if activationTTL <= 0 {
		activationTTL = defaults.ActivationTTL
	}
	introspectionTTL := policy.IntrospectionTTL
	if introspectionTTL <= 0 {
		introspectionTTL = defaults.IntrospectionTTL
	}
	invitationURL := strings.TrimSpace(policy.InvitationURL)
	if invitationURL == "" {
		invitationURL = defaults.InvitationURL
	}

	resetTTL := uc.resetPolicy.TokenTTL
	if resetTTL <= 0 {
		resetTTL = 30 * time.Minute
	}
	resetIPMax := uc.resetPolicy.IPMaxRequests
	if resetIPMax <= 0 {
		resetIPMax = 20
	}
	resetAccountMax := uc.resetPolicy.AccountMaxRequests
	if resetAccountMax <= 0 {
		resetAccountMax = 5
	}
	resetWindow := uc.resetPolicy.RateWindow
	if resetWindow <= 0 {
		resetWindow = 15 * time.Minute
	}

	mfaPendingTTL := time.Duration(policy.MFAPendingTTLMinutes) * time.Minute
	if mfaPendingTTL <= 0 {
		mfaPendingTTL = time.Duration(defaults.MFAPendingTTLMinutes) * time.Minute
	}
	mfaPeriod := time.Duration(policy.MFATotpPeriodSeconds) * time.Second
	if mfaPeriod <= 0 {
		mfaPeriod = time.Duration(defaults.MFATotpPeriodSeconds) * time.Second
	}
	mfaDigits := policy.MFATotpDigits
	if mfaDigits <= 0 {
		mfaDigits = defaults.MFATotpDigits
	}
	mfaMaxAttempts := policy.MFAMaxAttempts
	if mfaMaxAttempts <= 0 {
		mfaMaxAttempts = defaults.MFAMaxAttempts
	}
	emailVerifyTTL := time.Duration(policy.EmailVerificationTTLMinutes) * time.Minute
	if emailVerifyTTL <= 0 {
		emailVerifyTTL = time.Duration(defaults.EmailVerificationTTLMinutes) * time.Minute
	}

	return effectiveAuthPolicy{
		loginMaxAttempts:   loginMax,
		loginLockDuration:  lockDuration,
		ipMaxAttempts:      ipMax,
		ipWindow:           ipWindow,
		sessionTTL:         sessionTTL,
		invitationTTL:      invitationTTL,
		activationTTL:      activationTTL,
		introspectionTTL:   introspectionTTL,
		passwordPolicy:     uc.effectivePasswordPolicy(),
		resetTTL:           resetTTL,
		resetCooldown:      uc.resetPolicy.Cooldown,
		resetIPMaxRequests: resetIPMax,
		resetAccountMaxReq: resetAccountMax,
		resetRateWindow:    resetWindow,
		revokeOnReset:      true,
		invitationURL:      invitationURL,
		mfaEnabled:         policy.MFAEnabled,
		mfaRequiredRoles:   append([]string(nil), policy.MFARequiredRoles...),
		mfaPendingTTL:      mfaPendingTTL,
		mfaTotpPeriod:      mfaPeriod,
		mfaTotpDigits:      mfaDigits,
		mfaMaxAttempts:     mfaMaxAttempts,
		emailVerifyTTL:     emailVerifyTTL,
	}
}

// effectivePolicy resolves the organization policy: local values first, then
// the platform resolver when configured. An empty organization ID, a resolver
// error, or an out-of-range/inconsistent platform response keeps the local
// policy untouched.
func (uc *Usecase) effectivePolicy(ctx context.Context, organizationID string) effectiveAuthPolicy {
	effective := uc.localEffectivePolicy()
	orgID := strings.TrimSpace(organizationID)
	if uc.policyResolver == nil || orgID == "" {
		return effective
	}
	resolved, err := uc.policyResolver.ResolveAuthPolicy(ctx, orgID)
	if err != nil || resolved == nil || !ValidAuthPolicy(resolved) {
		return effective
	}
	effective.loginMaxAttempts = resolved.MaxFailedAttempts
	effective.loginLockDuration = time.Duration(resolved.LockMinutes) * time.Minute
	effective.ipMaxAttempts = resolved.IPMaxAttempts
	effective.ipWindow = time.Duration(resolved.IPWindowMinutes) * time.Minute
	effective.sessionTTL = time.Duration(resolved.SessionTTLHours) * time.Hour
	effective.invitationTTL = time.Duration(resolved.InvitationTTLDays) * 24 * time.Hour
	effective.activationTTL = time.Duration(resolved.ActivationTTLDays) * 24 * time.Hour
	effective.introspectionTTL = time.Duration(resolved.IntrospectionCacheSeconds) * time.Second
	effective.passwordPolicy = PasswordPolicy{
		MinLength:        resolved.PasswordMinLength,
		MaxLength:        resolved.PasswordMaxLength,
		RequireUppercase: resolved.PasswordRequireUppercase,
		RequireLowercase: resolved.PasswordRequireLowercase,
		RequireDigit:     resolved.PasswordRequireDigit,
		RequireSymbol:    resolved.PasswordRequireSymbol,
	}
	effective.resetTTL = time.Duration(resolved.ResetTTLHours) * time.Hour
	effective.resetCooldown = time.Duration(resolved.ResetCooldownSeconds) * time.Second
	effective.resetIPMaxRequests = resolved.ResetIPMaxRequests
	effective.resetAccountMaxReq = resolved.ResetAccountMaxRequests
	effective.resetRateWindow = time.Duration(resolved.ResetRateWindowMinutes) * time.Minute
	effective.revokeOnReset = resolved.RevokeOtherSessionsOnReset
	// MFA fields are zero-tolerant for backward compatibility with platform
	// responses that predate them: zero keeps the local value.
	effective.mfaEnabled = resolved.MfaEnabled
	if roles := splitRolesCSV(resolved.MfaRequiredRoles); roles != nil {
		effective.mfaRequiredRoles = roles
	}
	if resolved.MfaPendingTTLMinutes > 0 {
		effective.mfaPendingTTL = time.Duration(resolved.MfaPendingTTLMinutes) * time.Minute
	}
	if resolved.MfaTotpPeriodSeconds > 0 {
		effective.mfaTotpPeriod = time.Duration(resolved.MfaTotpPeriodSeconds) * time.Second
	}
	if resolved.MfaTotpDigits > 0 {
		effective.mfaTotpDigits = resolved.MfaTotpDigits
	}
	if resolved.MfaMaxAttempts > 0 {
		effective.mfaMaxAttempts = resolved.MfaMaxAttempts
	}
	if resolved.EmailVerificationTTLMinutes > 0 {
		effective.emailVerifyTTL = time.Duration(resolved.EmailVerificationTTLMinutes) * time.Minute
	}
	return effective
}

func splitRolesCSV(raw string) []string {
	if strings.TrimSpace(raw) == "" {
		return []string{}
	}
	var roles []string
	for _, part := range strings.Split(raw, ",") {
		if role := strings.ToLower(strings.TrimSpace(part)); role != "" {
			roles = append(roles, role)
		}
	}
	return roles
}

// ValidAuthPolicy reports whether a platform policy response is in range and
// internally consistent. Bounds mirror the platform registry metadata.
func ValidAuthPolicy(policy *AuthPolicy) bool {
	if policy == nil {
		return false
	}
	inRange := func(value, minValue, maxValue int) bool {
		return value >= minValue && value <= maxValue
	}
	switch {
	case !inRange(policy.MaxFailedAttempts, 1, 50):
		return false
	case !inRange(policy.LockMinutes, 1, 1440):
		return false
	case !inRange(policy.IPMaxAttempts, 1, 100):
		return false
	case !inRange(policy.IPWindowMinutes, 1, 1440):
		return false
	case !inRange(policy.PasswordMinLength, 8, 128):
		return false
	case !inRange(policy.PasswordMaxLength, 8, 256):
		return false
	case policy.PasswordMinLength > policy.PasswordMaxLength:
		return false
	case !inRange(policy.ResetTTLHours, 1, 720):
		return false
	case !inRange(policy.ResetCooldownSeconds, 1, 3600):
		return false
	case !inRange(policy.ResetIPMaxRequests, 1, 1000):
		return false
	case !inRange(policy.ResetAccountMaxRequests, 1, 100):
		return false
	case !inRange(policy.ResetRateWindowMinutes, 1, 1440):
		return false
	case !inRange(policy.InvitationTTLDays, 1, 365):
		return false
	case !inRange(policy.ActivationTTLDays, 1, 365):
		return false
	case !inRange(policy.SessionTTLHours, 1, 8760):
		return false
	case !inRange(policy.IntrospectionCacheSeconds, 1, 3600):
		return false
	}
	// MFA fields are zero-tolerant: older platform responses omit them and
	// the local fallback values stay authoritative in that case.
	zeroOrRange := func(value, minValue, maxValue int) bool {
		return value == 0 || inRange(value, minValue, maxValue)
	}
	if !zeroOrRange(policy.MfaPendingTTLMinutes, 1, 60) ||
		!zeroOrRange(policy.MfaTotpPeriodSeconds, 15, 120) ||
		!zeroOrRange(policy.MfaTotpDigits, 6, 8) ||
		!zeroOrRange(policy.MfaMaxAttempts, 1, 20) ||
		!zeroOrRange(policy.EmailVerificationTTLMinutes, 1, 1440) {
		return false
	}
	return true
}

// PasswordPolicyForOrg returns the effective password policy for an
// organization (local fallback when no org/resolver). Empty orgID preserves
// the public static behavior of PasswordPolicy.
func (uc *Usecase) PasswordPolicyForOrg(ctx context.Context, organizationID string) PasswordPolicy {
	if strings.TrimSpace(organizationID) == "" {
		return uc.effectivePasswordPolicy()
	}
	return uc.effectivePolicy(ctx, organizationID).passwordPolicy
}

// validatePasswordValue enforces the strength policy plus the reuse rules:
// the new password must differ from the previous password hash (when known)
// and from the account identifier (email and its local part).
func validatePasswordValue(raw string, policy PasswordPolicy, previousHash string, identifiers ...string) error {
	if err := ValidatePasswordPolicy(raw, policy); err != nil {
		return err
	}
	if strings.TrimSpace(previousHash) != "" {
		if matches, err := password.Compare(raw, previousHash); err == nil && matches {
			return apperr.Validation("password baru tidak boleh sama dengan password lama")
		}
	}
	normalized := strings.ToLower(strings.TrimSpace(raw))
	for _, identifier := range identifiers {
		candidate := strings.ToLower(strings.TrimSpace(identifier))
		if candidate == "" {
			continue
		}
		if normalized == candidate {
			return apperr.Validation("password baru tidak boleh sama dengan email/identifier")
		}
		if local, _, found := strings.Cut(candidate, "@"); found && local != "" && normalized == local {
			return apperr.Validation("password baru tidak boleh sama dengan email/identifier")
		}
	}
	return nil
}

func (uc *Usecase) validatePasswordForOrg(ctx context.Context, organizationID, raw, previousHash string, identifiers ...string) error {
	policy := uc.effectivePolicy(ctx, organizationID)
	return validatePasswordValue(raw, policy.passwordPolicy, previousHash, identifiers...)
}
