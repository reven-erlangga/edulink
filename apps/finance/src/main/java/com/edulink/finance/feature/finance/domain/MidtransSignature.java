package com.edulink.finance.feature.finance.domain;

import java.nio.charset.StandardCharsets;
import java.security.MessageDigest;
import java.util.HexFormat;

/**
 * Midtrans webhook signature verification (backend/app/services/payments.py):
 * SHA-512 of {@code order_id + status_code + gross_amount + server_key}.
 */
public final class MidtransSignature {
    private MidtransSignature() {}

    public static String signatureKey(String orderId, String statusCode, String grossAmount, String serverKey) {
        String raw = nullToEmpty(orderId) + nullToEmpty(statusCode) + nullToEmpty(grossAmount) + nullToEmpty(serverKey);
        try {
            byte[] digest = MessageDigest.getInstance("SHA-512")
                    .digest(raw.getBytes(StandardCharsets.UTF_8));
            return HexFormat.of().formatHex(digest);
        } catch (Exception ex) {
            throw new IllegalStateException("cannot compute midtrans signature", ex);
        }
    }

    public static boolean verify(String orderId, String statusCode, String grossAmount,
                                 String serverKey, String signatureKey) {
        if (signatureKey == null || signatureKey.isBlank()) {
            return false;
        }
        byte[] expected = signatureKey(orderId, statusCode, grossAmount, serverKey)
                .getBytes(StandardCharsets.UTF_8);
        byte[] actual = signatureKey.trim().toLowerCase().getBytes(StandardCharsets.UTF_8);
        return MessageDigest.isEqual(expected, actual);
    }

    private static String nullToEmpty(String raw) {
        return raw == null ? "" : raw;
    }
}
