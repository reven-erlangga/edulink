package com.edulink.finance.feature.finance.api;

import com.edulink.finance.feature.finance.application.PaymentGatewayService;
import com.edulink.finance.feature.finance.domain.FinanceModels.*;
import com.edulink.finance.shared.AuthUser;
import jakarta.servlet.http.HttpServletRequest;
import jakarta.validation.Valid;
import jakarta.validation.constraints.NotBlank;
import java.util.Arrays;
import java.util.Set;
import org.springframework.beans.factory.annotation.Value;
import org.springframework.core.env.Environment;
import org.springframework.web.bind.annotation.*;

@RestController
@RequestMapping("/api/v1/finance/gateway")
public class GatewayController {
    private final PaymentGatewayService service;
    private final Environment environment;
    private final boolean tenantHostHeaderEnabled;

    public GatewayController(PaymentGatewayService service, Environment environment,
            @Value("${finance.tenant-host-header-enabled:false}") boolean tenantHostHeaderEnabled) {
        this.service = service;
        this.environment = environment;
        this.tenantHostHeaderEnabled = tenantHostHeaderEnabled;
    }

    private AuthUser auth(HttpServletRequest request) {
        return (AuthUser) request.getAttribute(AuthUser.ATTR);
    }

    private String subdomain(HttpServletRequest request) {
        boolean productionProfile = Arrays.stream(environment.getActiveProfiles())
                .anyMatch(p -> p.equalsIgnoreCase("prod") || p.equalsIgnoreCase("production"));
        return resolveTenantSlug(request.getHeader("Host"), request.getHeader("X-Tenant-Host"),
                tenantHostHeaderEnabled, productionProfile);
    }

    /**
     * Resolve the tenant slug for gateway settings. The server-validated Host
     * header wins (surface hosts guru./belajar. map to the next label). The
     * custom X-Tenant-Host header is honored ONLY when explicitly enabled
     * (dev/test deployments) and never under a prod/production profile —
     * in production it is ignored entirely so it cannot spoof a tenant.
     * Unknown/root hosts resolve to null (no literal fallback tenant).
     */
    public static String resolveTenantSlug(String host, String tenantHostHeader, boolean headerAllowed,
            boolean productionProfile) {
        String candidate = host;
        if (headerAllowed && !productionProfile && tenantHostHeader != null && !tenantHostHeader.isBlank()) {
            candidate = tenantHostHeader;
        }
        return slugFromHost(candidate);
    }

    private static final Set<String> RESERVED_LABELS = Set.of("www", "admin", "login", "auth");

    public static String slugFromHost(String raw) {
        if (raw == null || raw.isBlank()) {
            return null;
        }
        String h = raw.trim().toLowerCase();
        if (h.startsWith("[") && h.indexOf(']') > 0) {
            h = h.substring(1, h.indexOf(']'));
        } else {
            h = h.split(":")[0];
        }
        if (h.endsWith(".")) {
            h = h.substring(0, h.length() - 1);
        }
        if (h.equals("localhost") || h.equals("127.0.0.1") || h.equals("::1")) {
            return null;
        }
        String[] parts = h.split("\\.");
        if (parts.length == 1) {
            return validSlug(parts[0]) && !RESERVED_LABELS.contains(parts[0]) ? parts[0] : null;
        }
        String first = parts[0];
        if (first.equals("guru") || first.equals("belajar")) {
            // guru.<tenant>.localhost (3 labels) or guru.<tenant>.<domain> (4+);
            // guru.<domain> carries no tenant label.
            boolean hasTenantLabel = parts.length >= 4
                    || (parts.length == 3 && h.endsWith(".localhost"));
            if (hasTenantLabel && validSlug(parts[1]) && !RESERVED_LABELS.contains(parts[1])) {
                return parts[1];
            }
            return null;
        }
        if (RESERVED_LABELS.contains(first)) {
            return null;
        }
        if (h.endsWith(".localhost")) {
            return validSlug(first) ? first : null;
        }
        return parts.length >= 3 && validSlug(first) ? first : null;
    }

    private static boolean validSlug(String slug) {
        return slug != null && slug.matches("[a-z0-9][a-z0-9-]{0,62}");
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
