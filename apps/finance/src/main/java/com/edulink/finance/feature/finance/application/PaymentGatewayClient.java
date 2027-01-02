package com.edulink.finance.feature.finance.application;

import java.util.Map;

public interface PaymentGatewayClient {
    record ValidationResult(boolean ok, String message) {}

    ValidationResult validateServerKey(String serverKey, boolean production);

    Map<String, String> createSnapTransaction(
            String serverKey, boolean production, String orderId, int grossAmount,
            String customerName, String itemTitle, String finishUrl);
}
