package com.edulink.finance.feature;

import static org.junit.jupiter.api.Assertions.*;

import com.edulink.finance.feature.finance.application.FinanceService;
import com.edulink.finance.feature.finance.application.FinanceRepository;
import com.edulink.finance.feature.finance.domain.FinanceModels.*;
import com.edulink.finance.feature.finance.domain.MidtransSignature;
import com.edulink.finance.support.TestGatewayConfig;
import com.edulink.finance.support.TestTokens;
import com.fasterxml.jackson.databind.JsonNode;
import com.fasterxml.jackson.databind.ObjectMapper;
import java.time.LocalDate;
import java.util.LinkedHashMap;
import java.util.Map;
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
import org.springframework.http.MediaType;
import org.springframework.http.ResponseEntity;

/**
 * Verifies the DopBase-injected global Midtrans credentials
 * (FINANCE_MIDTRANS_SERVER_KEY / CLIENT_KEY / ENVIRONMENT) work as a fallback
 * when a tenant has not configured per-org encrypted credentials.
 */
@SpringBootTest(webEnvironment = SpringBootTest.WebEnvironment.RANDOM_PORT, properties = {
        "finance.store=memory",
        "finance.jwt.secret=test-finance-secret",
        "finance.jwt.issuer=edulink",
        "finance.midtrans.server-key=global-server-key-from-dopbase",
        "finance.midtrans.client-key=global-client-key",
        "finance.midtrans.environment=sandbox",
        "spring.autoconfigure.exclude=org.springframework.boot.autoconfigure.jdbc.DataSourceAutoConfiguration,"
                + "org.springframework.boot.autoconfigure.jdbc.DataSourceTransactionManagerAutoConfiguration,"
                + "org.springframework.boot.autoconfigure.jdbc.JdbcTemplateAutoConfiguration,"
                + "org.springframework.boot.autoconfigure.sql.init.SqlInitializationAutoConfiguration"
})
@Import(TestGatewayConfig.class)
class FinanceMidtransFallbackFeatureTest {
    @Autowired TestRestTemplate rest;
    @Autowired FinanceRepository repo;
    private final ObjectMapper mapper = new ObjectMapper();

    private JsonNode call(HttpMethod method, String path, String token, Object body, HttpStatus want) {
        HttpHeaders headers = new HttpHeaders();
        if (token != null) headers.setBearerAuth(token);
        if (body != null) headers.setContentType(MediaType.APPLICATION_JSON);
        ResponseEntity<String> res = rest.exchange(path, method, new HttpEntity<>(body, headers), String.class);
        try {
            assertEquals(want, HttpStatus.valueOf(res.getStatusCode().value()), res.getBody());
            return res.getBody() == null || res.getBody().isBlank()
                    ? mapper.nullNode() : mapper.readTree(res.getBody());
        } catch (Exception ex) {
            throw new RuntimeException(ex);
        }
    }

    private Map<String, Object> map(Object... kv) {
        Map<String, Object> out = new LinkedHashMap<>();
        for (int i = 0; i < kv.length; i += 2) out.put((String) kv[i], kv[i + 1]);
        return out;
    }

    @Test
    void globalDopBaseMidtransKeyDrivesSettingsLinkAndWebhook() {
        String org = UUID.randomUUID().toString();
        repo.upsertStudentRef(new StudentRef(TestTokens.STUDENT_ID, org, TestTokens.SCHOOL, "NIS1", "Budi",
                TestTokens.STUDENT_USER));
        repo.upsertEnrollmentRef(new EnrollmentRef(UUID.randomUUID().toString(), org, TestTokens.SCHOOL,
                TestTokens.STUDENT_ID, "active", LocalDate.of(2027, 2, 1)));
        String owner = TestTokens.owner(org);

        // Settings surface the global credentials with masked key.
        JsonNode settings = call(HttpMethod.GET, "/api/v1/finance/gateway/settings", owner, null, HttpStatus.OK);
        assertEquals("midtrans", settings.path("provider").asText());
        assertTrue(settings.path("has_server_key").asBoolean());
        assertEquals("••••••••", settings.path("server_key_masked").asText());
        assertEquals("global-client-key", settings.path("client_key").asText());
        assertTrue(settings.path("is_active").asBoolean());
        JsonNode test = call(HttpMethod.POST, "/api/v1/finance/gateway/test", owner, null, HttpStatus.OK);
        assertTrue(test.path("ok").asBoolean());

        // Create bill and payment link using the global key.
        JsonNode bt = call(HttpMethod.POST, "/api/v1/finance/bill-types", owner, map(
                "school_id", TestTokens.SCHOOL, "code", "SPP", "name", "SPP",
                "default_amount", 100000, "frequency", "monthly"), HttpStatus.CREATED);
        call(HttpMethod.POST, "/api/v1/finance/bills/bulk/generate", owner, map(
                "school_id", TestTokens.SCHOOL, "bill_type_id", bt.path("id").asText(),
                "title", "SPP Feb", "due_date", "2027-02-01", "period_month", "2027-02"), HttpStatus.OK);
        JsonNode bills = call(HttpMethod.GET, "/api/v1/finance/bills", owner, null, HttpStatus.OK);
        String billId = bills.get(0).path("id").asText();
        JsonNode link = call(HttpMethod.POST, "/api/v1/finance/bills/" + billId + "/payment-link",
                owner, null, HttpStatus.OK);
        String orderId = link.path("order_id").asText();
        assertEquals(100000, link.path("gross_amount").asInt());

        // Webhook signed with the DopBase global server key settles the bill.
        String sig = MidtransSignature.signatureKey(orderId, "200", "100000.00", "global-server-key-from-dopbase");
        JsonNode webhook = call(HttpMethod.POST, "/webhooks/midtrans/demo", null, map(
                "order_id", orderId, "status_code", "200", "gross_amount", "100000.00",
                "transaction_status", "settlement", "signature_key", sig), HttpStatus.OK);
        assertEquals("ok", webhook.path("status").asText());
        JsonNode payments = call(HttpMethod.GET, "/api/v1/finance/payments?student_bill_id=" + billId,
                owner, null, HttpStatus.OK);
        assertEquals(1, payments.size());
        assertEquals("midtrans", payments.get(0).path("method").asText());
        assertEquals("verified", payments.get(0).path("status").asText());
        StudentBill bill = repo.findBill(org, billId).orElseThrow();
        assertEquals("paid", bill.status());
        assertEquals(100000, bill.paidAmount());
    }
}
