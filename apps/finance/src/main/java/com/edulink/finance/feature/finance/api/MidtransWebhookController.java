package com.edulink.finance.feature.finance.api;

import com.edulink.finance.feature.finance.application.PaymentGatewayService;
import java.util.Map;
import org.springframework.web.bind.annotation.PathVariable;
import org.springframework.web.bind.annotation.PostMapping;
import org.springframework.web.bind.annotation.RequestBody;
import org.springframework.web.bind.annotation.RequestMapping;
import org.springframework.web.bind.annotation.RestController;

/**
 * Public Midtrans notification endpoint ({@code POST /webhooks/midtrans/{subdomain}}).
 * Requests are authenticated by the Midtrans SHA-512 signature verified inside
 * the service, not by a user Bearer token.
 */
@RestController
@RequestMapping("/webhooks/midtrans")
public class MidtransWebhookController {
    private final PaymentGatewayService service;

    public MidtransWebhookController(PaymentGatewayService service) {
        this.service = service;
    }

    @PostMapping("/{subdomain}")
    public PaymentGatewayService.MidtransWebhookResult receive(
            @PathVariable String subdomain, @RequestBody Map<String, Object> body) {
        return service.handleMidtransWebhook(subdomain, body);
    }
}
