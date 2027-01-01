package com.edulink.finance.shared;

import java.util.List;
import java.util.Set;

public record AuthUser(
        String userId,
        String orgId,
        String email,
        String name,
        List<String> roles,
        List<String> schools,
        List<String> classes) {

    public static final String ATTR = "financeAuthUser";

    public boolean hasRole(String role) {
        return roles.contains(role.toLowerCase());
    }

    public boolean hasAnyRole(String... wanted) {
        for (String role : wanted) {
            if (hasRole(role)) {
                return true;
            }
        }
        return false;
    }

    public boolean hasOrgRole() {
        return hasAnyRole("owner", "admin", "treasurer");
    }

    public boolean isOrgAdmin() {
        return hasAnyRole("owner", "admin");
    }

    public boolean canAccessSchool(String schoolId) {
        if (schoolId == null || schoolId.isBlank()) {
            return true;
        }
        if (schools.isEmpty()) {
            return hasOrgRole();
        }
        return schools.contains(schoolId.toLowerCase());
    }

    public boolean hasClass(String classId) {
        return classId != null && classes.contains(classId.toLowerCase());
    }

    public boolean hasPermission(String permission) {
        Set<String> allowed = Permissions.rolesFor(permission);
        for (String role : roles) {
            if (allowed.contains(role)) {
                return true;
            }
        }
        return false;
    }

    public void requirePermission(String permission, String message) {
        if (!hasPermission(permission)) {
            throw ApiException.forbidden(message);
        }
    }

    public void requireOrgAdmin(String message) {
        if (!isOrgAdmin()) {
            throw ApiException.forbidden(message);
        }
    }
}
