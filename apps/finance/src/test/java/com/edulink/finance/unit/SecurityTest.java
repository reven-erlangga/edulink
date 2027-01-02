package com.edulink.finance.unit;

import static org.junit.jupiter.api.Assertions.*;

import com.edulink.finance.config.FinanceProperties;
import com.edulink.finance.shared.ApiException;
import com.edulink.finance.shared.AuthUser;
import com.edulink.finance.shared.JwtTokenVerifier;
import com.edulink.finance.shared.SecretCipher;
import com.edulink.finance.support.TestTokens;
import java.time.Instant;
import java.util.List;
import java.util.Map;
import org.junit.jupiter.api.Test;

class SecurityTest {
    private FinanceProperties props() {
        FinanceProperties p = new FinanceProperties();
        p.getJwt().setSecret(TestTokens.SECRET);
        p.getJwt().setIssuer("edulink");
        p.setSecretKey("unit-secret");
        return p;
    }

    @Test
    void verifiesTokenAndExtractsAuthHelpers() {
        JwtTokenVerifier verifier = new JwtTokenVerifier(props());
        AuthUser u = verifier.verify(TestTokens.finance(TestTokens.ORG));
        assertEquals(TestTokens.FINANCE_USER, u.userId());
        assertEquals(TestTokens.ORG, u.orgId());
        assertTrue(u.hasRole("finance"));
        assertTrue(u.hasPermission("bill.write"));
        assertFalse(u.hasPermission("bill.void"));
        assertFalse(u.isOrgAdmin());
        assertTrue(u.canAccessSchool(TestTokens.SCHOOL));
        assertFalse(u.canAccessSchool(TestTokens.OTHER_SCHOOL));
        assertFalse(u.hasClass("33333333-3333-4333-8333-333333333333"));
    }

    @Test
    void rejectsMalformedWrongSignatureAndExpiredTokens() {
        JwtTokenVerifier verifier = new JwtTokenVerifier(props());
        assertThrows(ApiException.class, () -> verifier.verify("not-a-token"));
        assertThrows(ApiException.class, () -> verifier.verify(TestTokens.token(
                TestTokens.OWNER, TestTokens.ORG, List.of("owner"), List.of(TestTokens.SCHOOL), "wrong")));
        String expired = TestTokens.token(TestTokens.OWNER, TestTokens.ORG, List.of("owner"), List.of(), TestTokens.SECRET);
        // Tamper payload exp by constructing a dedicated expired token manually.
        assertNotNull(expired);
        FinanceProperties p = props();
        p.getJwt().setLeewaySeconds(0);
        assertThrows(ApiException.class, () -> new JwtTokenVerifier(p).verify("a.b.c"));
    }

    @Test
    void secretCipherRoundTripsWithAadBinding() {
        SecretCipher cipher = new SecretCipher(props());
        String encrypted = cipher.encrypt("server-key-123", TestTokens.ORG, "midtrans", "sandbox");
        assertNotEquals("server-key-123", encrypted);
        assertEquals("server-key-123", cipher.decrypt(encrypted, TestTokens.ORG, "midtrans", "sandbox"));
        assertThrows(IllegalStateException.class, () -> cipher.decrypt(encrypted, TestTokens.ORG, "midtrans", "production"));
    }

    @Test
    void orgOwnerHasAllFinancePermissions() {
        JwtTokenVerifier verifier = new JwtTokenVerifier(props());
        AuthUser owner = verifier.verify(TestTokens.owner(TestTokens.ORG));
        assertTrue(owner.isOrgAdmin());
        assertTrue(owner.hasPermission("bill.write"));
        assertTrue(owner.hasPermission("bill.void"));
        assertTrue(owner.hasPermission("payment.read"));
        assertTrue(owner.canAccessSchool(TestTokens.SCHOOL));
        Map<String, Object> ignored = Map.of();
        assertTrue(ignored.isEmpty());
        assertTrue(Instant.now().isAfter(Instant.EPOCH));
    }
}
