package data_test

import (
	"reflect"
	"testing"

	"github.com/edulink/auth/internal/feature/auth/data"
)

func TestMergeBackfillUserOrgLevelGetsAllSchools(t *testing.T) {
	src := data.BackfillSourceUser{
		ID: "u-1", OrganizationID: "org-1", Tenant: "demo",
		Email: "Owner@Demo.Sch.ID", FullName: "Owner", PasswordHash: "hash", IsActive: true,
	}
	roles := []data.BackfillRoleRow{
		{UserID: "u-1", OrganizationID: "org-1", Role: "owner", Active: true},
	}
	user := data.MergeBackfillUser(src, roles, []string{"s2", "s1"}, []string{"c2", "c1", "c1"})
	if user.Email != "owner@demo.sch.id" {
		t.Fatalf("email = %q", user.Email)
	}
	if !reflect.DeepEqual(user.Roles, []string{"owner"}) {
		t.Fatalf("roles = %v", user.Roles)
	}
	if !reflect.DeepEqual(user.Schools, []string{"s1", "s2"}) {
		t.Fatalf("schools = %v", user.Schools)
	}
	if !reflect.DeepEqual(user.Classes, []string{"c1", "c2"}) {
		t.Fatalf("classes = %v", user.Classes)
	}
}

func TestMergeBackfillUserSchoolScopedTeacher(t *testing.T) {
	src := data.BackfillSourceUser{ID: "u-2", OrganizationID: "org-1", Tenant: "demo", Email: "t@demo.sch.id", FullName: "Teacher", IsActive: true}
	roles := []data.BackfillRoleRow{
		{UserID: "u-2", OrganizationID: "org-1", SchoolID: "s2", Role: "teacher", Active: true},
		{UserID: "u-2", OrganizationID: "org-1", SchoolID: "removed", Role: "staff", Active: true},
		{UserID: "u-2", OrganizationID: "org-1", SchoolID: "s1", Role: "old", Active: false},
	}
	user := data.MergeBackfillUser(src, roles, []string{"s1", "s2"}, []string{"c1"})
	if !reflect.DeepEqual(user.Roles, []string{"staff", "teacher"}) {
		t.Fatalf("roles = %v", user.Roles)
	}
	// Removed/inactive school rows are filtered against active org schools.
	if !reflect.DeepEqual(user.Schools, []string{"s2"}) {
		t.Fatalf("schools = %v", user.Schools)
	}
	if !reflect.DeepEqual(user.Classes, []string{"c1"}) {
		t.Fatalf("classes = %v", user.Classes)
	}
}

func TestMergeBackfillUserParentGetsOrgSchoolsWhenUnscoped(t *testing.T) {
	src := data.BackfillSourceUser{ID: "u-3", OrganizationID: "org-1", Tenant: "demo", Email: "p@demo.sch.id", FullName: "Parent", IsActive: true}
	roles := []data.BackfillRoleRow{{UserID: "u-3", OrganizationID: "org-1", Role: "parent", Active: true}}
	user := data.MergeBackfillUser(src, roles, []string{"s1", "s2"}, nil)
	if !reflect.DeepEqual(user.Schools, []string{"s1", "s2"}) {
		t.Fatalf("parent schools = %v", user.Schools)
	}
	if len(user.Classes) != 0 {
		t.Fatalf("parent classes = %v", user.Classes)
	}
}
