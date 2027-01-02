package biz_test

import (
	"testing"

	"github.com/edulink/auth/internal/feature/auth/biz"
)

func TestBuildSessionClaimsIncludesCompleteClaims(t *testing.T) {
	user := &biz.User{
		ID:             "user-1",
		OrganizationID: "org-1",
		Tenant:         "demo",
		Email:          "teacher@demo.sch.id",
		FullName:       "Guru Demo",
		Roles:          []string{"teacher", "owner"},
		Schools:        []string{"school-1", "school-2"},
		Classes:        []string{"class-1"},
		TokenVersion:   3,
	}
	claims := biz.BuildSessionClaims(user, "teacher", "sid-1")
	want := map[string]string{
		"tenant":             "demo",
		"org_id":             "org-1",
		"org":                "org-1",
		"organization_id":    "org-1",
		"email":              "teacher@demo.sch.id",
		"role":               "teacher",
		"roles":              "teacher,owner",
		"name":               "Guru Demo",
		"user_id":            "user-1",
		"schools":            "school-1,school-2",
		"accessible_schools": "school-1,school-2",
		"classes":            "class-1",
		"token_version":      "3",
		"sid":                "sid-1",
	}
	for key, value := range want {
		if claims[key] != value {
			t.Fatalf("claim %q = %q, want %q (all=%v)", key, claims[key], value, claims)
		}
	}
	if _, ok := claims["sub"]; ok {
		t.Fatalf("sub is supplied by Hydra subject, not session claims: %v", claims)
	}
}

func TestBuildSessionClaimsAddsSelectedRoleWhenMissing(t *testing.T) {
	user := &biz.User{
		ID: "user-2", OrganizationID: "org-2", Tenant: "demo",
		Email: "student@demo.sch.id", FullName: "Siswa", Roles: []string{},
	}
	claims := biz.BuildSessionClaims(user, "Student")
	if claims["role"] != "student" || claims["roles"] != "student" {
		t.Fatalf("role claims = %v", claims)
	}
	if claims["schools"] != "" || claims["classes"] != "" || claims["accessible_schools"] != "" {
		t.Fatalf("empty lists should be empty CSV: %v", claims)
	}
}

func TestPermissionsForRolesAndHasPermission(t *testing.T) {
	perms := biz.PermissionsForRoles([]string{"teacher", "student"})
	lookup := map[string]bool{}
	for _, perm := range perms {
		lookup[perm] = true
	}
	if !lookup["attendance.write"] || !lookup["assessment.write"] || !lookup["report_card.read"] {
		t.Fatalf("teacher/student permission union missing entries: %v", perms)
	}
	if biz.HasPermission([]string{"student"}, "org.role.assign") {
		t.Fatalf("student must not have org.role.assign")
	}
	if !biz.HasPermission([]string{"owner"}, "org.role.assign") {
		t.Fatalf("owner must have org.role.assign")
	}
	if len(biz.PermissionsForRoles([]string{"unknown"})) != 0 {
		t.Fatalf("unknown role must yield no permissions")
	}
}

func TestNormalizeRolesAndIDs(t *testing.T) {
	roles := biz.NormalizeRoles([]string{" Teacher ", "teacher", "OWNER", ""})
	if len(roles) != 2 || roles[0] != "teacher" || roles[1] != "owner" {
		t.Fatalf("normalized roles = %v", roles)
	}
	ids := biz.NormalizeIDs([]string{" s1 ", "s2", "s1", ""})
	if len(ids) != 2 || ids[0] != "s1" || ids[1] != "s2" {
		t.Fatalf("normalized ids = %v", ids)
	}
}
