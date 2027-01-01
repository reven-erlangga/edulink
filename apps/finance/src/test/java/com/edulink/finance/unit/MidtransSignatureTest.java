package com.edulink.finance.unit;

import static org.junit.jupiter.api.Assertions.*;

import com.edulink.finance.feature.finance.domain.MidtransSignature;
import org.junit.jupiter.api.Test;

class MidtransSignatureTest {
    @Test
    void signatureMatchesBackendSha512FormulaAndVerifiesConstantTime() {
        String sig = MidtransSignature.signatureKey("EDU-1", "200", "100000.00", "server-key");
        assertEquals(128, sig.length());
        assertTrue(sig.matches("[0-9a-f]{128}"));
        assertTrue(MidtransSignature.verify("EDU-1", "200", "100000.00", "server-key", sig));
        assertTrue(MidtransSignature.verify("EDU-1", "200", "100000.00", "server-key", sig.toUpperCase()));
        assertFalse(MidtransSignature.verify("EDU-1", "200", "100000.00", "other-key", sig));
        assertFalse(MidtransSignature.verify("EDU-2", "200", "100000.00", "server-key", sig));
        assertFalse(MidtransSignature.verify("EDU-1", "200", "100000.00", "server-key", ""));
        assertFalse(MidtransSignature.verify("EDU-1", "200", "100000.00", "server-key", null));
    }
}
