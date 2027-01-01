package rbac_test

import (
	"context"
	"net/http"
	"testing"

	"github.com/edulink/academic/internal/shared/apperr"
	"github.com/edulink/academic/internal/shared/authctx"
	"github.com/edulink/academic/internal/shared/rbac"
	"github.com/edulink/academic/internal/shared/scope"
	"github.com/edulink/academic/tests/testutil"
)

func TestRolePermissions(t *testing.T) {
	if !rbac.Has([]string{"owner"}, rbac.ReportCardPublish) {
		t.Fatal("owner should publish report cards")
	}
	if rbac.Has([]string{"teacher"}, rbac.ReportCardPublish) {
		t.Fatal("teacher must not publish report cards")
	}
	if !rbac.Has([]string{"teacher"}, rbac.AssessmentWrite) {
		t.Fatal("teacher should write assessments")
	}
	if rbac.Has([]string{"principal"}, rbac.GradeWrite) {
		t.Fatal("principal must not write grades")
	}
	if !rbac.Has([]string{"principal"}, rbac.ReportCardRead) {
		t.Fatal("principal should read report cards")
	}
	if rbac.Has([]string{"it"}, rbac.ClassRead) {
		t.Fatal("it has no academic permissions by default")
	}
	if !rbac.Has([]string{"owner", "teacher"}, rbac.GradeWrite) {
		t.Fatal("union of roles should grant permission")
	}
	err := rbac.Require([]string{"student"}, rbac.GradeWrite)
	var appErr *apperr.Error
	if err == nil || !errorsAs(err, &appErr) || appErr.Status != http.StatusForbidden || appErr.Code != "PERMISSION_DENIED" {
		t.Fatalf("expected permission denied, got %v", err)
	}
}

func errorsAs(err error, target **apperr.Error) bool {
	e, ok := err.(*apperr.Error)
	if ok {
		*target = e
	}
	return ok
}

func TestOrgLevelRoles(t *testing.T) {
	if !rbac.IsOrgLevelRole(" owner ") || !rbac.IsOrgLevelRole("superadmin") {
		t.Fatal("owner and superadmin should be org-level")
	}
	if rbac.IsOrgLevelRole("teacher") || rbac.IsOrgLevelRole("parent") {
		t.Fatal("teacher and parent are not org-wide")
	}
	if !rbac.HasOrgLevelRole([]string{"teacher", "treasurer"}) {
		t.Fatal("union containing org-level role should be org-level")
	}
}

func TestScopeFromContext(t *testing.T) {
	identity := authctx.Identity{
		UserID:         testutil.TeacherID,
		OrganizationID: testutil.OrgID,
		Roles:          []string{"teacher", "admin"},
		Schools:        []string{testutil.SchoolID, testutil.SchoolID, "all"},
	}
	ctx := authctx.WithIdentity(context.Background(), identity)
	sc, err := scope.FromContext(ctx)
	if err != nil {
		t.Fatalf("scope: %v", err)
	}
	if !sc.Wildcard {
		t.Fatal("admin/all schools should be wildcard")
	}
	if len(sc.Schools) != 1 || sc.Schools[0] != testutil.SchoolID {
		t.Fatalf("schools = %#v", sc.Schools)
	}
	if _, err := sc.RequireOrg(); err != nil {
		t.Fatalf("require org: %v", err)
	}
	if !sc.CanAccessSchool("anything") {
		t.Fatal("wildcard should access any school")
	}
}

func TestScopeResolveSchoolAndCheck(t *testing.T) {
	sc := scope.Scope{OrgID: testutil.OrgID, Roles: []string{"teacher"}, Schools: []string{testutil.SchoolID}}
	school, err := sc.ResolveSchool("", "fallback")
	if err != nil || school != testutil.SchoolID {
		t.Fatalf("resolve fallback: %q %v", school, err)
	}
	if _, err := sc.ResolveSchool(testutil.OtherSchoolID, ""); err == nil {
		t.Fatal("expected out-of-scope denial")
	}
	if err := sc.CheckSchool(testutil.OtherSchoolID, ""); err == nil {
		t.Fatal("expected check school failure")
	}
	if err := sc.CheckSchool(testutil.SchoolID, ""); err != nil {
		t.Fatalf("check own school: %v", err)
	}
}

func TestScopeMissingIdentity(t *testing.T) {
	if _, err := scope.FromContext(context.Background()); err == nil {
		t.Fatal("expected unauthorized without identity")
	}
	if _, err := (scope.Scope{}).RequireOrg(); err == nil {
		t.Fatal("expected unauthorized without org")
	}
}
