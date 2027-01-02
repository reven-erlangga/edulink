package com.edulink.finance.feature.finance.domain;

import java.time.Instant;
import java.time.LocalDate;
import java.util.List;

public final class FinanceModels {
    private FinanceModels() {}

    public record BillType(
            String id, String orgId, String schoolId, String code, String name,
            int defaultAmount, String frequency, boolean isActive, Instant createdAt) {}

    public record StudentBill(
            String id, String orgId, String schoolId, String studentId, String billTypeId,
            String title, int amount, int discountAmount, int creditApplied, int paidAmount,
            LocalDate dueDate, String periodMonth, String status, String voidReason,
            Instant createdAt, Instant updatedAt) {

        public int netDue() {
            return Math.max(0, amount - Math.max(0, discountAmount) - Math.max(0, creditApplied));
        }

        public int remainingDue() {
            return Math.max(0, netDue() - paidAmount);
        }
    }

    public record Payment(
            String id, String orgId, String schoolId, String studentBillId, String studentId,
            int amount, String method, String referenceNo, String status,
            String verifiedBy, Instant verifiedAt, Instant paidAt, String notes, Instant createdAt) {}

    public record BulkRun(
            String id, String orgId, String idempotencyKey, String schoolId, String billTypeId,
            String title, LocalDate dueDate, String periodMonth, int total, int createdCount,
            int skippedCount, String status, String createdBy, Instant createdAt) {}

    public record StudentRef(
            String id, String orgId, String schoolId, String nis, String fullName, String userId) {}

    public record EnrollmentRef(
            String id, String orgId, String schoolId, String studentId, String status, LocalDate enrolledAt) {}

    public record BulkStudent(
            String id, String orgId, String schoolId, String nis, String fullName, LocalDate enrolledAt) {}

    public record GatewayCredentials(
            String id, String orgId, String provider, String environment, String merchantId,
            String clientKey, String serverKeyCiphertext, boolean isActive, Instant verifiedAt,
            String lastError, String createdBy, String updatedBy, Instant createdAt, Instant updatedAt) {}

    public record GatewayTransaction(
            String id, String orgId, String schoolId, String studentBillId, String provider,
            String environment, String orderId, int grossAmount, String snapToken,
            String redirectUrl, String status, Instant createdAt, Instant updatedAt) {}

    public record FinanceSummary(
            int totalBilled, int totalPaid, int totalOutstanding,
            int unpaidCount, int partialCount, int paidCount) {}

    public record BulkBillSample(String studentNis, String studentName, int amount) {}

    public record BulkBillPreview(
            int totalStudents, int toCreate, int skippedExisting, int proratedCount,
            List<BulkBillSample> sample) {}

    public record BulkBillResult(int created, int skipped, int total, boolean duplicate) {}

    public record EducationBill(
            String id, String title, String studentId, String studentName,
            int due, LocalDate dueDate) {}

    public record PaymentLink(
            String orderId, String snapToken, String redirectUrl,
            int grossAmount, String status) {}

    public record PaymentTestResult(boolean ok, String message) {}

    public record GatewaySettingsView(
            String provider, String environment, String merchantId, String clientKey,
            boolean hasServerKey, String serverKeyMasked, boolean isActive,
            String verifiedAt, String lastError, String webhookPath) {}

    public record PaymentAllocation(
            int appliedToBill, int excessCredit, int newPaidAmount, String newStatus) {}

    public record PaymentVerification(Payment payment, int unallocatedCredit) {}
}
