package com.edulink.finance.unit;

import static org.junit.jupiter.api.Assertions.*;

import com.edulink.finance.config.FinanceProperties;
import com.edulink.finance.feature.finance.application.FinanceService;
import com.edulink.finance.feature.finance.domain.FinanceModels.*;
import com.edulink.finance.feature.finance.infrastructure.MemoryFinanceRepository;
import com.edulink.finance.shared.ApiException;
import com.edulink.finance.shared.AuthUser;
import com.edulink.finance.support.TestTokens;
import java.time.LocalDate;
import java.util.List;
import java.util.UUID;
import org.junit.jupiter.api.Test;

class FinanceServiceUnitTest {
    private final String org = UUID.randomUUID().toString();
    private final AuthUser owner = new AuthUser(TestTokens.OWNER, org, "o@test", "Owner",
            List.of("owner"), List.of(TestTokens.SCHOOL), List.of());

    private FinanceService newService(MemoryFinanceRepository repo, FinanceProperties props) {
        return new FinanceService(repo, props);
    }

    @Test
    void bulkGenerationProratesAndIsIdempotentThenPaymentsAllocateAcrossSameStudentBills() {
        FinanceProperties props = new FinanceProperties();
        props.setSecretKey("unit");
        props.getJwt().setSecret(TestTokens.SECRET);
        MemoryFinanceRepository repo = new MemoryFinanceRepository();
        FinanceService service = newService(repo, props);
        repo.upsertStudentRef(new StudentRef(TestTokens.STUDENT_ID, org, TestTokens.SCHOOL, "N1", "Budi", TestTokens.STUDENT_USER));
        repo.upsertStudentRef(new StudentRef(TestTokens.OTHER_STUDENT_ID, org, TestTokens.SCHOOL, "N2", "Ani", null));
        repo.upsertEnrollmentRef(new EnrollmentRef(UUID.randomUUID().toString(), org, TestTokens.SCHOOL,
                TestTokens.STUDENT_ID, "active", LocalDate.of(2027, 2, 15)));
        repo.upsertEnrollmentRef(new EnrollmentRef(UUID.randomUUID().toString(), org, TestTokens.SCHOOL,
                TestTokens.OTHER_STUDENT_ID, "active", LocalDate.of(2027, 2, 1)));

        BillType bt = service.createBillType(owner, new FinanceService.CreateBillTypeInput(
                TestTokens.SCHOOL, "SPP", "SPP", 100000, "monthly"));
        assertThrows(ApiException.class, () -> service.createBillType(owner,
                new FinanceService.CreateBillTypeInput(TestTokens.SCHOOL, "SPP", "SPP", 100000, "monthly")));
        BulkBillPreview preview = service.previewBulkBills(owner, new FinanceService.BulkBillInput(
                TestTokens.SCHOOL, bt.id(), "SPP Feb", "2027-02-01", "2027-02", null));
        assertEquals(2, preview.totalStudents());
        assertEquals(1, preview.proratedCount());
        assertEquals(50000, preview.sample().stream().filter(s -> s.studentNis().equals("N1")).findFirst().orElseThrow().amount());

        BulkBillResult run = service.generateBulkBills(owner, new FinanceService.BulkBillInput(
                TestTokens.SCHOOL, bt.id(), "SPP Feb", "2027-02-01", "2027-02", "k1"));
        assertEquals(2, run.created());
        assertFalse(run.duplicate());
        assertTrue(service.generateBulkBills(owner, new FinanceService.BulkBillInput(
                TestTokens.SCHOOL, bt.id(), "SPP Feb", "2027-02-01", "2027-02", "k1")).duplicate());

        // Add a second bill for the SAME student (period March) to test auto-apply.
        BulkBillResult march = service.generateBulkBills(owner, new FinanceService.BulkBillInput(
                TestTokens.SCHOOL, bt.id(), "SPP Mar", "2027-03-01", "2027-03", "k2"));
        assertEquals(2, march.created());
        List<StudentBill> budiBills = repo.listBills(org, null, null).stream()
                .filter(b -> b.studentId().equals(TestTokens.STUDENT_ID))
                .sorted((a, b) -> a.dueDate().compareTo(b.dueDate()))
                .toList();
        assertEquals(2, budiBills.size());
        assertEquals(50000, budiBills.get(0).amount());
        assertEquals(100000, budiBills.get(1).amount());

        // Pay 130k on the Feb (50k) bill: 80k excess auto-applies to March (100k) bill.
        Payment p = service.recordPayment(owner, new FinanceService.RecordPaymentInput(
                budiBills.get(0).id(), 130000, "transfer", "REF", null));
        PaymentVerification result = service.verifyPayment(owner, new FinanceService.VerifyPaymentInput(p.id(), true, null));
        assertEquals(0, result.unallocatedCredit());
        assertEquals("verified", result.payment().status());
        assertEquals("paid", repo.findBill(org, budiBills.get(0).id()).orElseThrow().status());
        StudentBill marchBill = repo.findBill(org, budiBills.get(1).id()).orElseThrow();
        assertEquals(80000, marchBill.paidAmount());
        assertEquals("partial", marchBill.status());
        assertThrows(ApiException.class, () -> service.verifyPayment(owner,
                new FinanceService.VerifyPaymentInput(p.id(), true, null)));

        // Void existing paid bill fails; unpaid new bill succeeds.
        BillType bt2 = service.createBillType(owner, new FinanceService.CreateBillTypeInput(
                TestTokens.SCHOOL, "KEG", "Kegiatan", 20000, "once"));
        service.generateBulkBills(owner, new FinanceService.BulkBillInput(
                TestTokens.SCHOOL, bt2.id(), "Kegiatan", "2027-04-01", "2027-04", "k3"));
        StudentBill unpaid = repo.listBills(org, null, "unpaid").get(0);
        service.voidBill(owner, unpaid.id(), "salah input");
        assertEquals("void", repo.findBill(org, unpaid.id()).orElseThrow().status());
        assertThrows(ApiException.class, () -> service.voidBill(owner, budiBills.get(0).id(), "x"));
    }

    @Test
    void validationsAndGatewayDefaults() {
        FinanceProperties props = new FinanceProperties();
        props.setSecretKey("unit");
        props.getJwt().setSecret(TestTokens.SECRET);
        MemoryFinanceRepository repo = new MemoryFinanceRepository();
        FinanceService service = newService(repo, props);
        AuthUser student = new AuthUser(TestTokens.STUDENT_USER, org, "s@test", "Student",
                List.of("student"), List.of(TestTokens.SCHOOL), List.of());
        assertThrows(ApiException.class, () -> service.createBillType(student, new FinanceService.CreateBillTypeInput(
                TestTokens.SCHOOL, "X", "X", 1000, "monthly")));
        assertThrows(ApiException.class, () -> service.createBillType(owner, new FinanceService.CreateBillTypeInput(
                "not-uuid", "X", "X", 1000, "monthly")));
        FinanceService.BulkBillInput invalid = new FinanceService.BulkBillInput(TestTokens.SCHOOL, UUID.randomUUID().toString(),
                "T", "bad-date", "2027-02", null);
        assertThrows(ApiException.class, () -> service.previewBulkBills(owner, invalid));
        assertThrows(ApiException.class, () -> service.previewBulkBills(owner, new FinanceService.BulkBillInput(
                TestTokens.SCHOOL, UUID.randomUUID().toString(), "T", "2027-02-01", "2027-02", null)));
        assertThrows(ApiException.class, () -> service.recordPayment(owner, new FinanceService.RecordPaymentInput(
                UUID.randomUUID().toString(), 1000, "cash", null, null)));
        assertEquals(0, service.summary(owner).totalBilled());
    }
}
