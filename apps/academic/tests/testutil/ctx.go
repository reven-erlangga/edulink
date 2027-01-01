package testutil

import (
	"context"

	"github.com/edulink/academic/internal/shared/authctx"
)

// IdentityCtx builds a request context with a verified academic identity.
func IdentityCtx(userID string, roles, schools []string) context.Context {
	role := ""
	if len(roles) > 0 {
		role = roles[0]
	}
	return authctx.WithIdentity(context.Background(), authctx.Identity{
		UserID:         userID,
		Email:          "operator@edulink.id",
		OrganizationID: OrgID,
		Role:           role,
		Roles:          append([]string(nil), roles...),
		Schools:        append([]string(nil), schools...),
		RawToken:       "test-token",
	})
}

// OwnerCtx returns an org-owner context (org-wide wildcard scope).
func OwnerCtx() context.Context { return IdentityCtx(OwnerID, []string{"owner"}, nil) }

// AdminCtx returns an org-admin context (org-wide wildcard scope).
func AdminCtx() context.Context { return IdentityCtx(AdminID, []string{"admin"}, nil) }

// TreasurerCtx returns a treasurer context (org-wide wildcard scope).
func TreasurerCtx() context.Context { return IdentityCtx(AdminID, []string{"treasurer"}, nil) }

// PrincipalCtx returns a school-scoped principal context.
func PrincipalCtx() context.Context {
	return IdentityCtx(OwnerID, []string{"principal"}, []string{SchoolID})
}

// TeacherCtx returns a school-scoped teacher context.
func TeacherCtx() context.Context {
	return IdentityCtx(TeacherID, []string{"teacher"}, []string{SchoolID})
}

// StudentCtx returns a school-scoped student context.
func StudentCtx() context.Context {
	return IdentityCtx(StudentUserID, []string{"student"}, []string{SchoolID})
}

// ParentCtx returns a school-scoped parent context.
func ParentCtx() context.Context {
	return IdentityCtx(ParentID, []string{"parent"}, []string{SchoolID})
}

// ITCtx returns a school-scoped IT context (no academic permissions).
func ITCtx() context.Context { return IdentityCtx(AdminID, []string{"it"}, []string{SchoolID}) }
