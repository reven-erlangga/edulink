package authctx_test

import (
	"errors"
	"net/http"
	"testing"
	"time"

	"github.com/edulink/platform/internal/shared/apperr"
	"github.com/edulink/platform/internal/shared/authctx"
	"github.com/edulink/platform/tests/testutil"
)

const userID = "11111111-1111-4111-8111-111111111111"

func newVerifier(t *testing.T) *authctx.Verifier {
	t.Helper()
	v, err := authctx.NewVerifier(authctx.Config{
		Secret:   testutil.Secret,
		Issuer:   "edulink",
		Audience: "edulink-api",
		Leeway:   5 * time.Second,
	})
	if err != nil {
		t.Fatalf("new verifier: %v", err)
	}
	return v
}

func TestParseBearer(t *testing.T) {
	token, err := authctx.ParseBearer("Bearer abc.def.ghi")
	if err != nil || token != "abc.def.ghi" {
		t.Fatalf("ParseBearer valid = %q, %v", token, err)
	}
	for _, header := range []string{"", "abc", "Basic abc", "Bearer", "Bearer a b"} {
		_, err := authctx.ParseBearer(header)
		var appErr *apperr.Error
		if !errors.As(err, &appErr) || appErr.Status != http.StatusUnauthorized {
			t.Fatalf("ParseBearer(%q) err = %v, want 401 app error", header, err)
		}
	}
}

func TestVerifierAcceptsValidToken(t *testing.T) {
	token := testutil.AccessTokenWithClaims(userID, map[string]any{
		"aud":     "edulink-api",
		"role":    "Admin",
		"roles":   []string{"ADMIN", "it"},
		"org":     "org-1",
		"tenant":  "demo",
		"schools": []string{"School-A", "school-b"},
	})
	id, err := newVerifier(t).Verify(token)
	if err != nil {
		t.Fatalf("verify: %v", err)
	}
	if id.UserID != userID || id.Email != "operator@edulink.id" || id.Role != "admin" {
		t.Fatalf("unexpected identity: %+v", id)
	}
	if len(id.Roles) != 2 || id.Roles[0] != "admin" || id.Roles[1] != "it" {
		t.Fatalf("unexpected roles: %+v", id.Roles)
	}
	if id.OrganizationID != "org-1" || id.Tenant != "demo" {
		t.Fatalf("unexpected org/tenant: %+v", id)
	}
	if len(id.Schools) != 2 || id.Schools[0] != "school-a" || id.Schools[1] != "school-b" {
		t.Fatalf("unexpected schools: %+v", id.Schools)
	}
}

func TestVerifierAcceptsAudienceArray(t *testing.T) {
	token := testutil.AccessTokenWithClaims(userID, map[string]any{
		"aud": []string{"other", "edulink-api"},
	})
	if _, err := newVerifier(t).Verify(token); err != nil {
		t.Fatalf("verify array audience: %v", err)
	}
}

func TestVerifierRejectsInvalidTokens(t *testing.T) {
	v := newVerifier(t)
	cases := []struct {
		name  string
		token func() string
	}{
		{"expired", func() string {
			return testutil.AccessTokenWithClaims(userID, map[string]any{
				"aud": "edulink-api",
				"exp": time.Now().Add(-time.Minute).Unix(),
			})
		}},
		{"not-before", func() string {
			return testutil.AccessTokenWithClaims(userID, map[string]any{
				"aud": "edulink-api",
				"nbf": time.Now().Add(time.Minute).Unix(),
			})
		}},
		{"wrong-issuer", func() string {
			return testutil.AccessTokenWithClaims(userID, map[string]any{
				"aud": "edulink-api",
				"iss": "other",
			})
		}},
		{"wrong-audience", func() string {
			return testutil.AccessTokenWithClaims(userID, map[string]any{
				"aud": "other",
			})
		}},
		{"refresh-typ", func() string {
			return testutil.AccessTokenWithClaims(userID, map[string]any{
				"aud": "edulink-api",
				"typ": "refresh",
			})
		}},
		{"non-uuid-sub", func() string {
			return testutil.AccessTokenWithClaims("not-a-uuid", map[string]any{"aud": "edulink-api"})
		}},
		{"wrong-secret", func() string {
			claims := map[string]any{
				"sub": userID, "iss": "edulink", "aud": "edulink-api",
				"exp": time.Now().Add(time.Hour).Unix(), "typ": "access",
			}
			return testutil.SignToken("different-secret", claims)
		}},
		{"malformed", func() string { return "a.b.c" }},
		{"missing-exp", func() string {
			return testutil.AccessTokenWithClaims(userID, map[string]any{
				"aud": "edulink-api",
				"exp": nil,
			})
		}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := v.Verify(tc.token())
			var appErr *apperr.Error
			if !errors.As(err, &appErr) || appErr.Status != http.StatusUnauthorized {
				t.Fatalf("Verify err = %v, want 401 app error", err)
			}
		})
	}
}

func TestVerifierClockLeewayAndContext(t *testing.T) {
	v, err := authctx.NewVerifier(authctx.Config{Secret: testutil.Secret, Issuer: "edulink"})
	if err != nil {
		t.Fatalf("new verifier: %v", err)
	}
	fixed := time.Date(2027, 1, 1, 10, 0, 0, 0, time.UTC)
	v.WithClock(func() time.Time { return fixed })
	claims := map[string]any{
		"sub": userID, "iss": "edulink", "typ": "access",
		"iat": fixed.Add(-time.Minute).Unix(),
		"exp": fixed.Add(time.Minute).Unix(),
	}
	if _, err := v.Verify(testutil.SignToken(testutil.Secret, claims)); err != nil {
		t.Fatalf("verify at fixed clock: %v", err)
	}
	// 30 seconds past expiry is rejected because leeway is zero.
	v.WithClock(func() time.Time { return fixed.Add(2 * time.Minute) })
	if _, err := v.Verify(testutil.SignToken(testutil.Secret, claims)); err == nil {
		t.Fatal("expected expired token rejection")
	}

	identity := authctx.Identity{UserID: userID}
	ctx := authctx.WithIdentity(t.Context(), identity)
	got, ok := authctx.FromContext(ctx)
	if !ok || got.UserID != userID {
		t.Fatalf("FromContext = %+v, %v", got, ok)
	}
	if _, ok := authctx.FromContext(t.Context()); ok {
		t.Fatal("empty context should not contain identity")
	}
}
