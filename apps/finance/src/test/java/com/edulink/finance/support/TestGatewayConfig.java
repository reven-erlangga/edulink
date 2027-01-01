package com.edulink.finance.support;

import com.edulink.finance.feature.finance.application.PaymentGatewayClient;
import java.util.Map;
import org.springframework.boot.test.context.TestConfiguration;
import org.springframework.context.annotation.Bean;
import org.springframework.context.annotation.Primary;

@TestConfiguration
public class TestGatewayConfig {
    @Bean
    @Primary
    public PaymentGatewayClient fakePaymentGatewayClient() {
        return new PaymentGatewayClient() {
            @Override
            public ValidationResult validateServerKey(String serverKey, boolean production) {
                if (serverKey == null || serverKey.isBlank() || serverKey.equals("bad-key")) {
                    return new ValidationResult(false, "Server key ditolak Midtrans (401)");
                }
                return new ValidationResult(true, null);
            }

            @Override
            public Map<String, String> createSnapTransaction(String serverKey, boolean production, String orderId,
                                                             int grossAmount, String customerName, String itemTitle, String finishUrl) {
                if (serverKey == null || serverKey.isBlank() || serverKey.equals("bad-key")) {
                    throw new RuntimeException("invalid server key");
                }
                return Map.of(
                        "token", "snap-" + orderId,
                        "redirect_url", "https://snap.test/" + orderId);
            }
        };
    }
}
