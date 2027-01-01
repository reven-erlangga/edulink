package com.edulink.finance.feature.finance.application;

import com.edulink.finance.feature.finance.domain.FinanceModels.*;
import java.time.Instant;
import java.time.LocalDate;
import java.util.List;
import java.util.Optional;
import java.util.Set;

public interface FinanceRepository {
    void ping();

    List<BillType> listBillTypes(String orgId, List<String> schools);
    void insertBillType(BillType billType);
    Optional<BillType> findBillType(String orgId, String id);

    List<StudentBill> listBills(String orgId, List<String> schools, String status);
    Optional<StudentBill> findBill(String orgId, String id);
    boolean insertBillIfAbsent(StudentBill bill);
    void updateBillPayment(String orgId, String billId, int paidAmount, String status);
    void voidBill(String orgId, String billId, String status, String reason);

    List<Payment> listPayments(String orgId, List<String> schools, String billId, String status, String paymentId);
    void insertPayment(Payment payment);
    Optional<Payment> findPayment(String orgId, String id);
    void updatePaymentVerified(String orgId, String paymentId, String verifiedBy, Instant verifiedAt, String extraNote);
    void updatePaymentRejected(String orgId, String paymentId, String verifiedBy, Instant verifiedAt, String reason);

    Optional<BulkRun> findBulkRun(String orgId, String idempotencyKey);
    void insertBulkRun(BulkRun run);
    List<BulkStudent> listStudentsForBulk(String orgId, String schoolId);
    Set<String> existingBillStudents(String orgId, String schoolId, String billTypeId, String periodMonth);

    List<StudentBill> findOtherUnpaidBills(String orgId, String studentId, String excludeBillId);
    List<StudentBill> listUnpaidBillsForStudents(String orgId, List<String> studentIds);
    Optional<StudentRef> findStudentRef(String orgId, String studentId);
    Optional<String> findStudentIdByUserId(String orgId, String userId);
    boolean studentOwnedByUser(String orgId, String studentId, String userId);
    boolean guardianAccess(String orgId, String studentId, String userId);
    List<String> guardianStudentIds(String orgId, String userId);
    List<String> listStudentIds(String orgId, List<String> schools);

    FinanceSummary summary(String orgId, List<String> schools);
    List<StudentBill> billsForPaymentLink(String orgId, List<String> schools);

    Optional<GatewayCredentials> findGateway(String orgId);
    void upsertGateway(GatewayCredentials credentials);
    void insertGatewayTransaction(GatewayTransaction transaction);
    Optional<GatewayTransaction> findGatewayTransactionByOrderId(String orderId);
    void updateGatewayTransactionStatus(String orgId, String transactionId, String status,
                                        String providerStatus, String paymentId);
    Optional<StudentBill> findPaymentLinkBill(String orgId, String billId);
    boolean payerCanAccessBill(String orgId, String studentId, String userId);

    // Read-model projections synced from S4/S2.
    void upsertStudentRef(StudentRef student);
    void upsertEnrollmentRef(EnrollmentRef enrollment);
    void upsertGuardianRef(String orgId, String studentId, String userId);

    static LocalDate parseDate(String raw) {
        if (raw == null || raw.isBlank()) {
            return null;
        }
        return LocalDate.parse(raw);
    }
}
