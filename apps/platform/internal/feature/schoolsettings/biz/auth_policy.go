package biz

import (
	"context"
	"encoding/json"
	"errors"
	"strings"

	"github.com/edulink/platform/internal/shared/apperr"
	"github.com/edulink/platform/internal/shared/repoerr"
	"github.com/edulink/platform/internal/shared/validate"
)

const (
	authPasswordMinKey = "auth.password_min_length"
	authPasswordMaxKey = "auth.password_max_length"
)

// DefaultAuthPolicy returns the built-in safe policy used when a registry row
// or organization override is missing, malformed, or outside its bounds.
func DefaultAuthPolicy(orgID string) AuthPolicy {
	return AuthPolicy{
		OrganizationID:              orgID,
		MaxFailedAttempts:           5,
		LockMinutes:                 15,
		IPMaxAttempts:               5,
		IPWindowMinutes:             15,
		PasswordMinLength:           8,
		PasswordMaxLength:           128,
		ResetTTLHours:               24,
		ResetCooldownSeconds:        60,
		ResetIPMaxRequests:          20,
		ResetAccountMaxRequests:     5,
		ResetRateWindowMinutes:      15,
		InvitationTTLDays:           7,
		ActivationTTLDays:           7,
		SessionTTLHours:             720,
		IntrospectionCacheSeconds:   30,
		RevokeOtherSessionsOnReset:  false,
		MfaEnabled:                  true,
		MfaPendingTTLMinutes:        10,
		MfaTotpPeriodSeconds:        30,
		MfaTotpDigits:               6,
		MfaMaxAttempts:              5,
		EmailVerificationTTLMinutes: 15,
	}
}

// GetAuthPolicy resolves registry defaults plus organization overrides for the
// internal auth service. School overrides are intentionally not part of this
// contract: authentication, tokens, and organization-wide password rules are
// organization scoped.
func (uc *Usecase) GetAuthPolicy(ctx context.Context, orgID string) (*AuthPolicy, error) {
	orgID = strings.ToLower(strings.TrimSpace(orgID))
	if !validate.IsUUID(orgID) {
		return nil, apperr.Validation("org_id wajib berupa UUID organisasi yang valid")
	}

	policy := DefaultAuthPolicy(orgID)
	values, err := uc.authPolicyRawValues(ctx, orgID)
	if err != nil {
		return nil, err
	}

	policy.MaxFailedAttempts = authPolicyInt(values, "auth.max_failed_attempts", policy.MaxFailedAttempts, 1, 50)
	policy.LockMinutes = authPolicyInt(values, "auth.lock_minutes", policy.LockMinutes, 1, 1440)
	policy.IPMaxAttempts = authPolicyInt(values, "auth.ip_max_attempts", policy.IPMaxAttempts, 1, 100)
	policy.IPWindowMinutes = authPolicyInt(values, "auth.ip_window_minutes", policy.IPWindowMinutes, 1, 1440)
	policy.PasswordMinLength = authPolicyInt(values, authPasswordMinKey, policy.PasswordMinLength, 8, 128)
	policy.PasswordMaxLength = authPolicyInt(values, authPasswordMaxKey, policy.PasswordMaxLength, 8, 256)
	policy.PasswordRequireUppercase = authPolicyBool(values, "auth.password_require_uppercase", policy.PasswordRequireUppercase)
	policy.PasswordRequireLowercase = authPolicyBool(values, "auth.password_require_lowercase", policy.PasswordRequireLowercase)
	policy.PasswordRequireDigit = authPolicyBool(values, "auth.password_require_digit", policy.PasswordRequireDigit)
	policy.PasswordRequireSymbol = authPolicyBool(values, "auth.password_require_symbol", policy.PasswordRequireSymbol)
	policy.ResetTTLHours = authPolicyInt(values, "auth.reset_ttl_hours", policy.ResetTTLHours, 1, 720)
	policy.ResetCooldownSeconds = authPolicyInt(values, "auth.reset_cooldown_seconds", policy.ResetCooldownSeconds, 1, 3600)
	policy.ResetIPMaxRequests = authPolicyInt(values, "auth.reset_ip_max_requests", policy.ResetIPMaxRequests, 1, 1000)
	policy.ResetAccountMaxRequests = authPolicyInt(values, "auth.reset_account_max_requests", policy.ResetAccountMaxRequests, 1, 100)
	policy.ResetRateWindowMinutes = authPolicyInt(values, "auth.reset_rate_window_minutes", policy.ResetRateWindowMinutes, 1, 1440)
	policy.InvitationTTLDays = authPolicyInt(values, "auth.invitation_ttl_days", policy.InvitationTTLDays, 1, 365)
	policy.ActivationTTLDays = authPolicyInt(values, "auth.activation_ttl_days", policy.ActivationTTLDays, 1, 365)
	policy.SessionTTLHours = authPolicyInt(values, "auth.session_ttl_hours", policy.SessionTTLHours, 1, 8760)
	policy.IntrospectionCacheSeconds = authPolicyInt(values, "auth.introspection_cache_seconds", policy.IntrospectionCacheSeconds, 1, 3600)
	policy.RevokeOtherSessionsOnReset = authPolicyBool(values, "security.revoke_other_sessions_on_reset", policy.RevokeOtherSessionsOnReset)
	policy.MfaEnabled = authPolicyBool(values, "auth.mfa_enabled", policy.MfaEnabled)
	policy.MfaRequiredRoles = authPolicyString(values, "auth.mfa_required_roles", policy.MfaRequiredRoles)
	policy.MfaPendingTTLMinutes = authPolicyInt(values, "auth.mfa_pending_ttl_minutes", policy.MfaPendingTTLMinutes, 1, 60)
	policy.MfaTotpPeriodSeconds = authPolicyInt(values, "auth.mfa_totp_period_seconds", policy.MfaTotpPeriodSeconds, 15, 120)
	policy.MfaTotpDigits = authPolicyInt(values, "auth.mfa_totp_digits", policy.MfaTotpDigits, 6, 8)
	policy.MfaMaxAttempts = authPolicyInt(values, "auth.mfa_max_attempts", policy.MfaMaxAttempts, 1, 20)
	policy.EmailVerificationTTLMinutes = authPolicyInt(values, "auth.email_verification_ttl_minutes", policy.EmailVerificationTTLMinutes, 1, 1440)

	// A corrupted or incompatible relation must not produce an unusable policy.
	// Both bounds return to the built-in safe pair.
	if policy.PasswordMinLength > policy.PasswordMaxLength {
		policy.PasswordMinLength = 8
		policy.PasswordMaxLength = 128
	}
	return &policy, nil
}

func (uc *Usecase) authPolicyRawValues(ctx context.Context, orgID string) (map[string]json.RawMessage, error) {
	registry, err := uc.repo.ListRegistry(ctx)
	if err != nil {
		return nil, err
	}
	values := make(map[string]json.RawMessage, len(registry)+20)
	for _, entry := range registry {
		if entry != nil {
			values[entry.Key] = cloneRaw(entry.DefaultValue)
		}
	}
	overrides, err := uc.repo.ListOrgOverrides(ctx, orgID)
	if err != nil {
		return nil, err
	}
	for _, override := range overrides {
		if override != nil && override.Scope == "organization" {
			values[override.Key] = cloneRaw(override.Value)
		}
	}
	return values, nil
}

func authPolicyInt(values map[string]json.RawMessage, key string, fallback, minValue, maxValue int) int {
	raw, ok := values[key]
	if !ok {
		return fallback
	}
	normalized, err := coerceRaw("int", raw, nil, float64Ptr(minValue), float64Ptr(maxValue))
	if err != nil {
		return fallback
	}
	var value int
	if err := json.Unmarshal(normalized, &value); err != nil {
		return fallback
	}
	return value
}

func authPolicyBool(values map[string]json.RawMessage, key string, fallback bool) bool {
	raw, ok := values[key]
	if !ok {
		return fallback
	}
	normalized, err := coerceRaw("bool", raw, nil, nil, nil)
	if err != nil {
		return fallback
	}
	var value bool
	if err := json.Unmarshal(normalized, &value); err != nil {
		return fallback
	}
	return value
}

func authPolicyString(values map[string]json.RawMessage, key string, fallback string) string {
	raw, ok := values[key]
	if !ok {
		return fallback
	}
	normalized, err := coerceRaw("string", raw, nil, nil, nil)
	if err != nil {
		return fallback
	}
	var value string
	if err := json.Unmarshal(normalized, &value); err != nil {
		return fallback
	}
	return value
}

func float64Ptr(value int) *float64 {
	converted := float64(value)
	return &converted
}

// validatePasswordLengthRelation enforces min <= max against the effective
// opposite value in the same organization/school context.
func (uc *Usecase) validatePasswordLengthRelation(ctx context.Context, orgID, schoolID, scope, key string, normalized json.RawMessage) error {
	if key != authPasswordMinKey && key != authPasswordMaxKey {
		return nil
	}
	current, err := rawConfigInt(normalized)
	if err != nil {
		return apperr.BadRequest("nilai konfigurasi password length tidak valid")
	}

	otherKey := authPasswordMaxKey
	if key == authPasswordMaxKey {
		otherKey = authPasswordMinKey
	}
	otherRaw, err := uc.effectiveConfigRaw(ctx, orgID, schoolID, scope, otherKey)
	if err != nil {
		return err
	}
	other, err := rawConfigInt(otherRaw)
	if err != nil {
		if otherKey == authPasswordMinKey {
			other = DefaultAuthPolicy(orgID).PasswordMinLength
		} else {
			other = DefaultAuthPolicy(orgID).PasswordMaxLength
		}
	}

	minLength, maxLength := current, other
	if key == authPasswordMaxKey {
		minLength, maxLength = other, current
	}
	if minLength > maxLength {
		return apperr.BadRequest("auth.password_min_length tidak boleh lebih besar dari auth.password_max_length")
	}
	return nil
}

func (uc *Usecase) effectiveConfigRaw(ctx context.Context, orgID, schoolID, scope, key string) (json.RawMessage, error) {
	var raw json.RawMessage
	if entry, err := uc.repo.GetRegistry(ctx, key); err == nil && entry != nil {
		raw = cloneRaw(entry.DefaultValue)
	} else if err != nil && !isNotFoundRepo(err) {
		return nil, err
	}

	if scope == "school" && schoolID != "" {
		schoolOverrides, err := uc.repo.ListSchoolOverrides(ctx, orgID, schoolID)
		if err != nil {
			return nil, err
		}
		for _, override := range schoolOverrides {
			if override != nil && override.Key == key {
				return cloneRaw(override.Value), nil
			}
		}
	}

	orgOverrides, err := uc.repo.ListOrgOverrides(ctx, orgID)
	if err != nil {
		return nil, err
	}
	for _, override := range orgOverrides {
		if override != nil && override.Key == key {
			return cloneRaw(override.Value), nil
		}
	}
	return raw, nil
}

func rawConfigInt(raw json.RawMessage) (int, error) {
	var value int
	if len(raw) == 0 {
		return value, apperr.Validation("nilai integer kosong")
	}
	if err := json.Unmarshal(raw, &value); err != nil {
		return value, err
	}
	return value, nil
}

func isNotFoundRepo(err error) bool {
	return errors.Is(err, repoerr.ErrNotFound)
}
