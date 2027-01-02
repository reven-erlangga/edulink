package biz_test

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"testing"
	"time"

	"github.com/edulink/auth/internal/feature/auth/biz"
	"github.com/edulink/auth/internal/feature/auth/data"
	"github.com/edulink/auth/internal/shared/apperr"
)

const demoOrgID = "00000000-0000-0000-0000-000000000001"

type fakePolicyResolver struct {
	policy *biz.AuthPolicy
	err    error
	calls  int
	orgs   []string
}

func (r *fakePolicyResolver) ResolveAuthPolicy(_ context.Context, organizationID string) (*biz.AuthPolicy, error) {
	r.calls++
	r.orgs = append(r.orgs, organizationID)
	if r.err != nil {
		return nil, r.err
	}
	if r.policy == nil {
		return nil, errors.New("no policy configured")
	}
	policy := *r.policy
	policy.OrganizationID = organizationID
	return &policy, nil
}

// validPlatformPolicy returns a policy inside every registry bound. Tests
// mutate individual fields to prove specific config-driven behavior.
func validPlatformPolicy() *biz.AuthPolicy {
	return &biz.AuthPolicy{
		OrganizationID:            demoOrgID,
		MaxFailedAttempts:         5,
		LockMinutes:               15,
		IPMaxAttempts:             5,
		IPWindowMinutes:           15,
		PasswordMinLength:         8,
		PasswordMaxLength:         128,
		ResetTTLHours:             24,
		ResetCooldownSeconds:      60,
		ResetIPMaxRequests:        20,
		ResetAccountMaxRequests:   5,
		ResetRateWindowMinutes:    15,
		InvitationTTLDays:         7,
		ActivationTTLDays:         7,
		SessionTTLHours:           720,
		IntrospectionCacheSeconds: 30,
	}
}

func newPolicyFixture(t *testing.T, resolver biz.AuthPolicyResolver, tokens ...string) *resetFixture {
	t.Helper()
	if len(tokens) == 0 {
		tokens = []string{"policy-token-1", "policy-token-2", "policy-token-3", "policy-token-4"}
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
	options := []biz.UsecaseOption{
		biz.WithPasswordReset(repo, mailer, biz.PasswordResetPolicy{
			ResetURL:          "http://localhost:4321/auth/forgot-password",
			ResetURLTemplate:  "http://{tenant}.localhost:4321/auth/forgot-password",
			TokenTTL:          30 * time.Minute,
			Cooldown:          60 * time.Second,
			MinPasswordLength: 8,
		}),
		biz.WithPolicy(biz.SecurityPolicy{}),
		biz.WithClock(func() time.Time { return f.now }),
		biz.WithTokenGenerator(src.next),
	}
	if resolver != nil {
		options = append(options, biz.WithPolicyResolver(resolver))
	}
	f.uc = biz.NewUsecase(repo, hydra, "http://localhost:4444/", options...)
	return f
}

func requireValidationFailed(t *testing.T, err error, context string) *apperr.Error {
	t.Helper()
	var appErr *apperr.Error
	if !errors.As(err, &appErr) || appErr.Code != "VALIDATION_FAILED" {
		t.Fatalf("%s = %v, want VALIDATION_FAILED", context, err)
	}
	return appErr
}

func TestPlatformPolicyPasswordRulesApplyToReset(t *testing.T) {
	platform := validPlatformPolicy()
	platform.PasswordMinLength = 12
	platform.PasswordMaxLength = 16
	platform.PasswordRequireUppercase = true
	platform.PasswordRequireDigit = true
	f := newPolicyFixture(t, &fakePolicyResolver{policy: platform})
	ctx := context.Background()
	if err := f.uc.ForgotPassword(ctx, biz.ForgotPasswordInput{Tenant: "demo", Email: "owner@demo.sch.id", IP: "203.0.113.40"}); err != nil {
		t.Fatalf("ForgotPassword: %v", err)
	}
	token := tokenFromResetEmail(t, f.mailer.sent[0])

	// 8 chars would pass the local policy but fails the platform policy, and
	// the rejection must not consume the single-use token.
	requireValidationFailed(t, f.uc.ResetPassword(ctx, biz.ResetPasswordInput{Token: token, Password: "Short1Aa"}), "short under platform policy")
	// Missing digit fails platform complexity.
	requireValidationFailed(t, f.uc.ResetPassword(ctx, biz.ResetPasswordInput{Token: token, Password: "NoDigitsHere"}), "no digit under platform policy")
	// 17 chars exceeds platform max 16.
	requireValidationFailed(t, f.uc.ResetPassword(ctx, biz.ResetPasswordInput{Token: token, Password: "ValidPass12345678"}), "too long under platform policy")

	if err := f.uc.ResetPassword(ctx, biz.ResetPasswordInput{Token: token, Password: "ValidPass123"}); err != nil {
		t.Fatalf("ResetPassword with platform-valid password: %v", err)
	}
}

func TestPlatformPolicyResetRejectsOldPasswordAndIdentifier(t *testing.T) {
	platform := validPlatformPolicy()
	f := newPolicyFixture(t, &fakePolicyResolver{policy: platform})
	ctx := context.Background()
	if err := f.uc.ForgotPassword(ctx, biz.ForgotPasswordInput{Tenant: "demo", Email: "teacher@demo.sch.id", IP: "203.0.113.41"}); err != nil {
		t.Fatalf("ForgotPassword: %v", err)
	}
	token := tokenFromResetEmail(t, f.mailer.sent[0])

	// Demo password is "demo-password": reusing it must be rejected even
	// though it satisfies the strength policy.
	err := f.uc.ResetPassword(ctx, biz.ResetPasswordInput{Token: token, Password: "demo-password"})
	requireValidationFailed(t, err, "reset reusing old password")
	// Using the account identifier (email) as password is rejected too.
	err = f.uc.ResetPassword(ctx, biz.ResetPasswordInput{Token: token, Password: "teacher@demo.sch.id"})
	requireValidationFailed(t, err, "reset using email as password")

	// Neither rejection consumed the token.
	if err := f.uc.ResetPassword(ctx, biz.ResetPasswordInput{Token: token, Password: "brand-new-password"}); err != nil {
		t.Fatalf("ResetPassword after rejections: %v", err)
	}
}

func TestPlatformPolicyResetTTLCooldownAndRateLimits(t *testing.T) {
	platform := validPlatformPolicy()
	platform.ResetTTLHours = 2
	platform.ResetCooldownSeconds = 3600
	platform.ResetAccountMaxRequests = 1
	platform.ResetIPMaxRequests = 100
	f := newPolicyFixture(t, &fakePolicyResolver{policy: platform})
	ctx := context.Background()

	if err := f.uc.ForgotPassword(ctx, biz.ForgotPasswordInput{Tenant: "demo", Email: "owner@demo.sch.id", IP: "203.0.113.50"}); err != nil {
		t.Fatalf("first ForgotPassword: %v", err)
	}
	if got := f.mailer.sent[0].ExpiresMinutes; got != 120 {
		t.Fatalf("expires minutes = %d, want 120 from platform reset_ttl_hours=2", got)
	}
	token := tokenFromResetEmail(t, f.mailer.sent[0])

	// Platform per-account budget is 1: a second request (different IP)
	// is rate limited even though the local budget is 5.
	err := f.uc.ForgotPassword(ctx, biz.ForgotPasswordInput{Tenant: "demo", Email: "owner@demo.sch.id", IP: "203.0.113.51"})
	var appErr *apperr.Error
	if !errors.As(err, &appErr) || appErr.Code != "RATE_LIMITED" {
		t.Fatalf("second ForgotPassword = %v, want RATE_LIMITED from platform account budget", err)
	}

	// The platform TTL governs expiry: after 2h the token is invalid.
	f.advance(2 * time.Hour)
	err = f.uc.ResetPassword(ctx, biz.ResetPasswordInput{Token: token, Password: "ValidPass123"})
	if !errors.As(err, &appErr) || appErr.Code != "RESET_TOKEN_INVALID" {
		t.Fatalf("expired platform-TTL token = %v, want RESET_TOKEN_INVALID", err)
	}
}

func TestPlatformPolicyRevokeOnResetFalseKeepsSessions(t *testing.T) {
	ctx := context.Background()

	// Platform false: tracked session and Hydra login session survive.
	platform := validPlatformPolicy()
	platform.RevokeOtherSessionsOnReset = false
	f := newPolicyFixture(t, &fakePolicyResolver{policy: platform})
	teacher := demoUserByEmail(t, f.repo, "teacher@demo.sch.id")
	session := &biz.Session{
		ID: "session-platform-false", UserID: teacher.ID, OrganizationID: demoOrgID, Tenant: "demo",
		CreatedAt: f.now, LastSeenAt: f.now, ExpiresAt: f.now.Add(time.Hour),
	}
	if err := f.repo.CreateSession(ctx, session); err != nil {
		t.Fatalf("CreateSession: %v", err)
	}
	if err := f.uc.ForgotPassword(ctx, biz.ForgotPasswordInput{Tenant: "demo", Email: "teacher@demo.sch.id", IP: "203.0.113.60"}); err != nil {
		t.Fatalf("ForgotPassword: %v", err)
	}
	token := tokenFromResetEmail(t, f.mailer.sent[0])
	if err := f.uc.ResetPassword(ctx, biz.ResetPasswordInput{Token: token, Password: "new-password-1"}); err != nil {
		t.Fatalf("ResetPassword: %v", err)
	}
	stored, err := f.repo.GetSession(ctx, session.ID)
	if err != nil {
		t.Fatalf("GetSession: %v", err)
	}
	if stored.RevokedAt != nil {
		t.Fatal("platform revoke=false must keep tracked sessions")
	}
	if len(f.hydra.deletedSubjects) != 0 {
		t.Fatalf("platform revoke=false must skip Hydra deletion, got %v", f.hydra.deletedSubjects)
	}

	// Platform true: immediate revocation like the local default.
	platformTrue := validPlatformPolicy()
	platformTrue.RevokeOtherSessionsOnReset = true
	f2 := newPolicyFixture(t, &fakePolicyResolver{policy: platformTrue})
	teacher2 := demoUserByEmail(t, f2.repo, "teacher@demo.sch.id")
	session2 := &biz.Session{
		ID: "session-platform-true", UserID: teacher2.ID, OrganizationID: demoOrgID, Tenant: "demo",
		CreatedAt: f2.now, LastSeenAt: f2.now, ExpiresAt: f2.now.Add(time.Hour),
	}
	if err := f2.repo.CreateSession(ctx, session2); err != nil {
		t.Fatalf("CreateSession: %v", err)
	}
	if err := f2.uc.ForgotPassword(ctx, biz.ForgotPasswordInput{Tenant: "demo", Email: "teacher@demo.sch.id", IP: "203.0.113.61"}); err != nil {
		t.Fatalf("ForgotPassword: %v", err)
	}
	token2 := tokenFromResetEmail(t, f2.mailer.sent[0])
	if err := f2.uc.ResetPassword(ctx, biz.ResetPasswordInput{Token: token2, Password: "new-password-1"}); err != nil {
		t.Fatalf("ResetPassword: %v", err)
	}
	stored2, err := f2.repo.GetSession(ctx, session2.ID)
	if err != nil {
		t.Fatalf("GetSession: %v", err)
	}
	if stored2.RevokedAt == nil {
		t.Fatal("platform revoke=true must revoke tracked sessions")
	}
	if len(f2.hydra.deletedSubjects) != 1 {
		t.Fatalf("platform revoke=true must delete Hydra sessions, got %v", f2.hydra.deletedSubjects)
	}
}

func demoUserByEmail(t *testing.T, repo *data.MemoryUserRepository, email string) *biz.User {
	t.Helper()
	user, err := repo.FindByEmail(context.Background(), "demo", email)
	if err != nil || user == nil {
		t.Fatalf("FindByEmail(%s): %v", email, err)
	}
	return user
}

func TestPlatformPolicyLoginLockoutAndIPThrottle(t *testing.T) {
	ctx := context.Background()

	// Account lockout after 2 failures (platform) instead of local 5.
	lockPlatform := validPlatformPolicy()
	lockPlatform.MaxFailedAttempts = 2
	lockPlatform.IPMaxAttempts = 50
	f := newPolicyFixture(t, &fakePolicyResolver{policy: lockPlatform})
	for i, ip := range []string{"198.51.100.10", "198.51.100.11"} {
		_, err := f.uc.Login(ctx, biz.LoginInput{
			Tenant: "demo", Identifier: "teacher@demo.sch.id", Password: "wrong-password", IP: ip,
		})
		var appErr *apperr.Error
		if !errors.As(err, &appErr) || appErr.Code != "BAD_CREDENTIALS" {
			t.Fatalf("failure %d = %v, want BAD_CREDENTIALS", i+1, err)
		}
	}
	_, err := f.uc.Login(ctx, biz.LoginInput{
		Tenant: "demo", Identifier: "teacher@demo.sch.id", Password: "demo-password", IP: "198.51.100.12",
	})
	var appErr *apperr.Error
	if !errors.As(err, &appErr) || appErr.Code != "ACCOUNT_LOCKED" {
		t.Fatalf("locked login = %v, want ACCOUNT_LOCKED after platform max=2", err)
	}

	// IP throttle after 2 failures from same IP+identifier (platform),
	// with the account lockout raised so only the throttle can fire.
	ipPlatform := validPlatformPolicy()
	ipPlatform.MaxFailedAttempts = 50
	ipPlatform.IPMaxAttempts = 2
	f2 := newPolicyFixture(t, &fakePolicyResolver{policy: ipPlatform})
	for i := 0; i < 2; i++ {
		_, err := f2.uc.Login(ctx, biz.LoginInput{
			Tenant: "demo", Identifier: "admin@demo.sch.id", Password: "wrong-password", IP: "198.51.100.20",
		})
		if err == nil {
			t.Fatal("expected BAD_CREDENTIALS")
		}
	}
	_, err = f2.uc.Login(ctx, biz.LoginInput{
		Tenant: "demo", Identifier: "admin@demo.sch.id", Password: "demo-password", IP: "198.51.100.20",
	})
	if !errors.As(err, &appErr) || appErr.Code != "RATE_LIMITED" {
		t.Fatalf("throttled login = %v, want RATE_LIMITED after platform ip_max=2", err)
	}
}

func TestPlatformPolicySessionTTL(t *testing.T) {
	platform := validPlatformPolicy()
	platform.SessionTTLHours = 1
	f := newPolicyFixture(t, &fakePolicyResolver{policy: platform})
	ctx := context.Background()
	out, err := f.uc.Login(ctx, biz.LoginInput{
		Tenant: "demo", Identifier: "teacher@demo.sch.id", Password: "demo-password", IP: "198.51.100.30",
	})
	if err != nil {
		t.Fatalf("Login: %v", err)
	}
	if out.SessionID == "" {
		t.Fatal("expected tracked session id")
	}
	session, err := f.repo.GetSession(ctx, out.SessionID)
	if err != nil {
		t.Fatalf("GetSession: %v", err)
	}
	if want := f.now.Add(time.Hour); !session.ExpiresAt.Equal(want) {
		t.Fatalf("session expires = %v, want %v (platform session_ttl_hours=1)", session.ExpiresAt, want)
	}
}

func TestPlatformPolicyIntrospectionCacheTTL(t *testing.T) {
	ctx := context.Background()
	platform := validPlatformPolicy()
	platform.IntrospectionCacheSeconds = 1
	f := newPolicyFixture(t, &fakePolicyResolver{policy: platform})
	teacher := demoUserByEmail(t, f.repo, "teacher@demo.sch.id")
	f.hydra.introspection = biz.Introspection{
		Active: true, Sub: teacher.ID, Exp: f.now.Add(time.Hour).Unix(),
	}
	claims, err := f.uc.Introspect(ctx, "token-ttl")
	if err != nil || !claims.Active {
		t.Fatalf("first Introspect = %+v, %v", claims, err)
	}
	// Within the 1s platform TTL the cache is used even though Hydra would
	// now report the token inactive.
	f.hydra.introspection = biz.Introspection{Active: false}
	cached, err := f.uc.Introspect(ctx, "token-ttl")
	if err != nil || !cached.Active {
		t.Fatalf("cached Introspect = %+v, %v, want still active from cache", cached, err)
	}
	// After the platform TTL (but well inside the 30s local default) the
	// entry expires and Hydra is consulted again.
	f.advance(2 * time.Second)
	expired, err := f.uc.Introspect(ctx, "token-ttl")
	if err != nil {
		t.Fatalf("Introspect after TTL: %v", err)
	}
	if expired.Active {
		t.Fatal("introspection cache must expire after platform TTL of 1s")
	}
}

func TestPlatformPolicyInvitationAndActivationPasswordRules(t *testing.T) {
	ctx := context.Background()
	platform := validPlatformPolicy()
	platform.PasswordMinLength = 12
	platform.PasswordRequireDigit = true
	f := newPolicyFixture(t, &fakePolicyResolver{policy: platform})

	invitation := &biz.Invitation{
		ID: "inv-policy-1", OrganizationID: demoOrgID, Tenant: "demo", FullName: "New Hire",
		Email: "newhire@demo.sch.id", Role: "teacher", Status: "pending",
		TokenHash: hashOfToken("invite-token-1"), ExpiresAt: f.now.Add(24 * time.Hour), CreatedAt: f.now,
	}
	if err := f.repo.CreateInvitation(ctx, invitation); err != nil {
		t.Fatalf("CreateInvitation: %v", err)
	}
	// Locally-valid (8 chars) but platform-invalid (min 12): rejected and
	// the invitation stays pending.
	_, _, err := f.uc.AcceptInvitation(ctx, biz.AcceptInvitationInput{Token: "invite-token-1", Password: "Short1Aa"})
	requireValidationFailed(t, err, "AcceptInvitation weak password")
	stored, err := f.repo.FindInvitationByID(ctx, invitation.ID)
	if err != nil || stored.Status != "pending" {
		t.Fatalf("invitation after rejection = %+v, %v, want pending", stored, err)
	}
	if _, _, err := f.uc.AcceptInvitation(ctx, biz.AcceptInvitationInput{Token: "invite-token-1", Password: "ValidPass123"}); err != nil {
		t.Fatalf("AcceptInvitation valid: %v", err)
	}

	// Activation: password equal to the generated email identifier rejected,
	// otherwise platform rules apply.
	expires := f.now.Add(24 * time.Hour)
	code := &biz.ActivationCode{
		ID: "act-policy-1", OrganizationID: demoOrgID, Tenant: "demo", SchoolID: "school-1",
		Code: "EDUPOLICY1", Role: "student", Email: "newstudent@demo.sch.id", Status: "unused",
		ExpiresAt: &expires, CreatedAt: f.now,
	}
	if err := f.repo.IssueActivationCode(ctx, code); err != nil {
		t.Fatalf("IssueActivationCode: %v", err)
	}
	_, _, err = f.uc.AcceptActivation(ctx, biz.AcceptActivationInput{Code: "EDUPOLICY1", Password: "newstudent@demo.sch.id"})
	requireValidationFailed(t, err, "AcceptActivation email-as-password")
	_, _, err = f.uc.AcceptActivation(ctx, biz.AcceptActivationInput{Code: "EDUPOLICY1", Password: "Short1Aa"})
	requireValidationFailed(t, err, "AcceptActivation weak password")
	if _, _, err := f.uc.AcceptActivation(ctx, biz.AcceptActivationInput{Code: "EDUPOLICY1", Password: "ValidPass123"}); err != nil {
		t.Fatalf("AcceptActivation valid: %v", err)
	}
}

func hashOfToken(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

func TestPlatformPolicyResolverFailureFallsBackToLocal(t *testing.T) {
	ctx := context.Background()

	// Resolver error: local TTL (30m) and password rules (min 8) apply.
	failing := &fakePolicyResolver{err: errors.New("platform unavailable")}
	f := newPolicyFixture(t, failing)
	if err := f.uc.ForgotPassword(ctx, biz.ForgotPasswordInput{Tenant: "demo", Email: "owner@demo.sch.id", IP: "203.0.113.70"}); err != nil {
		t.Fatalf("ForgotPassword: %v", err)
	}
	if got := f.mailer.sent[0].ExpiresMinutes; got != 30 {
		t.Fatalf("expires minutes = %d, want local fallback 30", got)
	}
	token := tokenFromResetEmail(t, f.mailer.sent[0])
	requireValidationFailed(t, f.uc.ResetPassword(ctx, biz.ResetPasswordInput{Token: token, Password: "short"}), "local min length after resolver failure")
	if err := f.uc.ResetPassword(ctx, biz.ResetPasswordInput{Token: token, Password: "new-password-1"}); err != nil {
		t.Fatalf("ResetPassword with local-valid password: %v", err)
	}

	// Out-of-range platform response (min length 2 below registry bound 8):
	// the whole response is ignored in favor of local policy.
	invalid := validPlatformPolicy()
	invalid.PasswordMinLength = 2
	f2 := newPolicyFixture(t, &fakePolicyResolver{policy: invalid})
	if err := f2.uc.ForgotPassword(ctx, biz.ForgotPasswordInput{Tenant: "demo", Email: "owner@demo.sch.id", IP: "203.0.113.71"}); err != nil {
		t.Fatalf("ForgotPassword: %v", err)
	}
	token2 := tokenFromResetEmail(t, f2.mailer.sent[0])
	requireValidationFailed(t, f2.uc.ResetPassword(ctx, biz.ResetPasswordInput{Token: token2, Password: "Ab11234"}), "invalid platform policy must not weaken local rules")
}

func TestPeekResetTokenDoesNotConsume(t *testing.T) {
	ctx := context.Background()
	f := newPolicyFixture(t, nil)
	if err := f.uc.ForgotPassword(ctx, biz.ForgotPasswordInput{Tenant: "demo", Email: "owner@demo.sch.id", IP: "203.0.113.80"}); err != nil {
		t.Fatalf("ForgotPassword: %v", err)
	}
	token := tokenFromResetEmail(t, f.mailer.sent[0])
	tokenHash := hashOfToken(token)

	for i := 0; i < 2; i++ {
		user, err := f.repo.PeekResetToken(ctx, tokenHash, f.now)
		if err != nil || user == nil || user.Email != "owner@demo.sch.id" {
			t.Fatalf("peek %d = %+v, %v", i+1, user, err)
		}
	}
	// Unknown and expired tokens peek as invalid.
	if _, err := f.repo.PeekResetToken(ctx, hashOfToken("unknown"), f.now); !errors.Is(err, biz.ErrResetTokenInvalid) {
		t.Fatalf("peek unknown = %v, want ErrResetTokenInvalid", err)
	}
	if _, err := f.repo.PeekResetToken(ctx, tokenHash, f.now.Add(31*time.Minute)); !errors.Is(err, biz.ErrResetTokenInvalid) {
		t.Fatalf("peek expired = %v, want ErrResetTokenInvalid", err)
	}
	// Peeking never consumed the token.
	if err := f.uc.ResetPassword(ctx, biz.ResetPasswordInput{Token: token, Password: "new-password-1"}); err != nil {
		t.Fatalf("ResetPassword after peeks: %v", err)
	}
	if _, err := f.repo.PeekResetToken(ctx, tokenHash, f.now); !errors.Is(err, biz.ErrResetTokenInvalid) {
		t.Fatalf("peek consumed = %v, want ErrResetTokenInvalid", err)
	}
}
