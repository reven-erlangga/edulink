package authctx_test

import (
	"strings"
	"testing"
	"time"

	"github.com/edulink/academic/internal/shared/authctx"
	"github.com/edulink/academic/tests/testutil"
)

func newVerifier(t *testing.T, now time.Time) *authctx.Verifier {
	t.Helper()
	v, err := authctx.NewVerifier(authctx.Config{
		Secret: testutil.Secret,
		Issuer: "edulink",
		Leeway: 5 * time.Second,
	})
	if err != nil {
		t.Fatalf("new verifier: %v", err)
	}
	return v.WithClock(func() time.Time { return now })
}

func TestVerifyValidTokenAndClaims(t *testing.T) {
	now := time.Now().UTC()
	v := newVerifier(t, now)
	token := testutil.Token(testutil.TeacherID, map[string]any{
		"roles":   "teacher,owner",
		"schools": []string{testutil.SchoolID, "all"},
		"org":     nil,
		"org_id":  testutil.OrgID,
	})
	identity, err := v.Verify(token)
	if err != nil {
		t.Fatalf("verify: %v", err)
	}
	if identity.UserID != testutil.TeacherID {
		t.Fatalf("user id = %s", identity.UserID)
	}
	if identity.OrganizationID != testutil.OrgID {
		t.Fatalf("org = %s", identity.OrganizationID)
	}
	if identity.Role != "teacher" {
		t.Fatalf("role = %s", identity.Role)
	}
	if len(identity.Roles) != 2 || identity.Roles[0] != "teacher" || identity.Roles[1] != "owner" {
		t.Fatalf("roles = %#v", identity.Roles)
	}
	if len(identity.Schools) != 2 || identity.Schools[1] != "all" {
		t.Fatalf("schools = %#v", identity.Schools)
	}
	if identity.RawToken != token {
		t.Fatal("raw token not preserved")
	}
}

func TestVerifyAlternateClaimNames(t *testing.T) {
	now := time.Date(2027, 1, 1, 10, 0, 0, 0, time.UTC)
	v := newVerifier(t, now)
	token := testutil.SignToken(testutil.Secret, map[string]any{
		"sub":                testutil.OwnerID,
		"iss":                "edulink",
		"typ":                "access",
		"exp":                now.Add(time.Minute).Unix(),
		"organization_id":    testutil.OrgID,
		"role":               "Owner",
		"accessible_schools": []string{testutil.SchoolID},
	})
	identity, err := v.Verify(token)
	if err != nil {
		t.Fatalf("verify: %v", err)
	}
	if identity.OrganizationID != testutil.OrgID || identity.Role != "owner" {
		t.Fatalf("identity = %#v", identity)
	}
	if len(identity.Roles) != 1 || identity.Roles[0] != "owner" {
		t.Fatalf("roles = %#v", identity.Roles)
	}
}

func TestVerifyRejectsInvalidTokens(t *testing.T) {
	now := time.Date(2027, 1, 1, 10, 0, 0, 0, time.UTC)
	v := newVerifier(t, now)
	expired := testutil.SignToken(testutil.Secret, map[string]any{
		"sub": testutil.OwnerID, "iss": "edulink", "typ": "access",
		"exp": now.Add(-time.Minute).Unix(),
	})
	future := testutil.SignToken(testutil.Secret, map[string]any{
		"sub": testutil.OwnerID, "iss": "edulink", "typ": "access",
		"nbf": now.Add(10 * time.Minute).Unix(), "exp": now.Add(time.Hour).Unix(),
	})
	badIssuer := testutil.SignToken(testutil.Secret, map[string]any{
		"sub": testutil.OwnerID, "iss": "other", "typ": "access", "exp": now.Add(time.Hour).Unix(),
	})
	badType := testutil.SignToken(testutil.Secret, map[string]any{
		"sub": testutil.OwnerID, "iss": "edulink", "typ": "refresh", "exp": now.Add(time.Hour).Unix(),
	})
	badSub := testutil.SignToken(testutil.Secret, map[string]any{
		"sub": "not-a-uuid", "iss": "edulink", "typ": "access", "exp": now.Add(time.Hour).Unix(),
	})
	missingExp := testutil.SignToken(testutil.Secret, map[string]any{
		"sub": testutil.OwnerID, "iss": "edulink", "typ": "access",
	})
	wrongSecret := testutil.SignToken("another-secret", map[string]any{
		"sub": testutil.OwnerID, "iss": "edulink", "typ": "access", "exp": now.Add(time.Hour).Unix(),
	})
	valid := testutil.Token(testutil.OwnerID, nil)
	tampered := valid[:len(valid)-2] + "xx"

	cases := map[string]string{
		"malformed":    "abc",
		"wrong secret": wrongSecret,
		"expired":      expired,
		"future nbf":   future,
		"bad issuer":   badIssuer,
		"bad typ":      badType,
		"bad sub":      badSub,
		"missing exp":  missingExp,
		"tampered":     tampered,
	}
	for name, token := range cases {
		t.Run(name, func(t *testing.T) {
			if _, err := v.Verify(token); err == nil {
				t.Fatalf("expected error for %s", name)
			}
		})
	}
}

func TestParseBearer(t *testing.T) {
	token, err := authctx.ParseBearer("Bearer abc.def.ghi")
	if err != nil || token != "abc.def.ghi" {
		t.Fatalf("token=%q err=%v", token, err)
	}
	for _, header := range []string{"", "abc", "Basic abc", "Bearer", "Bearer a b"} {
		if _, err := authctx.ParseBearer(header); err == nil {
			t.Fatalf("expected error for %q", header)
		}
	}
}

func TestNewVerifierRequiresSecret(t *testing.T) {
	if _, err := authctx.NewVerifier(authctx.Config{}); err == nil || !strings.Contains(err.Error(), "jwt_secret") {
		t.Fatalf("expected secret error, got %v", err)
	}
}
