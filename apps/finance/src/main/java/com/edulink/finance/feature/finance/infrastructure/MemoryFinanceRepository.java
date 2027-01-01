package com.edulink.finance.feature.finance.infrastructure;

import com.edulink.finance.feature.finance.application.FinanceRepository;
import com.edulink.finance.feature.finance.domain.FinanceModels.*;
import java.time.Instant;
import java.time.LocalDate;
import java.util.ArrayList;
import java.util.Comparator;
import java.util.HashMap;
import java.util.HashSet;
import java.util.LinkedHashMap;
import java.util.List;
import java.util.Map;
import java.util.Optional;
import java.util.Set;
import org.springframework.boot.autoconfigure.condition.ConditionalOnProperty;
import org.springframework.stereotype.Repository;

@Repository
@ConditionalOnProperty(name = "finance.store", havingValue = "memory")
public class MemoryFinanceRepository implements FinanceRepository {
    private final Map<String, BillType> billTypes = new LinkedHashMap<>();
    private final Map<String, StudentBill> bills = new LinkedHashMap<>();
    private final Map<String, Payment> payments = new LinkedHashMap<>();
    private final Map<String, BulkRun> bulkRuns = new LinkedHashMap<>();
    private final Map<String, GatewayCredentials> gateways = new LinkedHashMap<>();
    private final Map<String, GatewayTransaction> gatewayTransactions = new LinkedHashMap<>();
    private final Map<String, StudentRef> students = new LinkedHashMap<>();
    private final Map<String, EnrollmentRef> enrollments = new LinkedHashMap<>();
    private final Map<String, String> guardians = new LinkedHashMap<>();

    @Override
    public void ping() {}

    private boolean inScope(String orgId, String schoolId, List<String> schools) {
        if (!orgId.equals(orgId)) return false;
        if (schools == null) return true;
        return schools.contains(schoolId == null ? "" : schoolId.toLowerCase());
    }

    private boolean orgMatches(String orgId, List<String> schools, String itemOrg, String schoolId) {
        if (!orgId.equals(itemOrg)) return false;
        if (schools == null) return true;
        return schools.contains(schoolId == null ? "" : schoolId.toLowerCase());
    }

    @Override
    public synchronized List<BillType> listBillTypes(String orgId, List<String> schools) {
        return billTypes.values().stream()
                .filter(b -> orgMatches(orgId, schools, b.orgId(), b.schoolId()))
                .sorted(Comparator.comparing(BillType::name))
                .toList();
    }

    @Override
    public synchronized void insertBillType(BillType billType) {
        boolean duplicate = billTypes.values().stream().anyMatch(b ->
                b.orgId().equals(billType.orgId()) && b.schoolId().equals(billType.schoolId())
                        && b.code().equals(billType.code()));
        if (duplicate) {
            throw new com.edulink.finance.shared.ApiException(
                    org.springframework.http.HttpStatus.CONFLICT, "CONFLICT", "kode jenis tagihan sudah ada");
        }
        billTypes.put(billType.id(), billType);
    }

    @Override
    public synchronized Optional<BillType> findBillType(String orgId, String id) {
        return Optional.ofNullable(billTypes.get(id)).filter(b -> b.orgId().equals(orgId));
    }

    @Override
    public synchronized List<StudentBill> listBills(String orgId, List<String> schools, String status) {
        return bills.values().stream()
                .filter(b -> orgMatches(orgId, schools, b.orgId(), b.schoolId()))
                .filter(b -> status == null || status.equals(b.status()))
                .sorted(Comparator.comparing(StudentBill::dueDate).reversed())
                .limit(200)
                .toList();
    }

    @Override
    public synchronized Optional<StudentBill> findBill(String orgId, String id) {
        return Optional.ofNullable(bills.get(id)).filter(b -> b.orgId().equals(orgId));
    }

    @Override
    public synchronized boolean insertBillIfAbsent(StudentBill bill) {
        if (bill.periodMonth() != null) {
            boolean dup = bills.values().stream().anyMatch(b ->
                    b.schoolId().equals(bill.schoolId())
                            && b.billTypeId().equals(bill.billTypeId())
                            && b.studentId().equals(bill.studentId())
                            && bill.periodMonth().equals(b.periodMonth()));
            if (dup) return false;
        }
        if (bills.containsKey(bill.id())) return false;
        bills.put(bill.id(), bill);
        return true;
    }

    @Override
    public synchronized void updateBillPayment(String orgId, String billId, int paidAmount, String status) {
        StudentBill b = bills.get(billId);
        if (b == null || !b.orgId().equals(orgId)) return;
        bills.put(billId, new StudentBill(
                b.id(), b.orgId(), b.schoolId(), b.studentId(), b.billTypeId(), b.title(),
                b.amount(), b.discountAmount(), b.creditApplied(), paidAmount, b.dueDate(),
                b.periodMonth(), status, b.voidReason(), b.createdAt(), Instant.now()));
    }

    @Override
    public synchronized void voidBill(String orgId, String billId, String status, String reason) {
        StudentBill b = bills.get(billId);
        if (b == null || !b.orgId().equals(orgId)) return;
        bills.put(billId, new StudentBill(
                b.id(), b.orgId(), b.schoolId(), b.studentId(), b.billTypeId(), b.title(),
                b.amount(), b.discountAmount(), b.creditApplied(), b.paidAmount(), b.dueDate(),
                b.periodMonth(), status, reason, b.createdAt(), Instant.now()));
    }

    @Override
    public synchronized List<Payment> listPayments(String orgId, List<String> schools, String billId, String status, String paymentId) {
        return payments.values().stream()
                .filter(p -> orgMatches(orgId, schools, p.orgId(), p.schoolId()))
                .filter(p -> billId == null || p.studentBillId().equals(billId))
                .filter(p -> status == null || p.status().equals(status))
                .filter(p -> paymentId == null || p.id().equals(paymentId))
                .sorted(Comparator.comparing(Payment::paidAt).reversed())
                .toList();
    }

    @Override
    public synchronized void insertPayment(Payment payment) {
        payments.put(payment.id(), payment);
    }

    @Override
    public synchronized Optional<Payment> findPayment(String orgId, String id) {
        return Optional.ofNullable(payments.get(id)).filter(p -> p.orgId().equals(orgId));
    }

    @Override
    public synchronized void updatePaymentVerified(String orgId, String paymentId, String verifiedBy, Instant verifiedAt, String extraNote) {
        Payment p = payments.get(paymentId);
        if (p == null || !p.orgId().equals(orgId)) return;
        payments.put(paymentId, new Payment(
                p.id(), p.orgId(), p.schoolId(), p.studentBillId(), p.studentId(), p.amount(),
                p.method(), p.referenceNo(), "verified", verifiedBy, verifiedAt, p.paidAt(),
                extraNote, p.createdAt()));
    }

    @Override
    public synchronized void updatePaymentRejected(String orgId, String paymentId, String verifiedBy, Instant verifiedAt, String reason) {
        Payment p = payments.get(paymentId);
        if (p == null || !p.orgId().equals(orgId)) return;
        payments.put(paymentId, new Payment(
                p.id(), p.orgId(), p.schoolId(), p.studentBillId(), p.studentId(), p.amount(),
                p.method(), p.referenceNo(), "rejected", verifiedBy, verifiedAt, p.paidAt(),
                reason, p.createdAt()));
    }

    @Override
    public synchronized Optional<BulkRun> findBulkRun(String orgId, String idempotencyKey) {
        return bulkRuns.values().stream()
                .filter(r -> r.orgId().equals(orgId) && r.idempotencyKey().equals(idempotencyKey))
                .findFirst();
    }

    @Override
    public synchronized void insertBulkRun(BulkRun run) {
        boolCheck: {
            for (BulkRun r : bulkRuns.values()) {
                if (r.idempotencyKey().equals(run.idempotencyKey())) {
                    break boolCheck;
                }
            }
            bulkRuns.put(run.id(), run);
        }
    }

    @Override
    public synchronized List<BulkStudent> listStudentsForBulk(String orgId, String schoolId) {
        Map<String, EnrollmentRef> byStudent = new HashMap<>();
        for (EnrollmentRef e : enrollments.values()) {
            if (e.orgId().equals(orgId) && e.schoolId().equalsIgnoreCase(schoolId) && "active".equals(e.status())) {
                byStudent.putIfAbsent(e.studentId(), e);
            }
        }
        return students.values().stream()
                .filter(s -> s.orgId().equals(orgId) && s.schoolId().equalsIgnoreCase(schoolId))
                .sorted(Comparator.comparing(StudentRef::nis))
                .map(s -> {
                    EnrollmentRef e = byStudent.get(s.id());
                    return new BulkStudent(s.id(), s.orgId(), s.schoolId(), s.nis(), s.fullName(), e == null ? null : e.enrolledAt());
                })
                .toList();
    }

    @Override
    public synchronized Set<String> existingBillStudents(String orgId, String schoolId, String billTypeId, String periodMonth) {
        Set<String> out = new HashSet<>();
        for (StudentBill b : bills.values()) {
            if (b.orgId().equals(orgId) && b.schoolId().equalsIgnoreCase(schoolId)
                    && b.billTypeId().equals(billTypeId) && periodMonth.equals(b.periodMonth())) {
                out.add(b.studentId());
            }
        }
        return out;
    }

    @Override
    public synchronized List<StudentBill> findOtherUnpaidBills(String orgId, String studentId, String excludeBillId) {
        return bills.values().stream()
                .filter(b -> b.orgId().equals(orgId) && b.studentId().equals(studentId)
                        && List.of("unpaid", "partial").contains(b.status()) && !b.id().equals(excludeBillId))
                .sorted(Comparator.comparing(StudentBill::dueDate).thenComparing(StudentBill::createdAt))
                .limit(20)
                .toList();
    }

    @Override
    public synchronized List<StudentBill> listUnpaidBillsForStudents(String orgId, List<String> studentIds) {
        Set<String> ids = new HashSet<>(studentIds);
        return bills.values().stream()
                .filter(b -> b.orgId().equals(orgId) && ids.contains(b.studentId())
                        && List.of("unpaid", "partial").contains(b.status()))
                .sorted(Comparator.comparing((StudentBill b) -> b.dueDate() == null ? LocalDate.MAX : b.dueDate())
                        .thenComparing(StudentBill::title))
                .toList();
    }

    @Override
    public synchronized Optional<StudentRef> findStudentRef(String orgId, String studentId) {
        return Optional.ofNullable(students.get(studentId)).filter(s -> s.orgId().equals(orgId));
    }

    @Override
    public synchronized Optional<String> findStudentIdByUserId(String orgId, String userId) {
        return students.values().stream()
                .filter(s -> s.orgId().equals(orgId) && userId.equals(s.userId()))
                .map(StudentRef::id)
                .findFirst();
    }

    @Override
    public synchronized boolean studentOwnedByUser(String orgId, String studentId, String userId) {
        StudentRef s = students.get(studentId);
        return s != null && s.orgId().equals(orgId) && userId.equals(s.userId());
    }

    @Override
    public synchronized boolean guardianAccess(String orgId, String studentId, String userId) {
        return guardians.containsKey(orgId + ":" + studentId + ":" + userId);
    }

    @Override
    public synchronized List<String> guardianStudentIds(String orgId, String userId) {
        List<String> out = new ArrayList<>();
        for (String key : guardians.keySet()) {
            String[] parts = key.split(":");
            if (parts.length == 3 && parts[0].equals(orgId) && parts[2].equals(userId)) {
                out.add(parts[1]);
            }
        }
        return out;
    }

    @Override
    public synchronized List<String> listStudentIds(String orgId, List<String> schools) {
        return students.values().stream()
                .filter(s -> orgMatches(orgId, schools, s.orgId(), s.schoolId()))
                .limit(500)
                .map(StudentRef::id)
                .toList();
    }

    @Override
    public synchronized FinanceSummary summary(String orgId, List<String> schools) {
        int billed = 0;
        int paid = 0;
        int unpaid = 0;
        int partial = 0;
        int paidCount = 0;
        for (StudentBill b : bills.values()) {
            if (!orgMatches(orgId, schools, b.orgId(), b.schoolId())) continue;
            if (!"void".equals(b.status())) {
                billed += b.netDue();
                paid += b.paidAmount();
            }
            if ("unpaid".equals(b.status())) unpaid++;
            if ("partial".equals(b.status())) partial++;
            if ("paid".equals(b.status())) paidCount++;
        }
        return new FinanceSummary(billed, paid, Math.max(0, billed - paid), unpaid, partial, paidCount);
    }

    @Override
    public synchronized List<StudentBill> billsForPaymentLink(String orgId, List<String> schools) {
        return bills.values().stream()
                .filter(b -> orgMatches(orgId, schools, b.orgId(), b.schoolId()) && !"void".equals(b.status()))
                .toList();
    }

    @Override
    public synchronized Optional<GatewayCredentials> findGateway(String orgId) {
        return Optional.ofNullable(gateways.get(orgId));
    }

    @Override
    public synchronized void upsertGateway(GatewayCredentials credentials) {
        gateways.put(credentials.orgId(), credentials);
    }

    @Override
    public synchronized void insertGatewayTransaction(GatewayTransaction transaction) {
        gatewayTransactions.put(transaction.id(), transaction);
    }

    @Override
    public synchronized Optional<GatewayTransaction> findGatewayTransactionByOrderId(String orderId) {
        return gatewayTransactions.values().stream()
                .filter(t -> t.orderId().equals(orderId))
                .findFirst();
    }

    @Override
    public synchronized void updateGatewayTransactionStatus(String orgId, String transactionId, String status,
                                                            String providerStatus, String paymentId) {
        GatewayTransaction t = gatewayTransactions.get(transactionId);
        if (t == null || !t.orgId().equals(orgId)) return;
        gatewayTransactions.put(transactionId, new GatewayTransaction(
                t.id(), t.orgId(), t.schoolId(), t.studentBillId(), t.provider(), t.environment(),
                t.orderId(), t.grossAmount(), t.snapToken(), t.redirectUrl(), status,
                t.createdAt(), Instant.now()));
    }

    @Override
    public synchronized Optional<StudentBill> findPaymentLinkBill(String orgId, String billId) {
        return Optional.ofNullable(bills.get(billId))
                .filter(b -> b.orgId().equals(orgId) && !"void".equals(b.status()));
    }

    @Override
    public synchronized boolean payerCanAccessBill(String orgId, String studentId, String userId) {
        return studentOwnedByUser(orgId, studentId, userId) || guardianAccess(orgId, studentId, userId);
    }

    @Override
    public synchronized void upsertStudentRef(StudentRef student) {
        students.put(student.id(), student);
    }

    @Override
    public synchronized void upsertEnrollmentRef(EnrollmentRef enrollment) {
        enrollments.put(enrollment.id(), enrollment);
    }

    @Override
    public synchronized void upsertGuardianRef(String orgId, String studentId, String userId) {
        guardians.put(orgId + ":" + studentId + ":" + userId, "1");
    }
}
