//go:build integration

package integration_test

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"testing"

	"github.com/edulink/auth/internal/feature/auth/biz"
	"github.com/edulink/auth/internal/feature/auth/data"
)

// Tenant routing against real Hydra: in production mode the tenant must come
// from the server Host (or BFF X-Forwarded-Host); body tenant is only a
// cross-check, X-Tenant-Host is never trusted, unknown hosts are rejected.
func TestIntegrationTenantRoutingHostAuthority(t *testing.T) {
	h := newIntegrationHydra(t)
	baseURL := startIntegrationAuthServerWithRepo(t, h,
		data.NewMemoryUserRepository(data.DemoUsers()), nil,
		biz.WithEnvironment("production"))

	postLogin := func(host string, headers map[string]string, body map[string]any) int {
		t.Helper()
		raw, err := json.Marshal(body)
		if err != nil {
			t.Fatalf("marshal: %v", err)
		}
		req, err := http.NewRequest(http.MethodPost, baseURL+"/api/v1/auth/login", bytes.NewReader(raw))
		if err != nil {
			t.Fatalf("new request: %v", err)
		}
		req.Header.Set("Content-Type", "application/json")
		if host != "" {
			req.Host = host
		}
		for k, v := range headers {
			req.Header.Set(k, v)
		}
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatalf("login request: %v", err)
		}
		defer resp.Body.Close()
		_, _ = io.Copy(io.Discard, resp.Body)
		return resp.StatusCode
	}

	creds := func(tenant string) map[string]any {
		body := map[string]any{"identifier": "teacher@demo.sch.id", "password": "demo-password"}
		if tenant != "" {
			body["tenant"] = tenant
		}
		return body
	}

	// Tenant host, no body tenant: succeeds against real Hydra.
	if status := postLogin("demo.edulink.id", nil, creds("")); status != http.StatusOK {
		t.Fatalf("tenant-host login = %d, want 200", status)
	}
	// Spoofed body tenant against tenant host: rejected before Hydra.
	if status := postLogin("demo.edulink.id", nil, creds("evil")); status != http.StatusBadRequest {
		t.Fatalf("spoofed body login = %d, want 400", status)
	}
	// BFF-forwarded host (internal direct host): succeeds.
	if status := postLogin("", map[string]string{"X-Forwarded-Host": "demo.edulink.id"}, creds("")); status != http.StatusOK {
		t.Fatalf("forwarded-host login = %d, want 200", status)
	}
	// Unknown login host + body tenant in production: rejected.
	if status := postLogin("login.edulink.com", nil, creds("demo")); status != http.StatusBadRequest {
		t.Fatalf("unknown-host body-tenant login = %d, want 400", status)
	}
	// X-Tenant-Host spoof never substitutes for a real host.
	if status := postLogin("login.edulink.com", map[string]string{"X-Tenant-Host": "demo.edulink.id"}, creds("demo")); status != http.StatusBadRequest {
		t.Fatalf("x-tenant-host spoof login = %d, want 400", status)
	}
}
