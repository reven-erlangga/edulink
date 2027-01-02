// Package scope resolves the authenticated caller's organization and school
// visibility from verified JWT claims.
package scope

import (
	"context"
	"sort"
	"strings"

	"github.com/edulink/academic/internal/shared/apperr"
	"github.com/edulink/academic/internal/shared/authctx"
	"github.com/edulink/academic/internal/shared/rbac"
)

// Scope is the caller's access scope derived from the access token.
type Scope struct {
	UserID   string
	OrgID    string
	Roles    []string
	Schools  []string
	Wildcard bool
	RawToken string
	Email    string
	Tenant   string
}

// FromContext builds a Scope from the authenticated identity in context.
func FromContext(ctx context.Context) (Scope, error) {
	id, ok := authctx.FromContext(ctx)
	if !ok {
		return Scope{}, apperr.Unauthorized("")
	}
	roles := append([]string(nil), id.Roles...)
	if id.Role != "" {
		roles = append(roles, strings.ToLower(strings.TrimSpace(id.Role)))
	}
	wildcard := rbac.HasOrgLevelRole(roles)
	var schools []string
	seen := map[string]bool{}
	for _, school := range id.Schools {
		school = strings.TrimSpace(school)
		if school == "*" || strings.EqualFold(school, "all") {
			wildcard = true
			continue
		}
		if school != "" && !seen[school] {
			seen[school] = true
			schools = append(schools, school)
		}
	}
	sort.Strings(schools)
	return Scope{
		UserID:   id.UserID,
		OrgID:    id.OrganizationID,
		Roles:    roles,
		Schools:  schools,
		Wildcard: wildcard,
		RawToken: id.RawToken,
		Email:    id.Email,
		Tenant:   id.Tenant,
	}, nil
}

// RequireOrg ensures the token carries an organization id.
func (s Scope) RequireOrg() (string, error) {
	if strings.TrimSpace(s.OrgID) == "" {
		return "", apperr.Unauthorized("token tidak memuat organisasi")
	}
	return s.OrgID, nil
}

// CanAccessSchool reports whether the caller can access the school id.
func (s Scope) CanAccessSchool(schoolID string) bool {
	if s.Wildcard {
		return true
	}
	for _, item := range s.Schools {
		if item == schoolID {
			return true
		}
	}
	return false
}

// AllowedSchools returns the explicit school filter and whether it is wildcard.
func (s Scope) AllowedSchools() ([]string, bool) {
	if s.Wildcard {
		return nil, true
	}
	return s.Schools, false
}

// ResolveSchool resolves an explicit or default school and checks scope.
func (s Scope) ResolveSchool(requested, fallback string) (string, error) {
	requested = strings.TrimSpace(requested)
	if requested != "" {
		if !s.CanAccessSchool(requested) {
			return "", apperr.PermissionDenied("sekolah di luar scope")
		}
		return requested, nil
	}
	if s.Wildcard {
		if strings.TrimSpace(fallback) == "" {
			return "", apperr.BadRequest("sekolah wajib diisi")
		}
		return strings.TrimSpace(fallback), nil
	}
	if len(s.Schools) > 0 {
		return s.Schools[0], nil
	}
	return "", apperr.PermissionDenied("tidak ada sekolah dalam cakupan akses")
}

// CheckSchool returns NOT_FOUND-style error when a resource's school is out of scope.
func (s Scope) CheckSchool(schoolID string, notFoundMsg string) error {
	if !s.CanAccessSchool(schoolID) {
		if notFoundMsg == "" {
			notFoundMsg = "data tidak ditemukan/out-of-scope"
		}
		return apperr.NotFound(notFoundMsg)
	}
	return nil
}
