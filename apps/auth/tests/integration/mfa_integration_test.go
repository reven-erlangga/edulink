//go:build integration

package integration_test

// Integration test (real Hydra): MFA enrollment and two-step login over
// HTTP, plus email-verification OTP delivery through a capturing notifier.

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"testing"
	"time"

	"github.com/edulink/auth/internal/feature/auth/biz"
	"github.com/edulink/auth/internal/feature/auth/data"
)

type captureNotifier struct {
	sent []biz.SecurityNotification
}

func (c *captureNotifier) SendSecurityNotification(_ context.Context, n biz.SecurityNotification) error {
	c.sent = append(c.sent, n)
	return nil
}

func postAuthedJSON(t *testing.T, endpoint string, body any, token string) (int, map[string]any) {
	t.Helper()
	raw, err := json.Marshal(body)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	req, err := http.NewRequest(http.MethodPost, endpoint, bytes.NewReader(raw))
	if err != nil {
		t.Fatalf("build request: %v", err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+token)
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

func TestIntegrationMfaLoginAgainstRealHydra(t *testing.T) {
	h := newIntegrationHydra(t)
	notifier := &captureNotifier{}
	baseURL := startIntegrationAuthServerWithRepo(t, h,
		data.NewMemoryUserRepository(data.DemoUsers()), nil,
		biz.WithSecurityNotifier(notifier),
	)

	login := func() (int, map[string]any) {
		return postIntegrationJSON(t, baseURL+"/api/v1/auth/login", map[string]any{
			"tenant": "demo", "identifier": "teacher@demo.sch.id", "password": "demo-password", "role": "teacher",
		})
	}
	status, first := login()
	if status != http.StatusOK {
		t.Fatalf("login HTTP %d: %v", status, first)
	}
	access := fmt.Sprint(first["access_token"])
	if access == "" {
		t.Fatalf("missing access token: %v", first)
	}

	status, started := postAuthedJSON(t, baseURL+"/api/v1/auth/mfa/enroll/start", map[string]any{}, access)
	if status != http.StatusOK {
		t.Fatalf("enroll start HTTP %d: %v", status, started)
	}
	secret := fmt.Sprint(started["secret"])
	code, err := biz.TotpCodeAt(secret, 30*time.Second, 6, time.Now())
	if err != nil {
		t.Fatalf("totp: %v", err)
	}
	status, confirmed := postAuthedJSON(t, baseURL+"/api/v1/auth/mfa/enroll/confirm", map[string]any{"code": code}, access)
	if status != http.StatusOK || confirmed["status"] != "active" {
		t.Fatalf("enroll confirm HTTP %d: %v", status, confirmed)
	}

	status, pending := login()
	if status != http.StatusOK || pending["mfa_required"] != true || pending["access_token"] != "" {
		t.Fatalf("expected pending MFA login: %d %v", status, pending)
	}
	mfaToken := fmt.Sprint(pending["mfa_token"])
	code, _ = biz.TotpCodeAt(secret, 30*time.Second, 6, time.Now())
	status, verified := postIntegrationJSON(t, baseURL+"/api/v1/auth/mfa/verify", map[string]any{
		"mfa_token": mfaToken, "code": code,
	})
	if status != http.StatusOK {
		t.Fatalf("mfa verify HTTP %d: %v", status, verified)
	}
	newAccess := fmt.Sprint(verified["access_token"])
	if newAccess == "" {
		t.Fatalf("verify without access token: %v", verified)
	}
	if active, _ := h.introspect(t, newAccess)["active"].(bool); !active {
		t.Fatal("access token from MFA-completed login must be active at Hydra")
	}

	// Email verification OTP round-trip.
	status, _ = postAuthedJSON(t, baseURL+"/api/v1/auth/email/request-verification", map[string]any{}, newAccess)
	if status != http.StatusOK {
		t.Fatalf("request email verification HTTP %d", status)
	}
	var otp string
	for _, n := range notifier.sent {
		if n.Kind == biz.NotificationEmailVerificationCode {
			otp = n.Code
		}
	}
	if len(otp) != 6 {
		t.Fatalf("expected OTP notification, sent=%+v", notifier.sent)
	}
	status, verifiedEmail := postAuthedJSON(t, baseURL+"/api/v1/auth/email/verify", map[string]any{"code": otp}, newAccess)
	if status != http.StatusOK || verifiedEmail["email_verified"] != true {
		t.Fatalf("email verify HTTP %d: %v", status, verifiedEmail)
	}
}
