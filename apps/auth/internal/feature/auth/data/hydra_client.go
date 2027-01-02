package data

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/edulink/auth/internal/conf"
	"github.com/edulink/auth/internal/feature/auth/biz"
	"github.com/edulink/auth/internal/shared/apperr"
)

// HydraClient implements biz.HydraClient against Ory Hydra.
type HydraClient struct {
	cfg       conf.HydraConfig
	apiClient *http.Client

	mu    sync.Mutex
	flows map[string]*authFlow
}

type authFlow struct {
	client  *http.Client
	expires time.Time
}

// NewHydraClient creates a Hydra OAuth2/OIDC client.
func NewHydraClient(cfg conf.HydraConfig) *HydraClient {
	timeout := cfg.Timeout.Duration
	if timeout <= 0 {
		timeout = 5 * time.Second
	}
	return &HydraClient{
		cfg:       cfg,
		apiClient: &http.Client{Timeout: timeout},
		flows:     map[string]*authFlow{},
	}
}

func noRedirect(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }

// BeginAuthorization starts an authorization-code + PKCE flow and returns the
// Hydra login challenge without sending a browser. A per-flow cookie jar keeps
// the Hydra login-session cookie across the redirect steps.
func (c *HydraClient) BeginAuthorization(ctx context.Context, tenant string) (biz.AuthSession, error) {
	verifier, err := randomToken(32)
	if err != nil {
		return biz.AuthSession{}, apperr.HydraUnavailable("gagal membuat PKCE verifier")
	}
	state, err := randomToken(16)
	if err != nil {
		return biz.AuthSession{}, apperr.HydraUnavailable("gagal membuat OAuth2 state")
	}
	flowID, err := randomToken(16)
	if err != nil {
		return biz.AuthSession{}, apperr.HydraUnavailable("gagal membuat flow session")
	}
	challengeBytes := sha256.Sum256([]byte(verifier))
	challenge := base64.RawURLEncoding.EncodeToString(challengeBytes[:])

	u, err := url.Parse(strings.TrimRight(c.cfg.InternalURL, "/") + "/oauth2/auth")
	if err != nil {
		return biz.AuthSession{}, apperr.HydraUnavailable("AUTH_HYDRA_INTERNAL_URL tidak valid")
	}
	q := u.Query()
	q.Set("client_id", c.cfg.ClientID)
	q.Set("redirect_uri", c.cfg.RedirectURI)
	q.Set("response_type", "code")
	q.Set("scope", strings.Join(c.cfg.Scopes, " "))
	q.Set("state", state)
	q.Set("code_challenge", challenge)
	q.Set("code_challenge_method", "S256")
	q.Set("audience", c.cfg.Audience)
	if tenant != "" {
		q.Set("tenant", tenant)
	}
	u.RawQuery = q.Encode()

	flow, err := c.newFlow()
	if err != nil {
		return biz.AuthSession{}, apperr.HydraUnavailable("gagal membuat cookie jar Hydra")
	}
	location, err := c.getNoRedirect(ctx, flow.client, u.String())
	if err != nil {
		return biz.AuthSession{}, err
	}
	locURL, err := url.Parse(location)
	if err != nil {
		return biz.AuthSession{}, apperr.HydraUnavailable("redirect login challenge Hydra tidak valid")
	}
	loginChallenge := locURL.Query().Get("login_challenge")
	if loginChallenge == "" {
		return biz.AuthSession{}, apperr.HydraUnavailable("login_challenge tidak ditemukan pada redirect Hydra")
	}
	c.storeFlow(flowID, flow)
	return biz.AuthSession{
		FlowID:         flowID,
		LoginChallenge: loginChallenge,
		State:          state,
		CodeVerifier:   verifier,
		CreatedAt:      time.Now(),
	}, nil
}

type acceptLoginRequest struct {
	Subject     string         `json:"subject"`
	Session     map[string]any `json:"session,omitempty"`
	Remember    bool           `json:"remember"`
	RememberFor int            `json:"remember_for"`
}

type redirectResponse struct {
	RedirectTo string `json:"redirect_to"`
}

// AcceptLogin accepts a Hydra login challenge for subject.
func (c *HydraClient) AcceptLogin(ctx context.Context, session biz.AuthSession, subject string, claims map[string]string) (string, error) {
	body := acceptLoginRequest{
		Subject:     subject,
		Session:     sessionPayload(claims),
		Remember:    true,
		RememberFor: 3600,
	}
	var out redirectResponse
	if err := c.adminJSON(ctx, http.MethodPut,
		"/admin/oauth2/auth/requests/login/accept?login_challenge="+url.QueryEscape(session.LoginChallenge),
		body, &out); err != nil {
		return "", err
	}
	if out.RedirectTo == "" {
		return "", apperr.HydraUnavailable("Hydra tidak mengembalikan redirect_to")
	}
	return out.RedirectTo, nil
}

// AcceptConsentIfNeeded follows Hydra's login-verifier redirect and accepts a
// consent challenge when Hydra requires consent, returning the final callback
// redirect that contains the authorization code.
func (c *HydraClient) AcceptConsentIfNeeded(ctx context.Context, session biz.AuthSession, redirectTo string, claims map[string]string) (string, error) {
	flow := c.loadFlow(session.FlowID)
	if flow == nil {
		return "", apperr.HydraUnavailable("flow login Hydra sudah kedaluwarsa")
	}
	next, err := c.followAuthorization(ctx, flow.client, redirectTo)
	if err != nil {
		return "", err
	}
	u, err := url.Parse(next)
	if err != nil {
		return "", apperr.HydraUnavailable("redirect Hydra tidak valid")
	}
	if errCode := u.Query().Get("error"); errCode != "" {
		return "", apperr.HydraUnavailable("Hydra menolak authorization: " + errCode)
	}
	if u.Query().Get("code") != "" {
		return next, nil
	}
	consentChallenge := u.Query().Get("consent_challenge")
	if consentChallenge == "" {
		return "", apperr.HydraUnavailable("Hydra tidak mengembalikan consent challenge atau authorization code")
	}

	var consentReq struct {
		RequestedScope               []string `json:"requested_scope"`
		RequestedAccessTokenAudience []string `json:"requested_access_token_audience"`
	}
	if err := c.adminJSON(ctx, http.MethodGet,
		"/admin/oauth2/auth/requests/consent?consent_challenge="+url.QueryEscape(consentChallenge),
		nil, &consentReq); err != nil {
		return "", err
	}
	body := map[string]any{
		"grant_scope":                 consentReq.RequestedScope,
		"grant_access_token_audience": consentReq.RequestedAccessTokenAudience,
		"session":                     sessionPayload(claims),
		"remember":                    true,
		"remember_for":                3600,
	}
	var accepted redirectResponse
	if err := c.adminJSON(ctx, http.MethodPut,
		"/admin/oauth2/auth/requests/consent/accept?consent_challenge="+url.QueryEscape(consentChallenge),
		body, &accepted); err != nil {
		return "", err
	}
	if accepted.RedirectTo == "" {
		return "", apperr.HydraUnavailable("Hydra tidak mengembalikan redirect_to consent")
	}
	finalRedirect, err := c.followAuthorization(ctx, flow.client, accepted.RedirectTo)
	if err != nil {
		return "", err
	}
	finalURL, err := url.Parse(finalRedirect)
	if err != nil {
		return "", apperr.HydraUnavailable("redirect callback Hydra tidak valid")
	}
	if errCode := finalURL.Query().Get("error"); errCode != "" {
		return "", apperr.HydraUnavailable("Hydra menolak consent: " + errCode)
	}
	if finalURL.Query().Get("code") == "" {
		return "", apperr.HydraUnavailable("Hydra tidak mengembalikan authorization code")
	}
	return finalRedirect, nil
}

func (c *HydraClient) followAuthorization(ctx context.Context, client *http.Client, target string) (string, error) {
	u, err := url.Parse(target)
	if err != nil {
		return "", apperr.HydraUnavailable("redirect Hydra tidak valid")
	}
	// Hydra builds Location URLs from its public issuer. Rewrite to the
	// configured internal URL so containers can follow them.
	if publicBase, err := url.Parse(strings.TrimRight(c.cfg.PublicURL, "/")); err == nil && publicBase.Host != "" && u.Host == publicBase.Host {
		internalBase, err := url.Parse(strings.TrimRight(c.cfg.InternalURL, "/"))
		if err != nil {
			return "", apperr.HydraUnavailable("AUTH_HYDRA_INTERNAL_URL tidak valid")
		}
		u.Scheme = internalBase.Scheme
		u.Host = internalBase.Host
	}
	location, err := c.getNoRedirect(ctx, client, u.String())
	if err != nil {
		return "", err
	}
	resolved, err := url.Parse(location)
	if err != nil {
		return "", apperr.HydraUnavailable("redirect Hydra tidak valid")
	}
	if !resolved.IsAbs() {
		resolved = u.ResolveReference(resolved)
	}
	return resolved.String(), nil
}

func (c *HydraClient) getNoRedirect(ctx context.Context, client *http.Client, endpoint string) (string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return "", apperr.HydraUnavailable("gagal membuat request authorize Hydra")
	}
	req.Header.Set("Accept", "text/html,application/xhtml+xml")
	resp, err := client.Do(req)
	if err != nil {
		return "", apperr.HydraUnavailable("Hydra tidak dapat dihubungi")
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
	if resp.StatusCode < 300 || resp.StatusCode >= 400 {
		return "", apperr.HydraUnavailable(fmt.Sprintf("authorize Hydra mengembalikan HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(body))))
	}
	location := resp.Header.Get("Location")
	if location == "" {
		return "", apperr.HydraUnavailable("Hydra tidak mengembalikan redirect")
	}
	return location, nil
}

type tokenResponse struct {
	AccessToken  string `json:"access_token"`
	RefreshToken string `json:"refresh_token"`
	IDToken      string `json:"id_token"`
	TokenType    string `json:"token_type"`
	Scope        string `json:"scope"`
	ExpiresIn    int    `json:"expires_in"`
}

func toTokenSet(r tokenResponse) biz.TokenSet {
	return biz.TokenSet{
		AccessToken:  r.AccessToken,
		RefreshToken: r.RefreshToken,
		IDToken:      r.IDToken,
		TokenType:    r.TokenType,
		Scope:        r.Scope,
		ExpiresIn:    r.ExpiresIn,
	}
}

// ExchangeCode exchanges an authorization code (with PKCE verifier) for tokens.
func (c *HydraClient) ExchangeCode(ctx context.Context, session biz.AuthSession, code string) (biz.TokenSet, error) {
	defer c.dropFlow(session.FlowID)
	form := url.Values{}
	form.Set("grant_type", "authorization_code")
	form.Set("code", code)
	form.Set("redirect_uri", c.cfg.RedirectURI)
	form.Set("code_verifier", session.CodeVerifier)
	form.Set("client_id", c.cfg.ClientID)
	raw, status, err := c.formPost(ctx, c.apiClient, "/oauth2/token", form)
	if err != nil {
		return biz.TokenSet{}, apperr.HydraUnavailable("Hydra token endpoint tidak dapat dihubungi")
	}
	if status < 200 || status >= 300 {
		return biz.TokenSet{}, apperr.HydraUnavailable(fmt.Sprintf("token exchange ditolak Hydra (HTTP %d): %s", status, strings.TrimSpace(string(raw))))
	}
	var parsed tokenResponse
	if err := json.Unmarshal(raw, &parsed); err != nil {
		return biz.TokenSet{}, apperr.HydraUnavailable("respons token Hydra tidak valid")
	}
	return toTokenSet(parsed), nil
}

// RefreshToken requests a rotated token set from Hydra.
func (c *HydraClient) RefreshToken(ctx context.Context, refreshToken string) (biz.TokenSet, error) {
	form := url.Values{}
	form.Set("grant_type", "refresh_token")
	form.Set("refresh_token", refreshToken)
	form.Set("client_id", c.cfg.ClientID)
	raw, status, err := c.formPost(ctx, c.apiClient, "/oauth2/token", form)
	if err != nil {
		return biz.TokenSet{}, apperr.HydraUnavailable("Hydra token endpoint tidak dapat dihubungi")
	}
	if status == http.StatusBadRequest || status == http.StatusUnauthorized {
		return biz.TokenSet{}, apperr.TokenInvalid()
	}
	if status < 200 || status >= 300 {
		return biz.TokenSet{}, apperr.HydraUnavailable(fmt.Sprintf("refresh token ditolak Hydra (HTTP %d): %s", status, strings.TrimSpace(string(raw))))
	}
	var parsed tokenResponse
	if err := json.Unmarshal(raw, &parsed); err != nil {
		return biz.TokenSet{}, apperr.HydraUnavailable("respons refresh Hydra tidak valid")
	}
	return toTokenSet(parsed), nil
}

// RevokeToken revokes an access or refresh token at Hydra's RFC 7009 endpoint.
func (c *HydraClient) RevokeToken(ctx context.Context, token, hint string) error {
	form := url.Values{}
	form.Set("token", token)
	if hint != "" {
		form.Set("token_type_hint", hint)
	}
	form.Set("client_id", c.cfg.ClientID)
	raw, status, err := c.formPost(ctx, c.apiClient, "/oauth2/revoke", form)
	if err != nil {
		return apperr.HydraUnavailable("Hydra revocation endpoint tidak dapat dihubungi")
	}
	if status < 200 || status >= 300 {
		return apperr.HydraUnavailable(fmt.Sprintf("revoke token ditolak Hydra (HTTP %d): %s", status, strings.TrimSpace(string(raw))))
	}
	return nil
}

// Introspect returns active state and normalized fields for a token.
func (c *HydraClient) Introspect(ctx context.Context, token string) (biz.Introspection, error) {
	form := url.Values{}
	form.Set("token", token)
	raw, status, err := c.formPostURL(ctx, c.apiClient,
		strings.TrimRight(c.cfg.AdminURL, "/")+"/admin/oauth2/introspect", form)
	if err != nil {
		return biz.Introspection{}, apperr.HydraUnavailable("Hydra introspection tidak dapat dihubungi")
	}
	if status < 200 || status >= 300 {
		return biz.Introspection{}, apperr.HydraUnavailable(fmt.Sprintf("introspection ditolak Hydra (HTTP %d): %s", status, strings.TrimSpace(string(raw))))
	}
	var parsed struct {
		Active    bool            `json:"active"`
		Sub       string          `json:"sub"`
		Scope     string          `json:"scope"`
		Exp       int64           `json:"exp"`
		Iss       string          `json:"iss"`
		Aud       json.RawMessage `json:"aud"`
		Username  string          `json:"username"`
		TokenType string          `json:"token_type"`
		ClientID  string          `json:"client_id"`
		Session   map[string]any  `json:"session"`
		Ext       map[string]any  `json:"ext"`
	}
	if err := json.Unmarshal(raw, &parsed); err != nil {
		return biz.Introspection{}, apperr.HydraUnavailable("respons introspection Hydra tidak valid")
	}
	return biz.Introspection{
		Active:    parsed.Active,
		Sub:       parsed.Sub,
		Scope:     parsed.Scope,
		Exp:       parsed.Exp,
		Iss:       parsed.Iss,
		Aud:       parseAudience(parsed.Aud),
		Username:  parsed.Username,
		TokenType: parsed.TokenType,
		ClientID:  parsed.ClientID,
		Session:   parsed.Session,
		Ext:       parsed.Ext,
	}, nil
}

func parseAudience(raw json.RawMessage) []string {
	if len(raw) == 0 {
		return nil
	}
	var single string
	if err := json.Unmarshal(raw, &single); err == nil {
		if strings.TrimSpace(single) != "" {
			return []string{single}
		}
		return nil
	}
	var list []string
	if err := json.Unmarshal(raw, &list); err == nil {
		return list
	}
	return nil
}

// DeleteLoginSessions invalidates all Hydra login sessions for subject.
func (c *HydraClient) DeleteLoginSessions(ctx context.Context, subject string) error {
	return c.deleteSessionEndpoint(ctx, "/admin/oauth2/auth/sessions/login?subject="+url.QueryEscape(subject), false)
}

// DeleteLoginSessionByID invalidates a single Hydra login session by its
// OIDC session id (the `sid` claim from the ID token).
func (c *HydraClient) DeleteLoginSessionByID(ctx context.Context, sid string) error {
	sid = strings.TrimSpace(sid)
	if sid == "" {
		return nil
	}
	return c.deleteSessionEndpoint(ctx, "/admin/oauth2/auth/sessions/login?sid="+url.QueryEscape(sid), false)
}

// DeleteConsentSessions invalidates all consent sessions (and associated
// access/refresh tokens) for subject.
func (c *HydraClient) DeleteConsentSessions(ctx context.Context, subject string) error {
	return c.deleteSessionEndpoint(ctx, "/admin/oauth2/auth/sessions/consent?subject="+url.QueryEscape(subject)+"&all=true", true)
}

func (c *HydraClient) deleteSessionEndpoint(ctx context.Context, path string, ignoreNotFound bool) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodDelete,
		strings.TrimRight(c.cfg.AdminURL, "/")+path, nil)
	if err != nil {
		return apperr.HydraUnavailable("gagal membuat request hapus sesi Hydra")
	}
	c.addClientAuth(req)
	resp, err := c.apiClient.Do(req)
	if err != nil {
		return apperr.HydraUnavailable("Hydra admin API tidak dapat dihubungi")
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
	if ignoreNotFound && (resp.StatusCode == http.StatusNotFound || resp.StatusCode == http.StatusMethodNotAllowed) {
		return nil
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return apperr.HydraUnavailable(fmt.Sprintf("hapus login session Hydra gagal (HTTP %d): %s", resp.StatusCode, strings.TrimSpace(string(body))))
	}
	return nil
}

func (c *HydraClient) adminJSON(ctx context.Context, method, path string, body any, out any) error {
	var reader io.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			return apperr.HydraUnavailable("gagal encode request Hydra admin")
		}
		reader = strings.NewReader(string(raw))
	}
	req, err := http.NewRequestWithContext(ctx, method, strings.TrimRight(c.cfg.AdminURL, "/")+path, reader)
	if err != nil {
		return apperr.HydraUnavailable("gagal membuat request Hydra admin")
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	req.Header.Set("Accept", "application/json")
	c.addClientAuth(req)
	resp, err := c.apiClient.Do(req)
	if err != nil {
		return apperr.HydraUnavailable("Hydra admin API tidak dapat dihubungi")
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return apperr.HydraUnavailable(fmt.Sprintf("Hydra admin %s %s gagal (HTTP %d): %s", method, path, resp.StatusCode, strings.TrimSpace(string(raw))))
	}
	if out != nil && len(raw) > 0 {
		if err := json.Unmarshal(raw, out); err != nil {
			return apperr.HydraUnavailable("respons Hydra admin tidak valid")
		}
	}
	return nil
}

func (c *HydraClient) formPost(ctx context.Context, client *http.Client, path string, form url.Values) ([]byte, int, error) {
	return c.formPostURL(ctx, client, strings.TrimRight(c.cfg.InternalURL, "/")+path, form)
}

func (c *HydraClient) formPostURL(ctx context.Context, client *http.Client, endpoint string, form url.Values) ([]byte, int, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, strings.NewReader(form.Encode()))
	if err != nil {
		return nil, 0, err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Accept", "application/json")
	c.addClientAuth(req)
	resp, err := client.Do(req)
	if err != nil {
		return nil, 0, err
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return nil, resp.StatusCode, err
	}
	return raw, resp.StatusCode, nil
}

func (c *HydraClient) addClientAuth(req *http.Request) {
	if c.cfg.ClientSecret == "" {
		return
	}
	req.SetBasicAuth(c.cfg.ClientID, c.cfg.ClientSecret)
}

func (c *HydraClient) newFlow() (*authFlow, error) {
	jar, err := cookiejar.New(nil)
	if err != nil {
		return nil, err
	}
	timeout := c.cfg.Timeout.Duration
	if timeout <= 0 {
		timeout = 5 * time.Second
	}
	return &authFlow{
		client: &http.Client{
			Timeout:       timeout,
			Jar:           jar,
			CheckRedirect: noRedirect,
		},
		expires: time.Now().Add(10 * time.Minute),
	}, nil
}

func (c *HydraClient) storeFlow(id string, flow *authFlow) {
	c.mu.Lock()
	defer c.mu.Unlock()
	now := time.Now()
	for key, existing := range c.flows {
		if existing.expires.Before(now) {
			delete(c.flows, key)
		}
	}
	c.flows[id] = flow
}

func (c *HydraClient) loadFlow(id string) *authFlow {
	c.mu.Lock()
	defer c.mu.Unlock()
	flow, ok := c.flows[id]
	if !ok || flow.expires.Before(time.Now()) {
		delete(c.flows, id)
		return nil
	}
	return flow
}

func (c *HydraClient) dropFlow(id string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	delete(c.flows, id)
}

func sessionPayload(claims map[string]string) map[string]any {
	return map[string]any{
		"access_token": claims,
		"id_token":     claims,
	}
}

func randomToken(n int) (string, error) {
	buf := make([]byte, n)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(buf), nil
}
