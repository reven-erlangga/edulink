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

type fakeResetMailer struct {
	sent []biz.PasswordResetEmail
	err  error
}

func (m *fakeResetMailer) SendPasswordReset(_ context.Context, email biz.PasswordResetEmail) error {
	m.sent = append(m.sent, email)
	return m.err
}

type fakeTokenSource struct {
	values []string
	err    error
}

func (s *fakeTokenSource) next() (string, error) {
	if s.err != nil {
		return "", s.err
	}
	v := s.values[0]
	s.values = s.values[1:]
	return v, nil
}

type resetFixture struct {
	uc     *biz.Usecase
	repo   *data.MemoryUserRepository
	hydra  *fakeHydra
	mailer *fakeResetMailer
	now    time.Time
}

func newResetFixture(t *testing.T, users []biz.User, tokens ...string) *resetFixture {
	t.Helper()
	if users == nil {
		users = data.DemoUsers()
	}
	if len(tokens) == 0 {
		tokens = []string{"reset-token-1", "reset-token-2"}
	}
	repo := data.NewMemoryUserRepository(users)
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
		biz.WithPasswordReset(repo, mailer, biz.PasswordResetPolicy{
			ResetURL:          "http://localhost:4321/auth/reset-password",
			TokenTTL:          30 * time.Minute,
			Cooldown:          60 * time.Second,
			MinPasswordLength: 8,
		}),
		biz.WithClock(func() time.Time { return f.now }),
		biz.WithTokenGenerator(src.next),
	)
	return f
}

func (f *resetFixture) advance(d time.Duration) { f.now = f.now.Add(d) }

func tokenFromResetEmail(t *testing.T, email biz.PasswordResetEmail) string {
	t.Helper()
	u, err := url.Parse(email.ResetURL)
	if err != nil {
		t.Fatalf("parse reset URL %q: %v", email.ResetURL, err)
	}
	if u.Scheme == "" || u.Host == "" || u.Path == "" {
		t.Fatalf("unexpected reset URL base: %q", email.ResetURL)
	}
	token := u.Query().Get("token")
	if token == "" {
		t.Fatalf("reset URL missing token: %q", email.ResetURL)
	}
	return token
}

func TestForgotPasswordSendsResetLinkForActiveUser(t *testing.T) {
	f := newResetFixture(t, nil)
	ctx := context.Background()
	if err := f.uc.ForgotPassword(ctx, biz.ForgotPasswordInput{
		Tenant: "  DEMO ",
		Email:  " Teacher@Demo.Sch.ID ",
	}); err != nil {
		t.Fatalf("ForgotPassword: %v", err)
	}
	if len(f.mailer.sent) != 1 {
		t.Fatalf("sent emails = %d, want 1", len(f.mailer.sent))
	}
	email := f.mailer.sent[0]
	if email.ToEmail != "teacher@demo.sch.id" || email.ToName != "Demo teacher" || email.Tenant != "demo" {
		t.Fatalf("unexpected reset email metadata: %+v", email)
	}
	if email.ExpiresMinutes != 30 {
		t.Fatalf("expires minutes = %d, want 30", email.ExpiresMinutes)
	}
	token := tokenFromResetEmail(t, email)
	if !strings.HasPrefix(email.ResetURL, "http://localhost:4321/auth/reset-password?token=") {
		t.Fatalf("unexpected reset URL: %q", email.ResetURL)
	}
	// The raw token must never be stored directly; using it must consume the
	// hashed token created by ForgotPassword.
	if err := f.uc.ResetPassword(ctx, biz.ResetPasswordInput{Token: token, Password: "new-password-1"}); err != nil {
		t.Fatalf("ResetPassword: %v", err)
	}
	if len(f.hydra.deletedSubjects) != 1 || f.hydra.deletedSubjects[0] != "00000000-0000-0000-0000-000000000109" {
		t.Fatalf("expected hydra login session deletion, got %v", f.hydra.deletedSubjects)
	}
}

func TestForgotPasswordEnumerationSafeNoOps(t *testing.T) {
	inactive := data.DemoUsers()
	inactive[0].IsActive = false
	cases := []struct {
		name  string
		users []biz.User
		input biz.ForgotPasswordInput
		setup func(*resetFixture)
	}{
		{
			name:  "unknown email",
			input: biz.ForgotPasswordInput{Tenant: "demo", Email: "nobody@demo.sch.id"},
		},
		{
			name:  "unknown tenant",
			input: biz.ForgotPasswordInput{Tenant: "other", Email: "owner@demo.sch.id"},
		},
		{
			name:  "inactive user",
			users: inactive,
			input: biz.ForgotPasswordInput{Tenant: "demo", Email: "owner@demo.sch.id"},
		},
		{
			name:  "cooldown suppression",
			input: biz.ForgotPasswordInput{Tenant: "demo", Email: "owner@demo.sch.id"},
			setup: func(f *resetFixture) {
				if err := f.uc.ForgotPassword(context.Background(), biz.ForgotPasswordInput{Tenant: "demo", Email: "owner@demo.sch.id"}); err != nil {
					t.Fatalf("first ForgotPassword: %v", err)
				}
				f.advance(30 * time.Second)
			},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			f := newResetFixture(t, tc.users)
			baseline := 0
			if tc.setup != nil {
				tc.setup(f)
				baseline = len(f.mailer.sent)
			}
			if err := f.uc.ForgotPassword(context.Background(), tc.input); err != nil {
				t.Fatalf("ForgotPassword returned error: %v", err)
			}
			if len(f.mailer.sent) != baseline {
				t.Fatalf("sent emails = %d, want %d", len(f.mailer.sent), baseline)
			}
		})
	}
}

func TestForgotPasswordCooldownExpires(t *testing.T) {
	f := newResetFixture(t, nil, "token-1", "token-2")
	ctx := context.Background()
	in := biz.ForgotPasswordInput{Tenant: "demo", Email: "owner@demo.sch.id"}
	if err := f.uc.ForgotPassword(ctx, in); err != nil {
		t.Fatalf("first ForgotPassword: %v", err)
	}
	f.advance(61 * time.Second)
	if err := f.uc.ForgotPassword(ctx, in); err != nil {
		t.Fatalf("second ForgotPassword: %v", err)
	}
	if len(f.mailer.sent) != 2 {
		t.Fatalf("sent emails = %d, want 2", len(f.mailer.sent))
	}
	if tokenFromResetEmail(t, f.mailer.sent[0]) == tokenFromResetEmail(t, f.mailer.sent[1]) {
		t.Fatalf("expected distinct reset tokens")
	}
}

func TestForgotPasswordValidationAndErrors(t *testing.T) {
	ctx := context.Background()
	f := newResetFixture(t, nil)
	for _, in := range []biz.ForgotPasswordInput{
		{Email: "owner@demo.sch.id"},
		{Tenant: "demo"},
		{Tenant: "Bad Tenant!", Email: "owner@demo.sch.id"},
	} {
		err := f.uc.ForgotPassword(ctx, in)
		var appErr *apperr.Error
		if !errors.As(err, &appErr) || appErr.Code != "VALIDATION_FAILED" || appErr.Status != 400 {
			t.Fatalf("ForgotPassword(%+v) = %v, want VALIDATION_FAILED", in, err)
		}
	}
	for _, in := range []biz.ForgotPasswordInput{
		{Tenant: "demo", Email: "not-an-email"},
		{Tenant: "demo", Email: "user@@example.com"},
	} {
		if err := f.uc.ForgotPassword(ctx, in); err != nil {
			t.Fatalf("non-email identifier ForgotPassword(%+v) = %v, want silent no-op", in, err)
		}
	}
	if len(f.mailer.sent) != 0 {
		t.Fatalf("non-email identifiers must not send email, sent = %d", len(f.mailer.sent))
	}

	unconfigured := biz.NewUsecase(data.NewMemoryUserRepository(data.DemoUsers()), &fakeHydra{}, "http://localhost:4444/")
	err := unconfigured.ForgotPassword(ctx, biz.ForgotPasswordInput{Tenant: "demo", Email: "owner@demo.sch.id"})
	var appErr *apperr.Error
	if !errors.As(err, &appErr) || appErr.Code != "PASSWORD_RESET_UNAVAILABLE" || appErr.Status != 503 {
		t.Fatalf("unconfigured ForgotPassword = %v, want PASSWORD_RESET_UNAVAILABLE", err)
	}

	mailErr := errors.New("plunk unavailable")
	f = newResetFixture(t, nil)
	f.mailer.err = mailErr
	err = f.uc.ForgotPassword(ctx, biz.ForgotPasswordInput{Tenant: "demo", Email: "owner@demo.sch.id"})
	if !errors.Is(err, mailErr) {
		t.Fatalf("ForgotPassword with mailer error = %v, want wrapped mailer error", err)
	}
}

func TestForgotPasswordTokenGenerationError(t *testing.T) {
	repo := data.NewMemoryUserRepository(data.DemoUsers())
	mailer := &fakeResetMailer{}
	genErr := errors.New("entropy unavailable")
	uc := biz.NewUsecase(repo, &fakeHydra{}, "http://localhost:4444/",
		biz.WithPasswordReset(repo, mailer, biz.PasswordResetPolicy{
			ResetURL:          "http://localhost:4321/auth/reset-password",
			TokenTTL:          30 * time.Minute,
			Cooldown:          60 * time.Second,
			MinPasswordLength: 8,
		}),
		biz.WithTokenGenerator(func() (string, error) { return "", genErr }),
	)
	err := uc.ForgotPassword(context.Background(), biz.ForgotPasswordInput{Tenant: "demo", Email: "owner@demo.sch.id"})
	if !errors.Is(err, genErr) {
		t.Fatalf("ForgotPassword error = %v, want token generation error", err)
	}
	if len(mailer.sent) != 0 {
		t.Fatalf("no email should be sent on token generation failure")
	}
}

func TestResetPasswordChangesPasswordAndConsumesToken(t *testing.T) {
	f := newResetFixture(t, nil)
	ctx := context.Background()
	if err := f.uc.ForgotPassword(ctx, biz.ForgotPasswordInput{Tenant: "demo", Email: "teacher@demo.sch.id"}); err != nil {
		t.Fatalf("ForgotPassword: %v", err)
	}
	token := tokenFromResetEmail(t, f.mailer.sent[0])

	if _, err := f.uc.Login(ctx, biz.LoginInput{
		Tenant: "demo", Identifier: "teacher@demo.sch.id", Password: "demo-password", Role: "teacher",
	}); err != nil {
		t.Fatalf("login with old password before reset: %v", err)
	}

	if err := f.uc.ResetPassword(ctx, biz.ResetPasswordInput{Token: token, Password: "brand-new-password"}); err != nil {
		t.Fatalf("ResetPassword: %v", err)
	}
	if len(f.hydra.deletedSubjects) != 1 || f.hydra.deletedSubjects[0] != "00000000-0000-0000-0000-000000000109" {
		t.Fatalf("hydra deleted subjects = %v", f.hydra.deletedSubjects)
	}

	if _, err := f.uc.Login(ctx, biz.LoginInput{
		Tenant: "demo", Identifier: "teacher@demo.sch.id", Password: "demo-password", Role: "teacher",
	}); err == nil {
		t.Fatalf("login with old password should fail after reset")
	}
	if _, err := f.uc.Login(ctx, biz.LoginInput{
		Tenant: "demo", Identifier: "teacher@demo.sch.id", Password: "brand-new-password", Role: "teacher",
	}); err != nil {
		t.Fatalf("login with new password after reset: %v", err)
	}

	err := f.uc.ResetPassword(ctx, biz.ResetPasswordInput{Token: token, Password: "another-password"})
	var appErr *apperr.Error
	if !errors.As(err, &appErr) || appErr.Code != "RESET_TOKEN_INVALID" || appErr.Status != 400 {
		t.Fatalf("reused token error = %v, want RESET_TOKEN_INVALID", err)
	}
}

func TestResetPasswordInvalidatesOtherOutstandingTokens(t *testing.T) {
	f := newResetFixture(t, nil, "token-old", "token-new")
	ctx := context.Background()
	in := biz.ForgotPasswordInput{Tenant: "demo", Email: "owner@demo.sch.id"}
	if err := f.uc.ForgotPassword(ctx, in); err != nil {
		t.Fatalf("first ForgotPassword: %v", err)
	}
	f.advance(2 * time.Minute)
	if err := f.uc.ForgotPassword(ctx, in); err != nil {
		t.Fatalf("second ForgotPassword: %v", err)
	}
	if len(f.mailer.sent) != 2 {
		t.Fatalf("sent emails = %d, want 2", len(f.mailer.sent))
	}
	first := tokenFromResetEmail(t, f.mailer.sent[0])
	second := tokenFromResetEmail(t, f.mailer.sent[1])

	if err := f.uc.ResetPassword(ctx, biz.ResetPasswordInput{Token: second, Password: "new-password-1"}); err != nil {
		t.Fatalf("ResetPassword: %v", err)
	}
	err := f.uc.ResetPassword(ctx, biz.ResetPasswordInput{Token: first, Password: "new-password-2"})
	var appErr *apperr.Error
	if !errors.As(err, &appErr) || appErr.Code != "RESET_TOKEN_INVALID" {
		t.Fatalf("older token after reset = %v, want RESET_TOKEN_INVALID", err)
	}
}

func TestResetPasswordExpiredTokenAndValidation(t *testing.T) {
	f := newResetFixture(t, nil)
	ctx := context.Background()
	if err := f.uc.ForgotPassword(ctx, biz.ForgotPasswordInput{Tenant: "demo", Email: "owner@demo.sch.id"}); err != nil {
		t.Fatalf("ForgotPassword: %v", err)
	}
	token := tokenFromResetEmail(t, f.mailer.sent[0])

	var appErr *apperr.Error
	err := f.uc.ResetPassword(ctx, biz.ResetPasswordInput{Token: "  ", Password: "valid-password"})
	if !errors.As(err, &appErr) || appErr.Code != "VALIDATION_FAILED" {
		t.Fatalf("empty token error = %v", err)
	}
	err = f.uc.ResetPassword(ctx, biz.ResetPasswordInput{Token: token, Password: "short"})
	if !errors.As(err, &appErr) || appErr.Code != "VALIDATION_FAILED" || !strings.Contains(appErr.Message, "8") {
		t.Fatalf("short password error = %v", err)
	}
	err = f.uc.ResetPassword(ctx, biz.ResetPasswordInput{Token: "unknown-token", Password: "valid-password"})
	if !errors.As(err, &appErr) || appErr.Code != "RESET_TOKEN_INVALID" {
		t.Fatalf("unknown token error = %v", err)
	}

	f.advance(30 * time.Minute)
	err = f.uc.ResetPassword(ctx, biz.ResetPasswordInput{Token: token, Password: "valid-password"})
	if !errors.As(err, &appErr) || appErr.Code != "RESET_TOKEN_INVALID" {
		t.Fatalf("expired token error = %v", err)
	}
}

func TestResetPasswordMinLengthFromPolicy(t *testing.T) {
	repo := data.NewMemoryUserRepository(data.DemoUsers())
	mailer := &fakeResetMailer{}
	uc := biz.NewUsecase(repo, &fakeHydra{}, "http://localhost:4444/",
		biz.WithPasswordReset(repo, mailer, biz.PasswordResetPolicy{
			ResetURL:          "http://localhost:4321/auth/reset-password",
			TokenTTL:          30 * time.Minute,
			Cooldown:          60 * time.Second,
			MinPasswordLength: 12,
		}),
		biz.WithTokenGenerator(func() (string, error) { return "tok", nil }),
	)
	ctx := context.Background()
	if err := uc.ForgotPassword(ctx, biz.ForgotPasswordInput{Tenant: "demo", Email: "owner@demo.sch.id"}); err != nil {
		t.Fatalf("ForgotPassword: %v", err)
	}
	err := uc.ResetPassword(ctx, biz.ResetPasswordInput{Token: "tok", Password: "12345678901"})
	var appErr *apperr.Error
	if !errors.As(err, &appErr) || appErr.Code != "VALIDATION_FAILED" || !strings.Contains(appErr.Message, "12") {
		t.Fatalf("min length error = %v", err)
	}
}

func TestResetPasswordBestEffortSessionDeletion(t *testing.T) {
	f := newResetFixture(t, nil)
	f.hydra.deleteErr = errors.New("hydra admin unreachable")
	ctx := context.Background()
	if err := f.uc.ForgotPassword(ctx, biz.ForgotPasswordInput{Tenant: "demo", Email: "owner@demo.sch.id"}); err != nil {
		t.Fatalf("ForgotPassword: %v", err)
	}
	token := tokenFromResetEmail(t, f.mailer.sent[0])
	if err := f.uc.ResetPassword(ctx, biz.ResetPasswordInput{Token: token, Password: "new-password-1"}); err != nil {
		t.Fatalf("ResetPassword should ignore hydra session deletion failure: %v", err)
	}
}

func TestResetPasswordUnavailableWithoutRepository(t *testing.T) {
	uc := biz.NewUsecase(data.NewMemoryUserRepository(data.DemoUsers()), &fakeHydra{}, "http://localhost:4444/")
	err := uc.ResetPassword(context.Background(), biz.ResetPasswordInput{Token: "tok", Password: "valid-password"})
	var appErr *apperr.Error
	if !errors.As(err, &appErr) || appErr.Code != "PASSWORD_RESET_UNAVAILABLE" || appErr.Status != 503 {
		t.Fatalf("unconfigured ResetPassword = %v, want PASSWORD_RESET_UNAVAILABLE", err)
	}
}

func TestBuildResetURLEdgeCases(t *testing.T) {
	f := newResetFixture(t, nil)
	f.uc = biz.NewUsecase(data.NewMemoryUserRepository(data.DemoUsers()), &fakeHydra{}, "http://localhost:4444/",
		biz.WithPasswordReset(f.repo, f.mailer, biz.PasswordResetPolicy{
			ResetURL:          "not a url",
			TokenTTL:          30 * time.Minute,
			Cooldown:          60 * time.Second,
			MinPasswordLength: 8,
		}),
	)
	err := f.uc.ForgotPassword(context.Background(), biz.ForgotPasswordInput{Tenant: "demo", Email: "owner@demo.sch.id"})
	if err == nil {
		t.Fatalf("expected error for invalid reset URL")
	}
	if len(f.mailer.sent) != 0 {
		t.Fatalf("no email should be sent with invalid reset URL")
	}
}

func TestForgotPasswordPreservesExistingResetURLQuery(t *testing.T) {
	repo := data.NewMemoryUserRepository(data.DemoUsers())
	mailer := &fakeResetMailer{}
	uc := biz.NewUsecase(repo, &fakeHydra{}, "http://localhost:4444/",
		biz.WithPasswordReset(repo, mailer, biz.PasswordResetPolicy{
			ResetURL:          "http://localhost:4321/auth/reset-password?lang=id",
			TokenTTL:          90 * time.Second,
			Cooldown:          60 * time.Second,
			MinPasswordLength: 8,
		}),
		biz.WithTokenGenerator(func() (string, error) { return "tok", nil }),
	)
	if err := uc.ForgotPassword(context.Background(), biz.ForgotPasswordInput{Tenant: "demo", Email: "owner@demo.sch.id"}); err != nil {
		t.Fatalf("ForgotPassword: %v", err)
	}
	if len(mailer.sent) != 1 {
		t.Fatalf("sent emails = %d, want 1", len(mailer.sent))
	}
	email := mailer.sent[0]
	if email.ExpiresMinutes != 1 {
		t.Fatalf("sub-minute TTL should report 1 minute, got %d", email.ExpiresMinutes)
	}
	u, err := url.Parse(email.ResetURL)
	if err != nil {
		t.Fatalf("parse URL: %v", err)
	}
	if u.Query().Get("lang") != "id" || u.Query().Get("token") != "tok" {
		t.Fatalf("unexpected reset URL query: %q", email.ResetURL)
	}
}
