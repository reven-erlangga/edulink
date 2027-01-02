package server_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/edulink/auth/internal/server"
)

func runSecurityFilter(t *testing.T, allowed []string, method, path string, headers map[string]string) *httptest.ResponseRecorder {
	t.Helper()
	reached := false
	handler := server.NewSecurityFilter(allowed)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		reached = true
		w.WriteHeader(http.StatusOK)
	}))
	req := httptest.NewRequest(method, "http://auth.internal"+path, nil)
	req.Host = "auth.internal"
	for k, v := range headers {
		if strings.EqualFold(k, "Host") {
			req.Host = v
			continue
		}
		req.Header.Set(k, v)
	}
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if !reached && rec.Code == http.StatusOK {
		t.Fatalf("handler not reached")
	}
	return rec
}

func decodeReason(t *testing.T, rec *httptest.ResponseRecorder) string {
	t.Helper()
	var body map[string]string
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode body %q: %v", rec.Body.String(), err)
	}
	return body["reason"]
}

func TestSecurityFilterRejectsCrossOriginAndBadReferer(t *testing.T) {
	allowed := []string{"https://app.edulink.id", "https://*.edulink.id"}
	for _, tc := range []struct {
		name    string
		headers map[string]string
	}{
		{"evil origin", map[string]string{"Origin": "https://evil.example"}},
		{"evil referer", map[string]string{"Referer": "https://evil.example/form"}},
		{"origin null", map[string]string{"Origin": "null"}},
		{"origin with path", map[string]string{"Origin": "https://app.edulink.id/path"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			rec := runSecurityFilter(t, allowed, http.MethodPost, "/api/v1/auth/login", tc.headers)
			if rec.Code != http.StatusForbidden {
				t.Fatalf("status = %d, want 403 body=%s", rec.Code, rec.Body.String())
			}
			if got := decodeReason(t, rec); got != "ORIGIN_INVALID" {
				t.Fatalf("reason = %q", got)
			}
			if got := rec.Header().Get("Cache-Control"); !strings.Contains(got, "no-store") {
				t.Fatalf("Cache-Control = %q", got)
			}
			if got := rec.Header().Get("Pragma"); got != "no-cache" {
				t.Fatalf("Pragma = %q", got)
			}
		})
	}
}

func TestSecurityFilterAllowsAllowedOriginRefererAndInternalCallers(t *testing.T) {
	allowed := []string{"https://app.edulink.id", "https://*.edulink.id"}
	for _, tc := range []struct {
		name    string
		headers map[string]string
	}{
		{"web app origin", map[string]string{"Origin": "https://app.edulink.id"}},
		{"tenant wildcard origin", map[string]string{"Origin": "https://demo.edulink.id"}},
		{"allowed referer", map[string]string{"Referer": "https://demo.edulink.id/auth/login"}},
		{"same origin", map[string]string{"Origin": "http://auth.internal"}},
		{"internal no headers", nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			rec := runSecurityFilter(t, allowed, http.MethodPost, "/api/v1/auth/login", tc.headers)
			if rec.Code != http.StatusOK {
				t.Fatalf("status = %d, want 200 body=%s", rec.Code, rec.Body.String())
			}
			if got := rec.Header().Get("Cache-Control"); !strings.Contains(got, "no-store") {
				t.Fatalf("Cache-Control = %q", got)
			}
		})
	}
}

func TestSecurityFilterRejectsStateChangingAuthViaGET(t *testing.T) {
	for _, path := range []string{
		"/api/v1/auth/login",
		"/api/v1/auth/logout",
		"/api/v1/auth/forgot-password",
		"/api/v1/auth/reset-password",
		"/api/v1/auth/sessions/revoke-all",
		"/api/v1/auth/sessions/abc/revoke",
	} {
		rec := runSecurityFilter(t, nil, http.MethodGet, path, map[string]string{"Origin": "http://localhost:4321"})
		if rec.Code != http.StatusMethodNotAllowed {
			t.Fatalf("GET %s status = %d, want 405 body=%s", path, rec.Code, rec.Body.String())
		}
		if decodeReason(t, rec) != "METHOD_NOT_ALLOWED" {
			t.Fatalf("GET %s did not return METHOD_NOT_ALLOWED", path)
		}
		if !strings.Contains(rec.Header().Get("Cache-Control"), "no-store") {
			t.Fatalf("GET %s missing no-store", path)
		}
	}
}

func TestSecurityFilterAllowsReadOnlyAuthGETWithNoStore(t *testing.T) {
	for _, path := range []string{
		"/api/v1/auth/password-policy",
		"/api/v1/auth/me",
		"/api/v1/auth/sessions",
		"/api/v1/auth/mfa/status",
		"/api/v1/auth/users",
	} {
		rec := runSecurityFilter(t, nil, http.MethodGet, path, nil)
		if rec.Code != http.StatusOK {
			t.Fatalf("GET %s status = %d, want 200", path, rec.Code)
		}
		if !strings.Contains(rec.Header().Get("Cache-Control"), "no-store") ||
			rec.Header().Get("Vary") != "Cookie" {
			t.Fatalf("GET %s missing no-store/vary headers: %v", path, rec.Header())
		}
	}
}

func TestMethodNotAllowedHandlerReturnsJSON405(t *testing.T) {
	rec := httptest.NewRecorder()
	server.NewMethodNotAllowedHandler().ServeHTTP(rec, httptest.NewRequest(http.MethodPut, "/api/v1/auth/login", nil))
	if rec.Code != http.StatusMethodNotAllowed || decodeReason(t, rec) != "METHOD_NOT_ALLOWED" {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
}
