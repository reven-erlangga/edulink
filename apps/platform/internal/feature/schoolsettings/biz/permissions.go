package biz

import (
	"strings"

	"github.com/edulink/platform/internal/shared/apperr"
)

// Permission identifiers mirrored from backend/app/core/permissions.py.
const (
	PermOrgConfigUpdate    = "org.config.update"
	PermSchoolConfigUpdate = "school.config.update"
	PermOrgSchoolCreate    = "org.school.create"
)

func set(items ...string) map[string]struct{} {
	out := make(map[string]struct{}, len(items))
	for _, item := range items {
		out[item] = struct{}{}
	}
	return out
}

var rolePermissions = map[string]map[string]struct{}{
	"owner":     set(PermOrgConfigUpdate, PermSchoolConfigUpdate, PermOrgSchoolCreate),
	"admin":     set(PermOrgConfigUpdate, PermSchoolConfigUpdate, PermOrgSchoolCreate),
	"principal": set(PermSchoolConfigUpdate),
	// superadmin is the platform control-plane role; treated as full access.
	"superadmin": set(PermOrgConfigUpdate, PermSchoolConfigUpdate, PermOrgSchoolCreate),
}

// HasPermission reports whether any role grants permission.
func HasPermission(roles []string, permission string) bool {
	for _, role := range roles {
		allowed := rolePermissions[strings.ToLower(strings.TrimSpace(role))]
		if _, ok := allowed[permission]; ok {
			return true
		}
	}
	return false
}

// RequirePermission returns FORBIDDEN unless a role grants permission.
func RequirePermission(roles []string, permission, message string) error {
	if !HasPermission(roles, permission) {
		if message == "" {
			message = "Anda tidak memiliki izin untuk aksi ini"
		}
		return apperr.Forbidden(message)
	}
	return nil
}

// IsOrgLevelRole reports roles that carry organization-wide scope.
func IsOrgLevelRole(role string) bool {
	switch strings.ToLower(strings.TrimSpace(role)) {
	case "owner", "admin", "treasurer", "superadmin":
		return true
	default:
		return false
	}
}

// HasOrgLevelRole reports whether any role carries organization-wide scope.
func HasOrgLevelRole(roles []string) bool {
	for _, role := range roles {
		if IsOrgLevelRole(role) {
			return true
		}
	}
	return false
}
