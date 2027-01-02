package biz

import "sort"

// defaultRolePermissions mirrors backend/app/core/permissions.py. It is the
// display/guard matrix for the identity service; the backend/access service
// remains the policy owner for tenant GraphQL guards.
var defaultRolePermissions = map[string]map[string]bool{
	"owner": setOf(
		"org.read", "org.update", "org.branding.update", "org.config.update",
		"org.billing.read", "org.billing.update", "org.school.create", "org.school.update",
		"org.school.delete", "org.quota.set", "org.role.assign", "org.transfer.approve",
		"org.export.all_schools", "school.read", "school.config.update",
		"student.read", "student.create", "student.update", "student.delete",
		"teacher.read", "teacher.manage", "class.read", "class.manage",
		"subject.read", "subject.manage", "enrollment.manage", "promotion.run",
		"transfer.request", "user.read", "user.create", "user.update", "user.delete",
		"user.reset_password", "role.read", "role.assign", "role.unassign", "audit.read",
		"attendance.read", "attendance.write", "attendance.override",
		"assessment.read", "assessment.write", "grade.read", "grade.write",
		"report_card.read", "report_card.publish", "report.consolidated",
		"bill.read", "bill.write", "bill.void", "payment.read", "payment.refund",
		"export.this_school", "export.all_schools", "setting.read", "setting.update",
	),
	"admin": setOf(
		"org.read", "org.branding.update", "org.config.update", "org.billing.read",
		"org.school.create", "org.school.update", "org.quota.set", "org.role.assign",
		"org.transfer.approve", "org.export.all_schools", "school.read", "school.config.update",
		"student.read", "student.create", "student.update", "user.read", "user.create",
		"user.update", "user.delete", "user.reset_password", "role.read", "role.assign",
		"role.unassign", "audit.read", "attendance.read", "attendance.write",
		"assessment.read", "assessment.write", "grade.read", "grade.write",
		"report_card.read", "report_card.publish", "report.consolidated",
		"bill.read", "bill.write", "bill.void", "payment.read",
		"export.this_school", "export.all_schools", "promotion.run",
		"setting.read", "setting.update", "enrollment.manage", "teacher.manage",
		"subject.manage", "class.manage", "teacher.read", "class.read", "subject.read",
	),
	"treasurer": setOf(
		"org.billing.read", "report.consolidated", "audit.read", "user.read",
		"school.read", "export.all_schools", "export.this_school",
		"bill.read", "payment.read", "student.read", "class.read", "subject.read",
		"teacher.read", "grade.read", "attendance.read",
	),
	"principal": setOf(
		"school.read", "school.config.update", "setting.read", "setting.update",
		"user.read", "user.create", "user.update", "student.read", "student.create",
		"student.update", "teacher.read", "teacher.manage", "class.read", "class.manage",
		"subject.read", "subject.manage", "enrollment.manage", "promotion.run",
		"transfer.request", "attendance.read", "attendance.override",
		"assessment.read", "grade.read", "report_card.read", "report_card.publish",
		"bill.read", "audit.read", "export.this_school",
	),
	"it": setOf(
		"user.read", "user.create", "user.update", "user.reset_password",
		"role.read", "role.assign", "role.unassign", "student.read", "setting.read",
	),
	"teacher": setOf(
		"user.read", "student.read", "student.create", "teacher.read", "teacher.manage",
		"class.read", "class.manage", "subject.read", "subject.manage", "enrollment.manage",
		"attendance.read", "attendance.write", "assessment.read", "assessment.write",
		"grade.read", "grade.write", "report_card.read", "school.read",
		"setting.read", "export.this_school",
	),
	"student": setOf(
		"student.read", "class.read", "subject.read", "attendance.read",
		"assessment.read", "grade.read", "report_card.read", "bill.read",
		"export.this_school",
	),
	"parent": setOf(
		"student.read", "user.read", "class.read", "attendance.read", "grade.read",
		"report_card.read", "bill.read", "payment.read", "export.this_school",
	),
	"finance": setOf(
		"user.read", "bill.read", "bill.write", "payment.read", "export.this_school",
		"audit.read", "setting.read", "student.read", "class.read", "subject.read",
		"teacher.read", "grade.read", "attendance.read",
	),
	"librarian": setOf(
		"student.read", "class.read", "subject.read", "teacher.read",
		"attendance.read", "grade.read", "user.read", "bill.read", "setting.read",
	),
	"staff": setOf(
		"student.read", "class.read", "subject.read", "teacher.read",
		"attendance.read", "grade.read", "user.read", "bill.read", "setting.read",
	),
}

func setOf(items ...string) map[string]bool {
	out := make(map[string]bool, len(items))
	for _, item := range items {
		out[item] = true
	}
	return out
}

// PermissionsForRoles returns the sorted union of permissions for roles.
func PermissionsForRoles(roles []string) []string {
	union := map[string]bool{}
	for _, raw := range roles {
		for perm := range defaultRolePermissions[normalizeRole(raw)] {
			union[perm] = true
		}
	}
	out := make([]string, 0, len(union))
	for perm := range union {
		out = append(out, perm)
	}
	sort.Strings(out)
	return out
}

// HasPermission reports whether any role grants permission.
func HasPermission(roles []string, permission string) bool {
	for _, raw := range roles {
		if defaultRolePermissions[normalizeRole(raw)][permission] {
			return true
		}
	}
	return false
}

func normalizeRole(raw string) string {
	out := make([]byte, 0, len(raw))
	for i := 0; i < len(raw); i++ {
		c := raw[i]
		if c == ' ' || c == '\t' || c == '\n' || c == '\r' {
			continue
		}
		if c >= 'A' && c <= 'Z' {
			c += 'a' - 'A'
		}
		out = append(out, c)
	}
	return string(out)
}
