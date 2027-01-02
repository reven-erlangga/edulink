package biz_test

import (
	"context"
	"errors"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/edulink/auth/internal/feature/auth/biz"
	"github.com/edulink/auth/internal/feature/auth/data"
	"github.com/edulink/auth/internal/shared/apperr"
)

type fakeHydra struct {
	session          biz.AuthSession
	acceptedSubject  string
	acceptedClaims   map[string]string
	consentCalls     int
	exchangeCode     string
	exchangeVerifier string
	exchangeResult   biz.TokenSet
	exchangeErr      error
	refreshResult    biz.TokenSet
	refreshErr       error
	refreshCalls     int32
	refreshGate      chan struct{}
	revoked          []string
	revokeErr        error
	introspection    biz.Introspection
	introspectErr    error
	introspectCalls  int
	deletedSubjects  []string
	deletedSIDs      []string
	deleteErr        error
	beginErr         error
	acceptErr        error
	consentErr       error
}

func (f *fakeHydra) BeginAuthorization(_ context.Context, _ string) (biz.AuthSession, error) {
	if f.beginErr != nil {
		return biz.AuthSession{}, f.beginErr
	}
	if f.session.LoginChallenge == "" {
		f.session = biz.AuthSession{LoginChallenge: "challenge-1", State: "state-1", CodeVerifier: "verifier-1"}
	}
	return f.session, nil
}

func (f *fakeHydra) AcceptLogin(_ context.Context, _ biz.AuthSession, subject string, claims map[string]string) (string, error) {
	if f.acceptErr != nil {
		return "", f.acceptErr
	}
	f.acceptedSubject = subject
	f.acceptedClaims = claims
	return "http://hydra/consent?consent_challenge=c-1", nil
}

func (f *fakeHydra) AcceptConsentIfNeeded(_ context.Context, session biz.AuthSession, _ string, claims map[string]string) (string, error) {
	if f.consentErr != nil {
		return "", f.consentErr
	}
	f.consentCalls++
	if f.acceptedClaims == nil {
		f.acceptedClaims = claims
	}
	return "http://localhost:8102/api/v1/auth/callback?code=code-1&state=" + session.State, nil
}

func (f *fakeHydra) ExchangeCode(_ context.Context, session biz.AuthSession, code string) (biz.TokenSet, error) {
	f.exchangeCode = code
	f.exchangeVerifier = session.CodeVerifier
	if f.exchangeErr != nil {
		return biz.TokenSet{}, f.exchangeErr
	}
	if f.exchangeResult.AccessToken == "" {
		return biz.TokenSet{AccessToken: "access-1", RefreshToken: "refresh-1", IDToken: "id-1", TokenType: "bearer", ExpiresIn: 900}, nil
	}
	return f.exchangeResult, nil
}

func (f *fakeHydra) RefreshToken(_ context.Context, _ string) (biz.TokenSet, error) {
	atomic.AddInt32(&f.refreshCalls, 1)
	if f.refreshGate != nil {
		<-f.refreshGate
	}
	if f.refreshErr != nil {
		return biz.TokenSet{}, f.refreshErr
	}
	if f.refreshResult.AccessToken == "" {
		return biz.TokenSet{AccessToken: "access-2", RefreshToken: "refresh-2", TokenType: "bearer", ExpiresIn: 900}, nil
	}
	return f.refreshResult, nil
}

func (f *fakeHydra) RevokeToken(_ context.Context, token, _ string) error {
	f.revoked = append(f.revoked, token)
	return f.revokeErr
}

func (f *fakeHydra) Introspect(_ context.Context, _ string) (biz.Introspection, error) {
	f.introspectCalls++
	if f.introspectErr != nil {
		return biz.Introspection{}, f.introspectErr
	}
	return f.introspection, nil
}

func (f *fakeHydra) DeleteLoginSessions(_ context.Context, subject string) error {
	if f.deleteErr != nil {
		return f.deleteErr
	}
	f.deletedSubjects = append(f.deletedSubjects, subject)
	return nil
}

func (f *fakeHydra) DeleteLoginSessionByID(_ context.Context, sid string) error {
	if f.deleteErr != nil {
		return f.deleteErr
	}
	f.deletedSIDs = append(f.deletedSIDs, sid)
	return nil
}

func newTestUsecase(h *fakeHydra) *biz.Usecase {
	if h == nil {
		h = &fakeHydra{}
	}
	repo := data.NewMemoryUserRepository(data.DemoUsers())
	return biz.NewUsecase(repo, h, "http://localhost:4444/")
}

func TestLoginSuccessForEveryRole(t *testing.T) {
	for _, role := range biz.SupportedRoles {
		role := role
		t.Run(role, func(t *testing.T) {
			h := &fakeHydra{}
			uc := newTestUsecase(h)
			out, err := uc.Login(context.Background(), biz.LoginInput{
				Tenant:     "demo",
				Identifier: role + "@demo.sch.id",
				Password:   "demo-password",
				Role:       role,
			})
			if err != nil {
				t.Fatalf("Login returned error: %v", err)
			}
			if out.Role != role {
				t.Fatalf("role = %q, want %q", out.Role, role)
			}
			if out.Tokens.AccessToken != "access-1" || out.Tokens.RefreshToken != "refresh-1" {
				t.Fatalf("unexpected tokens: %+v", out.Tokens)
			}
			if h.acceptedSubject != out.User.ID {
				t.Fatalf("accepted subject = %q, want %q", h.acceptedSubject, out.User.ID)
			}
			if h.acceptedClaims["role"] != role {
				t.Fatalf("claim role = %q, want %q", h.acceptedClaims["role"], role)
			}
			if h.acceptedClaims["tenant"] != "demo" || h.acceptedClaims["email"] != role+"@demo.sch.id" {
				t.Fatalf("unexpected claims: %+v", h.acceptedClaims)
			}
			if h.exchangeCode != "code-1" || h.exchangeVerifier != "verifier-1" {
				t.Fatalf("exchange code/verifier = %q/%q", h.exchangeCode, h.exchangeVerifier)
			}
		})
	}
}

func TestLoginDefaultsToPrimaryRole(t *testing.T) {
	h := &fakeHydra{}
	uc := newTestUsecase(h)
	out, err := uc.Login(context.Background(), biz.LoginInput{
		Tenant:     "demo",
		Identifier: "teacher@demo.sch.id",
		Password:   "demo-password",
	})
	if err != nil {
		t.Fatalf("Login returned error: %v", err)
	}
	if out.Role != "teacher" {
		t.Fatalf("role = %q, want teacher", out.Role)
	}
}

func TestLoginErrors(t *testing.T) {
	cases := []struct {
		name     string
		input    biz.LoginInput
		hydra    *fakeHydra
		wantCode string
		wantHTTP int
	}{
		{
			name:     "missing fields",
			input:    biz.LoginInput{Tenant: "demo", Identifier: "", Password: ""},
			wantCode: "VALIDATION_FAILED",
			wantHTTP: 400,
		},
		{
			name:     "unknown user",
			input:    biz.LoginInput{Tenant: "demo", Identifier: "nobody@demo.sch.id", Password: "demo-password"},
			wantCode: "BAD_CREDENTIALS",
			wantHTTP: 401,
		},
		{
			name:     "wrong password",
			input:    biz.LoginInput{Tenant: "demo", Identifier: "owner@demo.sch.id", Password: "wrong"},
			wantCode: "BAD_CREDENTIALS",
			wantHTTP: 401,
		},
		{
			name:     "role not assigned",
			input:    biz.LoginInput{Tenant: "demo", Identifier: "owner@demo.sch.id", Password: "demo-password", Role: "student"},
			wantCode: "ROLE_NOT_ALLOWED",
			wantHTTP: 403,
		},
		{
			name:     "hydra unavailable",
			input:    biz.LoginInput{Tenant: "demo", Identifier: "owner@demo.sch.id", Password: "demo-password"},
			hydra:    &fakeHydra{beginErr: errors.New("dial tcp refused")},
			wantCode: "HYDRA_UNAVAILABLE",
			wantHTTP: 502,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			uc := newTestUsecase(tc.hydra)
			_, err := uc.Login(context.Background(), tc.input)
			var appErr *apperr.Error
			if !errors.As(err, &appErr) {
				t.Fatalf("expected app error, got %v", err)
			}
			if appErr.Code != tc.wantCode || appErr.Status != tc.wantHTTP {
				t.Fatalf("got %s/%d, want %s/%d", appErr.Code, appErr.Status, tc.wantCode, tc.wantHTTP)
			}
		})
	}
}

func TestLoginInactiveUser(t *testing.T) {
	repo := data.NewMemoryUserRepository([]biz.User{{
		ID:             "u-1",
		OrganizationID: "org-1",
		Tenant:         "demo",
		Email:          "disabled@demo.sch.id",
		PasswordHash:   data.DevPasswordHash,
		Roles:          []string{"teacher"},
		IsActive:       false,
	}})
	uc := biz.NewUsecase(repo, &fakeHydra{}, "http://localhost:4444/")
	_, err := uc.Login(context.Background(), biz.LoginInput{
		Tenant:     "demo",
		Identifier: "disabled@demo.sch.id",
		Password:   "demo-password",
	})
	var appErr *apperr.Error
	if !errors.As(err, &appErr) || appErr.Code != "ACCOUNT_DISABLED" {
		t.Fatalf("expected ACCOUNT_DISABLED, got %v", err)
	}
}

func TestRefresh(t *testing.T) {
	h := &fakeHydra{}
	uc := newTestUsecase(h)
	tokens, err := uc.Refresh(context.Background(), biz.RefreshInput{RefreshToken: "refresh-old"})
	if err != nil {
		t.Fatalf("Refresh: %v", err)
	}
	if tokens.AccessToken != "access-2" || tokens.RefreshToken != "refresh-2" {
		t.Fatalf("unexpected tokens: %+v", tokens)
	}

	empties := &fakeHydra{refreshResult: biz.TokenSet{AccessToken: "access-3"}}
	uc = newTestUsecase(empties)
	tokens, err = uc.Refresh(context.Background(), biz.RefreshInput{RefreshToken: "refresh-old"})
	if err != nil {
		t.Fatalf("Refresh preserving token: %v", err)
	}
	if tokens.RefreshToken != "refresh-old" {
		t.Fatalf("expected old refresh token preserved, got %q", tokens.RefreshToken)
	}
}

func TestRefreshErrors(t *testing.T) {
	uc := newTestUsecase(nil)
	_, err := uc.Refresh(context.Background(), biz.RefreshInput{RefreshToken: "  "})
	var appErr *apperr.Error
	if !errors.As(err, &appErr) || appErr.Code != "VALIDATION_FAILED" {
		t.Fatalf("expected VALIDATION_FAILED, got %v", err)
	}

	h := &fakeHydra{refreshErr: apperr.TokenInvalid()}
	uc = newTestUsecase(h)
	_, err = uc.Refresh(context.Background(), biz.RefreshInput{RefreshToken: "revoked"})
	if !errors.As(err, &appErr) || appErr.Code != "TOKEN_INVALID" {
		t.Fatalf("expected TOKEN_INVALID, got %v", err)
	}
}

func TestLogoutRevokesTokensAndSession(t *testing.T) {
	h := &fakeHydra{introspection: biz.Introspection{Active: true, Sub: "u-1"}}
	uc := newTestUsecase(h)
	out, err := uc.Logout(context.Background(), biz.LogoutInput{
		AccessToken:           "access-1",
		RefreshToken:          "refresh-1",
		IDTokenHint:           "id-1",
		PostLogoutRedirectURI: "http://localhost:4321/auth/login",
	})
	if err != nil {
		t.Fatalf("Logout: %v", err)
	}
	if out.Subject != "u-1" {
		t.Fatalf("subject = %q, want u-1", out.Subject)
	}
	if strings.Join(h.revoked, ",") != "refresh-1,access-1" {
		t.Fatalf("revoked = %v", h.revoked)
	}
	if len(h.deletedSubjects) != 1 || h.deletedSubjects[0] != "u-1" {
		t.Fatalf("deleted subjects = %v", h.deletedSubjects)
	}
	if !strings.Contains(out.LogoutURL, "id_token_hint=id-1") || !strings.Contains(out.LogoutURL, "post_logout_redirect_uri=") {
		t.Fatalf("unexpected logout URL: %q", out.LogoutURL)
	}
}

func TestLogoutErrors(t *testing.T) {
	uc := newTestUsecase(nil)
	_, err := uc.Logout(context.Background(), biz.LogoutInput{})
	var appErr *apperr.Error
	if !errors.As(err, &appErr) || appErr.Code != "VALIDATION_FAILED" {
		t.Fatalf("expected VALIDATION_FAILED, got %v", err)
	}

	h := &fakeHydra{revokeErr: apperr.HydraUnavailable("down")}
	uc = newTestUsecase(h)
	_, err = uc.Logout(context.Background(), biz.LogoutInput{RefreshToken: "refresh-1", Subject: "u-1"})
	if !errors.As(err, &appErr) || appErr.Code != "LOGOUT_FAILED" {
		t.Fatalf("expected LOGOUT_FAILED, got %v", err)
	}
}
