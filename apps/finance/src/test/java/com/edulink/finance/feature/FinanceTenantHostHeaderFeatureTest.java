package com.edulink.finance.feature;

import static org.junit.jupiter.api.Assertions.assertEquals;
import static org.junit.jupiter.api.Assertions.assertTrue;

import com.edulink.finance.support.TestGatewayConfig;
import com.edulink.finance.support.TestTokens;
import com.fasterxml.jackson.databind.JsonNode;
import com.fasterxml.jackson.databind.ObjectMapper;
import java.util.UUID;
import org.junit.jupiter.api.Test;
import org.springframework.beans.factory.annotation.Autowired;
import org.springframework.boot.test.context.SpringBootTest;
import org.springframework.boot.test.web.client.TestRestTemplate;
import org.springframework.context.annotation.Import;
import org.springframework.http.HttpEntity;
import org.springframework.http.HttpHeaders;
import org.springframework.http.HttpMethod;
import org.springframework.http.HttpStatus;
import org.springframework.http.ResponseEntity;

/**
 * Feature test: with finance.tenant-host-header-enabled=true (dev/test
 * deployments only), X-Tenant-Host may carry the tenant for direct calls.
 * The default (disabled, production) behavior is covered in
 * FinanceFeatureTest#gatewaySettingsIgnoreSpoofedTenantHostHeaderByDefault
 * and unit-tested in GatewayTenantHostTest.
 */
@SpringBootTest(webEnvironment = SpringBootTest.WebEnvironment.RANDOM_PORT, properties = {
        "finance.store=memory",
        "finance.jwt.secret=test-finance-secret",
        "finance.jwt.issuer=edulink",
        "finance.tenant-host-header-enabled=true",
        "spring.autoconfigure.exclude=org.springframework.boot.autoconfigure.jdbc.DataSourceAutoConfiguration,"
                + "org.springframework.boot.autoconfigure.jdbc.DataSourceTransactionManagerAutoConfiguration,"
                + "org.springframework.boot.autoconfigure.jdbc.JdbcTemplateAutoConfiguration,"
                + "org.springframework.boot.autoconfigure.sql.init.SqlInitializationAutoConfiguration"
})
@Import(TestGatewayConfig.class)
class FinanceTenantHostHeaderFeatureTest {
    @Autowired TestRestTemplate rest;
    private final ObjectMapper mapper = new ObjectMapper();

    private JsonNode settingsWithTenantHeader(String tenantHeader) throws Exception {
        String owner = TestTokens.owner(UUID.randomUUID().toString());
        HttpHeaders headers = new HttpHeaders();
        headers.setBearerAuth(owner);
        if (tenantHeader != null) {
            headers.set("X-Tenant-Host", tenantHeader);
        }
        ResponseEntity<String> res = rest.exchange("/api/v1/finance/gateway/settings",
                HttpMethod.GET, new HttpEntity<>(headers), String.class);
        assertEquals(HttpStatus.OK, res.getStatusCode(), res.getBody());
        return mapper.readTree(res.getBody());
    }

    @Test
    void tenantHostHeaderEnabledHonorsBareSlugInDev() throws Exception {
        JsonNode body = settingsWithTenantHeader("demo");
        assertTrue(body.path("webhook_path").asText().endsWith("/webhooks/midtrans/demo"),
                body.path("webhook_path").asText());
    }

    @Test
    void tenantHostHeaderEnabledWithoutHeaderFallsBackToHost() throws Exception {
        JsonNode body = settingsWithTenantHeader(null);
        String path = body.path("webhook_path").asText();
        assertTrue(path.startsWith("/webhooks/midtrans/"), path);
        assertTrue(!path.endsWith("/demo"), path);
    }
}
