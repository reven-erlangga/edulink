package com.edulink.finance.feature;

import static org.junit.jupiter.api.Assertions.*;

import com.edulink.finance.feature.finance.application.FinanceRepository;
import com.edulink.finance.feature.finance.domain.FinanceModels.*;
import com.edulink.finance.feature.finance.domain.MidtransSignature;
import com.edulink.finance.support.TestGatewayConfig;
import com.edulink.finance.support.TestTokens;
import com.fasterxml.jackson.databind.JsonNode;
import com.fasterxml.jackson.databind.ObjectMapper;
import java.time.LocalDate;
import java.util.LinkedHashMap;
import java.util.List;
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

@SpringBootTest(webEnvironment = SpringBootTest.WebEnvironment.RANDOM_PORT, properties = {
        "finance.store=memory",
        "finance.jwt.secret=test-finance-secret",
        "finance.jwt.issuer=edulink",
        "spring.autoconfigure.exclude=org.springframework.boot.autoconfigure.jdbc.DataSourceAutoConfiguration,"
                + "org.springframework.boot.autoconfigure.jdbc.DataSourceTransactionManagerAutoConfiguration,"
                + "org.springframework.boot.autoconfigure.jdbc.JdbcTemplateAutoConfiguration,"
                + "org.springframework.boot.autoconfigure.sql.init.SqlInitializationAutoConfiguration"
})
@Import(TestGatewayConfig.class)
class FinanceFeatureTest {
    @Autowired TestRestTemplate rest;
    @Autowired FinanceRepository repo;
    private final ObjectMapper mapper = new ObjectMapper();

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

    private static String org() { return UUID.randomUUID().toString(); }

    private Map<String, Object> map(Object... kv) {
        Map<String, Object> out = new LinkedHashMap<>();
        for (int i = 0; i < kv.length; i += 2) out.put((String) kv[i], kv[i + 1]);
        return out;
    }

    private String createBillType(String org, String token, String code) {
        Resp res = call(HttpMethod.POST, "/api/v1/finance/bill-types", token, map(
                "school_id", TestTokens.SCHOOL, "code", code, "name", "SPP " + code,
                "default_amount", 100000, "frequency", "monthly"));
        assertEquals(HttpStatus.CREATED, res.status(), res.raw());
        return res.body().path("id").asText();
    }

    private void seedStudent(String org, String studentId, String nis, String name, String userId,
                             LocalDate enrolledAt, String guardianUserId) {
        repo.upsertStudentRef(new StudentRef(studentId, org, TestTokens.SCHOOL, nis, name, userId));
        repo.upsertEnrollmentRef(new EnrollmentRef(UUID.randomUUID().toString(), org, TestTokens.SCHOOL,
                studentId, "active", enrolledAt));
        if (guardianUserId != null) {
            repo.upsertGuardianRef(org, studentId, guardianUserId);
        }
    }

    @Test
    void healthIsPublicAndAuthErrorsAreJson() {
        Resp health = call(HttpMethod.GET, "/healthz", null, null);
        assertEquals(HttpStatus.OK, health.status());
        assertEquals("ok", health.body().path("status").asText());

        Resp missing = call(HttpMethod.GET, "/api/v1/finance/bill-types", null, null);
        assertEquals(HttpStatus.UNAUTHORIZED, missing.status());
        assertEquals("UNAUTHORIZED", missing.body().path("error").path("code").asText());

        Resp invalid = call(HttpMethod.GET, "/api/v1/finance/bill-types", "not-a-token", null);
        assertEquals(HttpStatus.UNAUTHORIZED, invalid.status());
        assertEquals("UNAUTHORIZED", invalid.body().path("error").path("code").asText());
    }

    @Test
    void billingBulkPreviewGeneratePaymentsMyBillsAndVoid() {
        String org = org();
        seedStudent(org, TestTokens.STUDENT_ID, "NIS1", "Budi", TestTokens.STUDENT_USER, LocalDate.of(2027, 2, 15), TestTokens.PARENT_USER);
        seedStudent(org, TestTokens.OTHER_STUDENT_ID, "NIS2", "Ani", null, LocalDate.of(2027, 2, 1), null);
        String owner = TestTokens.owner(org);
        String finance = TestTokens.finance(org);
        String student = TestTokens.student(org);
        String parent = TestTokens.parent(org);

        // Create bill type + permission/conflict checks.
        Resp denied = call(HttpMethod.POST, "/api/v1/finance/bill-types", student, map(
                "school_id", TestTokens.SCHOOL, "code", "SPP", "name", "SPP", "default_amount", 100000));
        assertEquals(HttpStatus.FORBIDDEN, denied.status());
        assertEquals("PERMISSION_DENIED", denied.body().path("error").path("code").asText());
        String btId = createBillType(org, owner, "SPP");
        Resp conflict = call(HttpMethod.POST, "/api/v1/finance/bill-types", owner, map(
                "school_id", TestTokens.SCHOOL, "code", "SPP", "name", "SPP", "default_amount", 100000));
        assertEquals(HttpStatus.CONFLICT, conflict.status());
        assertEquals("CONFLICT", conflict.body().path("error").path("code").asText());

        // Preview: one mid-month prorated student (50k) and one full (100k).
        Map<String, Object> bulk = map("school_id", TestTokens.SCHOOL, "bill_type_id", btId,
                "title", "SPP Feb", "due_date", "2027-02-01", "period_month", "2027-02");
        Resp preview = call(HttpMethod.POST, "/api/v1/finance/bills/bulk/preview", finance, bulk);
        assertEquals(HttpStatus.OK, preview.status(), preview.raw());
        assertEquals(2, preview.body().path("total_students").asInt());
        assertEquals(2, preview.body().path("to_create").asInt());
        assertEquals(0, preview.body().path("skipped_existing").asInt());
        assertEquals(1, preview.body().path("prorated_count").asInt());
        assertEquals(2, preview.body().path("sample").size());

        // Generate idempotently.
        Map<String, Object> gen = new LinkedHashMap<>(bulk);
        gen.put("idempotency_key", "feb-run");
        Resp generated = call(HttpMethod.POST, "/api/v1/finance/bills/bulk/generate", finance, gen);
        assertEquals(HttpStatus.OK, generated.status(), generated.raw());
        assertEquals(2, generated.body().path("created").asInt());
        assertEquals(0, generated.body().path("skipped").asInt());
        assertFalse(generated.body().path("duplicate").asBoolean());
        Resp duplicate = call(HttpMethod.POST, "/api/v1/finance/bills/bulk/generate", finance, gen);
        assertEquals(HttpStatus.OK, duplicate.status());
        assertTrue(duplicate.body().path("duplicate").asBoolean());
        Map<String, Object> gen2 = new LinkedHashMap<>(bulk);
        gen2.put("idempotency_key", "feb-run-2");
        Resp secondRun = call(HttpMethod.POST, "/api/v1/finance/bills/bulk/generate", finance, gen2);
        assertEquals(0, secondRun.body().path("created").asInt());
        assertEquals(2, secondRun.body().path("skipped").asInt());

        Resp billsResp = call(HttpMethod.GET, "/api/v1/finance/bills", owner, null);
        assertEquals(HttpStatus.OK, billsResp.status());
        assertEquals(2, billsResp.body().size());
        String midBillId = null, fullBillId = null;
        for (JsonNode b : billsResp.body()) {
            if (b.path("student_id").asText().equals(TestTokens.STUDENT_ID)) {
                midBillId = b.path("id").asText();
                assertEquals(50000, b.path("amount").asInt());
                assertEquals("unpaid", b.path("status").asText());
            } else {
                fullBillId = b.path("id").asText();
                assertEquals(100000, b.path("amount").asInt());
            }
        }
        assertNotNull(midBillId);
        assertNotNull(fullBillId);

        // Summary before payments.
        Resp summary = call(HttpMethod.GET, "/api/v1/finance/summary", owner, null);
        assertEquals(150000, summary.body().path("total_billed").asInt());
        assertEquals(150000, summary.body().path("total_outstanding").asInt());
        assertEquals(2, summary.body().path("unpaid_count").asInt());

        // my-bills role/scope behavior.
        Resp studentMine = call(HttpMethod.GET, "/api/v1/finance/my-bills", student, null);
        assertEquals(HttpStatus.OK, studentMine.status(), studentMine.raw());
        assertEquals(1, studentMine.body().size());
        assertEquals(midBillId, studentMine.body().get(0).path("id").asText());
        Resp parentMine = call(HttpMethod.GET, "/api/v1/finance/my-bills", parent, null);
        assertEquals(1, parentMine.body().size());
        Resp parentOther = call(HttpMethod.GET, "/api/v1/finance/my-bills?student_id=" + TestTokens.OTHER_STUDENT_ID, parent, null);
        assertEquals(HttpStatus.FORBIDDEN, parentOther.status());
        Resp studentOther = call(HttpMethod.GET, "/api/v1/finance/my-bills?student_id=" + TestTokens.OTHER_STUDENT_ID, student, null);
        assertEquals(HttpStatus.FORBIDDEN, studentOther.status());
        Resp parentChild = call(HttpMethod.GET, "/api/v1/finance/my-bills?student_id=" + TestTokens.STUDENT_ID, parent, null);
        assertEquals(HttpStatus.OK, parentChild.status());

        // payments read permission.
        Resp paymentsDenied = call(HttpMethod.GET, "/api/v1/finance/payments", student, null);
        assertEquals(HttpStatus.FORBIDDEN, paymentsDenied.status());

        // Record + verify overpayment across bills.
        Resp pay1 = call(HttpMethod.POST, "/api/v1/finance/bills/" + midBillId + "/payments", finance,
                map("amount", 70000, "method", "transfer", "reference_no", "TRX-1"));
        assertEquals(HttpStatus.CREATED, pay1.status(), pay1.raw());
        String pay1Id = pay1.body().path("id").asText();
        assertEquals("pending", pay1.body().path("status").asText());
        Resp verify1 = call(HttpMethod.POST, "/api/v1/finance/payments/" + pay1Id + "/verify", finance,
                map("approve", true));
        assertEquals(HttpStatus.OK, verify1.status(), verify1.raw());
        assertEquals("verified", verify1.body().path("status").asText());
        // 70k paid on a 50k bill for student 1; the 20k excess is unallocated
        // because the other bill belongs to a different student.
        assertEquals(20000, verify1.body().path("unallocated_credit").asInt());
        assertTrue(verify1.body().path("notes").asText().contains("unallocated credit: 20000"));

        Resp billsAfter1 = call(HttpMethod.GET, "/api/v1/finance/bills", owner, null);
        for (JsonNode b : billsAfter1.body()) {
            if (b.path("id").asText().equals(midBillId)) {
                assertEquals("paid", b.path("status").asText());
                assertEquals(50000, b.path("paid_amount").asInt());
            } else {
                assertEquals("unpaid", b.path("status").asText());
                assertEquals(0, b.path("paid_amount").asInt());
            }
        }
        // Second payment closes the other student's full 100k bill.
        Resp pay2 = call(HttpMethod.POST, "/api/v1/finance/bills/" + fullBillId + "/payments", finance,
                map("amount", 100000, "method", "cash"));
        String pay2Id = pay2.body().path("id").asText();
        Resp verify2 = call(HttpMethod.POST, "/api/v1/finance/payments/" + pay2Id + "/verify", finance, map("approve", true));
        assertEquals("verified", verify2.body().path("status").asText());
        Resp summaryPaid = call(HttpMethod.GET, "/api/v1/finance/summary", owner, null);
        assertEquals(150000, summaryPaid.body().path("total_paid").asInt());
        assertEquals(0, summaryPaid.body().path("total_outstanding").asInt());
        assertEquals(2, summaryPaid.body().path("paid_count").asInt());

        // March bills + huge overpayment => auto-apply oldest and report leftover credit.
        Map<String, Object> march = map("school_id", TestTokens.SCHOOL, "bill_type_id", btId,
                "title", "SPP Mar", "due_date", "2027-03-01", "period_month", "2027-03");
        Resp marchGen = call(HttpMethod.POST, "/api/v1/finance/bills/bulk/generate", finance, march);
        assertEquals(2, marchGen.body().path("created").asInt());
        Resp marchBills = call(HttpMethod.GET, "/api/v1/finance/bills?status=unpaid", owner, null);
        assertEquals(2, marchBills.body().size());
        String marchFirst = marchBills.body().get(0).path("id").asText();
        Resp huge = call(HttpMethod.POST, "/api/v1/finance/bills/" + marchFirst + "/payments", finance,
                map("amount", 220000, "method", "transfer"));
        String hugeId = huge.body().path("id").asText();
        Resp hugeVerify = call(HttpMethod.POST, "/api/v1/finance/payments/" + hugeId + "/verify", finance, map("approve", true));
        assertEquals(HttpStatus.OK, hugeVerify.status(), hugeVerify.raw());
        assertEquals(120000, hugeVerify.body().path("unallocated_credit").asInt());
        assertTrue(hugeVerify.body().path("notes").asText().contains("unallocated credit: 120000"));

        // Rejection flow requires a reason and sets status rejected.
        Resp aprilGen = call(HttpMethod.POST, "/api/v1/finance/bills/bulk/generate", finance, map(
                "school_id", TestTokens.SCHOOL, "bill_type_id", btId, "title", "SPP Apr",
                "due_date", "2027-04-01", "period_month", "2027-04"));
        assertEquals(2, aprilGen.body().path("created").asInt());
        Resp aprilBills = call(HttpMethod.GET, "/api/v1/finance/bills?status=unpaid", owner, null);
        String aprilBill = aprilBills.body().get(0).path("id").asText();
        Resp aprilPay = call(HttpMethod.POST, "/api/v1/finance/bills/" + aprilBill + "/payments", finance,
                map("amount", 10000, "method", "cash"));
        String aprilPayId = aprilPay.body().path("id").asText();
        Resp rejectNoReason = call(HttpMethod.POST, "/api/v1/finance/payments/" + aprilPayId + "/verify", finance,
                map("approve", false));
        assertEquals(HttpStatus.BAD_REQUEST, rejectNoReason.status());
        Resp rejected = call(HttpMethod.POST, "/api/v1/finance/payments/" + aprilPayId + "/verify", finance,
                map("approve", false, "reason", "bukti tidak jelas"));
        assertEquals("rejected", rejected.body().path("status").asText());

        // Void rules: bill with payments cannot be voided; unpaid bill can.
        Resp voidPaid = call(HttpMethod.POST, "/api/v1/finance/bills/" + marchFirst + "/void", owner,
                map("reason", "salah input"));
        // marchFirst was fully paid by huge payment; cannot void.
        assertEquals(HttpStatus.PRECONDITION_FAILED, voidPaid.status());
        Resp voidUnpaid = call(HttpMethod.POST, "/api/v1/finance/bills/" + aprilBill + "/void", owner,
                map("reason", "salah input"));
        assertEquals(HttpStatus.OK, voidUnpaid.status(), voidUnpaid.raw());
        Resp voidDenied = call(HttpMethod.POST, "/api/v1/finance/bills/" + marchFirst + "/void", finance,
                map("reason", "x"));
        assertEquals(HttpStatus.FORBIDDEN, voidDenied.status());
    }

    @Test
    void midtransWebhookVerifiesSignatureSettlesBillAndIsIdempotent() {
        String org = org();
        seedStudent(org, TestTokens.STUDENT_ID, "NIS1", "Budi", TestTokens.STUDENT_USER,
                LocalDate.of(2027, 2, 1), TestTokens.PARENT_USER);
        String owner = TestTokens.owner(org);
        String finance = TestTokens.finance(org);
        String btId = createBillType(org, owner, "SPP");
        call(HttpMethod.POST, "/api/v1/finance/bills/bulk/generate", owner, map(
                "school_id", TestTokens.SCHOOL, "bill_type_id", btId, "title", "SPP Feb",
                "due_date", "2027-02-01", "period_month", "2027-02"));
        String billId = call(HttpMethod.GET, "/api/v1/finance/bills", owner, null)
                .body().get(0).path("id").asText();

        Resp saved = call(HttpMethod.PUT, "/api/v1/finance/gateway/settings", owner, map(
                "environment", "sandbox", "client_key", "ck", "server_key", "webhook-secret-key",
                "merchant_id", "M-1", "is_active", true));
        assertEquals(HttpStatus.OK, saved.status(), saved.raw());
        Resp link = call(HttpMethod.POST, "/api/v1/finance/bills/" + billId + "/payment-link", owner, null);
        assertEquals(HttpStatus.OK, link.status(), link.raw());
        String orderId = link.body().path("order_id").asText();
        String gross = "100000";

        // Missing fields -> 400; unknown order -> 404; bad signature -> 403.
        Resp missing = call(HttpMethod.POST, "/webhooks/midtrans/demo", null, map("order_id", orderId));
        assertEquals(HttpStatus.BAD_REQUEST, missing.status(), missing.raw());
        assertEquals("BAD_REQUEST", missing.body().path("error").path("code").asText());
        Resp unknown = call(HttpMethod.POST, "/webhooks/midtrans/demo", null, map(
                "order_id", "EDU-UNKNOWN", "status_code", "200", "gross_amount", gross,
                "transaction_status", "settlement",
                "signature_key", MidtransSignature.signatureKey("EDU-UNKNOWN", "200", gross, "webhook-secret-key")));
        assertEquals(HttpStatus.NOT_FOUND, unknown.status(), unknown.raw());
        Resp badSig = call(HttpMethod.POST, "/webhooks/midtrans/demo", null, map(
                "order_id", orderId, "status_code", "200", "gross_amount", gross,
                "transaction_status", "settlement", "signature_key", "deadbeef"));
        assertEquals(HttpStatus.FORBIDDEN, badSig.status(), badSig.raw());
        assertEquals("PERMISSION_DENIED", badSig.body().path("error").path("code").asText());

        // Amount mismatch (valid signature for a smaller amount) -> 400.
        Resp mismatch = call(HttpMethod.POST, "/webhooks/midtrans/demo", null, map(
                "order_id", orderId, "status_code", "200", "gross_amount", "90000",
                "transaction_status", "settlement",
                "signature_key", MidtransSignature.signatureKey(orderId, "200", "90000", "webhook-secret-key")));
        assertEquals(HttpStatus.BAD_REQUEST, mismatch.status(), mismatch.raw());

        // Pending notification records no payment and keeps bill unpaid.
        Resp pending = call(HttpMethod.POST, "/webhooks/midtrans/demo", null, map(
                "order_id", orderId, "status_code", "201", "gross_amount", gross,
                "transaction_status", "pending",
                "signature_key", MidtransSignature.signatureKey(orderId, "201", gross, "webhook-secret-key")));
        assertEquals(HttpStatus.OK, pending.status(), pending.raw());
        assertEquals("ok", pending.body().path("status").asText());
        assertTrue(pending.body().path("duplicate").isMissingNode());
        assertEquals(0, call(HttpMethod.GET, "/api/v1/finance/payments?student_bill_id=" + billId, finance, null)
                .body().size());

        // Settlement settles bill and inserts verified Midtrans payment.
        String settlementSig = MidtransSignature.signatureKey(orderId, "200", gross, "webhook-secret-key");
        Resp settled = call(HttpMethod.POST, "/webhooks/midtrans/demo", null, map(
                "order_id", orderId, "status_code", "200", "gross_amount", gross,
                "transaction_status", "settlement", "signature_key", settlementSig));
        assertEquals(HttpStatus.OK, settled.status(), settled.raw());
        assertEquals("ok", settled.body().path("status").asText());
        Resp payments = call(HttpMethod.GET, "/api/v1/finance/payments?student_bill_id=" + billId, finance, null);
        assertEquals(1, payments.body().size());
        assertEquals("verified", payments.body().get(0).path("status").asText());
        assertEquals("midtrans", payments.body().get(0).path("method").asText());
        assertEquals(orderId, payments.body().get(0).path("reference_no").asText());
        Resp bills = call(HttpMethod.GET, "/api/v1/finance/bills?status=paid", owner, null);
        assertEquals(1, bills.body().size());
        assertEquals(100000, bills.body().get(0).path("paid_amount").asInt());

        // Duplicate settlement is idempotent (no second payment).
        Resp duplicate = call(HttpMethod.POST, "/webhooks/midtrans/demo", null, map(
                "order_id", orderId, "status_code", "200", "gross_amount", gross,
                "transaction_status", "settlement", "signature_key", settlementSig));
        assertEquals(HttpStatus.OK, duplicate.status(), duplicate.raw());
        assertEquals("ok", duplicate.body().path("status").asText());
        assertTrue(duplicate.body().path("duplicate").asBoolean());
        assertEquals(1, call(HttpMethod.GET, "/api/v1/finance/payments?student_bill_id=" + billId, finance, null)
                .body().size());
    }

    @Test
    void gatewaySettingsIgnoreSpoofedTenantHostHeaderByDefault() throws Exception {
        // Default context: finance.tenant-host-header-enabled=false, so a
        // spoofed X-Tenant-Host must never leak into the webhook path.
        String owner = TestTokens.owner(org());
        HttpHeaders headers = new HttpHeaders();
        headers.setBearerAuth(owner);
        headers.set("X-Tenant-Host", "eviltenant");
        ResponseEntity<String> res = rest.exchange("/api/v1/finance/gateway/settings",
                HttpMethod.GET, new HttpEntity<>(headers), String.class);
        assertEquals(HttpStatus.OK, res.getStatusCode(), res.getBody());
        JsonNode body = mapper.readTree(res.getBody());
        assertFalse(body.path("webhook_path").asText().contains("eviltenant"), body.path("webhook_path").asText());
    }

    @Test
    void paymentGatewaySettingsConnectionAndLink() {
        String org = org();
        seedStudent(org, TestTokens.STUDENT_ID, "NIS1", "Budi", TestTokens.STUDENT_USER, LocalDate.of(2027, 2, 1), TestTokens.PARENT_USER);
        String owner = TestTokens.owner(org);
        String finance = TestTokens.finance(org);
        String student = TestTokens.student(org);
        String btId = createBillType(org, owner, "SPP");
        call(HttpMethod.POST, "/api/v1/finance/bills/bulk/generate", owner, map(
                "school_id", TestTokens.SCHOOL, "bill_type_id", btId, "title", "SPP Feb",
                "due_date", "2027-02-01", "period_month", "2027-02"));
        Resp bills = call(HttpMethod.GET, "/api/v1/finance/bills", owner, null);
        String billId = bills.body().get(0).path("id").asText();

        // Before credentials: settings returns defaults, link fails precondition, test returns false.
        Resp settings0 = call(HttpMethod.GET, "/api/v1/finance/gateway/settings", owner, null);
        assertEquals(HttpStatus.OK, settings0.status(), settings0.raw());
        assertEquals("midtrans", settings0.body().path("provider").asText());
        assertFalse(settings0.body().path("has_server_key").asBoolean());
        assertEquals("midtrans", settings0.body().path("provider").asText());
        assertTrue(settings0.body().path("webhook_path").asText().startsWith("/webhooks/midtrans/"));
        Resp linkNoCreds = call(HttpMethod.POST, "/api/v1/finance/bills/" + billId + "/payment-link", owner, null);
        assertEquals(HttpStatus.PRECONDITION_FAILED, linkNoCreds.status());
        Resp test0 = call(HttpMethod.POST, "/api/v1/finance/gateway/test", owner, null);
        assertEquals(HttpStatus.OK, test0.status());
        assertFalse(test0.body().path("ok").asBoolean());

        // Only org admin can manage settings.
        Resp denied = call(HttpMethod.GET, "/api/v1/finance/gateway/settings", finance, null);
        assertEquals(HttpStatus.FORBIDDEN, denied.status());

        // Validation: bad environment, bad server key, missing client key.
        assertEquals(HttpStatus.BAD_REQUEST, call(HttpMethod.PUT, "/api/v1/finance/gateway/settings", owner,
                map("environment", "prod", "client_key", "ck", "server_key", "sk")).status());
        assertEquals(HttpStatus.BAD_REQUEST, call(HttpMethod.PUT, "/api/v1/finance/gateway/settings", owner,
                map("environment", "sandbox", "client_key", "ck", "server_key", "bad-key")).status());
        assertEquals(HttpStatus.BAD_REQUEST, call(HttpMethod.PUT, "/api/v1/finance/gateway/settings", owner,
                map("environment", "sandbox", "client_key", " ", "server_key", "sk")).status());

        // Save valid credentials, test connection, create payment link.
        Resp saved = call(HttpMethod.PUT, "/api/v1/finance/gateway/settings", owner,
                map("environment", "sandbox", "client_key", "client-key-123", "server_key", "server-key-123",
                        "merchant_id", "M-1", "is_active", true));
        assertEquals(HttpStatus.OK, saved.status(), saved.raw());
        assertTrue(saved.body().path("has_server_key").asBoolean());
        assertEquals("••••••••", saved.body().path("server_key_masked").asText());
        assertEquals("client-key-123", saved.body().path("client_key").asText());
        assertEquals("", saved.body().path("last_error").isNull() ? "" : saved.body().path("last_error").asText());

        Resp testOk = call(HttpMethod.POST, "/api/v1/finance/gateway/test", owner, null);
        assertEquals(HttpStatus.OK, testOk.status());
        assertTrue(testOk.body().path("ok").asBoolean());

        Resp link = call(HttpMethod.POST, "/api/v1/finance/bills/" + billId + "/payment-link", student, null);
        assertEquals(HttpStatus.OK, link.status(), link.raw());
        assertTrue(link.body().path("order_id").asText().startsWith("EDU-"));
        assertTrue(link.body().path("snap_token").asText().startsWith("snap-"));
        assertTrue(link.body().path("redirect_url").asText().startsWith("https://snap.test/"));
        assertEquals(100000, link.body().path("gross_amount").asInt());
        assertEquals("pending", link.body().path("status").asText());
    }
}
