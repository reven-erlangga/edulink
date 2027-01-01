package service_test

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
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

type fakeHydra struct {
	srv      *httptest.Server
	mu       sync.Mutex
	seq      int
	clientID string
	secret   string

	loginStates      map[string]*fakeLoginState
	consentStates    map[string]*fakeConsentState
	loginVerifiers   map[string]*fakeConsentState
	consentVerifiers map[string]*fakeCode
	codes            map[string]*fakeCode
	tokens           map[string]*fakeToken
	deleted          []string
}

type fakeLoginState struct {
	challenge     string
	state         string
	redirectURI   string
	codeChallenge string
	subject       string
	claims        map[string]string
}

type fakeConsentState struct {
	challenge string
	login     *fakeLoginState
}

type fakeCode struct {
	value         string
	login         *fakeLoginState
	codeChallenge string
	used          bool
}

type fakeToken struct {
	value   string
	kind    string
	subject string
	claims  map[string]string
	active  bool
	pairSeq int
}

func newFakeHydra(t *testing.T, clientID, secret string) *fakeHydra {
	t.Helper()
	f := &fakeHydra{
		clientID:         clientID,
		secret:           secret,
		loginStates:      map[string]*fakeLoginState{},
		consentStates:    map[string]*fakeConsentState{},
		loginVerifiers:   map[string]*fakeConsentState{},
		consentVerifiers: map[string]*fakeCode{},
		codes:            map[string]*fakeCode{},
		tokens:           map[string]*fakeToken{},
	}
	mux := http.NewServeMux()
	mux.HandleFunc("/oauth2/auth", f.handleAuthorize)
	mux.HandleFunc("/admin/oauth2/auth/requests/login/accept", f.handleAcceptLogin)
	mux.HandleFunc("/admin/oauth2/auth/requests/consent", f.handleGetConsent)
	mux.HandleFunc("/admin/oauth2/auth/requests/consent/accept", f.handleAcceptConsent)
	mux.HandleFunc("/oauth2/token", f.handleToken)
	mux.HandleFunc("/oauth2/revoke", f.handleRevoke)
	mux.HandleFunc("/admin/oauth2/introspect", f.handleIntrospect)
	mux.HandleFunc("/admin/oauth2/auth/sessions/login", f.handleDeleteLoginSessions)
	f.srv = httptest.NewServer(mux)
	t.Cleanup(f.srv.Close)
	return f
}

func (f *fakeHydra) nextID(prefix string) string {
	f.seq++
	return fmt.Sprintf("%s-%d", prefix, f.seq)
}

func (f *fakeHydra) requireBasicAuth(w http.ResponseWriter, r *http.Request) bool {
	id, secret, ok := r.BasicAuth()
	if !ok || id != f.clientID || secret != f.secret {
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = w.Write([]byte(`{"error":"invalid_client"}`))
		return false
	}
	return true
}

func (f *fakeHydra) handleAuthorize(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	f.mu.Lock()
	if verifier := q.Get("login_verifier"); verifier != "" {
		consent, ok := f.loginVerifiers[verifier]
		f.mu.Unlock()
		if !ok {
			http.Error(w, "unknown login verifier", http.StatusBadRequest)
			return
		}
		http.Redirect(w, r, f.srv.URL+"/consent?consent_challenge="+url.QueryEscape(consent.challenge), http.StatusFound)
		return
	}
	if verifier := q.Get("consent_verifier"); verifier != "" {
		code, ok := f.consentVerifiers[verifier]
		f.mu.Unlock()
		if !ok {
			http.Error(w, "unknown consent verifier", http.StatusBadRequest)
			return
		}
		u, _ := url.Parse(code.login.redirectURI)
		cq := u.Query()
		cq.Set("code", code.value)
		cq.Set("state", code.login.state)
		u.RawQuery = cq.Encode()
		http.Redirect(w, r, u.String(), http.StatusSeeOther)
		return
	}
	state := &fakeLoginState{
		challenge:     f.nextID("login"),
		state:         q.Get("state"),
		redirectURI:   q.Get("redirect_uri"),
		codeChallenge: q.Get("code_challenge"),
		claims:        map[string]string{},
	}
	f.loginStates[state.challenge] = state
	f.mu.Unlock()
	http.Redirect(w, r, "http://login.example/auth/hydra/login?login_challenge="+url.QueryEscape(state.challenge), http.StatusFound)
}

func (f *fakeHydra) handleAcceptLogin(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPut {
		http.Error(w, "method", http.StatusMethodNotAllowed)
		return
	}
	var body struct {
		Subject string         `json:"subject"`
		Session map[string]any `json:"session"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		http.Error(w, "bad json", http.StatusBadRequest)
		return
	}
	challenge := r.URL.Query().Get("login_challenge")
	f.mu.Lock()
	login, ok := f.loginStates[challenge]
	if !ok {
		f.mu.Unlock()
		http.Error(w, "unknown login challenge", http.StatusNotFound)
		return
	}
	login.subject = body.Subject
	login.claims = extractFlatClaims(body.Session)
	consent := &fakeConsentState{challenge: f.nextID("consent"), login: login}
	f.consentStates[consent.challenge] = consent
	loginVerifier := f.nextID("login-verifier")
	f.loginVerifiers[loginVerifier] = consent
	redirect := f.srv.URL + "/oauth2/auth?login_verifier=" + url.QueryEscape(loginVerifier)
	f.mu.Unlock()
	_ = json.NewEncoder(w).Encode(map[string]string{"redirect_to": redirect})
}

func extractFlatClaims(session map[string]any) map[string]string {
	out := map[string]string{}
	for _, key := range []string{"access_token", "id_token"} {
		if nested, ok := session[key].(map[string]any); ok {
			for k, v := range nested {
				if s, ok := v.(string); ok {
					out[k] = s
				}
			}
			return out
		}
	}
	return out
}

func (f *fakeHydra) handleGetConsent(w http.ResponseWriter, r *http.Request) {
	challenge := r.URL.Query().Get("consent_challenge")
	f.mu.Lock()
	_, ok := f.consentStates[challenge]
	f.mu.Unlock()
	if !ok {
		http.Error(w, "unknown consent challenge", http.StatusNotFound)
		return
	}
	_ = json.NewEncoder(w).Encode(map[string]any{
		"requested_scope":                 []string{"openid", "offline_access"},
		"requested_access_token_audience": []string{"https://api.edulink.id"},
	})
}

func (f *fakeHydra) handleAcceptConsent(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPut {
		http.Error(w, "method", http.StatusMethodNotAllowed)
		return
	}
	challenge := r.URL.Query().Get("consent_challenge")
	f.mu.Lock()
	consent, ok := f.consentStates[challenge]
	if !ok {
		f.mu.Unlock()
		http.Error(w, "unknown consent challenge", http.StatusNotFound)
		return
	}
	code := &fakeCode{
		value:         f.nextID("code"),
		login:         consent.login,
		codeChallenge: consent.login.codeChallenge,
	}
	f.codes[code.value] = code
	consentVerifier := f.nextID("consent-verifier")
	f.consentVerifiers[consentVerifier] = code
	redirect := f.srv.URL + "/oauth2/auth?consent_verifier=" + url.QueryEscape(consentVerifier)
	f.mu.Unlock()
	_ = json.NewEncoder(w).Encode(map[string]string{"redirect_to": redirect})
}

func (f *fakeHydra) handleToken(w http.ResponseWriter, r *http.Request) {
	if !f.requireBasicAuth(w, r) {
		return
	}
	if err := r.ParseForm(); err != nil {
		http.Error(w, "bad form", http.StatusBadRequest)
		return
	}
	grant := r.Form.Get("grant_type")
	f.mu.Lock()
	defer f.mu.Unlock()
	switch grant {
	case "authorization_code":
		code, ok := f.codes[r.Form.Get("code")]
		if !ok || code.used {
			writeOAuthError(w, "invalid_grant")
			return
		}
		sum := sha256.Sum256([]byte(r.Form.Get("code_verifier")))
		if base64.RawURLEncoding.EncodeToString(sum[:]) != code.codeChallenge {
			writeOAuthError(w, "invalid_grant")
			return
		}
		code.used = true
		writeJSON(w, f.issueTokens(code.login.subject, code.login.claims))
	case "refresh_token":
		record, ok := f.tokens[r.Form.Get("refresh_token")]
		if !ok || !record.active || record.kind != "refresh" {
			writeOAuthError(w, "invalid_grant")
			return
		}
		record.active = false
		writeJSON(w, f.issueTokens(record.subject, record.claims))
	default:
		writeOAuthError(w, "unsupported_grant_type")
	}
}

func (f *fakeHydra) issueTokens(subject string, claims map[string]string) map[string]any {
	seq := f.seq + 1
	access := fmt.Sprintf("access-%d", seq)
	refresh := fmt.Sprintf("refresh-%d", seq)
	idToken := fmt.Sprintf("id-%d", seq)
	f.seq++
	f.tokens[access] = &fakeToken{value: access, kind: "access", subject: subject, claims: claims, active: true}
	f.tokens[refresh] = &fakeToken{value: refresh, kind: "refresh", subject: subject, claims: claims, active: true}
	return map[string]any{
		"access_token":  access,
		"refresh_token": refresh,
		"id_token":      idToken,
		"token_type":    "bearer",
		"scope":         "openid offline_access",
		"expires_in":    900,
	}
}

func (f *fakeHydra) handleRevoke(w http.ResponseWriter, r *http.Request) {
	if !f.requireBasicAuth(w, r) {
		return
	}
	_ = r.ParseForm()
	f.mu.Lock()
	if tok, ok := f.tokens[r.Form.Get("token")]; ok {
		tok.active = false
	}
	f.mu.Unlock()
	w.WriteHeader(http.StatusOK)
}

func (f *fakeHydra) handleIntrospect(w http.ResponseWriter, r *http.Request) {
	if !f.requireBasicAuth(w, r) {
		return
	}
	_ = r.ParseForm()
	f.mu.Lock()
	tok, ok := f.tokens[r.Form.Get("token")]
	f.mu.Unlock()
	if !ok || !tok.active {
		writeJSON(w, map[string]any{"active": false})
		return
	}
	writeJSON(w, map[string]any{
		"active": true,
		"sub":    tok.subject,
		"scope":  "openid offline_access",
		"exp":    time.Now().Add(15 * time.Minute).Unix(),
	})
}

func (f *fakeHydra) handleDeleteLoginSessions(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodDelete {
		http.Error(w, "method", http.StatusMethodNotAllowed)
		return
	}
	f.mu.Lock()
	f.deleted = append(f.deleted, r.URL.Query().Get("subject"))
	f.mu.Unlock()
	w.WriteHeader(http.StatusNoContent)
}

func (f *fakeHydra) activeToken(token string) bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	t, ok := f.tokens[token]
	return ok && t.active
}

func (f *fakeHydra) deletedSubject(subject string) bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, s := range f.deleted {
		if s == subject {
			return true
		}
	}
	return false
}

func writeOAuthError(w http.ResponseWriter, code string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusBadRequest)
	_ = json.NewEncoder(w).Encode(map[string]string{"error": code})
}

func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(v)
}

type featureStack struct {
	baseURL string
	hydra   *fakeHydra
}

func startFeatureStack(t *testing.T) *featureStack {
	t.Helper()
	hydra := newFakeHydra(t, "edulink-auth", "test-secret")
	cfg := conf.Default()
	cfg.Hydra.PublicURL = hydra.srv.URL
	cfg.Hydra.InternalURL = hydra.srv.URL
	cfg.Hydra.AdminURL = hydra.srv.URL
	cfg.Hydra.ClientID = "edulink-auth"
	cfg.Hydra.ClientSecret = "test-secret"
	cfg.Hydra.RedirectURI = "http://localhost:8102/api/v1/auth/callback"
	cfg.Hydra.Timeout = conf.Duration{Duration: 5 * time.Second}
	cfg.Server.Timeout = conf.Duration{Duration: 5 * time.Second}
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
	waitHealthy(t, baseURL+"/healthz")
	t.Cleanup(func() {
		cancel()
		_ = httpSrv.Stop(context.Background())
		<-done
	})
	return &featureStack{baseURL: baseURL, hydra: hydra}
}

func waitHealthy(t *testing.T, endpoint string) {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		resp, err := http.Get(endpoint) //nolint:gosec
		if err == nil {
			resp.Body.Close()
			if resp.StatusCode == http.StatusOK {
				return
			}
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("server at %s did not become healthy", endpoint)
}

func postJSON(t *testing.T, endpoint string, body any) (int, map[string]any) {
	t.Helper()
	raw, err := json.Marshal(body)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	resp, err := http.Post(endpoint, "application/json", strings.NewReader(string(raw))) //nolint:gosec
	if err != nil {
		t.Fatalf("POST %s: %v", endpoint, err)
	}
	defer resp.Body.Close()
	data, _ := io.ReadAll(resp.Body)
	var out map[string]any
	_ = json.Unmarshal(data, &out)
	return resp.StatusCode, out
}

func TestFeatureLoginRefreshLogoutForEveryRole(t *testing.T) {
	stack := startFeatureStack(t)
	client := &http.Client{Timeout: 10 * time.Second}
	_ = client
	for _, role := range biz.SupportedRoles {
		role := role
		t.Run(role, func(t *testing.T) {
			status, login := postJSON(t, stack.baseURL+"/api/v1/auth/login", map[string]any{
				"tenant":     "demo",
				"identifier": role + "@demo.sch.id",
				"password":   "demo-password",
				"role":       role,
			})
			if status != http.StatusOK {
				t.Fatalf("login status = %d body=%v", status, login)
			}
			if login["role"] != role {
				t.Fatalf("login role = %v, want %s", login["role"], role)
			}
			access := login["access_token"].(string)
			refresh := login["refresh_token"].(string)
			subject := login["subject"].(string)
			if access == "" || refresh == "" || subject == "" {
				t.Fatalf("missing login fields: %v", login)
			}
			if !stack.hydra.activeToken(access) {
				t.Fatalf("access token not active in fake hydra")
			}

			status, refreshed := postJSON(t, stack.baseURL+"/api/v1/auth/refresh", map[string]any{
				"refresh_token": refresh,
			})
			if status != http.StatusOK {
				t.Fatalf("refresh status = %d body=%v", status, refreshed)
			}
			newAccess := refreshed["access_token"].(string)
			newRefresh := refreshed["refresh_token"].(string)
			if newAccess == "" || newRefresh == "" || newRefresh == refresh {
				t.Fatalf("unexpected refresh tokens: %v", refreshed)
			}
			if stack.hydra.activeToken(refresh) {
				t.Fatalf("old refresh token should be inactive after rotation")
			}

			status, logout := postJSON(t, stack.baseURL+"/api/v1/auth/logout", map[string]any{
				"access_token":             newAccess,
				"refresh_token":            newRefresh,
				"id_token_hint":            login["id_token"],
				"post_logout_redirect_uri": "http://localhost:4321/auth/login",
			})
			if status != http.StatusOK {
				t.Fatalf("logout status = %d body=%v", status, logout)
			}
			if logout["status"] != "ok" {
				t.Fatalf("logout response = %v", logout)
			}
			if !strings.Contains(fmt.Sprint(logout["logout_url"]), "/oauth2/sessions/logout") {
				t.Fatalf("missing logout_url: %v", logout)
			}
			if stack.hydra.activeToken(newAccess) || stack.hydra.activeToken(newRefresh) {
				t.Fatalf("tokens should be revoked after logout")
			}
			if !stack.hydra.deletedSubject(subject) {
				t.Fatalf("expected hydra login sessions deleted for %s", subject)
			}
			status, after := postJSON(t, stack.baseURL+"/api/v1/auth/refresh", map[string]any{
				"refresh_token": newRefresh,
			})
			if status != http.StatusUnauthorized {
				t.Fatalf("refresh after logout status = %d body=%v", status, after)
			}
			if after["reason"] != "TOKEN_INVALID" {
				t.Fatalf("refresh after logout reason = %v", after["reason"])
			}
		})
	}
}

func TestFeatureLoginErrors(t *testing.T) {
	stack := startFeatureStack(t)
	cases := []struct {
		name       string
		body       map[string]any
		wantStatus int
		wantReason string
	}{
		{
			name:       "wrong password",
			body:       map[string]any{"tenant": "demo", "identifier": "owner@demo.sch.id", "password": "bad"},
			wantStatus: http.StatusUnauthorized,
			wantReason: "BAD_CREDENTIALS",
		},
		{
			name:       "role mismatch",
			body:       map[string]any{"tenant": "demo", "identifier": "owner@demo.sch.id", "password": "demo-password", "role": "teacher"},
			wantStatus: http.StatusForbidden,
			wantReason: "ROLE_NOT_ALLOWED",
		},
		{
			name:       "missing tenant",
			body:       map[string]any{"identifier": "owner@demo.sch.id", "password": "demo-password"},
			wantStatus: http.StatusBadRequest,
			wantReason: "VALIDATION_FAILED",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			status, body := postJSON(t, stack.baseURL+"/api/v1/auth/login", tc.body)
			if status != tc.wantStatus {
				t.Fatalf("status = %d, want %d body=%v", status, tc.wantStatus, body)
			}
			if body["reason"] != tc.wantReason {
				t.Fatalf("reason = %v, want %s body=%v", body["reason"], tc.wantReason, body)
			}
		})
	}
}

func TestFeatureEmptyRefreshAndLogoutValidation(t *testing.T) {
	stack := startFeatureStack(t)
	status, body := postJSON(t, stack.baseURL+"/api/v1/auth/refresh", map[string]any{"refresh_token": ""})
	if status != http.StatusBadRequest || body["reason"] != "VALIDATION_FAILED" {
		t.Fatalf("empty refresh = %d %v", status, body)
	}
	status, body = postJSON(t, stack.baseURL+"/api/v1/auth/logout", map[string]any{})
	if status != http.StatusBadRequest || body["reason"] != "VALIDATION_FAILED" {
		t.Fatalf("empty logout = %d %v", status, body)
	}
	status, body = postJSON(t, stack.baseURL+"/api/v1/auth/refresh", map[string]any{"refresh_token": "does-not-exist"})
	if status != http.StatusUnauthorized || body["reason"] != "TOKEN_INVALID" {
		t.Fatalf("invalid refresh = %d %v", status, body)
	}
}
