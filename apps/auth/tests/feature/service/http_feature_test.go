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
	"github.com/edulink/auth/internal/shared/metrics"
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
	deletedSIDs      []string
	refreshCalls     int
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
	mux.HandleFunc("/admin/oauth2/auth/sessions/consent", f.handleDeleteLoginSessions)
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
		f.refreshCalls++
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
	sid := fmt.Sprintf("hydra-sid-%d", seq)
	idToken := fakeJWT(map[string]any{"sid": sid, "sub": subject})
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

func fakeJWT(claims map[string]any) string {
	header := base64.RawURLEncoding.EncodeToString([]byte(`{"alg":"none","typ":"JWT"}`))
	payload, _ := json.Marshal(claims)
	return header + "." + base64.RawURLEncoding.EncodeToString(payload) + ".sig"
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
		"active":   true,
		"sub":      tok.subject,
		"scope":    "openid offline_access",
		"exp":      time.Now().Add(15 * time.Minute).Unix(),
		"username": tok.claims["email"],
		"ext":      tok.claims,
	})
}

func (f *fakeHydra) handleDeleteLoginSessions(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodDelete {
		http.Error(w, "method", http.StatusMethodNotAllowed)
		return
	}
	f.mu.Lock()
	if sid := r.URL.Query().Get("sid"); sid != "" {
		f.deletedSIDs = append(f.deletedSIDs, sid)
	} else {
		f.deleted = append(f.deleted, r.URL.Query().Get("subject"))
	}
	f.mu.Unlock()
	w.WriteHeader(http.StatusNoContent)
}

func (f *fakeHydra) refreshCallCount() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.refreshCalls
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

func (f *fakeHydra) deletedSID(sid string) bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, s := range f.deletedSIDs {
		if s == sid {
			return true
		}
	}
	return false
}

func (f *fakeHydra) registerAccessToken(token, subject string, claims map[string]string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.tokens == nil {
		f.tokens = map[string]*fakeToken{}
	}
	f.tokens[token] = &fakeToken{value: token, kind: "access", subject: subject, claims: claims, active: true}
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
	plunk   *fakePlunk
	repo    *data.MemoryUserRepository
	metrics *metrics.Registry
}

type fakePlunkRequest struct {
	Auth     string
	Path     string
	ToEmail  string
	From     map[string]any
	Template string
	Data     map[string]map[string]any
}

type fakePlunk struct {
	srv      *httptest.Server
	mu       sync.Mutex
	expected string
	requests []fakePlunkRequest
	fail     bool
}

func newFakePlunk(t *testing.T, expectedKey string) *fakePlunk {
	t.Helper()
	f := &fakePlunk{expected: expectedKey}
	f.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		var body struct {
			To       map[string]any `json:"to"`
			From     map[string]any `json:"from"`
			Template string         `json:"template"`
			Data     map[string]struct {
				Value      any  `json:"value"`
				Persistent bool `json:"persistent"`
			} `json:"data"`
		}
		_ = json.Unmarshal(raw, &body)
		req := fakePlunkRequest{
			Auth:     r.Header.Get("Authorization"),
			Path:     r.URL.Path,
			From:     body.From,
			Template: body.Template,
			Data:     map[string]map[string]any{},
		}
		if to, ok := body.To["email"].(string); ok {
			req.ToEmail = to
		}
		for key, entry := range body.Data {
			req.Data[key] = map[string]any{"value": entry.Value, "persistent": entry.Persistent}
		}
		f.mu.Lock()
		f.requests = append(f.requests, req)
		fail := f.fail
		f.mu.Unlock()
		if r.Method != http.MethodPost || r.URL.Path != "/v1/send" || r.Header.Get("Authorization") != "Bearer "+f.expected {
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = w.Write([]byte(`{"success":false,"error":"unauthorized"}`))
			return
		}
		if fail {
			w.WriteHeader(http.StatusInternalServerError)
			_, _ = w.Write([]byte(`{"success":false,"error":"boom"}`))
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"success":true,"data":{"emails":[],"timestamp":1}}`))
	}))
	t.Cleanup(f.srv.Close)
	return f
}

func (f *fakePlunk) count() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.requests)
}

func (f *fakePlunk) last(t *testing.T) fakePlunkRequest {
	t.Helper()
	f.mu.Lock()
	defer f.mu.Unlock()
	if len(f.requests) == 0 {
		t.Fatalf("no Plunk send request captured")
	}
	return f.requests[len(f.requests)-1]
}

func (f *fakePlunk) setFail(fail bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.fail = fail
}

func startFeatureStack(t *testing.T) *featureStack {
	t.Helper()
	return startFeatureStackWithUsers(t, data.DemoUsers(), nil)
}

func startFeatureStackWithUsers(t *testing.T, users []biz.User, configure func(*conf.Config)) *featureStack {
	t.Helper()
	hydra := newFakeHydra(t, "edulink-auth", "test-secret")
	plunk := newFakePlunk(t, "test-plunk-key")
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
	cfg.PasswordReset.URL = "http://localhost:4321/auth/forgot-password"
	cfg.PasswordReset.URLTemplate = "http://{tenant}.localhost:4321/auth/forgot-password"
	cfg.PasswordReset.TokenTTL = conf.Duration{Duration: 30 * time.Minute}
	cfg.PasswordReset.Cooldown = conf.Duration{Duration: 60 * time.Second}
	cfg.PasswordReset.MinPasswordLength = 8
	cfg.PasswordReset.IPMaxRequests = 20
	cfg.PasswordReset.AccountMaxRequests = 5
	cfg.PasswordReset.RateWindow = conf.Duration{Duration: 15 * time.Minute}
	cfg.PasswordPolicy = conf.PasswordPolicyConfig{MinLength: 8, MaxLength: 128}
	cfg.Plunk.BaseURL = plunk.srv.URL
	cfg.Plunk.APIKey = "test-plunk-key"
	cfg.Plunk.TemplateID = "11111111-1111-4111-8111-111111111111"
	cfg.Plunk.PasswordResetTemplateID = "11111111-1111-4111-8111-111111111111"
	cfg.Plunk.FromEmail = "noreply@edulink.local"
	cfg.Plunk.FromName = "EduLink"
	cfg.Plunk.Timeout = conf.Duration{Duration: 2 * time.Second}
	if configure != nil {
		configure(cfg)
	}

	repo := data.NewMemoryUserRepository(users)
	hydraClient := data.NewHydraClient(cfg.Hydra)
	plunkClient := data.NewPlunkClient(cfg.Plunk)
	options := []biz.UsecaseOption{
		biz.WithPasswordReset(repo, plunkClient, biz.PasswordResetPolicy{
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
		biz.WithInvitationMailer(plunkClient),
		biz.WithPolicy(biz.SecurityPolicy{
			LoginMaxAttempts:  cfg.Security.LoginMaxAttempts,
			LoginLockDuration: time.Duration(cfg.Security.LoginLockMinutes) * time.Minute,
			IPMaxAttempts:     cfg.Security.IPMaxAttempts,
			IPWindow:          time.Duration(cfg.Security.IPWindowSeconds) * time.Second,
			SessionTTL:        cfg.Security.SessionTTL.Duration,
			InvitationTTL:     cfg.Invitations.TTL.Duration,
			InvitationURL:     cfg.Invitations.URL,
			ActivationTTL:     cfg.Security.ActivationTTL.Duration,
			MinPasswordLength: cfg.PasswordReset.MinPasswordLength,
			IntrospectionTTL:  cfg.Security.IntrospectionCacheTTL.Duration,
			MFAEnabled:                  cfg.Security.MFAEnabled,
			MFARequiredRoles:            cfg.Security.MFARequiredRoles,
			MFAPendingTTLMinutes:        cfg.Security.MFAPendingTTLMinutes,
			MFATotpPeriodSeconds:        cfg.Security.MFATotpPeriodSeconds,
			MFATotpDigits:               cfg.Security.MFATotpDigits,
			MFAMaxAttempts:              cfg.Security.MFAMaxAttempts,
			EmailVerificationTTLMinutes: cfg.Security.EmailVerificationTTLMinutes,
		}),
		biz.WithRefreshGraceWindow(cfg.Security.RefreshGrace.Duration),
		biz.WithSecurityNotifier(plunkClient),
	}
	if cfg.Audit.LogPath != "" {
		sink, err := data.NewFileAuditSink(cfg.Audit.LogPath)
		if err != nil {
			t.Fatalf("init file audit sink: %v", err)
		}
		t.Cleanup(func() { _ = sink.Close() })
		options = append(options, biz.WithAuditSink(sink))
	}
	if cfg.Platform.URL != "" {
		options = append(options, biz.WithPolicyResolver(data.NewPlatformPolicyClient(
			cfg.Platform.URL, cfg.Platform.InternalSecret, cfg.Platform.Timeout.Duration)))
	}
	registry := metrics.NewRegistry()
	options = append(options, biz.WithMetrics(registry))
	options = append(options, biz.WithEnvironment(cfg.Environment))
	uc := biz.NewUsecase(repo, hydraClient, cfg.Hydra.PublicURL, options...)
	logger := log.NewStdLogger(io.Discard)
	svc := service.NewHTTPService(uc, logger)
	svc.SetInternalSecret(cfg.Internal.Secret)
	svc.SetMetrics(registry)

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
	return &featureStack{baseURL: baseURL, hydra: hydra, plunk: plunk, repo: repo, metrics: registry}
}

func resetTokenFromPlunk(t *testing.T, req fakePlunkRequest) string {
	t.Helper()
	entry, ok := req.Data["reset_url"]
	if !ok {
		t.Fatalf("Plunk request missing reset_url data: %+v", req)
	}
	rawURL, ok := entry["value"].(string)
	if !ok {
		t.Fatalf("reset_url value is not a string: %#v", entry["value"])
	}
	u, err := url.Parse(rawURL)
	if err != nil {
		t.Fatalf("parse reset_url %q: %v", rawURL, err)
	}
	token := u.Query().Get("token")
	if token == "" {
		t.Fatalf("reset_url %q missing token", rawURL)
	}
	return token
}

func TestFeatureForgotPasswordResetFlowWithRealPlunkClient(t *testing.T) {
	stack := startFeatureStack(t)
	ctx := context.Background()
	_ = ctx

	status, resp := postJSON(t, stack.baseURL+"/api/v1/auth/forgot-password", map[string]any{
		"tenant": "demo",
		"email":  "teacher@demo.sch.id",
	})
	if status != http.StatusOK || resp["status"] != "ok" || resp["message"] != biz.ForgotPasswordMessage {
		t.Fatalf("forgot password = %d %v", status, resp)
	}
	if stack.plunk.count() != 1 {
		t.Fatalf("Plunk send count = %d, want 1", stack.plunk.count())
	}
	req := stack.plunk.last(t)
	if req.ToEmail != "teacher@demo.sch.id" || req.Path != "/v1/send" || req.Auth != "Bearer test-plunk-key" {
		t.Fatalf("unexpected Plunk request: %+v", req)
	}
	if req.Template != "11111111-1111-4111-8111-111111111111" {
		t.Fatalf("template = %q", req.Template)
	}
	if req.From["email"] != "noreply@edulink.local" || req.From["name"] != "EduLink" {
		t.Fatalf("from = %v", req.From)
	}
	for _, key := range []string{"name", "email", "reset_url", "login_url", "expires_minutes", "tenant", "year"} {
		entry, ok := req.Data[key]
		if !ok {
			t.Fatalf("missing template data %q: %+v", key, req.Data)
		}
		if entry["persistent"] != false {
			t.Fatalf("template data %q persistent = %v, want false", key, entry["persistent"])
		}
	}
	if req.Data["name"]["value"] != "Demo teacher" || req.Data["tenant"]["value"] != "demo" ||
		req.Data["email"]["value"] != "teacher@demo.sch.id" {
		t.Fatalf("unexpected template data: %+v", req.Data)
	}
	if got := req.Data["login_url"]["value"]; got != "http://demo.localhost:4321/auth/login" {
		t.Fatalf("login_url = %v, want tenant login URL", got)
	}
	if req.Data["expires_minutes"]["value"] != float64(30) {
		t.Fatalf("expires_minutes = %#v, want 30", req.Data["expires_minutes"]["value"])
	}
	token := resetTokenFromPlunk(t, req)

	// The old password works before reset and must stop working afterwards.
	status, login := postJSON(t, stack.baseURL+"/api/v1/auth/login", map[string]any{
		"tenant": "demo", "identifier": "teacher@demo.sch.id", "password": "demo-password", "role": "teacher",
	})
	if status != http.StatusOK {
		t.Fatalf("login before reset = %d %v", status, login)
	}
	teacherID := fmt.Sprint(login["subject"])

	status, reset := postJSON(t, stack.baseURL+"/api/v1/auth/reset-password", map[string]any{
		"token":        token,
		"new_password": "feature-new-password",
	})
	if status != http.StatusOK || reset["status"] != "ok" {
		t.Fatalf("reset password = %d %v", status, reset)
	}
	if !stack.hydra.deletedSubject(teacherID) {
		t.Fatalf("expected Hydra login sessions deleted for %s", teacherID)
	}

	status, login = postJSON(t, stack.baseURL+"/api/v1/auth/login", map[string]any{
		"tenant": "demo", "identifier": "teacher@demo.sch.id", "password": "demo-password", "role": "teacher",
	})
	if status != http.StatusUnauthorized || login["reason"] != "BAD_CREDENTIALS" {
		t.Fatalf("login with old password = %d %v", status, login)
	}
	status, login = postJSON(t, stack.baseURL+"/api/v1/auth/login", map[string]any{
		"tenant": "demo", "identifier": "teacher@demo.sch.id", "password": "feature-new-password", "role": "teacher",
	})
	if status != http.StatusOK || login["role"] != "teacher" {
		t.Fatalf("login with new password = %d %v", status, login)
	}

	status, reuse := postJSON(t, stack.baseURL+"/api/v1/auth/reset-password", map[string]any{
		"token":    token,
		"password": "another-password",
	})
	if status != http.StatusBadRequest || reuse["reason"] != "RESET_TOKEN_INVALID" {
		t.Fatalf("reused token = %d %v", status, reuse)
	}
}

func TestFeatureForgotPasswordEnumerationSafeAndCooldown(t *testing.T) {
	users := append([]biz.User{}, data.DemoUsers()...)
	users = append(users, biz.User{
		ID: "00000000-0000-0000-0000-000000000199", OrganizationID: "00000000-0000-0000-0000-000000000001",
		Tenant: "demo", Email: "inactive@demo.sch.id", FullName: "Demo inactive",
		PasswordHash: data.DevPasswordHash, Roles: []string{"teacher"}, IsActive: false,
	})
	stack := startFeatureStackWithUsers(t, users, nil)

	known := map[string]any{"tenant": "demo", "email": "owner@demo.sch.id"}
	status, first := postJSON(t, stack.baseURL+"/api/v1/auth/forgot-password", known)
	if status != http.StatusOK || first["message"] != biz.ForgotPasswordMessage {
		t.Fatalf("known forgot password = %d %v", status, first)
	}
	if stack.plunk.count() != 1 {
		t.Fatalf("Plunk send count = %d, want 1", stack.plunk.count())
	}

	for _, body := range []map[string]any{
		known,
		{"tenant": "demo", "email": "unknown@demo.sch.id"},
		{"tenant": "other", "email": "owner@demo.sch.id"},
		{"tenant": "demo", "email": "inactive@demo.sch.id"},
		{"tenant": "demo", "identifier": "unknown2@demo.sch.id"},
	} {
		status, resp := postJSON(t, stack.baseURL+"/api/v1/auth/forgot-password", body)
		if status != http.StatusOK || resp["status"] != "ok" || resp["message"] != biz.ForgotPasswordMessage {
			t.Fatalf("forgot password %v = %d %v", body, status, resp)
		}
	}
	if stack.plunk.count() != 1 {
		t.Fatalf("unknown/inactive/cooldown requests must not send email, count = %d", stack.plunk.count())
	}
}

func TestFeatureForgotPasswordMasksPlunkFailure(t *testing.T) {
	stack := startFeatureStack(t)
	stack.plunk.setFail(true)
	status, resp := postJSON(t, stack.baseURL+"/api/v1/auth/forgot-password", map[string]any{
		"tenant": "demo", "email": "owner@demo.sch.id",
	})
	if status != http.StatusOK || resp["message"] != biz.ForgotPasswordMessage {
		t.Fatalf("plunk failure should be masked as generic success: %d %v", status, resp)
	}
	if stack.plunk.count() != 1 {
		t.Fatalf("Plunk should have been called once, count = %d", stack.plunk.count())
	}
}

func TestFeaturePasswordEndpointValidationAndTokenErrors(t *testing.T) {
	stack := startFeatureStack(t)
	cases := []struct {
		name       string
		path       string
		body       map[string]any
		wantStatus int
		wantReason string
	}{
		{
			name: "forgot missing tenant and host", path: "/api/v1/auth/forgot-password",
			body:       map[string]any{"email": "owner@demo.sch.id"},
			wantStatus: 400, wantReason: "VALIDATION_FAILED",
		},
		{
			name: "forgot invalid identifier is enumeration safe", path: "/api/v1/auth/forgot-password",
			body:       map[string]any{"tenant": "demo", "email": "not-an-email"},
			wantStatus: 200,
		},
		{
			name: "reset missing token", path: "/api/v1/auth/reset-password",
			body:       map[string]any{"token": "", "password": "valid-password"},
			wantStatus: 400, wantReason: "VALIDATION_FAILED",
		},
		{
			name: "reset short password", path: "/api/v1/auth/reset-password",
			body:       map[string]any{"token": "some-token", "password": "short"},
			wantStatus: 400, wantReason: "VALIDATION_FAILED",
		},
		{
			name: "reset unknown token", path: "/api/v1/auth/reset-password",
			body:       map[string]any{"token": "some-token", "password": "valid-password"},
			wantStatus: 400, wantReason: "RESET_TOKEN_INVALID",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			status, body := postJSON(t, stack.baseURL+tc.path, tc.body)
			if status != tc.wantStatus {
				t.Fatalf("got %d %v, want %d", status, body, tc.wantStatus)
			}
			if tc.wantReason != "" && body["reason"] != tc.wantReason {
				t.Fatalf("got reason %v, want %s (%d %v)", body["reason"], tc.wantReason, status, body)
			}
		})
	}
	if stack.plunk.count() != 0 {
		t.Fatalf("validation errors must not send email, count = %d", stack.plunk.count())
	}
}

func TestFeatureResetPasswordExpiredToken(t *testing.T) {
	stack := startFeatureStackWithUsers(t, data.DemoUsers(), func(cfg *conf.Config) {
		cfg.PasswordReset.TokenTTL = conf.Duration{Duration: 50 * time.Millisecond}
	})
	status, resp := postJSON(t, stack.baseURL+"/api/v1/auth/forgot-password", map[string]any{
		"tenant": "demo", "email": "owner@demo.sch.id",
	})
	if status != http.StatusOK {
		t.Fatalf("forgot password = %d %v", status, resp)
	}
	token := resetTokenFromPlunk(t, stack.plunk.last(t))
	time.Sleep(80 * time.Millisecond)
	status, resp = postJSON(t, stack.baseURL+"/api/v1/auth/reset-password", map[string]any{
		"token": token, "password": "feature-new-password",
	})
	if status != http.StatusBadRequest || resp["reason"] != "RESET_TOKEN_INVALID" {
		t.Fatalf("expired token reset = %d %v", status, resp)
	}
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

func postJSONWithHeaders(t *testing.T, endpoint string, body any, headers map[string]string) (int, map[string]any) {
	t.Helper()
	raw, err := json.Marshal(body)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	req, err := http.NewRequest(http.MethodPost, endpoint, strings.NewReader(string(raw)))
	if err != nil {
		t.Fatalf("build request %s: %v", endpoint, err)
	}
	req.Header.Set("Content-Type", "application/json")
	for k, v := range headers {
		if strings.EqualFold(k, "Host") {
			req.Host = v
			continue
		}
		req.Header.Set(k, v)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("POST %s: %v", endpoint, err)
	}
	defer resp.Body.Close()
	data, _ := io.ReadAll(resp.Body)
	var out map[string]any
	_ = json.Unmarshal(data, &out)
	return resp.StatusCode, out
}

func TestFeatureForgotPasswordDerivesTenantHostAndTenantAwareURL(t *testing.T) {
	stack := startFeatureStack(t)
	// Tenant omitted from body: resolved from the server-validated Host header.
	status, resp := postJSONWithHeaders(t, stack.baseURL+"/api/v1/auth/forgot-password", map[string]any{
		"identifier": "teacher@demo.sch.id",
	}, map[string]string{"Host": "demo.localhost:8102", "X-Forwarded-For": "203.0.113.10"})
	if status != http.StatusOK || resp["status"] != "ok" || resp["message"] != biz.ForgotPasswordMessage {
		t.Fatalf("host-derived forgot password = %d %v", status, resp)
	}
	if stack.plunk.count() != 1 {
		t.Fatalf("Plunk send count = %d, want 1", stack.plunk.count())
	}
	req := stack.plunk.last(t)
	if req.Data["tenant"]["value"] != "demo" {
		t.Fatalf("tenant template data = %v", req.Data["tenant"]["value"])
	}
	rawURL, _ := req.Data["reset_url"]["value"].(string)
	if !strings.HasPrefix(rawURL, "http://demo.localhost:4321/auth/forgot-password?token=") {
		t.Fatalf("reset_url must use tenant host: %q", rawURL)
	}

	// Unknown tenant derived from Host is still the generic response, no email.
	status, resp = postJSONWithHeaders(t, stack.baseURL+"/api/v1/auth/forgot-password", map[string]any{
		"identifier": "owner@demo.sch.id",
	}, map[string]string{"Host": "missing.localhost:8102", "X-Forwarded-For": "203.0.113.11"})
	if status != http.StatusOK || resp["message"] != biz.ForgotPasswordMessage {
		t.Fatalf("unknown tenant forgot password = %d %v", status, resp)
	}
	if stack.plunk.count() != 1 {
		t.Fatalf("unknown tenant must not send email, count = %d", stack.plunk.count())
	}

	// Explicit body tenant takes precedence (server-to-server BFF call).
	status, resp = postJSON(t, stack.baseURL+"/api/v1/auth/forgot-password", map[string]any{
		"tenant": "demo", "identifier": "owner@demo.sch.id",
	})
	if status != http.StatusOK || resp["message"] != biz.ForgotPasswordMessage {
		t.Fatalf("explicit tenant forgot password = %d %v", status, resp)
	}
	if stack.plunk.count() != 2 {
		t.Fatalf("explicit tenant should send email, count = %d", stack.plunk.count())
	}
}

func TestFeatureForgotPasswordTTLFromConfigAndPolicyEndpoint(t *testing.T) {
	stack := startFeatureStackWithUsers(t, data.DemoUsers(), func(cfg *conf.Config) {
		cfg.PasswordReset.TokenTTL = conf.Duration{Duration: 45 * time.Minute}
		cfg.PasswordPolicy = conf.PasswordPolicyConfig{
			MinLength: 10, MaxLength: 48, RequireUppercase: true, RequireDigit: true,
		}
	})
	status, resp := postJSON(t, stack.baseURL+"/api/v1/auth/forgot-password", map[string]any{
		"tenant": "demo", "email": "teacher@demo.sch.id",
	})
	if status != http.StatusOK || resp["message"] != biz.ForgotPasswordMessage {
		t.Fatalf("forgot password = %d %v", status, resp)
	}
	req := stack.plunk.last(t)
	if got := req.Data["expires_minutes"]["value"]; got != float64(45) {
		t.Fatalf("expires_minutes = %#v, want 45 from config TTL", got)
	}

	// Public password policy endpoint exposes config to the frontend.
	res, err := http.Get(stack.baseURL + "/api/v1/auth/password-policy")
	if err != nil {
		t.Fatalf("GET password-policy: %v", err)
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		t.Fatalf("password-policy status = %d", res.StatusCode)
	}
	var policy map[string]any
	if err := json.NewDecoder(res.Body).Decode(&policy); err != nil {
		t.Fatalf("decode password-policy: %v", err)
	}
	if policy["min_length"] != float64(10) || policy["max_length"] != float64(48) ||
		policy["require_uppercase"] != true || policy["require_digit"] != true ||
		policy["require_symbol"] != false {
		t.Fatalf("unexpected password policy response: %v", policy)
	}
}

func TestFeatureForgotPasswordRateLimits(t *testing.T) {
	t.Run("per account", func(t *testing.T) {
		stack := startFeatureStackWithUsers(t, data.DemoUsers(), func(cfg *conf.Config) {
			cfg.PasswordReset.AccountMaxRequests = 1
			cfg.PasswordReset.IPMaxRequests = 10
		})
		first := postWithXFF(t, stack, "198.51.100.1", "owner@demo.sch.id")
		if first != http.StatusOK {
			t.Fatalf("first account request = %d", first)
		}
		second := postWithXFF(t, stack, "198.51.100.2", "owner@demo.sch.id")
		if second != http.StatusTooManyRequests {
			t.Fatalf("second account request = %d, want 429", second)
		}
		if stack.plunk.count() != 1 {
			t.Fatalf("rate limited account must not send second email, count = %d", stack.plunk.count())
		}
		// Unknown identifiers share the same account budget behaviour.
		if got := postWithXFF(t, stack, "198.51.100.3", "nobody@demo.sch.id"); got != http.StatusOK {
			t.Fatalf("first unknown request = %d", got)
		}
		if got := postWithXFF(t, stack, "198.51.100.4", "nobody@demo.sch.id"); got != http.StatusTooManyRequests {
			t.Fatalf("second unknown request = %d, want 429", got)
		}
	})

	t.Run("per ip", func(t *testing.T) {
		stack := startFeatureStackWithUsers(t, data.DemoUsers(), func(cfg *conf.Config) {
			cfg.PasswordReset.AccountMaxRequests = 10
			cfg.PasswordReset.IPMaxRequests = 1
		})
		if got := postWithXFF(t, stack, "192.0.2.10", "owner@demo.sch.id"); got != http.StatusOK {
			t.Fatalf("first ip request = %d", got)
		}
		if got := postWithXFF(t, stack, "192.0.2.10", "teacher@demo.sch.id"); got != http.StatusTooManyRequests {
			t.Fatalf("second ip request = %d, want 429", got)
		}
		if stack.plunk.count() != 1 {
			t.Fatalf("ip rate limit must suppress second email, count = %d", stack.plunk.count())
		}
		// A different IP is unaffected.
		if got := postWithXFF(t, stack, "192.0.2.11", "teacher@demo.sch.id"); got != http.StatusOK {
			t.Fatalf("different ip request = %d", got)
		}
	})
}

func postWithXFF(t *testing.T, stack *featureStack, ip, identifier string) int {
	t.Helper()
	status, _ := postJSONWithHeaders(t, stack.baseURL+"/api/v1/auth/forgot-password", map[string]any{
		"tenant": "demo", "email": identifier,
	}, map[string]string{"X-Forwarded-For": ip})
	return status
}

func TestFeaturePasswordPolicyAndTokenT1ConsumedOnce(t *testing.T) {
	stack := startFeatureStackWithUsers(t, data.DemoUsers(), func(cfg *conf.Config) {
		cfg.PasswordPolicy = conf.PasswordPolicyConfig{
			MinLength: 8, MaxLength: 32, RequireUppercase: true, RequireDigit: true,
		}
	})
	status, resp := postJSON(t, stack.baseURL+"/api/v1/auth/forgot-password", map[string]any{
		"tenant": "demo", "identifier": "owner@demo.sch.id",
	})
	if status != http.StatusOK {
		t.Fatalf("forgot password = %d %v", status, resp)
	}
	tokenT1 := resetTokenFromPlunk(t, stack.plunk.last(t))

	// Weak password does not consume T1.
	status, resp = postJSON(t, stack.baseURL+"/api/v1/auth/reset-password", map[string]any{
		"token": tokenT1, "password": "weakpassword",
	})
	if status != http.StatusBadRequest || resp["reason"] != "VALIDATION_FAILED" {
		t.Fatalf("weak password = %d %v", status, resp)
	}
	status, resp = postJSON(t, stack.baseURL+"/api/v1/auth/reset-password", map[string]any{
		"token": tokenT1, "password": "StrongPass123",
	})
	if status != http.StatusOK || resp["status"] != "ok" {
		t.Fatalf("reset with policy-compliant password = %d %v", status, resp)
	}
	// T1 is single-use: replay after consumption fails.
	status, resp = postJSON(t, stack.baseURL+"/api/v1/auth/reset-password", map[string]any{
		"token": tokenT1, "password": "AnotherPass123",
	})
	if status != http.StatusBadRequest || resp["reason"] != "RESET_TOKEN_INVALID" {
		t.Fatalf("reused token T1 = %d %v", status, resp)
	}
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

func doRequestWithHeaders(t *testing.T, method, endpoint string, body string, headers map[string]string) (int, http.Header, map[string]any) {
	t.Helper()
	req, err := http.NewRequest(method, endpoint, strings.NewReader(body))
	if err != nil {
		t.Fatalf("build request: %v", err)
	}
	if body != "" {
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
	var out map[string]any
	_ = json.Unmarshal(raw, &out)
	return resp.StatusCode, resp.Header, out
}

func TestFeatureAuthBrowserHardeningOriginMethodAndNoStore(t *testing.T) {
	stack := startFeatureStackWithUsers(t, data.DemoUsers(), func(cfg *conf.Config) {
		cfg.Security.AllowedOrigins = []string{"https://app.edulink.id", "https://*.edulink.id"}
	})
	loginBody := `{"tenant":"demo","identifier":"teacher@demo.sch.id","password":"demo-password","role":"teacher"}`

	// Cross-origin Origin and Referer are rejected before reaching the login usecase.
	status, headers, resp := doRequestWithHeaders(t, http.MethodPost, stack.baseURL+"/api/v1/auth/login", loginBody, map[string]string{
		"Origin": "https://evil.example",
	})
	if status != http.StatusForbidden || resp["reason"] != "ORIGIN_INVALID" {
		t.Fatalf("evil origin login = %d %v", status, resp)
	}
	if !strings.Contains(headers.Get("Cache-Control"), "no-store") || headers.Get("Pragma") != "no-cache" {
		t.Fatalf("rejected login missing no-store headers: %v", headers)
	}
	status, _, resp = doRequestWithHeaders(t, http.MethodPost, stack.baseURL+"/api/v1/auth/login", loginBody, map[string]string{
		"Referer": "https://evil.example/phish",
	})
	if status != http.StatusForbidden || resp["reason"] != "ORIGIN_INVALID" {
		t.Fatalf("evil referer login = %d %v", status, resp)
	}

	// Allowed Origin works and the response itself is no-store.
	status, headers, resp = doRequestWithHeaders(t, http.MethodPost, stack.baseURL+"/api/v1/auth/login", loginBody, map[string]string{
		"Origin": "https://app.edulink.id",
	})
	if status != http.StatusOK || resp["access_token"] == "" {
		t.Fatalf("allowed origin login = %d %v", status, resp)
	}
	if !strings.Contains(headers.Get("Cache-Control"), "no-store") || headers.Get("Vary") != "Cookie" {
		t.Fatalf("login response missing no-store headers: %v", headers)
	}

	// State-changing auth routes reject GET with 405 and no-store.
	status, headers, resp = doRequestWithHeaders(t, http.MethodGet, stack.baseURL+"/api/v1/auth/logout", "", map[string]string{
		"Origin": "https://app.edulink.id",
	})
	if status != http.StatusMethodNotAllowed || resp["reason"] != "METHOD_NOT_ALLOWED" {
		t.Fatalf("GET logout = %d %v", status, resp)
	}
	if !strings.Contains(headers.Get("Cache-Control"), "no-store") {
		t.Fatalf("GET logout missing no-store: %v", headers)
	}

	// Read-only auth GET endpoints remain available and no-store.
	status, headers, resp = doRequestWithHeaders(t, http.MethodGet, stack.baseURL+"/api/v1/auth/password-policy", "", nil)
	if status != http.StatusOK || resp["min_length"] == nil {
		t.Fatalf("password policy = %d %v", status, resp)
	}
	if !strings.Contains(headers.Get("Cache-Control"), "no-store") {
		t.Fatalf("password policy missing no-store: %v", headers)
	}
}
