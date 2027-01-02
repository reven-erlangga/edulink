package service_test

import (
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/edulink/auth/internal/feature/auth/biz"
	"github.com/edulink/auth/internal/shared/metrics"
)

func TestFeatureAuditEventsMaskPIIAndSecretsAcrossAuthFlows(t *testing.T) {
	stack := startFeatureStack(t)

	// Failed login must not persist the submitted email or password.
	status, body := postJSON(t, stack.baseURL+"/api/v1/auth/login", map[string]any{
		"tenant": "demo", "identifier": "owner@demo.sch.id", "password": "wrong-password",
	})
	if status != http.StatusUnauthorized {
		t.Fatalf("failed login = %d %v", status, body)
	}

	owner := loginFeature(t, stack.baseURL, "owner@demo.sch.id", "demo-password", "laptop", "10.10.0.1")
	token := fmt.Sprint(owner["access_token"])

	// Activation issue used to persist the raw code and email.
	status, issued := doJSON(t, http.MethodPost, stack.baseURL+"/api/v1/auth/activation/issue", token, nil, map[string]any{
		"role": "student", "school_id": "school-1", "target_nis": "20260099",
		"full_name": "Siswa Rahasia", "email": "siswa.rahasia@demo.sch.id",
	})
	if status != http.StatusOK {
		t.Fatalf("issue activation = %d %v", status, issued)
	}
	activationCode := fmt.Sprint(issued["code"])
	status, accepted := doJSON(t, http.MethodPost, stack.baseURL+"/api/v1/auth/activate", "", nil, map[string]any{
		"code": activationCode, "password": "student-password-1",
	})
	if status != http.StatusOK {
		t.Fatalf("accept activation = %d %v", status, accepted)
	}

	status, logout := doJSON(t, http.MethodPost, stack.baseURL+"/api/v1/auth/logout", token, nil, map[string]any{
		"access_token": token,
	})
	if status != http.StatusOK {
		t.Fatalf("logout = %d %v", status, logout)
	}

	events := stack.repo.AuditEvents()
	byAction := map[string][]biz.AuditEvent{}
	for _, event := range events {
		byAction[event.Action] = append(byAction[event.Action], event)
	}
	for _, action := range []string{
		biz.AuditLoginFailed,
		biz.AuditLoginSuccess,
		biz.AuditActivationIssue,
		biz.AuditActivationAccept,
		biz.AuditLogout,
	} {
		if len(byAction[action]) == 0 {
			t.Fatalf("missing audit action %q in %v", action, auditActions(events))
		}
	}

	issue := byAction[biz.AuditActivationIssue][0]
	if issue.After["code"] != biz.RedactedAuditValue {
		t.Fatalf("activation code leaked: %v", issue.After)
	}
	if email, ok := issue.After["email"]; ok && email != "s***@***.id" {
		t.Fatalf("activation email leaked: %v", issue.After)
	}

	for _, event := range events {
		assertNoRawSecret(t, event)
	}
	for _, raw := range []string{
		"owner@demo.sch.id",
		"siswa.rahasia@demo.sch.id",
		"wrong-password",
		"student-password-1",
		activationCode,
	} {
		for _, event := range events {
			if auditPayloadContains(event, raw) {
				t.Fatalf("audit event %q leaks %q: %+v", event.Action, raw, event)
			}
		}
	}
}

func TestFeatureLockoutEmitsAuditAndMetrics(t *testing.T) {
	stack := startFeatureStack(t)
	for i := 1; i <= 5; i++ {
		status, body := doJSON(t, http.MethodPost, stack.baseURL+"/api/v1/auth/login", "", map[string]string{
			"X-Forwarded-For": fmt.Sprintf("10.20.0.%d", i),
		}, map[string]any{
			"tenant": "demo", "identifier": "teacher@demo.sch.id", "password": "wrong-password",
		})
		if status != http.StatusUnauthorized {
			t.Fatalf("attempt %d = %d %v", i, status, body)
		}
	}
	status, locked := doJSON(t, http.MethodPost, stack.baseURL+"/api/v1/auth/login", "", map[string]string{
		"X-Forwarded-For": "10.20.0.99",
	}, map[string]any{
		"tenant": "demo", "identifier": "teacher@demo.sch.id", "password": "demo-password",
	})
	if status != http.StatusLocked || locked["reason"] != "ACCOUNT_LOCKED" {
		t.Fatalf("locked login = %d %v", status, locked)
	}

	events := stack.repo.AuditEvents()
	lockouts := 0
	accountLocked := 0
	for _, event := range events {
		if event.Action == biz.AuditLockout {
			lockouts++
		}
		if event.Action == biz.AuditLoginFailed && event.Meta["reason"] == "account_locked" {
			accountLocked++
		}
	}
	if lockouts != 1 {
		t.Fatalf("lockout audit count = %d, want 1 (%v)", lockouts, auditActions(events))
	}
	if accountLocked != 1 {
		t.Fatalf("account_locked login.failed count = %d, want 1", accountLocked)
	}
	if got := stack.metrics.Value(metrics.MetricLockout, nil); got != 1 {
		t.Fatalf("lockout metric = %d, want 1", got)
	}
	if got := stack.metrics.Value(metrics.MetricLoginFailed, map[string]string{"reason": "account_locked"}); got != 1 {
		t.Fatalf("account_locked metric = %d, want 1", got)
	}
}

func TestFeatureRateLimitAuditsAndMetrics(t *testing.T) {
	stack := startFeatureStack(t)
	for i := 0; i < 6; i++ {
		status, body := doJSON(t, http.MethodPost, stack.baseURL+"/api/v1/auth/login", "", map[string]string{
			"X-Forwarded-For": "10.30.0.1",
		}, map[string]any{
			"tenant": "demo", "identifier": "unknown@demo.sch.id", "password": "wrong-password",
		})
		if status != http.StatusUnauthorized && status != http.StatusTooManyRequests {
			t.Fatalf("login %d = %d %v", i, status, body)
		}
	}
	rateLimited := 0
	for _, event := range stack.repo.AuditEvents() {
		if event.Action == biz.AuditLoginFailed && event.Meta["reason"] == "rate_limited" {
			rateLimited++
		}
	}
	if rateLimited == 0 {
		t.Fatalf("no rate_limited audit event: %v", auditActions(stack.repo.AuditEvents()))
	}
	if got := stack.metrics.Value(metrics.MetricRateLimited, map[string]string{"scope": "login"}); got == 0 {
		t.Fatalf("login rate limit metric = %d, want > 0", got)
	}

	body, status := getRaw(t, stack.baseURL+"/metrics")
	if status != http.StatusOK {
		t.Fatalf("metrics status = %d", status)
	}
	for _, want := range []string{
		"# TYPE " + metrics.MetricLoginFailed + " counter",
		`edulink_auth_login_failed_total{reason="bad_credentials"}`,
		`edulink_auth_login_failed_total{reason="rate_limited"}`,
		`edulink_auth_rate_limited_total{scope="login"}`,
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("metrics output missing %q:\n%s", want, body)
		}
	}
}

func getRaw(t *testing.T, endpoint string) (string, int) {
	t.Helper()
	res, err := http.Get(endpoint)
	if err != nil {
		t.Fatalf("GET %s: %v", endpoint, err)
	}
	defer res.Body.Close()
	payload, err := io.ReadAll(res.Body)
	if err != nil {
		t.Fatalf("read %s: %v", endpoint, err)
	}
	return string(payload), res.StatusCode
}

func auditActions(events []biz.AuditEvent) []string {
	out := make([]string, 0, len(events))
	for _, event := range events {
		out = append(out, event.Action)
	}
	return out
}

func assertNoRawSecret(t *testing.T, event biz.AuditEvent) {
	t.Helper()
	for key, value := range auditMaps(event) {
		normalized := strings.ToLower(strings.ReplaceAll(key, "_", ""))
		if strings.Contains(normalized, "password") || strings.Contains(normalized, "token") || normalized == "code" {
			if value != biz.RedactedAuditValue {
				t.Fatalf("secret key %q not redacted in %q: %v", key, event.Action, value)
			}
		}
	}
}

func auditMaps(event biz.AuditEvent) map[string]any {
	out := map[string]any{}
	for key, value := range event.Before {
		out[key] = value
	}
	for key, value := range event.After {
		out[key] = value
	}
	for key, value := range event.Meta {
		out[key] = value
	}
	return out
}

func auditPayloadContains(event biz.AuditEvent, needle string) bool {
	for _, value := range auditMaps(event) {
		if strings.Contains(fmt.Sprint(value), needle) {
			return true
		}
	}
	return false
}
