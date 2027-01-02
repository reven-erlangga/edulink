package service_test

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"testing"

	"github.com/edulink/auth/internal/conf"
	"github.com/edulink/auth/internal/feature/auth/data"
)

// Tenant routing safety (feature level): the server-validated Host is the
// tenant authority for credential mutations. A conflicting body
// tenant/subdomain is rejected, X-Tenant-Host is never trusted, and in
// production a body-only tenant is not accepted at all.

func doJSONWithHost(t *testing.T, method, endpoint, host string, headers map[string]string, body any) (int, map[string]any) {
	t.Helper()
	var reader io.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			t.Fatalf("marshal: %v", err)
		}
		reader = bytes.NewReader(raw)
	}
	req, err := http.NewRequest(method, endpoint, reader)
	if err != nil {
		t.Fatalf("new request: %v", err)
	}
	if host != "" {
		req.Host = host
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("%s %s: %v", method, endpoint, err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)
	out := map[string]any{}
	if len(raw) > 0 {
		_ = json.Unmarshal(raw, &out)
	}
	return resp.StatusCode, out
}

func loginBody(tenant string) map[string]any {
	body := map[string]any{
		"identifier": "teacher@demo.sch.id",
		"password":   "demo-password",
		"device":     "tenant-routing-test",
	}
	if tenant != "" {
		body["tenant"] = tenant
	}
	return body
}

func TestFeatureTenantFromHostRejectsSpoofedBody(t *testing.T) {
	stack := startFeatureStack(t)

	// Matching body tenant against tenant host: allowed.
	if status, body := doJSONWithHost(t, http.MethodPost, stack.baseURL+"/api/v1/auth/login", "demo.edulink.id", nil, loginBody("demo")); status != http.StatusOK {
		t.Fatalf("host+matching body login = %d %v", status, body)
	}
	// Spoofed body tenant against tenant host: rejected.
	if status, body := doJSONWithHost(t, http.MethodPost, stack.baseURL+"/api/v1/auth/login", "demo.edulink.id", nil, loginBody("evil")); status != http.StatusBadRequest {
		t.Fatalf("spoofed body login = %d %v, want 400", status, body)
	}
	// X-Forwarded-Host (BFF) carries tenant; spoofed body still rejected.
	if status, body := doJSONWithHost(t, http.MethodPost, stack.baseURL+"/api/v1/auth/login", "", map[string]string{"X-Forwarded-Host": "demo.edulink.id"}, loginBody("evil")); status != http.StatusBadRequest {
		t.Fatalf("forwarded-host spoofed body login = %d %v, want 400", status, body)
	}
	if status, body := doJSONWithHost(t, http.MethodPost, stack.baseURL+"/api/v1/auth/login", "", map[string]string{"X-Forwarded-Host": "demo.edulink.id"}, loginBody("demo")); status != http.StatusOK {
		t.Fatalf("forwarded-host login = %d %v, want 200", status, body)
	}
	// X-Tenant-Host is never trusted: internal host + header only, no body tenant.
	if status, body := doJSONWithHost(t, http.MethodPost, stack.baseURL+"/api/v1/auth/login", "", map[string]string{"X-Tenant-Host": "demo.edulink.id"}, loginBody("")); status != http.StatusBadRequest {
		t.Fatalf("x-tenant-host only login = %d %v, want 400", status, body)
	}
	// Unknown (login) host without body tenant: no tenant can be resolved.
	if status, body := doJSONWithHost(t, http.MethodPost, stack.baseURL+"/api/v1/auth/login", "login.edulink.com", nil, loginBody("")); status != http.StatusBadRequest {
		t.Fatalf("unknown host login = %d %v, want 400", status, body)
	}
	// Dev fallback: internal host + body tenant still works for direct internal calls.
	if status, body := doJSONWithHost(t, http.MethodPost, stack.baseURL+"/api/v1/auth/login", "", nil, loginBody("demo")); status != http.StatusOK {
		t.Fatalf("dev body fallback login = %d %v, want 200", status, body)
	}
	// Forgot-password: host wins, spoofed body subdomain rejected.
	if status, body := doJSONWithHost(t, http.MethodPost, stack.baseURL+"/api/v1/auth/forgot-password", "demo.edulink.id", nil, map[string]any{
		"subdomain": "evil", "identifier": "teacher@demo.sch.id",
	}); status != http.StatusBadRequest {
		t.Fatalf("forgot spoofed subdomain = %d %v, want 400", status, body)
	}
	if status, body := doJSONWithHost(t, http.MethodPost, stack.baseURL+"/api/v1/auth/forgot-password", "demo.edulink.id", nil, map[string]any{
		"tenant": "demo", "identifier": "teacher@demo.sch.id",
	}); status != http.StatusOK {
		t.Fatalf("forgot host tenant = %d %v, want 200", status, body)
	}
}

func TestFeatureTenantProductionRequiresHost(t *testing.T) {
	stack := startFeatureStackWithUsers(t, data.DemoUsers(), func(cfg *conf.Config) {
		cfg.Environment = "production"
	})

	// Body-only tenant is not accepted in production (unknown/internal host).
	if status, body := doJSONWithHost(t, http.MethodPost, stack.baseURL+"/api/v1/auth/login", "login.edulink.com", nil, loginBody("demo")); status != http.StatusBadRequest {
		t.Fatalf("prod body-only login via login host = %d %v, want 400", status, body)
	}
	if status, body := doJSONWithHost(t, http.MethodPost, stack.baseURL+"/api/v1/auth/login", "", nil, loginBody("demo")); status != http.StatusBadRequest {
		t.Fatalf("prod body-only login via internal host = %d %v, want 400", status, body)
	}
	// Tenant host login without any body tenant works in production.
	if status, body := doJSONWithHost(t, http.MethodPost, stack.baseURL+"/api/v1/auth/login", "demo.edulink.id", nil, loginBody("")); status != http.StatusOK {
		t.Fatalf("prod tenant-host login = %d %v, want 200", status, body)
	}
	// BFF-forwarded host works in production.
	if status, body := doJSONWithHost(t, http.MethodPost, stack.baseURL+"/api/v1/auth/login", "", map[string]string{"X-Forwarded-Host": "demo.edulink.id"}, loginBody("")); status != http.StatusOK {
		t.Fatalf("prod forwarded-host login = %d %v, want 200", status, body)
	}
	// X-Tenant-Host spoof in production: ignored, body-only still rejected.
	if status, body := doJSONWithHost(t, http.MethodPost, stack.baseURL+"/api/v1/auth/login", "login.edulink.com", map[string]string{"X-Tenant-Host": "demo.edulink.id"}, loginBody("demo")); status != http.StatusBadRequest {
		t.Fatalf("prod x-tenant-host spoof login = %d %v, want 400", status, body)
	}
}
