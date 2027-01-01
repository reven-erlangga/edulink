//go:build e2e

package e2e_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/go-kratos/kratos/v2/log"
	khttp "github.com/go-kratos/kratos/v2/transport/http"

	"github.com/edulink/auth/internal/conf"
	"github.com/edulink/auth/internal/feature/auth/biz"
	"github.com/edulink/auth/internal/feature/auth/data"
	"github.com/edulink/auth/internal/feature/auth/service"
	"github.com/edulink/auth/internal/server"
)

type e2eHydra struct {
	publicURL string
	adminURL  string
	clientID  string
	secret    string
	client    *http.Client
}

func newE2EHydra(t *testing.T) *e2eHydra {
	t.Helper()
	publicURL := strings.TrimRight(envOr("AUTH_E2E_HYDRA_PUBLIC_URL", "http://localhost:4444"), "/")
	adminURL := strings.TrimRight(envOr("AUTH_E2E_HYDRA_ADMIN_URL", "http://127.0.0.1:4445"), "/")
	h := &e2eHydra{
		publicURL: publicURL,
		adminURL:  adminURL,
		clientID:  fmt.Sprintf("edulink-auth-e2e-%d", time.Now().UnixNano()),
		secret:    fmt.Sprintf("e2e-secret-%d", time.Now().UnixNano()),
		client:    &http.Client{Timeout: 10 * time.Second},
	}
	h.requireReady(t)
	h.registerClient(t)
	t.Cleanup(func() { h.deleteClient(t) })
	return h
}

func envOr(key, fallback string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return fallback
}

func (h *e2eHydra) requireReady(t *testing.T) {
	t.Helper()
	resp, err := h.client.Get(h.publicURL + "/.well-known/openid-configuration")
	if err != nil {
		t.Fatalf("Hydra public endpoint %s unreachable: %v", h.publicURL, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("Hydra public endpoint returned HTTP %d", resp.StatusCode)
	}
	resp, err = h.client.Get(h.adminURL + "/admin/health/ready")
	if err != nil {
		t.Fatalf("Hydra admin endpoint %s unreachable: %v", h.adminURL, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("Hydra admin endpoint returned HTTP %d", resp.StatusCode)
	}
}

func (h *e2eHydra) registerClient(t *testing.T) {
	t.Helper()
	body := map[string]any{
		"client_id":      h.clientID,
		"client_name":    "EduLink Auth E2E",
		"client_secret":  h.secret,
		"grant_types":    []string{"authorization_code", "refresh_token"},
		"response_types": []string{"code"},
		"redirect_uris": []string{
			"http://localhost:8102/api/v1/auth/callback",
			// Hydra requires logout redirect URIs to share origin/scheme/port
			// with at least one registered redirect URI.
			"http://localhost:4321/api/auth/callback",
		},
		"post_logout_redirect_uris":  []string{"http://localhost:4321/auth/login"},
		"scope":                      "openid offline_access",
		"audience":                   []string{"https://api.edulink.id"},
		"token_endpoint_auth_method": "client_secret_basic",
		"skip_consent":               true,
		"skip_logout_consent":        true,
	}
	raw, _ := json.Marshal(body)
	resp, err := h.client.Post(h.adminURL+"/admin/clients", "application/json", bytes.NewReader(raw))
	if err != nil {
		t.Fatalf("register hydra client: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		msg, _ := io.ReadAll(resp.Body)
		t.Fatalf("register hydra client HTTP %d: %s", resp.StatusCode, msg)
	}
}

func (h *e2eHydra) deleteClient(t *testing.T) {
	t.Helper()
	req, err := http.NewRequest(http.MethodDelete, h.adminURL+"/admin/clients/"+url.PathEscape(h.clientID), nil)
	if err != nil {
		return
	}
	resp, err := h.client.Do(req)
	if err == nil {
		resp.Body.Close()
	}
}

func (h *e2eHydra) introspect(t *testing.T, token string) map[string]any {
	t.Helper()
	form := url.Values{}
	form.Set("token", token)
	req, err := http.NewRequest(http.MethodPost, h.adminURL+"/admin/oauth2/introspect", strings.NewReader(form.Encode()))
	if err != nil {
		t.Fatalf("build introspect request: %v", err)
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.SetBasicAuth(h.clientID, h.secret)
	resp, err := h.client.Do(req)
	if err != nil {
		t.Fatalf("introspect request: %v", err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("introspect HTTP %d: %s", resp.StatusCode, raw)
	}
	var out map[string]any
	if err := json.Unmarshal(raw, &out); err != nil {
		t.Fatalf("decode introspect: %v body=%s", err, raw)
	}
	return out
}

func startE2EAuthServer(t *testing.T, h *e2eHydra) string {
	t.Helper()
	cfg := conf.Default()
	cfg.Hydra.PublicURL = h.publicURL
	cfg.Hydra.InternalURL = h.publicURL
	cfg.Hydra.AdminURL = h.adminURL
	cfg.Hydra.Issuer = h.publicURL + "/"
	cfg.Hydra.ClientID = h.clientID
	cfg.Hydra.ClientSecret = h.secret
	cfg.Hydra.RedirectURI = "http://localhost:8102/api/v1/auth/callback"
	cfg.Hydra.Timeout = conf.Duration{Duration: 10 * time.Second}
	cfg.Server.Timeout = conf.Duration{Duration: 20 * time.Second}
	cfg.Database.UserStore = "memory"

	repo := data.NewMemoryUserRepository(data.DemoUsers())
	hydraClient := data.NewHydraClient(cfg.Hydra)
	uc := biz.NewUsecase(repo, hydraClient, cfg.Hydra.PublicURL)
	logger := log.NewStdLogger(io.Discard)
	svc := service.NewHTTPService(uc, logger)

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	httpSrv := server.NewHTTPServer(cfg, svc, logger, khttp.Listener(ln))
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- httpSrv.Start(ctx) }()
	baseURL := "http://" + ln.Addr().String()
	deadline := time.Now().Add(3 * time.Second)
	for {
		resp, err := http.Get(baseURL + "/healthz")
		if err == nil {
			resp.Body.Close()
			if resp.StatusCode == http.StatusOK {
				break
			}
		}
		if time.Now().After(deadline) {
			t.Fatalf("auth server did not become healthy")
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Cleanup(func() {
		cancel()
		_ = httpSrv.Stop(context.Background())
		<-done
	})
	return baseURL
}

func postE2EJSON(t *testing.T, endpoint string, body any) (int, map[string]any) {
	t.Helper()
	raw, err := json.Marshal(body)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	resp, err := http.Post(endpoint, "application/json", bytes.NewReader(raw))
	if err != nil {
		t.Fatalf("POST %s: %v", endpoint, err)
	}
	defer resp.Body.Close()
	data, _ := io.ReadAll(resp.Body)
	var out map[string]any
	_ = json.Unmarshal(data, &out)
	return resp.StatusCode, out
}

func TestE2ELoginRefreshLogoutEveryRoleAgainstRealHydra(t *testing.T) {
	h := newE2EHydra(t)
	baseURL := startE2EAuthServer(t, h)

	for _, role := range biz.SupportedRoles {
		role := role
		t.Run(role, func(t *testing.T) {
			status, login := postE2EJSON(t, baseURL+"/api/v1/auth/login", map[string]any{
				"tenant":     "demo",
				"identifier": role + "@demo.sch.id",
				"password":   "demo-password",
				"role":       role,
			})
			if status != http.StatusOK {
				t.Fatalf("login HTTP %d: %v", status, login)
			}
			if login["role"] != role {
				t.Fatalf("login role = %v, want %s", login["role"], role)
			}
			access := fmt.Sprint(login["access_token"])
			refresh := fmt.Sprint(login["refresh_token"])
			subject := fmt.Sprint(login["subject"])
			if access == "" || refresh == "" || subject == "" {
				t.Fatalf("missing tokens in login response: %v", login)
			}

			intro := h.introspect(t, access)
			if active, _ := intro["active"].(bool); !active {
				t.Fatalf("access token not active in Hydra: %v", intro)
			}
			if intro["sub"] != subject {
				t.Fatalf("introspection sub = %v, want %s", intro["sub"], subject)
			}
			ext, _ := intro["ext"].(map[string]any)
			if ext["role"] != role || ext["tenant"] != "demo" || ext["email"] != role+"@demo.sch.id" {
				t.Fatalf("unexpected SSO session claims: %v", ext)
			}

			status, refreshed := postE2EJSON(t, baseURL+"/api/v1/auth/refresh", map[string]any{
				"refresh_token": refresh,
			})
			if status != http.StatusOK {
				t.Fatalf("refresh HTTP %d: %v", status, refreshed)
			}
			newAccess := fmt.Sprint(refreshed["access_token"])
			newRefresh := fmt.Sprint(refreshed["refresh_token"])
			if newAccess == "" || newAccess == "null" {
				t.Fatalf("missing refreshed access token: %v", refreshed)
			}
			if newRefresh == "" || newRefresh == "null" || newRefresh == "<nil>" {
				newRefresh = refresh
			}
			intro = h.introspect(t, newAccess)
			if active, _ := intro["active"].(bool); !active {
				t.Fatalf("refreshed access token not active: %v", intro)
			}

			logoutBody := map[string]any{
				"access_token":             newAccess,
				"refresh_token":            newRefresh,
				"post_logout_redirect_uri": "http://localhost:4321/auth/login",
			}
			if idToken, ok := login["id_token"].(string); ok && idToken != "" {
				logoutBody["id_token_hint"] = idToken
			}
			status, logout := postE2EJSON(t, baseURL+"/api/v1/auth/logout", logoutBody)
			if status != http.StatusOK {
				t.Fatalf("logout HTTP %d: %v", status, logout)
			}
			if logout["status"] != "ok" {
				t.Fatalf("unexpected logout response: %v", logout)
			}
			if logout["subject"] != subject {
				t.Fatalf("logout subject = %v, want %s", logout["subject"], subject)
			}

			intro = h.introspect(t, newAccess)
			if active, _ := intro["active"].(bool); active {
				t.Fatalf("access token still active after logout: %v", intro)
			}

			status, after := postE2EJSON(t, baseURL+"/api/v1/auth/refresh", map[string]any{
				"refresh_token": newRefresh,
			})
			if status != http.StatusUnauthorized {
				t.Fatalf("refresh after logout HTTP %d: %v", status, after)
			}
			if after["reason"] != "TOKEN_INVALID" {
				t.Fatalf("refresh after logout reason = %v: %v", after["reason"], after)
			}
		})
	}
}
