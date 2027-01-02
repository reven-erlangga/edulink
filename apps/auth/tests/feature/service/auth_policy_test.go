package service_test

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"github.com/edulink/auth/internal/conf"
	"github.com/edulink/auth/internal/feature/auth/biz"
	"github.com/edulink/auth/internal/feature/auth/data"
)

const policyDemoOrgID = "00000000-0000-0000-0000-000000000001"
const policyTestSecret = "platform-test-secret"

type fakePlatformPolicy struct {
	mu     sync.Mutex
	policy biz.AuthPolicy
	calls  int
	orgs   []string
}

func (f *fakePlatformPolicy) handler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-Internal-Secret") != policyTestSecret {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		orgID := r.URL.Query().Get("org_id")
		if orgID == "" {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		f.mu.Lock()
		f.calls++
		f.orgs = append(f.orgs, orgID)
		policy := f.policy
		f.mu.Unlock()
		policy.OrganizationID = orgID
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(policy)
	})
}

func (f *fakePlatformPolicy) callCount() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.calls
}

func validFeaturePlatformPolicy() biz.AuthPolicy {
	return biz.AuthPolicy{
		MaxFailedAttempts:         5,
		LockMinutes:               15,
		IPMaxAttempts:             5,
		IPWindowMinutes:           15,
		PasswordMinLength:         8,
		PasswordMaxLength:         128,
		ResetTTLHours:             24,
		ResetCooldownSeconds:      60,
		ResetIPMaxRequests:        20,
		ResetAccountMaxRequests:   5,
		ResetRateWindowMinutes:    15,
		InvitationTTLDays:         7,
		ActivationTTLDays:         7,
		SessionTTLHours:           720,
		IntrospectionCacheSeconds: 30,
	}
}

func startPolicyFeatureStack(t *testing.T, policy biz.AuthPolicy) (*featureStack, *fakePlatformPolicy) {
	t.Helper()
	platform := &fakePlatformPolicy{policy: policy}
	srv := httptest.NewServer(platform.handler())
	t.Cleanup(srv.Close)
	stack := startFeatureStackWithUsers(t, data.DemoUsers(), func(cfg *conf.Config) {
		cfg.Platform.URL = srv.URL
		cfg.Platform.InternalSecret = policyTestSecret
	})
	return stack, platform
}

func TestFeaturePlatformPolicyAccountLockout(t *testing.T) {
	policy := validFeaturePlatformPolicy()
	policy.MaxFailedAttempts = 2
	policy.IPMaxAttempts = 50
	stack, platform := startPolicyFeatureStack(t, policy)

	for i := 1; i <= 2; i++ {
		status, body := doJSON(t, http.MethodPost, stack.baseURL+"/api/v1/auth/login", "", map[string]string{
			"X-Forwarded-For": fmt.Sprintf("10.40.0.%d", i),
		}, map[string]any{"tenant": "demo", "identifier": "teacher@demo.sch.id", "password": "wrong"})
		if status != http.StatusUnauthorized || body["reason"] != "BAD_CREDENTIALS" {
			t.Fatalf("failure %d = %d %v", i, status, body)
		}
	}
	status, body := doJSON(t, http.MethodPost, stack.baseURL+"/api/v1/auth/login", "", map[string]string{
		"X-Forwarded-For": "10.40.0.3",
	}, map[string]any{"tenant": "demo", "identifier": "teacher@demo.sch.id", "password": "demo-password"})
	if status != http.StatusLocked || body["reason"] != "ACCOUNT_LOCKED" {
		t.Fatalf("login after platform max_failed_attempts=2 = %d %v, want ACCOUNT_LOCKED", status, body)
	}
	if platform.callCount() == 0 {
		t.Fatal("auth service never resolved the platform policy")
	}
}

func TestFeaturePlatformPolicyResetPasswordRules(t *testing.T) {
	policy := validFeaturePlatformPolicy()
	policy.PasswordMinLength = 12
	policy.PasswordRequireUppercase = true
	policy.PasswordRequireDigit = true
	stack, _ := startPolicyFeatureStack(t, policy)

	status, resp := postJSON(t, stack.baseURL+"/api/v1/auth/forgot-password", map[string]any{
		"tenant": "demo", "email": "teacher@demo.sch.id",
	})
	if status != http.StatusOK {
		t.Fatalf("forgot password = %d %v", status, resp)
	}
	token := resetTokenFromPlunk(t, stack.plunk.last(t))

	// Locally acceptable (8 chars) but below platform min 12.
	status, body := doJSON(t, http.MethodPost, stack.baseURL+"/api/v1/auth/reset-password", "", nil, map[string]any{
		"token": token, "password": "Short1Aa",
	})
	if status != http.StatusBadRequest || body["reason"] != "VALIDATION_FAILED" {
		t.Fatalf("reset with platform-weak password = %d %v, want VALIDATION_FAILED", status, body)
	}
	// Token was not consumed by the rejected attempt.
	status, resp = doJSON(t, http.MethodPost, stack.baseURL+"/api/v1/auth/reset-password", "", nil, map[string]any{
		"token": token, "password": "ValidPass123",
	})
	if status != http.StatusOK {
		t.Fatalf("reset with platform-valid password = %d %v", status, resp)
	}
	loginFeature(t, stack.baseURL, "teacher@demo.sch.id", "ValidPass123", "", "10.41.0.1")

	// Public password-policy endpoint resolves the org policy when org_id is
	// present and keeps the local fallback otherwise.
	res, err := http.Get(stack.baseURL + "/api/v1/auth/password-policy?org_id=" + policyDemoOrgID)
	if err != nil {
		t.Fatalf("GET password-policy?org_id: %v", err)
	}
	defer res.Body.Close()
	var orgPolicy map[string]any
	if err := json.NewDecoder(res.Body).Decode(&orgPolicy); err != nil {
		t.Fatalf("decode org password-policy: %v", err)
	}
	if orgPolicy["min_length"] != float64(12) || orgPolicy["require_uppercase"] != true || orgPolicy["require_digit"] != true {
		t.Fatalf("org password policy = %v, want platform values", orgPolicy)
	}

	res2, err := http.Get(stack.baseURL + "/api/v1/auth/password-policy")
	if err != nil {
		t.Fatalf("GET password-policy: %v", err)
	}
	defer res2.Body.Close()
	var localPolicy map[string]any
	if err := json.NewDecoder(res2.Body).Decode(&localPolicy); err != nil {
		t.Fatalf("decode local password-policy: %v", err)
	}
	if localPolicy["min_length"] != float64(8) {
		t.Fatalf("public password policy without org = %v, want local fallback min 8", localPolicy)
	}
}

func TestFeaturePlatformPolicyRejectsReuseAndKeepsSessionsWhenRevokeFalse(t *testing.T) {
	policy := validFeaturePlatformPolicy()
	policy.RevokeOtherSessionsOnReset = false
	stack, _ := startPolicyFeatureStack(t, policy)

	first := loginFeature(t, stack.baseURL, "teacher@demo.sch.id", "demo-password", "laptop", "10.42.0.1")
	second := loginFeature(t, stack.baseURL, "teacher@demo.sch.id", "demo-password", "phone", "10.42.0.2")
	token2 := fmt.Sprint(second["access_token"])

	status, resp := postJSON(t, stack.baseURL+"/api/v1/auth/forgot-password", map[string]any{
		"tenant": "demo", "email": "teacher@demo.sch.id",
	})
	if status != http.StatusOK {
		t.Fatalf("forgot password = %d %v", status, resp)
	}
	token := resetTokenFromPlunk(t, stack.plunk.last(t))

	// Reusing the current password and using the identifier are both rejected.
	for _, rejected := range []string{"demo-password", "teacher@demo.sch.id"} {
		status, body := doJSON(t, http.MethodPost, stack.baseURL+"/api/v1/auth/reset-password", "", nil, map[string]any{
			"token": token, "password": rejected,
		})
		if status != http.StatusBadRequest || body["reason"] != "VALIDATION_FAILED" {
			t.Fatalf("reset with %q = %d %v, want VALIDATION_FAILED", rejected, status, body)
		}
	}

	status, resp = doJSON(t, http.MethodPost, stack.baseURL+"/api/v1/auth/reset-password", "", nil, map[string]any{
		"token": token, "password": "new-password-123",
	})
	if status != http.StatusOK {
		t.Fatalf("reset with new password = %d %v", status, resp)
	}

	// revoke_other_sessions_on_reset=false: tracked sessions are NOT revoked
	// immediately. Old tokens still fail introspection because consuming the
	// token bumped token_version (the documented "revoked at next refresh"
	// semantics), but the session rows themselves remain listed/active.
	if introspectFeature(t, stack.baseURL, token2)["active"] != false {
		t.Fatal("pre-reset token must be inactive after token_version bump")
	}
	relLogin := loginFeature(t, stack.baseURL, "teacher@demo.sch.id", "new-password-123", "tablet", "10.42.0.3")
	relToken := fmt.Sprint(relLogin["access_token"])
	status, sessionsResp := doJSON(t, http.MethodGet, stack.baseURL+"/api/v1/auth/sessions", relToken, nil, nil)
	if status != http.StatusOK {
		t.Fatalf("sessions = %d %v", status, sessionsResp)
	}
	sessions, _ := sessionsResp["sessions"].([]any)
	foundFirst, foundSecond := false, false
	for _, item := range sessions {
		row, _ := item.(map[string]any)
		if row["id"] == first["session_id"] {
			foundFirst = true
		}
		if row["id"] == second["session_id"] {
			foundSecond = true
		}
	}
	if !foundFirst || !foundSecond {
		t.Fatalf("tracked sessions after reset = %v, want both pre-reset sessions kept (revoke=false)", sessionsResp["sessions"])
	}
}

func TestFeaturePlatformPolicySessionTTLFromConfig(t *testing.T) {
	policy := validFeaturePlatformPolicy()
	policy.SessionTTLHours = 1
	policy.ResetTTLHours = 2
	stack, _ := startPolicyFeatureStack(t, policy)

	login := loginFeature(t, stack.baseURL, "teacher@demo.sch.id", "demo-password", "laptop", "10.43.0.1")
	token := fmt.Sprint(login["access_token"])
	status, sessionsResp := doJSON(t, http.MethodGet, stack.baseURL+"/api/v1/auth/sessions", token, nil, nil)
	if status != http.StatusOK {
		t.Fatalf("sessions = %d %v", status, sessionsResp)
	}
	sessions, _ := sessionsResp["sessions"].([]any)
	if len(sessions) != 1 {
		t.Fatalf("sessions = %v", sessionsResp)
	}
	row, _ := sessions[0].(map[string]any)
	expiresAt, err := time.Parse(time.RFC3339, fmt.Sprint(row["expires_at"]))
	if err != nil {
		t.Fatalf("parse expires_at %v: %v", row["expires_at"], err)
	}
	now := time.Now()
	if expiresAt.Before(now.Add(30*time.Minute)) || expiresAt.After(now.Add(2*time.Hour)) {
		t.Fatalf("session expires_at = %v, want about now+1h from platform session_ttl_hours=1", expiresAt)
	}

	// Platform reset TTL flows into the emailed link expiry (2h = 120m)
	// instead of the local 30m default.
	status, resp := postJSON(t, stack.baseURL+"/api/v1/auth/forgot-password", map[string]any{
		"tenant": "demo", "email": "admin@demo.sch.id",
	})
	if status != http.StatusOK {
		t.Fatalf("forgot password = %d %v", status, resp)
	}
	if got := stack.plunk.last(t).Data["expires_minutes"]["value"]; got != float64(120) {
		t.Fatalf("expires_minutes = %#v, want 120 from platform reset_ttl_hours=2", got)
	}
}

func TestFeaturePlatformPolicyChangePasswordRules(t *testing.T) {
	policy := validFeaturePlatformPolicy()
	policy.PasswordMinLength = 12
	stack, _ := startPolicyFeatureStack(t, policy)

	login := loginFeature(t, stack.baseURL, "teacher@demo.sch.id", "demo-password", "laptop", "10.44.0.1")
	token := fmt.Sprint(login["access_token"])

	// New password equal to the old one is rejected.
	status, body := doJSON(t, http.MethodPost, stack.baseURL+"/api/v1/auth/change-password", token, nil, map[string]any{
		"old_password": "demo-password", "new_password": "demo-password",
	})
	if status != http.StatusBadRequest || body["reason"] != "VALIDATION_FAILED" {
		t.Fatalf("change-password reusing old = %d %v, want VALIDATION_FAILED", status, body)
	}
	// Below platform min length (12) rejected.
	status, body = doJSON(t, http.MethodPost, stack.baseURL+"/api/v1/auth/change-password", token, nil, map[string]any{
		"old_password": "demo-password", "new_password": "Short1Aa",
	})
	if status != http.StatusBadRequest || body["reason"] != "VALIDATION_FAILED" {
		t.Fatalf("change-password weak = %d %v, want VALIDATION_FAILED", status, body)
	}
	// Valid new password works; old password no longer logs in.
	status, body = doJSON(t, http.MethodPost, stack.baseURL+"/api/v1/auth/change-password", token, nil, map[string]any{
		"old_password": "demo-password", "new_password": "brand-new-password",
	})
	if status != http.StatusOK {
		t.Fatalf("change-password valid = %d %v", status, body)
	}
	loginFeature(t, stack.baseURL, "teacher@demo.sch.id", "brand-new-password", "tablet", "10.44.0.2")
}

func TestFeaturePlatformPolicyUnavailableFallsBackLocal(t *testing.T) {
	stack := startFeatureStackWithUsers(t, data.DemoUsers(), func(cfg *conf.Config) {
		// Nothing listens here: every resolution fails fast and the local
		// configuration must stay authoritative.
		cfg.Platform.URL = "http://127.0.0.1:1"
		cfg.Platform.InternalSecret = policyTestSecret
		cfg.Platform.Timeout = conf.Duration{Duration: time.Second}
	})

	// Login still works with the local demo password.
	loginFeature(t, stack.baseURL, "teacher@demo.sch.id", "demo-password", "", "10.45.0.1")

	// Local password policy is exposed for org queries too.
	res, err := http.Get(stack.baseURL + "/api/v1/auth/password-policy?org_id=" + policyDemoOrgID)
	if err != nil {
		t.Fatalf("GET password-policy: %v", err)
	}
	defer res.Body.Close()
	var policy map[string]any
	if err := json.NewDecoder(res.Body).Decode(&policy); err != nil {
		t.Fatalf("decode password-policy: %v", err)
	}
	if policy["min_length"] != float64(8) {
		t.Fatalf("password policy with platform down = %v, want local fallback min 8", policy)
	}
}
