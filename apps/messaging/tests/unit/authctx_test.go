package unit_test

import (
	"testing"
	"time"

	"github.com/edulink/messaging/internal/conf"
	"github.com/edulink/messaging/internal/shared/authctx"
	"github.com/edulink/messaging/tests/testutil"
)

func TestVerifierExtractsClaimsAndHelpers(t *testing.T) {
	v, err := authctx.NewVerifier(authctx.Config{Secret: testutil.Secret, Issuer: "edulink", Leeway: 5 * time.Second})
	if err != nil {
		t.Fatal(err)
	}
	tok := testutil.TeacherToken()
	id, err := v.Verify(tok)
	if err != nil {
		t.Fatalf("verify: %v", err)
	}
	if id.UserID != testutil.TeacherID || id.OrganizationID != testutil.OrgID {
		t.Fatalf("identity = %+v", id)
	}
	if !id.HasRole("teacher") || !id.HasAnyRole("principal", "teacher") || id.HasOrgRole() {
		t.Fatalf("role helpers failed: %+v", id)
	}
	if !id.CanAccessSchool(testutil.SchoolID) || id.CanAccessSchool(testutil.OtherSchoolID) {
		t.Fatalf("school scope failed")
	}
	if !id.HasClass(testutil.ClassID) || id.HasClass(testutil.OtherClassID) {
		t.Fatalf("class scope failed")
	}
	if got, _ := authctx.ParseBearer("Bearer " + tok); got != tok {
		t.Fatalf("bearer parse failed")
	}
}

func TestVerifierRejectsBadTokens(t *testing.T) {
	v, _ := authctx.NewVerifier(authctx.Config{Secret: testutil.Secret, Issuer: "edulink"})
	cases := []string{
		"not-a-token",
		testutil.SignToken(testutil.Secret, map[string]any{"sub": "bad", "org": testutil.OrgID, "exp": time.Now().Add(time.Hour).Unix()}),
		testutil.SignToken("wrong-secret", map[string]any{"sub": testutil.OwnerID, "org": testutil.OrgID, "iss": "edulink", "exp": time.Now().Add(time.Hour).Unix()}),
		testutil.SignToken(testutil.Secret, map[string]any{"sub": testutil.OwnerID, "org": testutil.OrgID, "iss": "other", "exp": time.Now().Add(time.Hour).Unix()}),
		testutil.SignToken(testutil.Secret, map[string]any{"sub": testutil.OwnerID, "org": testutil.OrgID, "iss": "edulink", "exp": time.Now().Add(-time.Hour).Unix()}),
	}
	for _, tok := range cases {
		if _, err := v.Verify(tok); err == nil {
			t.Fatalf("expected rejection for %q", tok)
		}
	}
	if _, err := authctx.ParseBearer(""); err == nil {
		t.Fatal("empty bearer should fail")
	}
	if _, err := authctx.ParseBearer("Basic abc"); err == nil {
		t.Fatal("basic auth should fail")
	}
}

func TestConfigDefaultsAndEnv(t *testing.T) {
	cfg := conf.Default()
	if err := cfg.Validate(); err != nil {
		t.Fatal(err)
	}
	if cfg.Server.HTTPAddr != ":8107" || cfg.Notification.FetchLimit != 50 {
		t.Fatalf("defaults = %+v", cfg)
	}
	t.Setenv("MESSAGING_HTTP_ADDR", "127.0.0.1:9999")
	t.Setenv("MESSAGING_DB_STORE", "postgres")
	cfg2, err := conf.Load("")
	if err == nil {
		t.Fatal("postgres without URL must fail")
	}
	t.Setenv("MESSAGING_DATABASE_URL", "postgres://x")
	cfg2, err = conf.Load("")
	if err != nil || cfg2.Server.HTTPAddr != "127.0.0.1:9999" || cfg2.Database.Store != "postgres" {
		t.Fatalf("env config = %+v err=%v", cfg2, err)
	}
}
