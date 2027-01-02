//go:build integration

package integration_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/edulink/auth/internal/conf"
	"github.com/edulink/auth/internal/feature/auth/biz"
	"github.com/edulink/auth/internal/feature/auth/data"
)

// TestIntegrationPlatformPolicyLockoutAgainstRealHydra proves the auth
// service resolves account-lockout policy from the platform config engine
// over HTTP (with the internal secret) while talking to real Hydra.
func TestIntegrationPlatformPolicyLockoutAgainstRealHydra(t *testing.T) {
	platform := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-Internal-Secret") != "integration-platform-secret" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		if r.URL.Path != "/api/v1/internal/auth-policy" {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		policy := biz.AuthPolicy{
			OrganizationID:            r.URL.Query().Get("org_id"),
			MaxFailedAttempts:         2,
			LockMinutes:               15,
			IPMaxAttempts:             50,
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
		_ = json.NewEncoder(w).Encode(policy)
	}))
	t.Cleanup(platform.Close)

	h := newIntegrationHydra(t)
	baseURL := startIntegrationAuthServerWithRepo(t, h, data.NewMemoryUserRepository(data.DemoUsers()), func(cfg *conf.Config) {
		cfg.Platform.URL = platform.URL
		cfg.Platform.InternalSecret = "integration-platform-secret"
	})

	login := func(password string) (int, map[string]any) {
		return postIntegrationJSON(t, baseURL+"/api/v1/auth/login", map[string]any{
			"tenant": "demo", "identifier": "teacher@demo.sch.id", "password": password,
		})
	}
	for i := 1; i <= 2; i++ {
		status, body := login("wrong-password")
		if status != http.StatusUnauthorized || body["reason"] != "BAD_CREDENTIALS" {
			t.Fatalf("failure %d = %d %v, want BAD_CREDENTIALS", i, status, body)
		}
	}
	status, body := login("demo-password")
	if status != http.StatusLocked || body["reason"] != "ACCOUNT_LOCKED" {
		t.Fatalf("login after platform max_failed_attempts=2 = %d %v, want ACCOUNT_LOCKED 423", status, body)
	}
}
