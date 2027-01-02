package service_test

// Feature test: MFA enrollment, two-step login, disable, and email
// verification OTP over HTTP against the fake Hydra/Plunk stack.

import (
	"fmt"
	"net/http"
	"testing"
	"time"

	"github.com/edulink/auth/internal/feature/auth/biz"
)

func bearerHeader(token string) map[string]string {
	return map[string]string{"Authorization": "Bearer " + token}
}

func totpNow(t *testing.T, secret string) string {
	t.Helper()
	code, err := biz.TotpCodeAt(secret, 30*time.Second, 6, time.Now())
	if err != nil {
		t.Fatalf("totp code: %v", err)
	}
	return code
}

func wrongCode(t *testing.T, secret string) string {
	t.Helper()
	good := totpNow(t, secret)
	if good == "000000" {
		return "111111"
	}
	return "000000"
}

func TestFeatureMfaEnrollLoginVerifyDisable(t *testing.T) {
	stack := startFeatureStack(t)

	status, login := postJSON(t, stack.baseURL+"/api/v1/auth/login", map[string]any{
		"tenant": "demo", "identifier": "teacher@demo.sch.id", "password": "demo-password", "role": "teacher",
	})
	if status != http.StatusOK {
		t.Fatalf("login status=%d body=%v", status, login)
	}
	access := fmt.Sprint(login["access_token"])
	if access == "" || login["mfa_required"] == true {
		t.Fatalf("pre-enrollment login must issue tokens: %v", login)
	}

	status, started := postJSONWithHeaders(t, stack.baseURL+"/api/v1/auth/mfa/enroll/start",
		map[string]any{}, bearerHeader(access))
	if status != http.StatusOK {
		t.Fatalf("enroll start status=%d body=%v", status, started)
	}
	secret := fmt.Sprint(started["secret"])
	if secret == "" || fmt.Sprint(started["otpauth_uri"]) == "" {
		t.Fatalf("enroll start missing secret/uri: %v", started)
	}

	status, bad := postJSONWithHeaders(t, stack.baseURL+"/api/v1/auth/mfa/enroll/confirm",
		map[string]any{"code": wrongCode(t, secret)}, bearerHeader(access))
	if status != http.StatusUnauthorized || bad["reason"] != "MFA_INVALID_CODE" {
		t.Fatalf("confirm wrong code = %d %v", status, bad)
	}
	status, confirmed := postJSONWithHeaders(t, stack.baseURL+"/api/v1/auth/mfa/enroll/confirm",
		map[string]any{"code": totpNow(t, secret)}, bearerHeader(access))
	if status != http.StatusOK || confirmed["status"] != "active" {
		t.Fatalf("confirm = %d %v", status, confirmed)
	}

	// Second login now stops at the MFA step with no tokens.
	status, pending := postJSON(t, stack.baseURL+"/api/v1/auth/login", map[string]any{
		"tenant": "demo", "identifier": "teacher@demo.sch.id", "password": "demo-password", "role": "teacher",
	})
	if status != http.StatusOK || pending["mfa_required"] != true || pending["access_token"] != "" {
		t.Fatalf("expected pending MFA login: %d %v", status, pending)
	}
	mfaToken := fmt.Sprint(pending["mfa_token"])
	if mfaToken == "" {
		t.Fatalf("pending login without mfa_token: %v", pending)
	}

	status, badVerify := postJSON(t, stack.baseURL+"/api/v1/auth/mfa/verify", map[string]any{
		"mfa_token": mfaToken, "code": wrongCode(t, secret),
	})
	if status != http.StatusUnauthorized || badVerify["reason"] != "MFA_INVALID_CODE" {
		t.Fatalf("verify wrong code = %d %v", status, badVerify)
	}
	status, verified := postJSON(t, stack.baseURL+"/api/v1/auth/mfa/verify", map[string]any{
		"mfa_token": mfaToken, "code": totpNow(t, secret),
	})
	if status != http.StatusOK || verified["access_token"] == "" {
		t.Fatalf("verify = %d %v", status, verified)
	}
	if !stack.hydra.activeToken(fmt.Sprint(verified["access_token"])) {
		t.Fatal("verified access token must be active at Hydra")
	}

	// Disable requires the current password.
	status, badDisable := postJSONWithHeaders(t, stack.baseURL+"/api/v1/auth/mfa/disable",
		map[string]any{"password": "wrong-password"}, bearerHeader(access))
	if status != http.StatusUnauthorized {
		t.Fatalf("disable wrong password = %d %v", status, badDisable)
	}
	status, disabled := postJSONWithHeaders(t, stack.baseURL+"/api/v1/auth/mfa/disable",
		map[string]any{"password": "demo-password"}, bearerHeader(access))
	if status != http.StatusOK || disabled["mfa_enabled"] != false {
		t.Fatalf("disable = %d %v", status, disabled)
	}
}

func TestFeatureEmailVerificationOtp(t *testing.T) {
	stack := startFeatureStack(t)
	status, login := postJSON(t, stack.baseURL+"/api/v1/auth/login", map[string]any{
		"tenant": "demo", "identifier": "teacher@demo.sch.id", "password": "demo-password", "role": "teacher",
	})
	if status != http.StatusOK {
		t.Fatalf("login status=%d body=%v", status, login)
	}
	access := fmt.Sprint(login["access_token"])
	before := stack.plunk.count()

	status, resp := postJSONWithHeaders(t, stack.baseURL+"/api/v1/auth/email/request-verification",
		map[string]any{}, bearerHeader(access))
	if status != http.StatusOK {
		t.Fatalf("request verification = %d %v", status, resp)
	}
	if got := stack.plunk.count() - before; got != 1 {
		t.Fatalf("expected 1 OTP email, got %d", got)
	}
	sent := stack.plunk.last(t)
	codeValue, _ := sent.Data["code"]["value"].(string)
	if len(codeValue) != 6 {
		t.Fatalf("OTP code in email data = %q, want 6 digits (data=%v)", codeValue, sent.Data)
	}
	kindValue, _ := sent.Data["kind"]["value"].(string)
	if kindValue != biz.NotificationEmailVerificationCode {
		t.Fatalf("notification kind = %q", kindValue)
	}

	wrong := "000000"
	if codeValue == wrong {
		wrong = "111111"
	}
	status, bad := postJSONWithHeaders(t, stack.baseURL+"/api/v1/auth/email/verify",
		map[string]any{"code": wrong}, bearerHeader(access))
	if status != http.StatusBadRequest || bad["reason"] != "EMAIL_CODE_INVALID" {
		t.Fatalf("verify wrong OTP = %d %v", status, bad)
	}
	status, ok := postJSONWithHeaders(t, stack.baseURL+"/api/v1/auth/email/verify",
		map[string]any{"code": codeValue}, bearerHeader(access))
	if status != http.StatusOK || ok["email_verified"] != true {
		t.Fatalf("verify OTP = %d %v", status, ok)
	}
}
