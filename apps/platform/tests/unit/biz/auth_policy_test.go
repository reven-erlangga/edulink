package biz_test

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/edulink/platform/internal/feature/schoolsettings/biz"
	"github.com/edulink/platform/internal/feature/schoolsettings/data"
)

const authPolicyOtherOrgID = "22222222-2222-4222-8222-222222222222"

func TestAuthPolicyDefaultsFromRegistry(t *testing.T) {
	uc := biz.NewUsecase(data.NewMemoryRepository())
	policy, err := uc.GetAuthPolicy(context.Background(), ssOrgID)
	if err != nil {
		t.Fatalf("GetAuthPolicy: %v", err)
	}
	if policy.OrganizationID != ssOrgID {
		t.Fatalf("org = %q, want %q", policy.OrganizationID, ssOrgID)
	}
	if policy.MaxFailedAttempts != 5 || policy.LockMinutes != 15 || policy.IPMaxAttempts != 5 || policy.IPWindowMinutes != 15 {
		t.Fatalf("login throttle defaults = %+v", policy)
	}
	if policy.PasswordMinLength != 8 || policy.PasswordMaxLength != 128 {
		t.Fatalf("password length defaults = %d/%d, want 8/128", policy.PasswordMinLength, policy.PasswordMaxLength)
	}
	if policy.PasswordRequireUppercase || policy.PasswordRequireLowercase || policy.PasswordRequireDigit || policy.PasswordRequireSymbol {
		t.Fatalf("password complexity defaults must be off: %+v", policy)
	}
	if policy.ResetTTLHours != 24 || policy.ResetCooldownSeconds != 60 || policy.ResetIPMaxRequests != 20 || policy.ResetAccountMaxRequests != 5 || policy.ResetRateWindowMinutes != 15 {
		t.Fatalf("reset defaults = %+v", policy)
	}
	if policy.InvitationTTLDays != 7 || policy.ActivationTTLDays != 7 || policy.SessionTTLHours != 720 || policy.IntrospectionCacheSeconds != 30 {
		t.Fatalf("ttl defaults = %+v", policy)
	}
	if policy.RevokeOtherSessionsOnReset {
		t.Fatal("registry default for revoke-other-sessions must be false")
	}
	if !policy.MfaEnabled || policy.MfaRequiredRoles != "" || policy.MfaPendingTTLMinutes != 10 || policy.MfaTotpPeriodSeconds != 30 || policy.MfaTotpDigits != 6 || policy.MfaMaxAttempts != 5 || policy.EmailVerificationTTLMinutes != 15 {
		t.Fatalf("mfa defaults = %+v", policy)
	}
}

func TestAuthPolicyOrganizationOverrides(t *testing.T) {
	repo := data.NewMemoryRepository()
	uc := biz.NewUsecase(repo)
	ownerCtx := ssCtx(ssOwnerID, []string{"owner"}, nil)
	overrides := map[string]json.RawMessage{
		"auth.password_min_length":                json.RawMessage("12"),
		"auth.password_require_uppercase":         json.RawMessage("true"),
		"auth.reset_ttl_hours":                    json.RawMessage("2"),
		"auth.session_ttl_hours":                  json.RawMessage("24"),
		"security.revoke_other_sessions_on_reset": json.RawMessage("true"),
		"auth.max_failed_attempts":                json.RawMessage("3"),
		"auth.mfa_enabled":                        json.RawMessage("false"),
		"auth.mfa_required_roles":                 json.RawMessage(`"owner,admin"`),
		"auth.mfa_pending_ttl_minutes":            json.RawMessage("5"),
		"auth.mfa_totp_digits":                    json.RawMessage("8"),
	}
	for key, value := range overrides {
		if _, err := uc.SetConfigSetting(ownerCtx, biz.ConfigInput{Key: key, Value: value, Scope: "organization"}); err != nil {
			t.Fatalf("set %s: %v", key, err)
		}
	}

	policy, err := uc.GetAuthPolicy(context.Background(), ssOrgID)
	if err != nil {
		t.Fatalf("GetAuthPolicy: %v", err)
	}
	if policy.PasswordMinLength != 12 || !policy.PasswordRequireUppercase || policy.ResetTTLHours != 2 || policy.SessionTTLHours != 24 || !policy.RevokeOtherSessionsOnReset || policy.MaxFailedAttempts != 3 {
		t.Fatalf("org overrides not resolved: %+v", policy)
	}
	if policy.MfaEnabled || policy.MfaRequiredRoles != "owner,admin" || policy.MfaPendingTTLMinutes != 5 || policy.MfaTotpDigits != 8 {
		t.Fatalf("mfa org overrides not resolved: %+v", policy)
	}

	// Another organization still sees registry defaults.
	other, err := uc.GetAuthPolicy(context.Background(), authPolicyOtherOrgID)
	if err != nil {
		t.Fatalf("GetAuthPolicy other org: %v", err)
	}
	if other.PasswordMinLength != 8 || other.MaxFailedAttempts != 5 || other.RevokeOtherSessionsOnReset {
		t.Fatalf("other org must keep defaults: %+v", other)
	}
	if !other.MfaEnabled || other.MfaRequiredRoles != "" {
		t.Fatalf("other org must keep mfa defaults: %+v", other)
	}
}

func TestAuthPolicyInvalidOrgAndFallback(t *testing.T) {
	repo := data.NewMemoryRepository()
	uc := biz.NewUsecase(repo)
	if _, err := uc.GetAuthPolicy(context.Background(), "not-a-uuid"); err == nil {
		t.Fatal("expected validation error for non-UUID org_id")
	}

	// Out-of-range and wrongly-typed stored overrides fall back to defaults
	// instead of leaking into the auth service.
	for key, value := range map[string]json.RawMessage{
		"auth.lock_minutes":    json.RawMessage("99999"),
		"auth.ip_max_attempts": json.RawMessage(`"abc"`),
		"auth.reset_ttl_hours": json.RawMessage("-5"),
	} {
		if err := repo.UpsertOverride(context.Background(), &biz.ConfigOverride{
			ID: "override-" + key, Key: key, Scope: "organization", OrgID: ssOrgID, Value: value, SetAt: time.Now(),
		}); err != nil {
			t.Fatalf("upsert %s: %v", key, err)
		}
	}
	policy, err := uc.GetAuthPolicy(context.Background(), ssOrgID)
	if err != nil {
		t.Fatalf("GetAuthPolicy: %v", err)
	}
	if policy.LockMinutes != 15 || policy.IPMaxAttempts != 5 || policy.ResetTTLHours != 24 {
		t.Fatalf("invalid overrides must fall back to defaults: %+v", policy)
	}
}

func TestAuthPolicyInconsistentPasswordLengthsFallBack(t *testing.T) {
	repo := data.NewMemoryRepository()
	uc := biz.NewUsecase(repo)
	for key, value := range map[string]json.RawMessage{
		"auth.password_min_length": json.RawMessage("100"),
		"auth.password_max_length": json.RawMessage("16"),
	} {
		if err := repo.UpsertOverride(context.Background(), &biz.ConfigOverride{
			ID: "override-" + key, Key: key, Scope: "organization", OrgID: ssOrgID, Value: value, SetAt: time.Now(),
		}); err != nil {
			t.Fatalf("upsert %s: %v", key, err)
		}
	}
	policy, err := uc.GetAuthPolicy(context.Background(), ssOrgID)
	if err != nil {
		t.Fatalf("GetAuthPolicy: %v", err)
	}
	if policy.PasswordMinLength != 8 || policy.PasswordMaxLength != 128 {
		t.Fatalf("min>max must fall back to the safe pair 8/128: %+v", policy)
	}
}

func TestSetConfigSettingPasswordLengthRelation(t *testing.T) {
	uc := biz.NewUsecase(data.NewMemoryRepository())
	ownerCtx := ssCtx(ssOwnerID, []string{"owner"}, nil)

	if _, err := uc.SetConfigSetting(ownerCtx, biz.ConfigInput{
		Key: "auth.password_max_length", Value: json.RawMessage("16"), Scope: "organization",
	}); err != nil {
		t.Fatalf("set password max 16: %v", err)
	}
	if _, err := uc.SetConfigSetting(ownerCtx, biz.ConfigInput{
		Key: "auth.password_min_length", Value: json.RawMessage("20"), Scope: "organization",
	}); err == nil {
		t.Fatal("expected relation error: min 20 > effective max 16")
	}
	if _, err := uc.SetConfigSetting(ownerCtx, biz.ConfigInput{
		Key: "auth.password_min_length", Value: json.RawMessage("12"), Scope: "organization",
	}); err != nil {
		t.Fatalf("set password min 12 (<= max 16): %v", err)
	}
	if _, err := uc.SetConfigSetting(ownerCtx, biz.ConfigInput{
		Key: "auth.password_max_length", Value: json.RawMessage("10"), Scope: "organization",
	}); err == nil {
		t.Fatal("expected relation error: max 10 < effective min 12")
	}
	// Registry bounds reject values outside the metadata range.
	if _, err := uc.SetConfigSetting(ownerCtx, biz.ConfigInput{
		Key: "auth.password_min_length", Value: json.RawMessage("4"), Scope: "organization",
	}); err == nil {
		t.Fatal("expected range error: min below registry bound 8")
	}
	if _, err := uc.SetConfigSetting(ownerCtx, biz.ConfigInput{
		Key: "auth.lock_minutes", Value: json.RawMessage("99999"), Scope: "organization",
	}); err == nil {
		t.Fatal("expected range error: lock minutes above registry bound")
	}
}
