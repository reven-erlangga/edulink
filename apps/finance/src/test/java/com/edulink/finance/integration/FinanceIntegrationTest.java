package com.edulink.finance.integration;

import static org.junit.jupiter.api.Assertions.*;

import com.edulink.finance.feature.finance.domain.MidtransSignature;
import com.edulink.finance.support.TestGatewayConfig;
import com.edulink.finance.support.TestTokens;
import com.fasterxml.jackson.databind.JsonNode;
import com.fasterxml.jackson.databind.ObjectMapper;
import java.time.LocalDate;
import java.util.LinkedHashMap;
import java.util.Map;
import java.util.UUID;
import org.junit.jupiter.api.BeforeEach;
import org.junit.jupiter.api.Test;
import org.junit.jupiter.api.condition.EnabledIfEnvironmentVariable;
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
import org.springframework.jdbc.core.JdbcTemplate;

@EnabledIfEnvironmentVariable(named = "FINANCE_E2E_DB_URL", matches = ".+")
@SpringBootTest(webEnvironment = SpringBootTest.WebEnvironment.RANDOM_PORT, properties = {
        "finance.store=jdbc",
        "finance.jwt.secret=test-finance-secret",
        "finance.jwt.issuer=edulink",
        "spring.datasource.url=${FINANCE_E2E_DB_URL}",
        "spring.datasource.username=${FINANCE_E2E_DB_USER:finance}",
        "spring.datasource.password=${FINANCE_E2E_DB_PASSWORD:finance}",
        "spring.datasource.driver-class-name=org.postgresql.Driver",
        "spring.sql.init.mode=always"
})
@Import(TestGatewayConfig.class)
class FinanceIntegrationTest {
    @Autowired TestRestTemplate rest;
    @Autowired JdbcTemplate jdbc;
    private final ObjectMapper mapper = new ObjectMapper();

    @BeforeEach
    void clean() {
        jdbc.execute("TRUNCATE bills, bill_types, payments, bulk_runs, gateway_credentials, gateway_transactions, "
                + "student_refs, enrollment_refs, guardian_refs CASCADE");
    }

    private record Resp(HttpStatus status, JsonNode body, String raw) {}

    private Resp call(HttpMethod method, String path, String token, Object body) {
        HttpHeaders headers = new HttpHeaders();
        if (token != null) headers.setBearerAuth(token);
        if (body != null) headers.setContentType(MediaType.APPLICATION_JSON);
        ResponseEntity<String> res = rest.exchange(path, method, new HttpEntity<>(body, headers), String.class);
        try {
            JsonNode node = res.getBody() == null || res.getBody().isBlank()
                    ? mapper.nullNode() : mapper.readTree(res.getBody());
            return new Resp(HttpStatus.valueOf(res.getStatusCode().value()), node, res.getBody());
        } catch (Exception ex) {
            throw new RuntimeException(ex);
        }
    }

    private Map<String, Object> map(Object... kv) {
        Map<String, Object> out = new LinkedHashMap<>();
        for (int i = 0; i < kv.length; i += 2) out.put((String) kv[i], kv[i + 1]);
        return out;
    }

    private void seedRefs(String org) {
        String school = TestTokens.SCHOOL;
        jdbc.update("INSERT INTO student_refs (id, org_id, school_id, nis, full_name, user_id) VALUES (?::uuid,?::uuid,?::uuid,?,?,?::uuid)",
                TestTokens.STUDENT_ID, org, school, "NIS1", "Budi", TestTokens.STUDENT_USER);
        jdbc.update("INSERT INTO student_refs (id, org_id, school_id, nis, full_name, user_id) VALUES (?::uuid,?::uuid,?::uuid,?,?,NULL)",
                TestTokens.OTHER_STUDENT_ID, org, school, "NIS2", "Ani");
        jdbc.update("INSERT INTO enrollment_refs (id, org_id, school_id, student_id, status, enrolled_at) VALUES (gen_random_uuid(),?::uuid,?::uuid,?::uuid,'active',?)",
                org, school, TestTokens.STUDENT_ID, LocalDate.of(2027, 2, 15));
        jdbc.update("INSERT INTO enrollment_refs (id, org_id, school_id, student_id, status, enrolled_at) VALUES (gen_random_uuid(),?::uuid,?::uuid,?::uuid,'active',?)",
                org, school, TestTokens.OTHER_STUDENT_ID, LocalDate.of(2027, 2, 1));
        jdbc.update("INSERT INTO guardian_refs (id, org_id, student_id, user_id) VALUES (gen_random_uuid(),?::uuid,?::uuid,?::uuid)",
                org, TestTokens.STUDENT_ID, TestTokens.PARENT_USER);
    }

    @Test
    void fullFinanceFlowThroughRealSpringAndPostgres() {
        String org = UUID.randomUUID().toString();
        seedRefs(org);
        String owner = TestTokens.owner(org);
        String finance = TestTokens.finance(org);
        String student = TestTokens.student(org);
        String parent = TestTokens.parent(org);

        Resp health = call(HttpMethod.GET, "/healthz", null, null);
        assertEquals(HttpStatus.OK, health.status());

        Resp created = call(HttpMethod.POST, "/api/v1/finance/bill-types", owner, map(
                "school_id", TestTokens.SCHOOL, "code", "SPP", "name", "SPP", "default_amount", 100000));
        assertEquals(HttpStatus.CREATED, created.status(), created.raw());
        String btId = created.body().path("id").asText();
        assertEquals(1, jdbc.queryForObject("SELECT count(*) FROM bill_types WHERE org_id=?::uuid", Integer.class, org));

        Map<String, Object> bulk = map("school_id", TestTokens.SCHOOL, "bill_type_id", btId,
                "title", "SPP Feb", "due_date", "2027-02-01", "period_month", "2027-02", "idempotency_key", "e2e-feb");
        Resp preview = call(HttpMethod.POST, "/api/v1/finance/bills/bulk/preview", finance, bulk);
        assertEquals(HttpStatus.OK, preview.status(), preview.raw());
        assertEquals(1, preview.body().path("prorated_count").asInt());
        Resp generated = call(HttpMethod.POST, "/api/v1/finance/bills/bulk/generate", finance, bulk);
        assertEquals(HttpStatus.OK, generated.status(), generated.raw());
        assertEquals(2, generated.body().path("created").asInt());
        assertEquals(2, jdbc.queryForObject("SELECT count(*) FROM bills WHERE org_id=?::uuid", Integer.class, org));
        assertEquals(1, jdbc.queryForObject("SELECT count(*) FROM bulk_runs WHERE org_id=?::uuid", Integer.class, org));

        Resp bills = call(HttpMethod.GET, "/api/v1/finance/bills", owner, null);
        assertEquals(2, bills.body().size());
        String billId = null;
        for (JsonNode b : bills.body()) {
            if (b.path("student_id").asText().equals(TestTokens.STUDENT_ID)) {
                billId = b.path("id").asText();
                assertEquals(50000, b.path("amount").asInt());
            }
        }
        assertNotNull(billId);

        Resp mine = call(HttpMethod.GET, "/api/v1/finance/my-bills", student, null);
        assertEquals(1, mine.body().size());
        Resp parentMine = call(HttpMethod.GET, "/api/v1/finance/my-bills", parent, null);
        assertEquals(1, parentMine.body().size());

        Resp pay = call(HttpMethod.POST, "/api/v1/finance/bills/" + billId + "/payments", finance,
                map("amount", 60000, "method", "transfer", "reference_no", "E2E-1"));
        assertEquals(HttpStatus.CREATED, pay.status(), pay.raw());
        String payId = pay.body().path("id").asText();
        Resp verified = call(HttpMethod.POST, "/api/v1/finance/payments/" + payId + "/verify", finance, map("approve", true));
        assertEquals(HttpStatus.OK, verified.status(), verified.raw());
        assertEquals("verified", verified.body().path("status").asText());
        assertEquals(10000, verified.body().path("unallocated_credit").asInt());
        assertEquals("paid", jdbc.queryForObject("SELECT status FROM bills WHERE id=?::uuid", String.class, billId));
        assertEquals(0, jdbc.queryForObject("SELECT paid_amount FROM bills WHERE student_id=?::uuid AND org_id=?::uuid",
                Integer.class, TestTokens.OTHER_STUDENT_ID, org));

        Resp summary = call(HttpMethod.GET, "/api/v1/finance/summary", owner, null);
        assertEquals(150000, summary.body().path("total_billed").asInt());
        assertEquals(50000, summary.body().path("total_paid").asInt());
        assertEquals(100000, summary.body().path("total_outstanding").asInt());

        // Gateway settings + payment link persisted to Postgres.
        Resp saved = call(HttpMethod.PUT, "/api/v1/finance/gateway/settings", owner, map(
                "environment", "sandbox", "client_key", "ck", "server_key", "sk", "is_active", true));
        assertEquals(HttpStatus.OK, saved.status(), saved.raw());
        assertEquals(1, jdbc.queryForObject("SELECT count(*) FROM gateway_credentials WHERE org_id=?::uuid", Integer.class, org));
        Resp link = call(HttpMethod.POST, "/api/v1/finance/bills/" + billId + "/payment-link", student, null);
        // billId is paid -> precondition failed.
        assertEquals(HttpStatus.PRECONDITION_FAILED, link.status());
        // Use the other student's unpaid bill via owner to create a link.
        Resp unpaidBills = call(HttpMethod.GET, "/api/v1/finance/bills?status=unpaid", owner, null);
        assertEquals(1, unpaidBills.body().size());
        String partialBillId = unpaidBills.body().get(0).path("id").asText();
        Resp linkOk = call(HttpMethod.POST, "/api/v1/finance/bills/" + partialBillId + "/payment-link", owner, null);
        assertEquals(HttpStatus.OK, linkOk.status(), linkOk.raw());
        assertEquals(1, jdbc.queryForObject("SELECT count(*) FROM gateway_transactions WHERE org_id=?::uuid", Integer.class, org));

        // Midtrans webhook verifies SHA-512 with the decrypted stored server key,
        // creates a verified payment, settles the bill and is idempotent.
        String orderId = linkOk.body().path("order_id").asText();
        String sig = MidtransSignature.signatureKey(orderId, "200", "100000", "sk");
        Map<String, Object> hook = map("order_id", orderId, "status_code", "200",
                "gross_amount", "100000", "transaction_status", "settlement", "signature_key", sig);
        Resp badHook = call(HttpMethod.POST, "/webhooks/midtrans/demo", null,
                map("order_id", orderId, "status_code", "200", "gross_amount", "100000",
                        "transaction_status", "settlement", "signature_key", "bad"));
        assertEquals(HttpStatus.FORBIDDEN, badHook.status(), badHook.raw());
        Resp settled = call(HttpMethod.POST, "/webhooks/midtrans/demo", null, hook);
        assertEquals(HttpStatus.OK, settled.status(), settled.raw());
        assertEquals("ok", settled.body().path("status").asText());
        assertEquals("paid", jdbc.queryForObject("SELECT status FROM bills WHERE id=?::uuid", String.class, partialBillId));
        assertEquals(1, jdbc.queryForObject(
                "SELECT count(*) FROM payments WHERE org_id=?::uuid AND student_bill_id=?::uuid AND method='midtrans' AND status='verified'",
                Integer.class, org, partialBillId));
        Map<String, Object> tx = jdbc.queryForMap(
                "SELECT status, provider_status, payment_id IS NOT NULL AS has_payment FROM gateway_transactions WHERE order_id=?",
                orderId);
        assertEquals("paid", tx.get("status"));
        assertEquals("settlement", tx.get("provider_status"));
        assertEquals(Boolean.TRUE, tx.get("has_payment"));

        Resp dup = call(HttpMethod.POST, "/webhooks/midtrans/demo", null, hook);
        assertEquals(HttpStatus.OK, dup.status(), dup.raw());
        assertTrue(dup.body().path("duplicate").asBoolean());
        assertEquals(1, jdbc.queryForObject(
                "SELECT count(*) FROM payments WHERE org_id=?::uuid AND student_bill_id=?::uuid AND method='midtrans'",
                Integer.class, org, partialBillId));
    }
}
