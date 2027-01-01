package com.edulink.finance.shared;

import java.util.Map;
import java.util.Set;

public final class Permissions {
    private Permissions() {}

    private static final Map<String, Set<String>> MATRIX = Map.of(
            "bill.write", Set.of("owner", "admin", "finance"),
            "bill.void", Set.of("owner", "admin"),
            "bill.read", Set.of("owner", "admin", "treasurer", "principal", "student", "parent", "finance", "librarian", "staff"),
            "payment.read", Set.of("owner", "admin", "treasurer", "parent", "finance"));

    public static Set<String> rolesFor(String permission) {
        return MATRIX.getOrDefault(permission, Set.of());
    }
}
