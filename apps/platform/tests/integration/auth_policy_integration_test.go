//go:build integration

package integration_test

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"

	"github.com/edulink/platform/tests/testutil"
)

func (s *integrationStack) getAuthPolicy(t *testing.T, orgID, secret string) (int, map[string]any) {
	t.Helper()
	req, err := http.NewRequest(http.MethodGet, s.apiURL+"/internal/auth-policy?org_id="+orgID, nil)
	if err != nil {
		t.Fatalf("new request: %v", err)
	}
	if secret != "" {
		req.Header.Set("X-Internal-Secret", secret)
	}
	resp, err := s.client.Do(req)
	if err != nil {
		t.Fatalf("GET auth-policy: %v", err)
	}
	defer resp.Body.Close()
	var body map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		t.Fatalf("decode auth-policy response: %v", err)
	}
	return resp.StatusCode, body
}

func TestPlatformAuthPolicyPostgres(t *testing.T) {
	s := newIntegrationStack(t)
	orgID := "11111111-1111-4111-8111-111111111111"
	ownerToken := testutil.AccessTokenWithClaims("33333333-3333-4333-8333-333333333331", map[string]any{
		"org": orgID, "roles": []string{"owner"}, "role": "owner",
	})

	// Migration 0008 seeds bounds and the new auth registry keys.
	var minVal, maxVal float64
	if err := s.pool.QueryRow(context.Background(), `SELECT min_value, max_value FROM settings WHERE scope='registry' AND key='auth.password_min_length'`).Scan(&minVal, &maxVal); err != nil {
		t.Fatalf("query password_min registry bounds: %v", err)
	}
	if minVal != 8 || maxVal != 128 {
		t.Fatalf("password_min bounds = %v/%v, want 8/128", minVal, maxVal)
	}
	if n := s.count(`SELECT count(*) FROM settings WHERE scope='registry' AND key IN (
		'auth.password_max_length','auth.password_require_uppercase','auth.password_require_lowercase',
		'auth.password_require_digit','auth.password_require_symbol','auth.reset_cooldown_seconds',
		'auth.reset_ip_max_requests','auth.reset_account_max_requests','auth.reset_rate_window_minutes',
		'auth.session_ttl_hours','auth.introspection_cache_seconds')`); n != 11 {
		t.Fatalf("new auth registry keys = %d, want 11", n)
	}

	// Defaults resolve through the internal endpoint with the shared secret.
	status, policy := s.getAuthPolicy(t, orgID, "test-internal-secret")
	if status != http.StatusOK || policy["password_min_length"].(float64) != 8 || policy["password_max_length"].(float64) != 128 {
		t.Fatalf("default policy = %d %v", status, policy)
	}
	// Missing secret is unauthorized.
	if status, _ := s.getAuthPolicy(t, orgID, ""); status != http.StatusUnauthorized {
		t.Fatalf("policy without secret = %d, want 401", status)
	}

	// Organization override persists and is reflected by the internal endpoint.
	s.do(http.MethodPut, "/school-settings/config/auth.password_min_length", ownerToken, map[string]any{
		"value": 12, "scope": "organization",
	}).expect(t, http.StatusOK)
	if n := s.count(`SELECT count(*) FROM settings WHERE key='auth.password_min_length' AND scope='organization' AND org_id=$1::uuid AND value='12'::jsonb`, orgID); n != 1 {
		t.Fatal("org password_min override not persisted")
	}
	status, policy = s.getAuthPolicy(t, orgID, "test-internal-secret")
	if status != http.StatusOK || policy["password_min_length"].(float64) != 12 {
		t.Fatalf("overridden policy = %d %v", status, policy)
	}

	// Relation validation runs against persisted effective values.
	s.do(http.MethodPut, "/school-settings/config/auth.password_max_length", ownerToken, map[string]any{
		"value": 8, "scope": "organization",
	}).expect(t, http.StatusBadRequest)
}
