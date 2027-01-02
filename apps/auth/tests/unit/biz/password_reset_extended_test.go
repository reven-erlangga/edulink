package biz_test

import (
	"context"
	"errors"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/edulink/auth/internal/feature/auth/biz"
	"github.com/edulink/auth/internal/feature/auth/data"
	"github.com/edulink/auth/internal/shared/apperr"
)

func newExtendedResetFixture(t *testing.T, reset biz.PasswordResetPolicy, password biz.PasswordPolicy, tokens ...string) *resetFixture {
	t.Helper()
	if len(tokens) == 0 {
		tokens = []string{"token-T1", "token-T2", "token-T3"}
	}
	repo := data.NewMemoryUserRepository(data.DemoUsers())
	hydra := &fakeHydra{}
	mailer := &fakeResetMailer{}
	src := &fakeTokenSource{values: tokens}
	f := &resetFixture{
		repo:   repo,
		hydra:  hydra,
		mailer: mailer,
		now:    time.Date(2027, 1, 1, 8, 0, 0, 0, time.UTC),
	}
	f.uc = biz.NewUsecase(repo, hydra, "http://localhost:4444/",
		biz.WithPasswordReset(repo, mailer, reset),
		biz.WithPasswordPolicy(password),
		biz.WithClock(func() time.Time { return f.now }),
		biz.WithTokenGenerator(src.next),
	)
	return f
}

func TestTenantFromHost(t *testing.T) {
	cases := []struct {
		host string
		want string
	}{
		{"demo.localhost:8102", "demo"},
		{"yadika.localhost", "yadika"},
		{"guru.demo.localhost", "demo"},
		{"belajar.yadika.edulink.com", "yadika"},
		{"demo.edulink.com", "demo"},
		{"localhost:8102", ""},
		{"127.0.0.1:8102", ""},
		{"login.localhost", ""},
		{"www.demo.localhost", ""},
		{"", ""},
		{"edulink.com", ""},
	}
	for _, tc := range cases {
		if got := biz.TenantFromHost(tc.host); got != tc.want {
			t.Errorf("TenantFromHost(%q) = %q, want %q", tc.host, got, tc.want)
		}
	}
}

func TestForgotPasswordTenantHostTemplateAndConfigTTL(t *testing.T) {
	f := newExtendedResetFixture(t, biz.PasswordResetPolicy{
		ResetURL:          "http://localhost:4321/auth/forgot-password",
		ResetURLTemplate:  "https://{tenant}.edulink.id/auth/forgot-password",
		TokenTTL:          2 * time.Hour,
		Cooldown:          60 * time.Second,
		MinPasswordLength: 8,
		IPMaxRequests:     20,
		AccountMaxRequests: 5,
		RateWindow:        15 * time.Minute,
	}, biz.PasswordPolicy{MinLength: 8, MaxLength: 128})

	// Tenant can be derived from the Host header when the body omits it.
	if err := f.uc.ForgotPassword(context.Background(), biz.ForgotPasswordInput{
		Email: "  Teacher@Demo.Sch.ID ",
		Host:  "demo.localhost:8102",
		IP:    "203.0.113.5",
	}); err != nil {
		t.Fatalf("ForgotPassword: %v", err)
	}
	if len(f.mailer.sent) != 1 {
		t.Fatalf("sent emails = %d, want 1", len(f.mailer.sent))
	}
	email := f.mailer.sent[0]
	if email.ExpiresMinutes != 120 {
		t.Fatalf("expires minutes = %d, want 120 from config TTL", email.ExpiresMinutes)
	}
	u, err := url.Parse(email.ResetURL)
	if err != nil {
		t.Fatalf("parse reset URL: %v", err)
	}
	if u.Host != "demo.edulink.id" || u.Path != "/auth/forgot-password" || u.Query().Get("token") == "" {
		t.Fatalf("reset URL must use tenant host and token: %q", email.ResetURL)
	}
}

func TestForgotPasswordRateLimitsIPAndAccount(t *testing.T) {
	t.Run("per account", func(t *testing.T) {
		f := newExtendedResetFixture(t, biz.PasswordResetPolicy{
			ResetURL:           "http://localhost:4321/auth/forgot-password",
			ResetURLTemplate:   "http://{tenant}.localhost:4321/auth/forgot-password",
			TokenTTL:           30 * time.Minute,
			Cooldown:           60 * time.Second,
			MinPasswordLength:  8,
			IPMaxRequests:      10,
			AccountMaxRequests: 1,
			RateWindow:         15 * time.Minute,
		}, biz.PasswordPolicy{MinLength: 8, MaxLength: 128})
		ctx := context.Background()
		if err := f.uc.ForgotPassword(ctx, biz.ForgotPasswordInput{Tenant: "demo", Email: "owner@demo.sch.id", IP: "198.51.100.1"}); err != nil {
			t.Fatalf("first request: %v", err)
		}
		err := f.uc.ForgotPassword(ctx, biz.ForgotPasswordInput{Tenant: "demo", Email: "owner@demo.sch.id", IP: "198.51.100.2"})
		var appErr *apperr.Error
		if !errors.As(err, &appErr) || appErr.Code != "RATE_LIMITED" || appErr.Status != 429 {
			t.Fatalf("second request = %v, want RATE_LIMITED 429", err)
		}
		if len(f.mailer.sent) != 1 {
			t.Fatalf("rate limited account must not resend email, sent = %d", len(f.mailer.sent))
		}
		// Unknown identifiers get the same per-account budget behaviour.
		if err := f.uc.ForgotPassword(ctx, biz.ForgotPasswordInput{Tenant: "demo", Email: "nobody@demo.sch.id", IP: "198.51.100.3"}); err != nil {
			t.Fatalf("first unknown request: %v", err)
		}
		err = f.uc.ForgotPassword(ctx, biz.ForgotPasswordInput{Tenant: "demo", Email: "nobody@demo.sch.id", IP: "198.51.100.4"})
		if !errors.As(err, &appErr) || appErr.Code != "RATE_LIMITED" {
			t.Fatalf("second unknown request = %v, want RATE_LIMITED", err)
		}
	})

	t.Run("per ip", func(t *testing.T) {
		f := newExtendedResetFixture(t, biz.PasswordResetPolicy{
			ResetURL:           "http://localhost:4321/auth/forgot-password",
			TokenTTL:           30 * time.Minute,
			Cooldown:           60 * time.Second,
			MinPasswordLength:  8,
			IPMaxRequests:      1,
			AccountMaxRequests: 10,
			RateWindow:         15 * time.Minute,
		}, biz.PasswordPolicy{MinLength: 8, MaxLength: 128})
		ctx := context.Background()
		if err := f.uc.ForgotPassword(ctx, biz.ForgotPasswordInput{Tenant: "demo", Email: "owner@demo.sch.id", IP: "192.0.2.10"}); err != nil {
			t.Fatalf("first ip request: %v", err)
		}
		err := f.uc.ForgotPassword(ctx, biz.ForgotPasswordInput{Tenant: "demo", Email: "teacher@demo.sch.id", IP: "192.0.2.10"})
		var appErr *apperr.Error
		if !errors.As(err, &appErr) || appErr.Code != "RATE_LIMITED" || appErr.Status != 429 {
			t.Fatalf("second ip request = %v, want RATE_LIMITED 429", err)
		}
		if len(f.mailer.sent) != 1 {
			t.Fatalf("ip rate limit must suppress email, sent = %d", len(f.mailer.sent))
		}
		if err := f.uc.ForgotPassword(ctx, biz.ForgotPasswordInput{Tenant: "demo", Email: "teacher@demo.sch.id", IP: "192.0.2.11"}); err != nil {
			t.Fatalf("different ip request should pass: %v", err)
		}
	})
}

func TestPasswordPolicyConfigAndTokenT1ConsumedOnce(t *testing.T) {
	f := newExtendedResetFixture(t, biz.PasswordResetPolicy{
		ResetURL:          "http://localhost:4321/auth/forgot-password",
		ResetURLTemplate:  "http://{tenant}.localhost:4321/auth/forgot-password",
		TokenTTL:          30 * time.Minute,
		Cooldown:          60 * time.Second,
		MinPasswordLength: 8,
	}, biz.PasswordPolicy{
		MinLength: 10, MaxLength: 24, RequireUppercase: true, RequireLowercase: true,
		RequireDigit: true, RequireSymbol: false,
	}, "token-T1")
	ctx := context.Background()
	if err := f.uc.ForgotPassword(ctx, biz.ForgotPasswordInput{Tenant: "demo", Email: "owner@demo.sch.id", IP: "203.0.113.20"}); err != nil {
		t.Fatalf("ForgotPassword: %v", err)
	}
	tokenT1 := tokenFromResetEmail(t, f.mailer.sent[0])
	if tokenT1 != "token-T1" {
		t.Fatalf("token T1 = %q, want token-T1", tokenT1)
	}

	// Each weak password is rejected by policy without consuming T1.
	for _, weak := range []string{
		"Short1A",          // too short
		"alllowercase1",    // no uppercase
		"ALLUPPERCASE1",    // no lowercase
		"NoDigitsHere",     // no digit
		strings.Repeat("Aa1", 9), // too long (27 > 24)
	} {
		err := f.uc.ResetPassword(ctx, biz.ResetPasswordInput{Token: tokenT1, Password: weak})
		var appErr *apperr.Error
		if !errors.As(err, &appErr) || appErr.Code != "VALIDATION_FAILED" || appErr.Status != 400 {
			t.Fatalf("ResetPassword(%q) = %v, want VALIDATION_FAILED", weak, err)
		}
	}

	if err := f.uc.ResetPassword(ctx, biz.ResetPasswordInput{Token: tokenT1, Password: "ValidPass123"}); err != nil {
		t.Fatalf("ResetPassword with valid password: %v", err)
	}
	// Token T1 is single-use: consuming it again fails.
	err := f.uc.ResetPassword(ctx, biz.ResetPasswordInput{Token: tokenT1, Password: "AnotherPass123"})
	var appErr *apperr.Error
	if !errors.As(err, &appErr) || appErr.Code != "RESET_TOKEN_INVALID" || appErr.Status != 400 {
		t.Fatalf("reused T1 = %v, want RESET_TOKEN_INVALID", err)
	}
}

func TestResetPasswordTTLFromConfig(t *testing.T) {
	f := newExtendedResetFixture(t, biz.PasswordResetPolicy{
		ResetURL:          "http://localhost:4321/auth/forgot-password",
		TokenTTL:          10 * time.Minute,
		Cooldown:          60 * time.Second,
		MinPasswordLength: 8,
	}, biz.PasswordPolicy{MinLength: 8, MaxLength: 128}, "token-T1")
	ctx := context.Background()
	if err := f.uc.ForgotPassword(ctx, biz.ForgotPasswordInput{Tenant: "demo", Email: "owner@demo.sch.id", IP: "203.0.113.30"}); err != nil {
		t.Fatalf("ForgotPassword: %v", err)
	}
	token := tokenFromResetEmail(t, f.mailer.sent[0])
	f.advance(10 * time.Minute)
	err := f.uc.ResetPassword(ctx, biz.ResetPasswordInput{Token: token, Password: "ValidPass123"})
	var appErr *apperr.Error
	if !errors.As(err, &appErr) || appErr.Code != "RESET_TOKEN_INVALID" {
		t.Fatalf("expired token = %v, want RESET_TOKEN_INVALID", err)
	}
}
