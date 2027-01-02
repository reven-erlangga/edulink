//go:build integration

package integration_test

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/go-kratos/kratos/v2/log"
	khttp "github.com/go-kratos/kratos/v2/transport/http"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/edulink/auth/internal/conf"
	"github.com/edulink/auth/internal/feature/auth/biz"
	"github.com/edulink/auth/internal/feature/auth/data"
	"github.com/edulink/auth/internal/feature/auth/service"
	"github.com/edulink/auth/internal/server"
)

type integrationHydra struct {
	publicURL string
	adminURL  string
	clientID  string
	secret    string
	client    *http.Client
}

func newIntegrationHydra(t *testing.T) *integrationHydra {
	t.Helper()
	publicURL := strings.TrimRight(envOr("AUTH_E2E_HYDRA_PUBLIC_URL", "http://localhost:4444"), "/")
	adminURL := strings.TrimRight(envOr("AUTH_E2E_HYDRA_ADMIN_URL", "http://127.0.0.1:4445"), "/")
	h := &integrationHydra{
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

func (h *integrationHydra) requireReady(t *testing.T) {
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

func (h *integrationHydra) registerClient(t *testing.T) {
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

func (h *integrationHydra) deleteClient(t *testing.T) {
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

func (h *integrationHydra) introspect(t *testing.T, token string) map[string]any {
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

type integrationAuthRepository interface {
	biz.UserRepository
	biz.PasswordResetRepository
}

func startIntegrationAuthServer(t *testing.T, h *integrationHydra) string {
	t.Helper()
	return startIntegrationAuthServerWithRepo(t, h, data.NewMemoryUserRepository(data.DemoUsers()), nil)
}

func startIntegrationAuthServerWithRepo(t *testing.T, h *integrationHydra, repo integrationAuthRepository, configure func(*conf.Config), extra ...biz.UsecaseOption) string {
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
	cfg.PasswordReset.URL = envOr("AUTH_E2E_PASSWORD_RESET_URL", "http://localhost:4321/auth/forgot-password")
	cfg.PasswordReset.URLTemplate = envOr("AUTH_E2E_PASSWORD_RESET_URL_TEMPLATE", "http://{tenant}.localhost:4321/auth/forgot-password")
	cfg.PasswordReset.TokenTTL = conf.Duration{Duration: 30 * time.Minute}
	cfg.PasswordReset.Cooldown = conf.Duration{Duration: 60 * time.Second}
	cfg.PasswordReset.MinPasswordLength = 8
	cfg.PasswordReset.IPMaxRequests = 20
	cfg.PasswordReset.AccountMaxRequests = 5
	cfg.PasswordReset.RateWindow = conf.Duration{Duration: 15 * time.Minute}
	cfg.PasswordPolicy = conf.PasswordPolicyConfig{MinLength: 8, MaxLength: 128}
	cfg.Plunk.BaseURL = envOr("AUTH_E2E_PLUNK_URL", "http://localhost:8092")
	cfg.Plunk.APIKey = envOr("AUTH_E2E_PLUNK_API_KEY", "sk_plunk_EduLinkLocalDevKey20270000000000000000000001lkINx")
	cfg.Plunk.TemplateID = envOr("AUTH_E2E_PLUNK_TEMPLATE_ID", "11111111-1111-4111-8111-111111111111")
	cfg.Plunk.FromEmail = envOr("AUTH_E2E_PLUNK_FROM_EMAIL", "noreply@edulink.local")
	cfg.Plunk.FromName = envOr("AUTH_E2E_PLUNK_FROM_NAME", "EduLink")
	cfg.Plunk.Timeout = conf.Duration{Duration: 10 * time.Second}
	if configure != nil {
		configure(cfg)
	}

	hydraClient := data.NewHydraClient(cfg.Hydra)
	options := []biz.UsecaseOption{
		biz.WithPasswordReset(repo, data.NewPlunkClient(cfg.Plunk), biz.PasswordResetPolicy{
			ResetURL:           cfg.PasswordReset.URL,
			ResetURLTemplate:   cfg.PasswordReset.URLTemplate,
			TokenTTL:           cfg.PasswordReset.TokenTTL.Duration,
			Cooldown:           cfg.PasswordReset.Cooldown.Duration,
			MinPasswordLength:  cfg.PasswordReset.MinPasswordLength,
			IPMaxRequests:      cfg.PasswordReset.IPMaxRequests,
			AccountMaxRequests: cfg.PasswordReset.AccountMaxRequests,
			RateWindow:         cfg.PasswordReset.RateWindow.Duration,
		}),
		biz.WithPasswordPolicy(biz.PasswordPolicy{
			MinLength:        cfg.PasswordPolicy.MinLength,
			MaxLength:        cfg.PasswordPolicy.MaxLength,
			RequireUppercase: cfg.PasswordPolicy.RequireUppercase,
			RequireLowercase: cfg.PasswordPolicy.RequireLowercase,
			RequireDigit:     cfg.PasswordPolicy.RequireDigit,
			RequireSymbol:    cfg.PasswordPolicy.RequireSymbol,
		}),
	}
	if cfg.Platform.URL != "" {
		options = append(options, biz.WithPolicyResolver(data.NewPlatformPolicyClient(
			cfg.Platform.URL, cfg.Platform.InternalSecret, cfg.Platform.Timeout.Duration)))
	}
	options = append(options, extra...)
	uc := biz.NewUsecase(repo, hydraClient, cfg.Hydra.PublicURL, options...)
	logger := log.NewStdLogger(io.Discard)
	svc := service.NewHTTPService(uc, logger)
	svc.SetInternalSecret(cfg.Internal.Secret)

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

func postIntegrationJSON(t *testing.T, endpoint string, body any) (int, map[string]any) {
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

func TestIntegrationLoginRefreshLogoutEveryRoleAgainstRealHydra(t *testing.T) {
	h := newIntegrationHydra(t)
	baseURL := startIntegrationAuthServer(t, h)

	for _, role := range biz.SupportedRoles {
		role := role
		t.Run(role, func(t *testing.T) {
			status, login := postIntegrationJSON(t, baseURL+"/api/v1/auth/login", map[string]any{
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

			status, refreshed := postIntegrationJSON(t, baseURL+"/api/v1/auth/refresh", map[string]any{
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
			hasIDToken := false
			if idToken, ok := login["id_token"].(string); ok && idToken != "" {
				logoutBody["id_token_hint"] = idToken
				hasIDToken = true
			}
			status, logout := postIntegrationJSON(t, baseURL+"/api/v1/auth/logout", logoutBody)
			if status != http.StatusOK {
				t.Fatalf("logout HTTP %d: %v", status, logout)
			}
			if logout["status"] != "ok" {
				t.Fatalf("unexpected logout response: %v", logout)
			}
			if logout["subject"] != subject {
				t.Fatalf("logout subject = %v, want %s", logout["subject"], subject)
			}
			logoutURL := fmt.Sprint(logout["logout_url"])
			if hasIDToken {
				// RP-initiated logout URL must be returned when id_token_hint +
				// post_logout_redirect_uri are supplied.
				if !strings.Contains(logoutURL, "/oauth2/sessions/logout?") ||
					!strings.Contains(logoutURL, "id_token_hint=") ||
					!strings.Contains(logoutURL, "post_logout_redirect_uri=") {
					t.Fatalf("logout_url is not RP-initiated: %q", logoutURL)
				}
			}

			intro = h.introspect(t, newAccess)
			if active, _ := intro["active"].(bool); active {
				t.Fatalf("access token still active after logout: %v", intro)
			}

			status, after := postIntegrationJSON(t, baseURL+"/api/v1/auth/refresh", map[string]any{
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

type mailpitMessageSummary struct {
	ID      string `json:"ID"`
	Subject string `json:"Subject"`
	To      []struct {
		Name    string `json:"Name"`
		Address string `json:"Address"`
	} `json:"To"`
}

type mailpitMessagesResponse struct {
	Messages []mailpitMessageSummary `json:"messages"`
}

type mailpitMessageDetail struct {
	ID      string `json:"ID"`
	Subject string `json:"Subject"`
	Text    string `json:"Text"`
	HTML    string `json:"HTML"`
}

func mailpitURL(path string) string {
	base := strings.TrimRight(envOr("AUTH_E2E_MAILPIT_URL", "http://127.0.0.1:8026"), "/")
	return base + path
}

func mailpitClear(t *testing.T) {
	t.Helper()
	req, err := http.NewRequest(http.MethodDelete, mailpitURL("/api/v1/messages"), nil)
	if err != nil {
		t.Fatalf("build mailpit clear request: %v", err)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("Mailpit API %s unreachable (start COMPOSE_PROFILES=sso,email): %v", mailpitURL(""), err)
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		raw, _ := io.ReadAll(resp.Body)
		t.Fatalf("Mailpit clear HTTP %d: %s", resp.StatusCode, raw)
	}
}

func mailpitList(t *testing.T) mailpitMessagesResponse {
	t.Helper()
	resp, err := http.Get(mailpitURL("/api/v1/messages"))
	if err != nil {
		t.Fatalf("Mailpit API %s unreachable: %v", mailpitURL(""), err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("Mailpit list HTTP %d: %s", resp.StatusCode, raw)
	}
	var out mailpitMessagesResponse
	if err := json.Unmarshal(raw, &out); err != nil {
		t.Fatalf("decode mailpit list: %v body=%s", err, raw)
	}
	return out
}

func mailpitDetail(t *testing.T, id string) mailpitMessageDetail {
	t.Helper()
	resp, err := http.Get(mailpitURL("/api/v1/message/" + url.PathEscape(id)))
	if err != nil {
		t.Fatalf("Mailpit detail: %v", err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("Mailpit detail HTTP %d: %s", resp.StatusCode, raw)
	}
	var out mailpitMessageDetail
	if err := json.Unmarshal(raw, &out); err != nil {
		t.Fatalf("decode mailpit detail: %v body=%s", err, raw)
	}
	return out
}

func waitForResetEmail(t *testing.T, recipient string, timeout time.Duration) mailpitMessageDetail {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for {
		for _, msg := range mailpitList(t).Messages {
			matchesRecipient := false
			for _, to := range msg.To {
				if strings.EqualFold(to.Address, recipient) {
					matchesRecipient = true
				}
			}
			if !matchesRecipient || msg.Subject != "Atur Ulang Kata Sandi EduLink" {
				continue
			}
			return mailpitDetail(t, msg.ID)
		}
		if time.Now().After(deadline) {
			t.Fatalf("reset email for %s not captured by Mailpit within %s", recipient, timeout)
		}
		time.Sleep(250 * time.Millisecond)
	}
}

var resetLinkPattern = regexp.MustCompile(`http://demo\.localhost:4321/auth/forgot-password\?token=([A-Za-z0-9_-]+)`)

func TestIntegrationForgotPasswordAgainstRealPlunkAndHydra(t *testing.T) {
	h := newIntegrationHydra(t)
	baseURL := startIntegrationAuthServer(t, h)
	mailpitClear(t)

	// Unknown accounts get the same generic response and never receive email.
	status, unknownResp := postIntegrationJSON(t, baseURL+"/api/v1/auth/forgot-password", map[string]any{
		"tenant": "demo",
		"email":  "nobody@demo.sch.id",
	})
	if status != http.StatusOK || unknownResp["status"] != "ok" || unknownResp["message"] != biz.ForgotPasswordMessage {
		t.Fatalf("unknown forgot-password = %d %v", status, unknownResp)
	}
	time.Sleep(1500 * time.Millisecond)
	if msgs := mailpitList(t).Messages; len(msgs) != 0 {
		t.Fatalf("unknown account should not send email, Mailpit has %d messages", len(msgs))
	}

	status, forgotResp := postIntegrationJSON(t, baseURL+"/api/v1/auth/forgot-password", map[string]any{
		"tenant": "demo",
		"email":  "teacher@demo.sch.id",
	})
	if status != http.StatusOK || forgotResp["status"] != "ok" || forgotResp["message"] != biz.ForgotPasswordMessage {
		t.Fatalf("forgot-password = %d %v", status, forgotResp)
	}

	mail := waitForResetEmail(t, "teacher@demo.sch.id", 20*time.Second)
	body := mail.HTML + "\n" + mail.Text
	for _, want := range []string{
		"Atur Ulang Kata Sandi",
		"teacher@demo.sch.id",
		"demo",
		"hanya dapat digunakan",
		"jangan bagikan tautan",
		"http://demo.localhost:4321/auth/login",
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("rendered reset email missing expected content %q: %q", want, body)
		}
	}
	match := resetLinkPattern.FindStringSubmatch(body)
	if len(match) != 2 {
		t.Fatalf("reset link not found in captured email body: %q", body)
	}
	token := match[1]

	// Existing credentials still work before the reset completes.
	status, login := postIntegrationJSON(t, baseURL+"/api/v1/auth/login", map[string]any{
		"tenant": "demo", "identifier": "teacher@demo.sch.id", "password": "demo-password", "role": "teacher",
	})
	if status != http.StatusOK {
		t.Fatalf("login before reset = %d %v", status, login)
	}

	newPassword := fmt.Sprintf("E2E-New-Password-%d", time.Now().UnixNano())
	status, resetResp := postIntegrationJSON(t, baseURL+"/api/v1/auth/reset-password", map[string]any{
		"token":    token,
		"password": newPassword,
	})
	if status != http.StatusOK || resetResp["status"] != "ok" {
		t.Fatalf("reset-password = %d %v", status, resetResp)
	}

	status, oldLogin := postIntegrationJSON(t, baseURL+"/api/v1/auth/login", map[string]any{
		"tenant": "demo", "identifier": "teacher@demo.sch.id", "password": "demo-password", "role": "teacher",
	})
	if status != http.StatusUnauthorized || oldLogin["reason"] != "BAD_CREDENTIALS" {
		t.Fatalf("login with old password after reset = %d %v", status, oldLogin)
	}
	status, newLogin := postIntegrationJSON(t, baseURL+"/api/v1/auth/login", map[string]any{
		"tenant": "demo", "identifier": "teacher@demo.sch.id", "password": newPassword, "role": "teacher",
	})
	if status != http.StatusOK || newLogin["role"] != "teacher" {
		t.Fatalf("login with new password after reset = %d %v", status, newLogin)
	}

	status, reused := postIntegrationJSON(t, baseURL+"/api/v1/auth/reset-password", map[string]any{
		"token":    token,
		"password": "Another-Password-2027",
	})
	if status != http.StatusBadRequest || reused["reason"] != "RESET_TOKEN_INVALID" {
		t.Fatalf("reused token = %d %v", status, reused)
	}
}

func TestIntegrationPasswordResetWithPostgresRepository(t *testing.T) {
	h := newIntegrationHydra(t)
	ctx := context.Background()
	dsn := envOr("AUTH_E2E_DATABASE_URL", "postgres://auth:auth@127.0.0.1:5437/edulink_auth?sslmode=disable")
	repo, err := data.NewPostgresUserRepository(ctx, dsn)
	if err != nil {
		t.Fatalf("connect auth Postgres %s (start COMPOSE_PROFILES=sso,email docker compose up -d auth-postgres): %v", dsn, err)
	}
	t.Cleanup(repo.Close)
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatalf("open test pool: %v", err)
	}
	t.Cleanup(pool.Close)

	suffix := time.Now().UnixNano()
	userID := fmt.Sprintf("e2e00000-0000-4000-8000-%012x", uint64(suffix)&0xffffffffffff)
	email := fmt.Sprintf("reset-pg-%d@demo.sch.id", suffix)
	_, err = pool.Exec(ctx, `
		INSERT INTO auth_users (id, organization_id, tenant, email, full_name, password_hash, roles, is_active)
		VALUES ($1::uuid, '10000000-0000-4000-8000-000000000001'::uuid, 'demo', $2, 'E2E reset user', $3, ARRAY['teacher'], TRUE)`,
		userID, email, data.DevPasswordHash)
	if err != nil {
		t.Fatalf("insert test user: %v", err)
	}
	t.Cleanup(func() {
		_, _ = pool.Exec(context.Background(), `DELETE FROM auth_users WHERE id = $1::uuid`, userID)
	})

	baseURL := startIntegrationAuthServerWithRepo(t, h, repo, nil)
	mailpitClear(t)

	status, forgot := postIntegrationJSON(t, baseURL+"/api/v1/auth/forgot-password", map[string]any{
		"tenant": "demo",
		"email":  email,
	})
	if status != http.StatusOK || forgot["message"] != biz.ForgotPasswordMessage {
		t.Fatalf("forgot-password = %d %v", status, forgot)
	}
	mail := waitForResetEmail(t, email, 20*time.Second)
	body := mail.HTML + "\n" + mail.Text
	match := resetLinkPattern.FindStringSubmatch(body)
	if len(match) != 2 {
		t.Fatalf("reset link not found in captured email body: %q", body)
	}
	token := match[1]

	var tokenHash string
	var consumedAt *time.Time
	if err := pool.QueryRow(ctx, `
		SELECT token_hash, consumed_at FROM auth_password_reset_tokens WHERE user_id = $1::uuid`,
		userID).Scan(&tokenHash, &consumedAt); err != nil {
		t.Fatalf("query stored reset token: %v", err)
	}
	sum := sha256.Sum256([]byte(token))
	if want := hex.EncodeToString(sum[:]); tokenHash != want || tokenHash == token {
		t.Fatalf("stored token hash = %q, want sha256 %q (raw token must not be stored)", tokenHash, want)
	}
	if consumedAt != nil {
		t.Fatalf("new reset token should not be consumed yet")
	}

	// Cooldown suppresses a second token insertion within the cooldown window.
	status, secondForgot := postIntegrationJSON(t, baseURL+"/api/v1/auth/forgot-password", map[string]any{
		"tenant": "demo",
		"email":  email,
	})
	if status != http.StatusOK || secondForgot["message"] != biz.ForgotPasswordMessage {
		t.Fatalf("cooldown forgot-password = %d %v", status, secondForgot)
	}
	var tokenCount int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM auth_password_reset_tokens WHERE user_id = $1::uuid`, userID).Scan(&tokenCount); err != nil {
		t.Fatalf("count reset tokens: %v", err)
	}
	if tokenCount != 1 {
		t.Fatalf("cooldown inserted extra tokens: count = %d", tokenCount)
	}

	newPassword := fmt.Sprintf("Pg-Reset-Password-%d", suffix)
	status, resetResp := postIntegrationJSON(t, baseURL+"/api/v1/auth/reset-password", map[string]any{
		"token":    token,
		"password": newPassword,
	})
	if status != http.StatusOK || resetResp["status"] != "ok" {
		t.Fatalf("reset-password = %d %v", status, resetResp)
	}

	var passwordHash string
	if err := pool.QueryRow(ctx, `
		SELECT password_hash FROM auth_users WHERE id = $1::uuid`, userID).Scan(&passwordHash); err != nil {
		t.Fatalf("query updated password hash: %v", err)
	}
	if passwordHash == data.DevPasswordHash || !strings.HasPrefix(passwordHash, "$argon2id$") {
		t.Fatalf("password hash was not updated with Argon2id: %q", passwordHash)
	}
	if err := pool.QueryRow(ctx, `
		SELECT consumed_at FROM auth_password_reset_tokens WHERE user_id = $1::uuid`, userID).Scan(&consumedAt); err != nil {
		t.Fatalf("query consumed token: %v", err)
	}
	if consumedAt == nil {
		t.Fatalf("reset token should be marked consumed")
	}

	status, oldLogin := postIntegrationJSON(t, baseURL+"/api/v1/auth/login", map[string]any{
		"tenant": "demo", "identifier": email, "password": "demo-password", "role": "teacher",
	})
	if status != http.StatusUnauthorized || oldLogin["reason"] != "BAD_CREDENTIALS" {
		t.Fatalf("login with old password after Postgres reset = %d %v", status, oldLogin)
	}
	status, newLogin := postIntegrationJSON(t, baseURL+"/api/v1/auth/login", map[string]any{
		"tenant": "demo", "identifier": email, "password": newPassword, "role": "teacher",
	})
	if status != http.StatusOK || newLogin["role"] != "teacher" {
		t.Fatalf("login with new password after Postgres reset = %d %v", status, newLogin)
	}
	status, reused := postIntegrationJSON(t, baseURL+"/api/v1/auth/reset-password", map[string]any{
		"token":    token,
		"password": "Another-Password-2027",
	})
	if status != http.StatusBadRequest || reused["reason"] != "RESET_TOKEN_INVALID" {
		t.Fatalf("reused Postgres token = %d %v", status, reused)
	}
}

func TestIntegrationIntrospectionContractAndSessionRevoke(t *testing.T) {
	h := newIntegrationHydra(t)
	baseURL := startIntegrationAuthServer(t, h)

	status, login := postIntegrationJSON(t, baseURL+"/api/v1/auth/login", map[string]any{
		"tenant": "demo", "identifier": "teacher@demo.sch.id",
		"password": "demo-password", "role": "teacher", "device": "e2e-laptop",
	})
	if status != http.StatusOK {
		t.Fatalf("login HTTP %d: %v", status, login)
	}
	token := fmt.Sprint(login["access_token"])
	secondStatus, second := postIntegrationJSON(t, baseURL+"/api/v1/auth/login", map[string]any{
		"tenant": "demo", "identifier": "teacher@demo.sch.id",
		"password": "demo-password", "role": "teacher", "device": "e2e-phone",
	})
	if secondStatus != http.StatusOK {
		t.Fatalf("second login HTTP %d: %v", secondStatus, second)
	}
	secondToken := fmt.Sprint(second["access_token"])
	secondSession := fmt.Sprint(second["session_id"])

	status, claims := postIntegrationJSON(t, baseURL+"/api/v1/auth/introspect", map[string]any{"token": token})
	if status != http.StatusOK || claims["active"] != true {
		t.Fatalf("auth introspect HTTP %d: %v", status, claims)
	}
	if claims["sub"] != login["subject"] || claims["org"] != login["organization_id"] ||
		claims["org_id"] != login["organization_id"] || claims["tenant"] != "demo" ||
		claims["email"] != "teacher@demo.sch.id" || claims["role"] != "teacher" {
		t.Fatalf("normalized introspection claims mismatch: %v", claims)
	}
	for _, key := range []string{"roles", "schools", "accessible_schools", "classes"} {
		if _, ok := claims[key].([]any); !ok {
			t.Fatalf("introspection claim %q must be an array: %v", key, claims[key])
		}
	}

	status, me := postIntegrationJSONAllowGET(t, baseURL+"/api/v1/auth/me", token)
	if status != http.StatusOK || me["user_id"] != login["subject"] {
		t.Fatalf("me HTTP %d: %v", status, me)
	}

	// Sessions expose Hydra source + mapped Hydra session id.
	status, sessionsResp := postIntegrationJSONAllowGET(t, baseURL+"/api/v1/auth/sessions", token)
	if status != http.StatusOK {
		t.Fatalf("sessions HTTP %d: %v", status, sessionsResp)
	}
	var secondHydraSID string
	sessions, _ := sessionsResp["sessions"].([]any)
	for _, raw := range sessions {
		row, _ := raw.(map[string]any)
		if row["id"] == secondSession {
			if row["source"] != "hydra" {
				t.Fatalf("second session source = %v, want hydra", row["source"])
			}
			secondHydraSID = fmt.Sprint(row["hydra_session_id"])
			if secondHydraSID == "" || secondHydraSID == "<nil>" {
				t.Fatalf("second session missing hydra_session_id: %v", row)
			}
		}
	}
	if secondHydraSID == "" {
		t.Fatalf("second session not found in list: %v", sessionsResp)
	}

	// Warm the introspection cache for the second token, then revoke it.
	if st, claims := postIntegrationJSON(t, baseURL+"/api/v1/auth/introspect", map[string]any{"token": secondToken}); st != http.StatusOK || claims["active"] != true {
		t.Fatalf("second token should start active: %d %v", st, claims)
	}

	req, err := http.NewRequest(http.MethodPost, baseURL+"/api/v1/auth/sessions/"+secondSession+"/revoke", nil)
	if err != nil {
		t.Fatalf("build revoke: %v", err)
	}
	req.Header.Set("Authorization", "Bearer "+token)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("revoke request: %v", err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("revoke session HTTP %d", resp.StatusCode)
	}
	status, revokedClaims := postIntegrationJSON(t, baseURL+"/api/v1/auth/introspect", map[string]any{"token": secondToken})
	if status != http.StatusOK || revokedClaims["active"] != false {
		t.Fatalf("revoked session token should be inactive: %d %v", status, revokedClaims)
	}
	status, activeClaims := postIntegrationJSON(t, baseURL+"/api/v1/auth/introspect", map[string]any{"token": token})
	if status != http.StatusOK || activeClaims["active"] != true {
		t.Fatalf("current session token should stay active: %d %v", status, activeClaims)
	}
}

func legacyHS256Token(t *testing.T, secret string, claims map[string]any) string {
	t.Helper()
	header := base64.RawURLEncoding.EncodeToString([]byte(`{"alg":"HS256","typ":"JWT"}`))
	raw, err := json.Marshal(claims)
	if err != nil {
		t.Fatalf("marshal legacy claims: %v", err)
	}
	payload := base64.RawURLEncoding.EncodeToString(raw)
	mac := hmac.New(sha256.New, []byte(secret))
	_, _ = mac.Write([]byte(header + "." + payload))
	sig := base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
	return header + "." + payload + "." + sig
}

func TestIntegrationSessionLifecycleLegacyAndHydra(t *testing.T) {
	h := newIntegrationHydra(t)
	const (
		teacherID = "00000000-0000-0000-0000-000000000109"
		orgID     = "00000000-0000-0000-0000-000000000001"
		legacyID  = "66666666-6666-4666-8666-666666666666"
		legacySec = "legacy-e2e-secret"
	)
	now := time.Now().UTC()
	repo := data.NewMemoryUserRepository(data.DemoUsers())
	if err := repo.CreateSession(context.Background(), &biz.Session{
		ID: legacyID, UserID: teacherID, OrganizationID: orgID, Tenant: "demo",
		Device: "legacy-browser", IP: "10.1.0.9", Source: biz.SessionSourceLegacy,
		CreatedAt: now.Add(-time.Hour), LastSeenAt: now, ExpiresAt: now.Add(24 * time.Hour),
	}); err != nil {
		t.Fatalf("create legacy session: %v", err)
	}
	baseURL := startIntegrationAuthServerWithRepo(t, h, repo, nil, biz.WithLegacyJWT(legacySec, "edulink"))

	legacyToken := legacyHS256Token(t, legacySec, map[string]any{
		"sub": teacherID, "org": orgID, "tenant": "demo", "email": "teacher@demo.sch.id",
		"name": "Demo teacher", "role": "teacher", "roles": []string{"teacher"},
		"sid": legacyID, "iss": "edulink", "typ": "access",
		"iat": now.Unix(), "exp": now.Add(15 * time.Minute).Unix(),
	})
	status, claims := postIntegrationJSON(t, baseURL+"/api/v1/auth/introspect", map[string]any{"token": legacyToken})
	if status != http.StatusOK || claims["active"] != true {
		t.Fatalf("legacy token introspect = %d %v", status, claims)
	}

	status, login := postIntegrationJSON(t, baseURL+"/api/v1/auth/login", map[string]any{
		"tenant": "demo", "identifier": "teacher@demo.sch.id",
		"password": "demo-password", "role": "teacher", "device": "hydra-laptop",
	})
	if status != http.StatusOK {
		t.Fatalf("hydra login = %d %v", status, login)
	}
	token := fmt.Sprint(login["access_token"])
	hydraSession := fmt.Sprint(login["session_id"])

	status, sessionsResp := postIntegrationJSONAllowGET(t, baseURL+"/api/v1/auth/sessions", token)
	if status != http.StatusOK {
		t.Fatalf("sessions = %d %v", status, sessionsResp)
	}
	sourceByID := map[string]map[string]any{}
	list, _ := sessionsResp["sessions"].([]any)
	for _, raw := range list {
		row, _ := raw.(map[string]any)
		sourceByID[fmt.Sprint(row["id"])] = row
	}
	legacyRow := sourceByID[legacyID]
	hydraRow := sourceByID[hydraSession]
	if legacyRow == nil || legacyRow["source"] != "legacy" {
		t.Fatalf("legacy session row = %v", legacyRow)
	}
	if hydraRow == nil || hydraRow["source"] != "hydra" || fmt.Sprint(hydraRow["hydra_session_id"]) == "" {
		t.Fatalf("hydra session row = %v", hydraRow)
	}

	// Revoke legacy session through unified service: local only, legacy token dies.
	req, err := http.NewRequest(http.MethodPost, baseURL+"/api/v1/auth/sessions/"+legacyID+"/revoke", nil)
	req.Header.Set("Authorization", "Bearer "+token)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("revoke legacy request: %v", err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("revoke legacy HTTP %d", resp.StatusCode)
	}
	if st, claims := postIntegrationJSON(t, baseURL+"/api/v1/auth/introspect", map[string]any{"token": legacyToken}); st != http.StatusOK || claims["active"] != false {
		t.Fatalf("legacy token should be inactive after revoke: %d %v", st, claims)
	}

	// Revoke current Hydra session and confirm token becomes inactive via cache purge.
	req, err = http.NewRequest(http.MethodPost, baseURL+"/api/v1/auth/sessions/"+hydraSession+"/revoke", nil)
	req.Header.Set("Authorization", "Bearer "+token)
	resp, err = http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("revoke hydra request: %v", err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("revoke hydra HTTP %d", resp.StatusCode)
	}
	if st, claims := postIntegrationJSON(t, baseURL+"/api/v1/auth/introspect", map[string]any{"token": token}); st != http.StatusOK || claims["active"] != false {
		t.Fatalf("hydra token should be inactive after revoke: %d %v", st, claims)
	}
}

func postIntegrationJSONAllowGET(t *testing.T, endpoint, token string) (int, map[string]any) {
	t.Helper()
	req, err := http.NewRequest(http.MethodGet, endpoint, nil)
	if err != nil {
		t.Fatalf("build request: %v", err)
	}
	req.Header.Set("Authorization", "Bearer "+token)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("GET %s: %v", endpoint, err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)
	out := map[string]any{}
	_ = json.Unmarshal(raw, &out)
	return resp.StatusCode, out
}

func TestIntegrationRoleSyncInvalidatesStaleTokens(t *testing.T) {
	h := newIntegrationHydra(t)
	baseURL := startIntegrationAuthServer(t, h)

	status, login := postIntegrationJSON(t, baseURL+"/api/v1/auth/login", map[string]any{
		"tenant": "demo", "identifier": "teacher@demo.sch.id",
		"password": "demo-password", "role": "teacher",
	})
	if status != http.StatusOK {
		t.Fatalf("login HTTP %d: %v", status, login)
	}
	oldToken := fmt.Sprint(login["access_token"])
	userID := fmt.Sprint(login["subject"])

	req, err := http.NewRequest(http.MethodPost, baseURL+"/api/v1/auth/internal/roles/sync", bytes.NewReader([]byte(fmt.Sprintf(
		`{"user_id":%q,"organization_id":%q,"roles":["owner","teacher"],"schools":["school-1"],"classes":["class-1"]}`,
		userID, fmt.Sprint(login["organization_id"])))))
	if err != nil {
		t.Fatalf("build sync request: %v", err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Internal-Secret", "dev-only-auth-internal-secret-change-me")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("sync roles: %v", err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("sync roles HTTP %d", resp.StatusCode)
	}

	status, stale := postIntegrationJSON(t, baseURL+"/api/v1/auth/introspect", map[string]any{"token": oldToken})
	if status != http.StatusOK || stale["active"] != false {
		t.Fatalf("old token must be inactive after role sync: %d %v", status, stale)
	}

	status, relogin := postIntegrationJSON(t, baseURL+"/api/v1/auth/login", map[string]any{
		"tenant": "demo", "identifier": "teacher@demo.sch.id",
		"password": "demo-password", "role": "owner",
	})
	if status != http.StatusOK {
		t.Fatalf("relogin HTTP %d: %v", status, relogin)
	}
	status, fresh := postIntegrationJSON(t, baseURL+"/api/v1/auth/introspect", map[string]any{
		"token": fmt.Sprint(relogin["access_token"]),
	})
	if status != http.StatusOK || fresh["active"] != true {
		t.Fatalf("fresh token after role sync = %d %v", status, fresh)
	}
	roles, _ := fresh["roles"].([]any)
	foundOwner := false
	for _, r := range roles {
		if r == "owner" {
			foundOwner = true
		}
	}
	if !foundOwner {
		t.Fatalf("fresh token roles = %v, want owner", fresh["roles"])
	}
}

func TestIntegrationAuthBrowserHardeningHeaders(t *testing.T) {
	h := newIntegrationHydra(t)
	baseURL := startIntegrationAuthServer(t, h)
	loginBody := `{"tenant":"demo","identifier":"teacher@demo.sch.id","password":"demo-password","role":"teacher"}`

	do := func(method, path, body string, headers map[string]string) (int, http.Header, map[string]any) {
		t.Helper()
		req, err := http.NewRequest(method, baseURL+path, strings.NewReader(body))
		if err != nil {
			t.Fatalf("request: %v", err)
		}
		if body != "" {
			req.Header.Set("Content-Type", "application/json")
		}
		for k, v := range headers {
			req.Header.Set(k, v)
		}
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatalf("%s %s: %v", method, path, err)
		}
		defer resp.Body.Close()
		raw, _ := io.ReadAll(resp.Body)
		var out map[string]any
		_ = json.Unmarshal(raw, &out)
		return resp.StatusCode, resp.Header, out
	}

	status, headers, out := do(http.MethodPost, "/api/v1/auth/login", loginBody, map[string]string{
		"Origin": "https://evil.example",
	})
	if status != http.StatusForbidden || out["reason"] != "ORIGIN_INVALID" {
		t.Fatalf("cross-origin real login = %d %v", status, out)
	}
	if !strings.Contains(headers.Get("Cache-Control"), "no-store") || headers.Get("Pragma") != "no-cache" {
		t.Fatalf("cross-origin response missing no-store: %v", headers)
	}

	status, headers, out = do(http.MethodPost, "/api/v1/auth/login", loginBody, map[string]string{
		"Origin": "http://localhost:4321",
	})
	if status != http.StatusOK || out["access_token"] == nil {
		t.Fatalf("allowed-origin real login = %d %v", status, out)
	}
	if !strings.Contains(headers.Get("Cache-Control"), "no-store") || headers.Get("Vary") != "Cookie" {
		t.Fatalf("real login response missing no-store: %v", headers)
	}

	status, headers, out = do(http.MethodGet, "/api/v1/auth/logout", "", map[string]string{
		"Origin": "http://localhost:4321",
	})
	if status != http.StatusMethodNotAllowed || out["reason"] != "METHOD_NOT_ALLOWED" {
		t.Fatalf("GET logout = %d %v", status, out)
	}
	if !strings.Contains(headers.Get("Cache-Control"), "no-store") {
		t.Fatalf("GET logout missing no-store: %v", headers)
	}
}
