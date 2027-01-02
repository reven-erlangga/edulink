package data_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/edulink/auth/internal/feature/auth/data"
)

const platformOrgID = "11111111-1111-4111-8111-111111111111"

func validPolicyJSON(orgID string) map[string]any {
	return map[string]any{
		"org_id":                         orgID,
		"max_failed_attempts":            3,
		"lock_minutes":                   20,
		"ip_max_attempts":                7,
		"ip_window_minutes":              10,
		"password_min_length":            12,
		"password_max_length":            64,
		"password_require_uppercase":     true,
		"password_require_lowercase":     false,
		"password_require_digit":         true,
		"password_require_symbol":        false,
		"reset_ttl_hours":                48,
		"reset_cooldown_seconds":         120,
		"reset_ip_max_requests":          30,
		"reset_account_max_requests":     4,
		"reset_rate_window_minutes":      30,
		"invitation_ttl_days":            14,
		"activation_ttl_days":            3,
		"session_ttl_hours":              24,
		"introspection_cache_seconds":    45,
		"revoke_other_sessions_on_reset": true,
	}
}

func TestPlatformPolicyClientResolveSuccess(t *testing.T) {
	var gotOrg, gotSecret, gotPath string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotOrg = r.URL.Query().Get("org_id")
		gotSecret = r.Header.Get("X-Internal-Secret")
		gotPath = r.URL.Path
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(validPolicyJSON(gotOrg))
	}))
	defer srv.Close()

	client := data.NewPlatformPolicyClient(srv.URL, "test-secret", 2*time.Second)
	policy, err := client.ResolveAuthPolicy(context.Background(), platformOrgID)
	if err != nil {
		t.Fatalf("ResolveAuthPolicy: %v", err)
	}
	if gotPath != "/api/v1/internal/auth-policy" || gotOrg != platformOrgID || gotSecret != "test-secret" {
		t.Fatalf("request = path %q org %q secret %q", gotPath, gotOrg, gotSecret)
	}
	if policy.MaxFailedAttempts != 3 || policy.PasswordMinLength != 12 || policy.PasswordMaxLength != 64 ||
		!policy.PasswordRequireUppercase || !policy.PasswordRequireDigit || policy.ResetTTLHours != 48 ||
		!policy.RevokeOtherSessionsOnReset || policy.SessionTTLHours != 24 {
		t.Fatalf("decoded policy = %+v", policy)
	}
}

func TestPlatformPolicyClientErrors(t *testing.T) {
	cases := []struct {
		name    string
		handler http.HandlerFunc
	}{
		{
			name: "server error",
			handler: func(w http.ResponseWriter, _ *http.Request) {
				w.WriteHeader(http.StatusInternalServerError)
			},
		},
		{
			name: "organization mismatch",
			handler: func(w http.ResponseWriter, _ *http.Request) {
				_ = json.NewEncoder(w).Encode(validPolicyJSON("22222222-2222-4222-8222-222222222222"))
			},
		},
		{
			name: "invalid policy relation",
			handler: func(w http.ResponseWriter, r *http.Request) {
				body := validPolicyJSON(r.URL.Query().Get("org_id"))
				body["password_min_length"] = 100
				body["password_max_length"] = 16
				_ = json.NewEncoder(w).Encode(body)
			},
		},
		{
			name: "malformed json",
			handler: func(w http.ResponseWriter, _ *http.Request) {
				_, _ = w.Write([]byte("not json"))
			},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			srv := httptest.NewServer(tc.handler)
			defer srv.Close()
			client := data.NewPlatformPolicyClient(srv.URL, "test-secret", 2*time.Second)
			if _, err := client.ResolveAuthPolicy(context.Background(), platformOrgID); err == nil {
				t.Fatal("expected error")
			}
		})
	}

	// Unconfigured client and empty org are errors (usecase falls back local).
	if _, err := data.NewPlatformPolicyClient("", "", time.Second).ResolveAuthPolicy(context.Background(), platformOrgID); err == nil {
		t.Fatal("expected error for empty base URL")
	}
	client := data.NewPlatformPolicyClient("http://127.0.0.1:1", "", time.Second)
	if _, err := client.ResolveAuthPolicy(context.Background(), ""); err == nil {
		t.Fatal("expected error for empty org id")
	}
}
