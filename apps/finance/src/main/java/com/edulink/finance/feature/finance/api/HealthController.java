package com.edulink.finance.feature.finance.api;

import com.edulink.finance.feature.finance.application.FinanceService;
import java.util.Map;
import org.springframework.web.bind.annotation.GetMapping;
import org.springframework.web.bind.annotation.RestController;

@RestController
public class HealthController {
    private final FinanceService service;

    public HealthController(FinanceService service) {
        this.service = service;
    }

    @GetMapping("/healthz")
    public Map<String, String> health() {
        service.health();
        return Map.of("status", "ok");
    }
}
