// Package rbac implements the academic slice of the EduLink role-to-permission
// matrix (backend/app/core/permissions.py). Thresholds and permissions are
// code-level authorization policy; all business thresholds remain in config.
package rbac

import (
	"strings"

	"github.com/edulink/academic/internal/shared/apperr"
)

// Permission identifiers matching backend/app/core/permissions.py.
const (
	ClassRead          = "class.read"
	ClassManage        = "class.manage"
	SubjectRead        = "subject.read"
	SubjectManage      = "subject.manage"
	AssessmentRead     = "assessment.read"
	AssessmentWrite    = "assessment.write"
	GradeRead          = "grade.read"
	GradeWrite         = "grade.write"
	ReportCardRead     = "report_card.read"
	ReportCardPublish  = "report_card.publish"
	AttendanceRead     = "attendance.read"
	AttendanceWrite    = "attendance.write"
	AttendanceOverride = "attendance.override"
	SchoolRead         = "school.read"
)

func set(items ...string) map[string]struct{} {
	m := make(map[string]struct{}, len(items))
	for _, item := range items {
		m[item] = struct{}{}
	}
	return m
}

var rolePermissions = map[string]map[string]struct{}{
	// Org-level admin roles. Note: backend matrix does not grant admin
	// assessment.read nor owner/admin report_card.read (grade.read governs).
	"owner": set(
		ClassRead, ClassManage, SubjectRead, SubjectManage,
		AssessmentRead, AssessmentWrite, GradeRead, GradeWrite,
		ReportCardPublish, SchoolRead, AttendanceRead, AttendanceWrite, AttendanceOverride,
	),
	"admin": set(
		ClassRead, ClassManage, SubjectRead, SubjectManage,
		AssessmentWrite, GradeRead, GradeWrite,
		ReportCardPublish, SchoolRead, AttendanceRead, AttendanceWrite,
	),
	// Superadmin is treated as admin for staff-level academic operations.
	"superadmin": set(
		ClassRead, ClassManage, SubjectRead, SubjectManage,
		AssessmentWrite, GradeRead, GradeWrite,
		ReportCardPublish, SchoolRead, AttendanceRead, AttendanceWrite,
	),
	"treasurer": set(ClassRead, SubjectRead, GradeRead, SchoolRead, AttendanceRead),
	"principal": set(
		ClassRead, ClassManage, SubjectRead, SubjectManage,
		AssessmentRead, GradeRead, ReportCardRead, ReportCardPublish, SchoolRead,
		AttendanceRead, AttendanceOverride,
	),
	"teacher": set(
		ClassRead, ClassManage, SubjectRead, SubjectManage,
		AssessmentRead, AssessmentWrite, GradeRead, GradeWrite,
		ReportCardRead, SchoolRead, AttendanceRead, AttendanceWrite,
	),
	"student": set(
		ClassRead, SubjectRead, AssessmentRead, GradeRead, ReportCardRead, AttendanceRead,
	),
	"parent":    set(ClassRead, GradeRead, ReportCardRead, AttendanceRead),
	"finance":   set(ClassRead, SubjectRead, GradeRead, AttendanceRead),
	"librarian": set(ClassRead, SubjectRead, GradeRead, AttendanceRead),
	"staff":     set(ClassRead, SubjectRead, GradeRead, AttendanceRead),
	"it":        set(),
}

// Has reports whether any of roles grants permission.
func Has(roles []string, permission string) bool {
	for _, role := range roles {
		allowed := rolePermissions[strings.ToLower(strings.TrimSpace(role))]
		if allowed == nil {
			continue
		}
		if _, ok := allowed[permission]; ok {
			return true
		}
	}
	return false
}

// Require returns PERMISSION_DENIED unless any role grants permission.
func Require(roles []string, permission string) error {
	if !Has(roles, permission) {
		return apperr.PermissionDenied("")
	}
	return nil
}

// IsOrgLevelRole reports whether the role normally carries organization-wide scope.
func IsOrgLevelRole(role string) bool {
	switch strings.ToLower(strings.TrimSpace(role)) {
	case "owner", "admin", "treasurer", "superadmin":
		return true
	default:
		return false
	}
}

// HasOrgLevelRole reports whether any role is organization-wide.
func HasOrgLevelRole(roles []string) bool {
	for _, role := range roles {
		if IsOrgLevelRole(role) {
			return true
		}
	}
	return false
}
