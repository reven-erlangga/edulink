package feature_test

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"testing"
)

func (s *stack) doWithHeaders(method, path, token string, headers map[string]string, body any) response {
	s.t.Helper()
	var reader io.Reader
	if body != nil {
		encoded, err := json.Marshal(body)
		if err != nil {
			s.t.Fatalf("marshal request body: %v", err)
		}
		reader = bytes.NewReader(encoded)
	}
	req, err := http.NewRequest(method, s.apiURL+path, reader)
	if err != nil {
		s.t.Fatalf("new request: %v", err)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	for name, value := range headers {
		req.Header.Set(name, value)
	}
	resp, err := s.client.Do(req)
	if err != nil {
		s.t.Fatalf("%s %s: %v", method, path, err)
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		s.t.Fatalf("read response body: %v", err)
	}
	return response{status: resp.StatusCode, body: raw, header: resp.Header}
}

func TestInternalAuthPolicyEndpoint(t *testing.T) {
	s := newStack(t)
	owner := ssToken(ssOwner, ssOrg, []string{"owner"}, nil)
	secret := map[string]string{"X-Internal-Secret": "test-internal-secret"}

	// Internal secret resolves registry defaults without a user JWT.
	r := s.doWithHeaders(http.MethodGet, "/internal/auth-policy?org_id="+ssOrg, "", secret, nil)
	s.requireStatus(r, http.StatusOK)
	policy := r.asMap(t)
	if policy["org_id"] != ssOrg || policy["password_min_length"].(float64) != 8 || policy["password_max_length"].(float64) != 128 {
		t.Fatalf("default auth policy = %v", policy)
	}
	if policy["reset_ttl_hours"].(float64) != 24 || policy["revoke_other_sessions_on_reset"] != false {
		t.Fatalf("reset defaults = %v", policy)
	}
	if policy["session_ttl_hours"].(float64) != 720 || policy["introspection_cache_seconds"].(float64) != 30 {
		t.Fatalf("session defaults = %v", policy)
	}

	// Missing or wrong secret without JWT is rejected by AuthFilter.
	s.requireError(s.do(http.MethodGet, "/internal/auth-policy?org_id="+ssOrg, "", nil), http.StatusUnauthorized, "UNAUTHORIZED")
	s.requireError(s.doWithHeaders(http.MethodGet, "/internal/auth-policy?org_id="+ssOrg, "", map[string]string{"X-Internal-Secret": "wrong"}, nil), http.StatusUnauthorized, "UNAUTHORIZED")

	// A valid user JWT also works (AuthFilter's normal path).
	r = s.do(http.MethodGet, "/internal/auth-policy?org_id="+ssOrg, owner, nil)
	s.requireStatus(r, http.StatusOK)

	// Invalid org_id is a validation error even with the secret.
	r = s.doWithHeaders(http.MethodGet, "/internal/auth-policy?org_id=not-a-uuid", "", secret, nil)
	s.requireStatus(r, http.StatusBadRequest)

	// Organization overrides are reflected in the internal policy.
	r = s.do(http.MethodPut, "/school-settings/config/auth.password_min_length", owner, map[string]any{
		"value": 12, "scope": "organization",
	})
	s.requireStatus(r, http.StatusOK)
	r = s.do(http.MethodPut, "/school-settings/config/auth.password_require_uppercase", owner, map[string]any{
		"value": true, "scope": "organization",
	})
	s.requireStatus(r, http.StatusOK)
	r = s.doWithHeaders(http.MethodGet, "/internal/auth-policy?org_id="+ssOrg, "", secret, nil)
	s.requireStatus(r, http.StatusOK)
	policy = r.asMap(t)
	if policy["password_min_length"].(float64) != 12 || policy["password_require_uppercase"] != true {
		t.Fatalf("overridden auth policy = %v", policy)
	}

	// Another organization still gets registry defaults.
	r = s.doWithHeaders(http.MethodGet, "/internal/auth-policy?org_id="+ssOtherOrg, "", secret, nil)
	s.requireStatus(r, http.StatusOK)
	if r.asMap(t)["password_min_length"].(float64) != 8 {
		t.Fatalf("other org policy = %v", r.asMap(t))
	}

	// Password length relation is enforced on writes: max 8 < effective min 12.
	s.requireError(s.do(http.MethodPut, "/school-settings/config/auth.password_max_length", owner, map[string]any{
		"value": 8, "scope": "organization",
	}), http.StatusBadRequest, "BAD_REQUEST")
	// Registry bounds reject out-of-range values.
	s.requireError(s.do(http.MethodPut, "/school-settings/config/auth.lock_minutes", owner, map[string]any{
		"value": 99999, "scope": "organization",
	}), http.StatusBadRequest, "BAD_REQUEST")
}
