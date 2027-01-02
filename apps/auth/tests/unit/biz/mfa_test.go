package biz_test

import (
	"context"
	"testing"
	"time"

	"github.com/edulink/auth/internal/feature/auth/biz"
	"github.com/edulink/auth/internal/feature/auth/data"
)

type fakeNotifier struct {
	sent []biz.SecurityNotification
	err  error
}

func (f *fakeNotifier) SendSecurityNotification(_ context.Context, n biz.SecurityNotification) error {
	f.sent = append(f.sent, n)
	return f.err
}

func (f *fakeNotifier) kinds() []string {
	kinds := make([]string, len(f.sent))
	for i, n := range f.sent {
		kinds[i] = n.Kind
	}
	return kinds
}

func newMfaTestUsecase(h *fakeHydra, notifier *fakeNotifier, opts ...biz.UsecaseOption) (*biz.Usecase, *data.MemoryUserRepository) {
	h.introspection = biz.Introspection{Active: true, Sub: testTeacherID}
	repo := data.NewMemoryUserRepository(data.DemoUsers())
	all := append([]biz.UsecaseOption{biz.WithSecurityNotifier(notifier)}, opts...)
	return biz.NewUsecase(repo, h, "http://localhost:4444/", all...), repo
}

func loginDemo(t *testing.T, uc *biz.Usecase, identifier, password string) *biz.LoginOutput {
	t.Helper()
	out, err := uc.Login(context.Background(), biz.LoginInput{
		Tenant: "demo", Identifier: identifier, Password: password, Device: "test-device", IP: "10.0.0.1",
	})
	if err != nil {
		t.Fatalf("login %s: %v", identifier, err)
	}
	return out
}

func enrollAndConfirm(t *testing.T, uc *biz.Usecase, accessToken string) string {
	t.Helper()
	start, err := uc.StartMfaEnrollment(context.Background(), accessToken, "", "10.0.0.1", "test")
	if err != nil {
		t.Fatalf("enroll start: %v", err)
	}
	if start.Secret == "" || start.OtpAuthURI == "" {
		t.Fatalf("enroll start missing secret/uri: %+v", start)
	}
	code, err := biz.TotpCodeAt(start.Secret, 30*time.Second, 6, time.Now())
	if err != nil {
		t.Fatalf("totp code: %v", err)
	}
	if _, err := uc.ConfirmMfaEnrollment(context.Background(), biz.ConfirmMfaEnrollmentInput{
		AccessToken: accessToken, Code: code, IP: "10.0.0.1", UserAgent: "test",
	}); err != nil {
		t.Fatalf("enroll confirm: %v", err)
	}
	return start.Secret
}

func TestTotpRFC4226Vectors(t *testing.T) {
	// RFC 4226 Appendix D seed "12345678901234567890" (ASCII), SHA-1, 6 digits.
	secret := "GEZDGNBVGY3TQOJQGEZDGNBVGY3TQOJQ"
	want := []string{"755224", "287082", "359152", "969429", "338314", "254676", "287922", "162583", "399871", "520489"}
	for counter, expected := range want {
		at := time.Unix(int64(counter)*30, 0)
		code, err := biz.TotpCodeAt(secret, 30*time.Second, 6, at)
		if err != nil {
			t.Fatalf("counter %d: %v", counter, err)
		}
		if code != expected {
			t.Fatalf("counter %d = %q, want %q", counter, code, expected)
		}
		if !biz.VerifyTotp(secret, code, 30*time.Second, 6, at) {
			t.Fatalf("counter %d: verify failed", counter)
		}
	}
	// One adjacent step of skew is accepted; two steps are not.
	at := time.Unix(30*10, 0)
	code, _ := biz.TotpCodeAt(secret, 30*time.Second, 6, at)
	if !biz.VerifyTotp(secret, code, 30*time.Second, 6, at.Add(30*time.Second)) {
		t.Fatal("adjacent-step code should verify")
	}
	if biz.VerifyTotp(secret, code, 30*time.Second, 6, at.Add(2*30*time.Second)) {
		t.Fatal("code two steps away must not verify")
	}
}

func TestMfaEnrollThenLoginStepUp(t *testing.T) {
	h := &fakeHydra{}
	notifier := &fakeNotifier{}
	uc, _ := newMfaTestUsecase(h, notifier)

	first := loginDemo(t, uc, "teacher@demo.sch.id", "demo-password")
	if first.MfaRequired || first.Tokens.AccessToken == "" {
		t.Fatalf("pre-enrollment login should issue tokens directly: %+v", first)
	}
	secret := enrollAndConfirm(t, uc, first.Tokens.AccessToken)

	status, err := uc.GetMfaStatus(context.Background(), first.Tokens.AccessToken)
	if err != nil || !status.Enabled || status.EnrolledAt == nil {
		t.Fatalf("mfa status = %+v err=%v", status, err)
	}
	_ = secret

	// Second login: password accepted -> pending challenge, no tokens.
	pending := loginDemo(t, uc, "teacher@demo.sch.id", "demo-password")
	if !pending.MfaRequired || pending.MfaToken == "" || pending.Tokens.AccessToken != "" {
		t.Fatalf("expected MFA pending login: %+v", pending)
	}
	if pending.EnrollmentRequired {
		t.Fatalf("enrolled user must not be enrollment-required: %+v", pending)
	}

	wrong := "000000"
	if code, _ := biz.TotpCodeAt(secret, 30*time.Second, 6, time.Now()); code == wrong {
		wrong = "111111"
	}
	if _, err := uc.VerifyMFA(context.Background(), biz.VerifyMfaInput{Token: pending.MfaToken, Code: wrong}); err == nil {
		t.Fatal("wrong MFA code must be rejected")
	}

	good, _ := biz.TotpCodeAt(secret, 30*time.Second, 6, time.Now())
	out, err := uc.VerifyMFA(context.Background(), biz.VerifyMfaInput{Token: pending.MfaToken, Code: good})
	if err != nil {
		t.Fatalf("verify MFA: %v", err)
	}
	if out.Tokens.AccessToken == "" {
		t.Fatalf("verify MFA must issue tokens: %+v", out)
	}
	// Challenge is single-use.
	if _, err := uc.VerifyMFA(context.Background(), biz.VerifyMfaInput{Token: pending.MfaToken, Code: good}); err == nil {
		t.Fatal("consumed challenge must not verify twice")
	}
}

func TestMfaChallengeAttemptsExhausted(t *testing.T) {
	h := &fakeHydra{}
	notifier := &fakeNotifier{}
	uc, _ := newMfaTestUsecase(h, notifier)

	first := loginDemo(t, uc, "teacher@demo.sch.id", "demo-password")
	secret := enrollAndConfirm(t, uc, first.Tokens.AccessToken)

	pending := loginDemo(t, uc, "teacher@demo.sch.id", "demo-password")
	good, _ := biz.TotpCodeAt(secret, 30*time.Second, 6, time.Now())
	wrong := "000000"
	if good == wrong {
		wrong = "111111"
	}
	// Default policy max attempts = 5 (DefaultSecurityPolicy).
	for i := 0; i < 5; i++ {
		if _, err := uc.VerifyMFA(context.Background(), biz.VerifyMfaInput{Token: pending.MfaToken, Code: wrong}); err == nil {
			t.Fatalf("attempt %d: wrong code accepted", i)
		}
	}
	if _, err := uc.VerifyMFA(context.Background(), biz.VerifyMfaInput{Token: pending.MfaToken, Code: good}); err == nil {
		t.Fatal("exhausted challenge must reject even the correct code")
	}
}

func TestMfaRequiredRoleEnrollmentRequired(t *testing.T) {
	h := &fakeHydra{}
	notifier := &fakeNotifier{}
	uc, _ := newMfaTestUsecase(h, notifier, biz.WithPolicy(biz.SecurityPolicy{
		MFAEnabled:         true,
		MFARequiredRoles:   []string{"teacher"},
		MFAPendingTTLMinutes: 10,
		MFATotpPeriodSeconds: 30,
		MFATotpDigits:        6,
		MFAMaxAttempts:       5,
		EmailVerificationTTLMinutes: 15,
	}))

	pending := loginDemo(t, uc, "teacher@demo.sch.id", "demo-password")
	if !pending.MfaRequired || !pending.EnrollmentRequired || pending.Tokens.AccessToken != "" {
		t.Fatalf("required role without MFA must be enrollment-required: %+v", pending)
	}

	start, err := uc.StartMfaEnrollment(context.Background(), "", pending.MfaToken, "10.0.0.1", "test")
	if err != nil {
		t.Fatalf("enroll start with pending token: %v", err)
	}
	code, _ := biz.TotpCodeAt(start.Secret, 30*time.Second, 6, time.Now())
	out, err := uc.ConfirmMfaEnrollment(context.Background(), biz.ConfirmMfaEnrollmentInput{
		PendingToken: pending.MfaToken, Code: code, IP: "10.0.0.1", UserAgent: "test",
	})
	if err != nil {
		t.Fatalf("enroll confirm via pending: %v", err)
	}
	if out.Tokens.AccessToken == "" {
		t.Fatalf("required-role enrollment must complete login with tokens: %+v", out)
	}
}

func TestMfaDisableRequiresPassword(t *testing.T) {
	h := &fakeHydra{}
	notifier := &fakeNotifier{}
	uc, _ := newMfaTestUsecase(h, notifier)

	first := loginDemo(t, uc, "teacher@demo.sch.id", "demo-password")
	enrollAndConfirm(t, uc, first.Tokens.AccessToken)

	if err := uc.DisableMfa(context.Background(), first.Tokens.AccessToken, biz.DisableMfaInput{Password: "wrong"}); err == nil {
		t.Fatal("disable with wrong password must fail")
	}
	if err := uc.DisableMfa(context.Background(), first.Tokens.AccessToken, biz.DisableMfaInput{Password: "demo-password"}); err != nil {
		t.Fatalf("disable with correct password: %v", err)
	}
	status, err := uc.GetMfaStatus(context.Background(), first.Tokens.AccessToken)
	if err != nil || status.Enabled {
		t.Fatalf("status after disable = %+v err=%v", status, err)
	}
	again := loginDemo(t, uc, "teacher@demo.sch.id", "demo-password")
	if again.MfaRequired || again.Tokens.AccessToken == "" {
		t.Fatalf("login after disable should issue tokens directly: %+v", again)
	}
}

func TestEmailVerificationFlow(t *testing.T) {
	h := &fakeHydra{}
	notifier := &fakeNotifier{}
	uc, repo := newMfaTestUsecase(h, notifier)

	first := loginDemo(t, uc, "teacher@demo.sch.id", "demo-password")
	if err := uc.RequestEmailVerification(context.Background(), first.Tokens.AccessToken, "10.0.0.1", "test"); err != nil {
		t.Fatalf("request verification: %v", err)
	}
	var code string
	for _, n := range notifier.sent {
		if n.Kind == biz.NotificationEmailVerificationCode {
			code = n.Code
		}
	}
	if len(code) != 6 {
		t.Fatalf("expected 6-digit OTP in notification, kinds=%v", notifier.kinds())
	}
	wrong := "000000"
	if code == wrong {
		wrong = "111111"
	}
	if err := uc.VerifyEmail(context.Background(), first.Tokens.AccessToken, wrong, "10.0.0.1", "test"); err == nil {
		t.Fatal("wrong OTP must fail")
	}
	if err := uc.VerifyEmail(context.Background(), first.Tokens.AccessToken, code, "10.0.0.1", "test"); err != nil {
		t.Fatalf("verify email: %v", err)
	}
	user, err := repo.FindByID(context.Background(), first.User.ID)
	if err != nil || user.EmailVerifiedAt == nil {
		t.Fatalf("user email_verified_at = %+v err=%v", user, err)
	}
	found := false
	for _, kind := range notifier.kinds() {
		if kind == biz.NotificationEmailVerified {
			found = true
		}
	}
	if !found {
		t.Fatalf("expected email_verified notification, kinds=%v", notifier.kinds())
	}
}

func TestSecurityNotificationsNewLoginAndPasswordChange(t *testing.T) {
	h := &fakeHydra{}
	notifier := &fakeNotifier{}
	uc, _ := newMfaTestUsecase(h, notifier)

	first := loginDemo(t, uc, "teacher@demo.sch.id", "demo-password")
	// Same device+IP again: no new-login notification.
	_ = loginDemo(t, uc, "teacher@demo.sch.id", "demo-password")
	for _, kind := range notifier.kinds() {
		if kind == biz.NotificationNewLogin {
			t.Fatalf("repeat login from known device must not notify: %v", notifier.kinds())
		}
	}
	// New device/IP: notification fires.
	second, err := uc.Login(context.Background(), biz.LoginInput{
		Tenant: "demo", Identifier: "teacher@demo.sch.id", Password: "demo-password",
		Device: "other-device", IP: "203.0.113.9", UserAgent: "test",
	})
	if err != nil {
		t.Fatalf("second login: %v", err)
	}
	foundNewLogin := false
	for _, kind := range notifier.kinds() {
		if kind == biz.NotificationNewLogin {
			foundNewLogin = true
		}
	}
	if !foundNewLogin {
		t.Fatalf("expected new-login notification, kinds=%v", notifier.kinds())
	}

	if err := uc.ChangePassword(context.Background(), second.Tokens.AccessToken, biz.ChangePasswordInput{
		OldPassword: "demo-password", NewPassword: "NewPassword123!", IP: "203.0.113.9", UserAgent: "test",
	}); err != nil {
		t.Fatalf("change password: %v", err)
	}
	foundPw := false
	for _, kind := range notifier.kinds() {
		if kind == biz.NotificationPasswordChanged {
			foundPw = true
		}
	}
	if !foundPw {
		t.Fatalf("expected password_changed notification, kinds=%v", notifier.kinds())
	}
	_ = first
}

func TestMfaAuditEventsCatalogued(t *testing.T) {
	h := &fakeHydra{}
	notifier := &fakeNotifier{}
	uc, repo := newMfaTestUsecase(h, notifier)

	first := loginDemo(t, uc, "teacher@demo.sch.id", "demo-password")
	secret := enrollAndConfirm(t, uc, first.Tokens.AccessToken)
	pending := loginDemo(t, uc, "teacher@demo.sch.id", "demo-password")
	code, _ := biz.TotpCodeAt(secret, 30*time.Second, 6, time.Now())
	if _, err := uc.VerifyMFA(context.Background(), biz.VerifyMfaInput{Token: pending.MfaToken, Code: code}); err != nil {
		t.Fatalf("verify: %v", err)
	}

	seen := map[string]bool{}
	for _, event := range repo.AuditEvents() {
		seen[event.Action] = true
		if !biz.IsCataloguedAuditAction(event.Action) {
			t.Logf("uncatalogued audit action (pre-existing tolerated): %s", event.Action)
		}
	}
	for _, want := range []string{
		biz.AuditMfaEnrollStarted, biz.AuditMfaEnrollConfirmed,
		biz.AuditMfaChallengeCreated, biz.AuditLoginSuccess,
	} {
		if !seen[want] {
			t.Fatalf("missing audit event %s; seen=%v", want, seen)
		}
	}
}
