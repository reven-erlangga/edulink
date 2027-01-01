package com.edulink.finance.feature.finance.api;

import com.edulink.finance.feature.finance.application.PaymentGatewayService;
import com.edulink.finance.feature.finance.domain.FinanceModels.*;
import com.edulink.finance.shared.AuthUser;
import jakarta.servlet.http.HttpServletRequest;
import jakarta.validation.Valid;
import jakarta.validation.constraints.NotBlank;
import org.springframework.web.bind.annotation.*;

@RestController
@RequestMapping("/api/v1/finance/gateway")
public class GatewayController {
    private final PaymentGatewayService service;

    public GatewayController(PaymentGatewayService service) {
        this.service = service;
    }

    private AuthUser auth(HttpServletRequest request) {
        return (AuthUser) request.getAttribute(AuthUser.ATTR);
    }

    private String subdomain(HttpServletRequest request) {
        String host = request.getHeader("X-Tenant-Host");
        if (host == null || host.isBlank()) {
            host = request.getHeader("Host");
        }
        if (host == null || host.isBlank()) {
            return "tenant";
        }
        host = host.split(":")[0];
        int dot = host.indexOf('.');
        return dot > 0 ? host.substring(0, dot) : host;
    }

    public record SaveSettingsRequest(
            String environment, @NotBlank String clientKey, String serverKey,
            String merchantId, Boolean isActive) {}

    @GetMapping("/settings")
    public GatewaySettingsView settings(HttpServletRequest request) {
        return service.getSettings(auth(request), subdomain(request));
    }

    @PutMapping("/settings")
    public GatewaySettingsView saveSettings(HttpServletRequest request, @Valid @RequestBody SaveSettingsRequest body) {
        return service.saveSettings(auth(request), new PaymentGatewayService.SaveSettingsInput(
                body.environment(), body.clientKey(), body.serverKey(), body.merchantId(), body.isActive()), subdomain(request));
    }

    @PostMapping("/test")
    public PaymentTestResult test(HttpServletRequest request) {
        return service.testConnection(auth(request));
    }
}
