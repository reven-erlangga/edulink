package biz_test

import (
	"testing"
	"time"

	"github.com/edulink/auth/internal/feature/auth/biz"
)

func TestAuditCatalogCoversAuthenticationLifecycle(t *testing.T) {
	required := []string{
		biz.AuditLoginSuccess,
		biz.AuditLoginFailed,
		biz.AuditLockout,
		biz.AuditLogout,
		biz.AuditPasswordResetRequested,
		biz.AuditPasswordResetCompleted,
		biz.AuditPasswordResetRateLimited,
		biz.AuditPasswordChange,
		biz.AuditPasswordChangeFailed,
		biz.AuditActivationIssue,
		biz.AuditActivationAccept,
		biz.AuditInvitationCreate,
		biz.AuditInvitationAccept,
		biz.AuditSessionRevoke,
		biz.AuditSessionRevokeAll,
	}

	seen := map[string]bool{}
	for _, definition := range biz.AuditCatalog {
		if definition.Action == "" || definition.Category == "" || definition.Severity == "" || definition.Description == "" {
			t.Fatalf("catalog entry is incomplete: %+v", definition)
		}
		if seen[definition.Action] {
			t.Fatalf("duplicate catalog action %q", definition.Action)
		}
		seen[definition.Action] = true
	}
	for _, action := range required {
		if !biz.IsCataloguedAuditAction(action) {
			t.Fatalf("catalog missing required action %q", action)
		}
	}
}

func TestMaskAuditEventRemovesSecretsAndMasksPII(t *testing.T) {
	lockedUntil := time.Date(2026, 11, 3, 10, 0, 0, 0, time.UTC)
	original := biz.AuditEvent{
		Action:         biz.AuditActivationIssue,
		OrganizationID: "org-1",
		Tenant:         "demo",
		IP:             "10.0.0.1",
		Before: map[string]any{
			"password": "super-secret-1",
			"email":    "ani@demo.sch.id",
		},
		After: map[string]any{
			"code":      "EDU-ACTIVATION-CODE",
			"email":     "ani@demo.sch.id",
			"full_name": "Ani Lestari",
			"phone":     "+6281234567890",
			"role":      "student",
			"nested": map[string]any{
				"refresh_token": "refresh-token-value",
				"nik":           "3201010101010001",
			},
		},
		Meta: map[string]any{
			"status_code":   200,
			"locked_until":  lockedUntil,
			"identifiers":   []any{"ani@demo.sch.id", "+6281234567890"},
			"authorization": "Bearer abc.def.ghi",
		},
	}

	masked := biz.MaskAuditEvent(original)

	if original.After["code"] != "EDU-ACTIVATION-CODE" || original.After["email"] != "ani@demo.sch.id" {
		t.Fatalf("masking mutated the original event: %+v", original.After)
	}
	if masked.Before["password"] != biz.RedactedAuditValue {
		t.Fatalf("password not redacted: %v", masked.Before["password"])
	}
	if masked.After["code"] != biz.RedactedAuditValue {
		t.Fatalf("activation code not redacted: %v", masked.After["code"])
	}
	if masked.After["email"] != "a***@***.id" {
		t.Fatalf("email not masked: %v", masked.After["email"])
	}
	if masked.After["full_name"] != "A***" {
		t.Fatalf("full name not masked: %v", masked.After["full_name"])
	}
	if masked.After["phone"] != "+***7890" {
		t.Fatalf("phone not masked: %v", masked.After["phone"])
	}
	if masked.After["role"] != "student" {
		t.Fatalf("non-PII value changed: %v", masked.After["role"])
	}
	nested, ok := masked.After["nested"].(map[string]any)
	if !ok {
		t.Fatalf("nested map missing: %T", masked.After["nested"])
	}
	if nested["refresh_token"] != biz.RedactedAuditValue || nested["nik"] != "***0001" {
		t.Fatalf("nested values not masked: %+v", nested)
	}
	if masked.Meta["status_code"] != 200 {
		t.Fatalf("status_code must not be treated as a secret: %v", masked.Meta["status_code"])
	}
	if masked.Meta["authorization"] != biz.RedactedAuditValue {
		t.Fatalf("authorization header not redacted: %v", masked.Meta["authorization"])
	}
	if lockedUntilValue, ok := masked.Meta["locked_until"].(time.Time); !ok || !lockedUntilValue.Equal(lockedUntil) {
		t.Fatalf("timestamp changed: %v", masked.Meta["locked_until"])
	}
	identifiers, ok := masked.Meta["identifiers"].([]any)
	if !ok || len(identifiers) != 2 {
		t.Fatalf("identifier slice missing: %#v", masked.Meta["identifiers"])
	}
	if identifiers[0] != "a***@***.id" || identifiers[1] != "+***7890" {
		t.Fatalf("slice values not masked: %#v", identifiers)
	}
}

func TestMaskEmailPhoneAndNameEdgeCases(t *testing.T) {
	if got := biz.MaskEmail("not-an-email"); got != "n***" {
		t.Fatalf("invalid email mask = %q", got)
	}
	if got := biz.MaskEmail("a@b.id"); got != "a***@***.id" {
		t.Fatalf("short email mask = %q", got)
	}
	if got := biz.MaskPhone("0812"); got != "***" {
		t.Fatalf("short phone mask = %q", got)
	}
	if got := biz.MaskName(""); got != "" {
		t.Fatalf("empty name mask = %q", got)
	}
	if got := biz.MaskPII("   "); got != "" {
		t.Fatalf("blank PII mask = %q", got)
	}
}
