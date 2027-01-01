package com.edulink.finance.support;

import com.fasterxml.jackson.databind.ObjectMapper;
import java.nio.charset.StandardCharsets;
import java.time.Instant;
import java.util.Base64;
import java.util.LinkedHashMap;
import java.util.List;
import java.util.Map;
import javax.crypto.Mac;
import javax.crypto.spec.SecretKeySpec;

public final class TestTokens {
    public static final String SECRET = "test-finance-secret";
    public static final String ORG = "11111111-1111-4111-8111-111111111111";
    public static final String SCHOOL = "22222222-2222-4222-8222-222222222222";
    public static final String OTHER_SCHOOL = "22222222-2222-4222-8222-222222222223";
    public static final String OWNER = "33333333-3333-4333-8333-333333333331";
    public static final String FINANCE_USER = "33333333-3333-4333-8333-333333333332";
    public static final String PRINCIPAL = "33333333-3333-4333-8333-333333333333";
    public static final String STUDENT_USER = "33333333-3333-4333-8333-333333333334";
    public static final String PARENT_USER = "33333333-3333-4333-8333-333333333335";
    public static final String STUDENT_ID = "44444444-4444-4444-8444-444444444441";
    public static final String OTHER_STUDENT_ID = "44444444-4444-4444-8444-444444444442";

    private static final ObjectMapper MAPPER = new ObjectMapper();

    private TestTokens() {}

    public static String token(String userId, String orgId, List<String> roles, List<String> schools, String secret) {
        try {
            Map<String, Object> header = new LinkedHashMap<>();
            header.put("alg", "HS256");
            header.put("typ", "JWT");
            Map<String, Object> claims = new LinkedHashMap<>();
            claims.put("sub", userId);
            claims.put("org_id", orgId);
            claims.put("iss", "edulink");
            claims.put("exp", Instant.now().getEpochSecond() + 3600);
            claims.put("name", "Test User");
            claims.put("roles", roles);
            claims.put("schools", schools);
            Base64.Encoder enc = Base64.getUrlEncoder().withoutPadding();
            String h = enc.encodeToString(MAPPER.writeValueAsBytes(header));
            String p = enc.encodeToString(MAPPER.writeValueAsBytes(claims));
            Mac mac = Mac.getInstance("HmacSHA256");
            mac.init(new SecretKeySpec(secret.getBytes(StandardCharsets.UTF_8), "HmacSHA256"));
            String sig = enc.encodeToString(mac.doFinal((h + "." + p).getBytes(StandardCharsets.UTF_8)));
            return h + "." + p + "." + sig;
        } catch (Exception ex) {
            throw new RuntimeException(ex);
        }
    }

    public static String owner(String orgId) {
        return token(OWNER, orgId, List.of("owner"), List.of(SCHOOL), SECRET);
    }

    public static String finance(String orgId) {
        return token(FINANCE_USER, orgId, List.of("finance"), List.of(SCHOOL), SECRET);
    }

    public static String principal(String orgId) {
        return token(PRINCIPAL, orgId, List.of("principal"), List.of(SCHOOL), SECRET);
    }

    public static String student(String orgId) {
        return token(STUDENT_USER, orgId, List.of("student"), List.of(SCHOOL), SECRET);
    }

    public static String parent(String orgId) {
        return token(PARENT_USER, orgId, List.of("parent"), List.of(SCHOOL), SECRET);
    }
}
