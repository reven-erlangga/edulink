package com.edulink.finance.integration;

import static org.junit.jupiter.api.Assertions.*;

import com.edulink.finance.feature.finance.domain.FinanceModels.*;
import com.edulink.finance.feature.finance.infrastructure.JdbcFinanceRepository;
import java.time.Instant;
import java.time.LocalDate;
import java.util.List;
import java.util.UUID;
import org.junit.jupiter.api.BeforeEach;
import org.junit.jupiter.api.Test;
import org.junit.jupiter.api.condition.EnabledIfEnvironmentVariable;
import org.springframework.core.io.ClassPathResource;
import org.springframework.jdbc.core.JdbcTemplate;
import org.springframework.jdbc.datasource.DriverManagerDataSource;
import org.springframework.jdbc.datasource.init.ResourceDatabasePopulator;

@EnabledIfEnvironmentVariable(named = "FINANCE_E2E_DB_URL", matches = ".+")
class FinanceRepositoryIntegrationTest {
    private JdbcTemplate jdbc;
    private JdbcFinanceRepository repo;
    private final String org = UUID.randomUUID().toString();
    private final String school = UUID.randomUUID().toString();

    @BeforeEach
    void setup() {
        DriverManagerDataSource ds = new DriverManagerDataSource();
        ds.setUrl(System.getenv("FINANCE_E2E_DB_URL"));
        ds.setUsername(System.getenv().getOrDefault("FINANCE_E2E_DB_USER", "finance"));
        ds.setPassword(System.getenv().getOrDefault("FINANCE_E2E_DB_PASSWORD", "finance"));
        ds.setDriverClassName("org.postgresql.Driver");
        jdbc = new JdbcTemplate(ds);
        new ResourceDatabasePopulator(new ClassPathResource("schema.sql")).execute(ds);
        jdbc.execute("TRUNCATE bills, bill_types, payments, bulk_runs, gateway_credentials, gateway_transactions, "
                + "student_refs, enrollment_refs, guardian_refs CASCADE");
        repo = new JdbcFinanceRepository(jdbc);
    }

    @Test
    void repositoryCrudAndQueriesAgainstRealPostgres() {
        repo.ping();
        Instant now = Instant.now();
        BillType bt = new BillType(UUID.randomUUID().toString(), org, school, "SPP", "SPP", 100000, "monthly", true, now);
        repo.insertBillType(bt);
        assertThrows(RuntimeException.class, () -> repo.insertBillType(
                new BillType(UUID.randomUUID().toString(), org, school, "SPP", "SPP2", 1, "monthly", true, now)));
        assertEquals(1, repo.listBillTypes(org, List.of(school)).size());
        assertEquals(bt.id(), repo.findBillType(org, bt.id()).orElseThrow().id());

        repo.upsertStudentRef(new StudentRef("44444444-4444-4444-8444-444444444441", org, school, "NIS1", "Budi", "33333333-3333-4333-8333-333333333334"));
        repo.upsertStudentRef(new StudentRef("44444444-4444-4444-8444-444444444442", org, school, "NIS2", "Ani", null));
        repo.upsertEnrollmentRef(new EnrollmentRef(UUID.randomUUID().toString(), org, school, "44444444-4444-4444-8444-444444444441", "active", LocalDate.of(2027, 2, 15)));
        repo.upsertEnrollmentRef(new EnrollmentRef(UUID.randomUUID().toString(), org, school, "44444444-4444-4444-8444-444444444442", "active", LocalDate.of(2027, 2, 1)));
        repo.upsertGuardianRef(org, "44444444-4444-4444-8444-444444444441", "33333333-3333-4333-8333-333333333335");
        assertTrue(repo.studentOwnedByUser(org, "44444444-4444-4444-8444-444444444441", "33333333-3333-4333-8333-333333333334"));
        assertTrue(repo.guardianAccess(org, "44444444-4444-4444-8444-444444444441", "33333333-3333-4333-8333-333333333335"));
        assertEquals(1, repo.guardianStudentIds(org, "33333333-3333-4333-8333-333333333335").size());
        assertTrue(repo.findStudentIdByUserId(org, "33333333-3333-4333-8333-333333333334").isPresent());
        assertEquals(2, repo.listStudentsForBulk(org, school).size());

        StudentBill b1 = new StudentBill(UUID.randomUUID().toString(), org, school, "44444444-4444-4444-8444-444444444441", bt.id(),
                "SPP Feb", 50000, 0, 0, 0, LocalDate.of(2027, 2, 1), "2027-02", "unpaid", null, now, now);
        StudentBill b2 = new StudentBill(UUID.randomUUID().toString(), org, school, "44444444-4444-4444-8444-444444444442", bt.id(),
                "SPP Feb", 100000, 0, 0, 0, LocalDate.of(2027, 2, 1), "2027-02", "unpaid", null, now, now);
        assertTrue(repo.insertBillIfAbsent(b1));
        assertTrue(repo.insertBillIfAbsent(b2));
        // Same school/type/student/period is deduped.
        StudentBill dup = new StudentBill(UUID.randomUUID().toString(), org, school, b1.studentId(), bt.id(),
                "dup", 50000, 0, 0, 0, LocalDate.of(2027, 2, 1), "2027-02", "unpaid", null, now, now);
        assertFalse(repo.insertBillIfAbsent(dup));
        assertEquals(2, repo.existingBillStudents(org, school, bt.id(), "2027-02").size());
        assertEquals(2, repo.listBills(org, List.of(school), "unpaid").size());
        assertEquals(0, repo.listBills(org, List.of(UUID.randomUUID().toString()), null).size());

        Payment p = new Payment(UUID.randomUUID().toString(), org, school, b1.id(), b1.studentId(),
                70000, "transfer", "TRX-1", "pending", null, null, now, null, now);
        repo.insertPayment(p);
        assertEquals(1, repo.listPayments(org, List.of(school), b1.id(), "pending", null).size());
        repo.updateBillPayment(org, b1.id(), 50000, "paid");
        repo.updatePaymentVerified(org, p.id(), "33333333-3333-4333-8333-333333333332", now, " [unallocated credit: 20000]");
        assertEquals("paid", repo.findBill(org, b1.id()).orElseThrow().status());
        Payment verified = repo.findPayment(org, p.id()).orElseThrow();
        assertEquals("verified", verified.status());
        assertTrue(verified.notes().contains("unallocated credit: 20000"));
        StudentBill b3 = new StudentBill(UUID.randomUUID().toString(), org, school, b1.studentId(), bt.id(),
                "SPP Mar", 100000, 0, 0, 0, LocalDate.of(2027, 3, 1), "2027-03", "unpaid", null, now, now);
        assertTrue(repo.insertBillIfAbsent(b3));
        assertEquals(1, repo.findOtherUnpaidBills(org, b1.studentId(), b1.id()).size());
        assertEquals(2, repo.listUnpaidBillsForStudents(org, List.of(b2.studentId(), b1.studentId())).size());

        BulkRun run = new BulkRun(UUID.randomUUID().toString(), org, "key-1", school, bt.id(), "SPP Feb",
                LocalDate.of(2027, 2, 1), "2027-02", 2, 2, 0, "completed", "33333333-3333-4333-8333-333333333331", now);
        repo.insertBulkRun(run);
        assertEquals(2, repo.findBulkRun(org, "key-1").orElseThrow().total());
        repo.voidBill(org, b2.id(), "void", "salah input");
        StudentBill voided = repo.findBill(org, b2.id()).orElseThrow();
        assertEquals("void", voided.status());
        assertEquals("salah input", voided.voidReason());

        FinanceSummary summary = repo.summary(org, List.of(school));
        assertEquals(150000, summary.totalBilled());
        assertEquals(50000, summary.totalPaid());
        assertEquals(1, summary.unpaidCount());
        assertEquals(1, summary.paidCount());

        String actor = "33333333-3333-4333-8333-333333333331";
        GatewayCredentials creds = new GatewayCredentials(UUID.randomUUID().toString(), org, "midtrans", "sandbox", "M1",
                "ck", "cipher", true, now, null, actor, actor, now, now);
        repo.upsertGateway(creds);
        GatewayCredentials saved = repo.findGateway(org).orElseThrow();
        assertEquals("cipher", saved.serverKeyCiphertext());
        assertTrue(saved.isActive());
        repo.upsertGateway(new GatewayCredentials(saved.id(), org, "midtrans", "production", "M2",
                "ck2", "cipher2", false, now, null, actor, actor, saved.createdAt(), now));
        assertEquals("production", repo.findGateway(org).orElseThrow().environment());

        GatewayTransaction txn = new GatewayTransaction(UUID.randomUUID().toString(), org, school, b1.id(), "midtrans",
                "production", "EDU-ORDER-1", 50000, "snap", "https://snap.test/1", "pending", now, now);
        repo.insertGatewayTransaction(txn);
        assertEquals(1, jdbc.queryForObject("SELECT count(*) FROM gateway_transactions WHERE order_id='EDU-ORDER-1'", Integer.class));
        GatewayTransaction foundTxn = repo.findGatewayTransactionByOrderId("EDU-ORDER-1").orElseThrow();
        assertEquals(txn.id(), foundTxn.id());
        assertEquals(org, foundTxn.orgId());
        assertEquals(50000, foundTxn.grossAmount());
        assertTrue(repo.findGatewayTransactionByOrderId("EDU-MISSING").isEmpty());

        Payment webhookPayment = new Payment(UUID.randomUUID().toString(), org, school, b1.id(), b1.studentId(),
                50000, "midtrans", "EDU-ORDER-1", "verified", null, now, now, "Midtrans EDU-ORDER-1", now);
        repo.insertPayment(webhookPayment);
        Payment storedWebhookPayment = repo.findPayment(org, webhookPayment.id()).orElseThrow();
        assertEquals("verified", storedWebhookPayment.status());
        assertEquals("midtrans", storedWebhookPayment.method());
        assertNull(storedWebhookPayment.verifiedBy());
        assertNotNull(storedWebhookPayment.verifiedAt());

        repo.updateGatewayTransactionStatus(org, txn.id(), "paid", "settlement", webhookPayment.id());
        assertEquals("paid", repo.findGatewayTransactionByOrderId("EDU-ORDER-1").orElseThrow().status());
        var txRow = jdbc.queryForMap(
                "SELECT status, provider_status, payment_id::text AS payment_id FROM gateway_transactions WHERE id=?::uuid",
                txn.id());
        assertEquals("paid", txRow.get("status"));
        assertEquals("settlement", txRow.get("provider_status"));
        assertEquals(webhookPayment.id(), txRow.get("payment_id"));
    }
}
