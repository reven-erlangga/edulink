package com.edulink.finance.feature.finance.application;

import com.edulink.finance.config.FinanceProperties;
import com.edulink.finance.feature.finance.domain.FinanceModels.*;
import com.edulink.finance.feature.finance.domain.FinanceRules;
import com.edulink.finance.shared.ApiException;
import com.edulink.finance.shared.AuthUser;
import java.time.Instant;
import java.time.LocalDate;
import java.time.YearMonth;
import java.util.ArrayList;
import java.util.HashSet;
import java.util.List;
import java.util.Map;
import java.util.Optional;
import java.util.Set;
import java.util.UUID;
import org.springframework.stereotype.Service;

@Service
public class FinanceService {
    private final FinanceRepository repo;
    private final FinanceProperties props;

    public FinanceService(FinanceRepository repo, FinanceProperties props) {
        this.repo = repo;
        this.props = props;
    }

    public void health() {
        repo.ping();
    }

    public record CreateBillTypeInput(String schoolId, String code, String name, Integer defaultAmount, String frequency) {}
    public record BulkBillInput(String schoolId, String billTypeId, String title, String dueDate, String periodMonth, String idempotencyKey) {}
    public record RecordPaymentInput(String billId, Integer amount, String method, String referenceNo, String notes) {}
    public record VerifyPaymentInput(String paymentId, Boolean approve, String reason) {}

    public List<BillType> listBillTypes(AuthUser user) {
        return repo.listBillTypes(user.orgId(), schoolScope(user));
    }

    public BillType createBillType(AuthUser user, CreateBillTypeInput in) {
        user.requirePermission("bill.write", "Anda tidak memiliki izin membuat jenis tagihan");
        String schoolId = requireUuid(in.schoolId(), "school_id");
        if (!user.canAccessSchool(schoolId)) {
            throw ApiException.forbidden("sekolah di luar cakupan Anda");
        }
        String code = trim(in.code());
        String name = trim(in.name());
        if (code.isEmpty() || name.isEmpty()) {
            throw ApiException.badRequest("kode dan nama wajib diisi");
        }
        int amount = in.defaultAmount() == null ? 0 : in.defaultAmount();
        if (amount < 0) {
            throw ApiException.validation("default_amount tidak boleh negatif");
        }
        String frequency = trim(in.frequency());
        if (frequency.isEmpty()) {
            frequency = "monthly";
        }
        BillType bt = new BillType(
                UUID.randomUUID().toString(), user.orgId(), schoolId, code, name, amount, frequency, true, Instant.now());
        repo.insertBillType(bt);
        return bt;
    }

    public List<StudentBill> listBills(AuthUser user, String status) {
        String st = trim(status).toLowerCase();
        if (!st.isEmpty() && !Set.of("unpaid", "partial", "paid", "void").contains(st)) {
            throw ApiException.validation("status tagihan tidak dikenal");
        }
        return repo.listBills(user.orgId(), schoolScope(user), st.isEmpty() ? null : st);
    }

    public List<Payment> listPayments(AuthUser user, String billId, String status, String paymentId) {
        user.requirePermission("payment.read", "Anda tidak memiliki izin melihat pembayaran");
        String bid = billId == null || billId.isBlank() ? null : requireUuid(billId, "student_bill_id");
        String pid = paymentId == null || paymentId.isBlank() ? null : requireUuid(paymentId, "payment_id");
        String st = trim(status).toLowerCase();
        if (!st.isEmpty() && !Set.of("pending", "verified", "rejected").contains(st)) {
            throw ApiException.validation("status pembayaran tidak dikenal");
        }
        return repo.listPayments(user.orgId(), schoolScope(user), bid, st.isEmpty() ? null : st, pid);
    }

    public FinanceSummary summary(AuthUser user) {
        FinanceSummary s = repo.summary(user.orgId(), schoolScope(user));
        return new FinanceSummary(
                s.totalBilled(), s.totalPaid(), Math.max(0, s.totalBilled() - s.totalPaid()),
                s.unpaidCount(), s.partialCount(), s.paidCount());
    }

    public List<EducationBill> myBills(AuthUser user, String studentId) {
        List<String> ids = new ArrayList<>();
        if (studentId != null && !studentId.isBlank()) {
            String sid = requireUuid(studentId, "student_id");
            if (user.hasRole("student")) {
                if (!repo.studentOwnedByUser(user.orgId(), sid, user.userId())) {
                    throw ApiException.forbidden("tidak boleh melihat tagihan ini");
                }
            } else if (user.hasRole("parent")) {
                if (!repo.guardianAccess(user.orgId(), sid, user.userId())) {
                    throw ApiException.forbidden("tidak boleh melihat tagihan ini");
                }
            }
            ids.add(sid);
        } else if (user.hasRole("parent")) {
            ids.addAll(repo.guardianStudentIds(user.orgId(), user.userId()));
        } else if (user.hasRole("student")) {
            repo.findStudentIdByUserId(user.orgId(), user.userId()).ifPresent(ids::add);
        } else if (user.hasOrgRole() || user.hasAnyRole("principal", "treasurer", "finance")) {
            ids.addAll(repo.listStudentIds(user.orgId(), schoolScope(user)));
        }
        if (ids.isEmpty()) {
            return List.of();
        }
        List<StudentBill> bills = repo.listUnpaidBillsForStudents(user.orgId(), ids).stream()
                .filter(b -> user.canAccessSchool(b.schoolId())).toList();
        Map<String, String> names = new java.util.HashMap<>();
        for (StudentBill b : bills) {
            names.computeIfAbsent(b.studentId(), sid -> repo.findStudentRef(user.orgId(), sid).map(StudentRef::fullName).orElse("Siswa"));
        }
        return bills.stream().map(b -> new EducationBill(
                b.id(), b.title(), b.studentId(), names.getOrDefault(b.studentId(), "Siswa"),
                b.remainingDue(), b.dueDate())).toList();
    }

    public BulkBillPreview previewBulkBills(AuthUser user, BulkBillInput in) {
        user.requirePermission("bill.read", "Anda tidak memiliki izin melihat tagihan");
        String schoolId = requireUuid(in.schoolId(), "school_id");
        // Backend preview resolves bill type and checks its school against accessible schools.
        BillType bt = requireBillType(user, in.billTypeId());
        if (!user.canAccessSchool(bt.schoolId())) {
            throw ApiException.forbidden("sekolah di luar cakupan Anda");
        }
        LocalDate due = parseDate(in.dueDate(), "due_date");
        String period = normalizePeriod(in.periodMonth());
        String title = trim(in.title());
        if (title.isEmpty()) {
            throw ApiException.badRequest("judul tagihan wajib diisi");
        }
        List<BulkStudent> students = repo.listStudentsForBulk(user.orgId(), schoolId);
        Set<String> existing = period == null ? Set.of()
                : repo.existingBillStudents(user.orgId(), schoolId, bt.id(), period);
        List<BulkBillSample> sample = new ArrayList<>();
        int proratedCount = 0;
        for (BulkStudent st : students) {
            if (existing.contains(st.id())) {
                continue;
            }
            int amount = proratedAmount(user, bt.defaultAmount(), st.enrolledAt(), period, due);
            if (amount != bt.defaultAmount()) {
                proratedCount++;
            }
            if (sample.size() < 5) {
                sample.add(new BulkBillSample(st.nis(), st.fullName(), amount));
            }
        }
        int skipped = existing.size();
        int toCreate = Math.max(0, students.size() - skipped);
        return new BulkBillPreview(students.size(), toCreate, skipped, proratedCount, sample);
    }

    public BulkBillResult generateBulkBills(AuthUser user, BulkBillInput in) {
        user.requirePermission("bill.write", "Anda tidak memiliki izin membuat tagihan");
        String schoolId = requireUuid(in.schoolId(), "school_id");
        if (!user.canAccessSchool(schoolId)) {
            throw ApiException.forbidden("sekolah di luar cakupan Anda");
        }
        LocalDate due = parseDate(in.dueDate(), "due_date");
        String period = normalizePeriod(in.periodMonth());
        String title = trim(in.title());
        if (title.isEmpty()) {
            throw ApiException.badRequest("judul tagihan wajib diisi");
        }
        if (period != null && !props.isAllowBackdated()) {
            YearMonth pm = YearMonth.parse(period);
            YearMonth dueMonth = YearMonth.from(due);
            YearMonth current = YearMonth.now();
            if (pm.isBefore(dueMonth) || pm.isBefore(current)) {
                throw ApiException.precondition("backdated billing disabled by config");
            }
        }
        String key = trim(in.idempotencyKey());
        if (key.isEmpty()) {
            key = schoolId + ":" + in.billTypeId() + ":" + (period == null ? "" : period) + ":" + due + ":" + title.toLowerCase();
        }
        Optional<BulkRun> prev = repo.findBulkRun(user.orgId(), key);
        if (prev.isPresent()) {
            BulkRun p = prev.get();
            return new BulkBillResult(p.createdCount(), p.skippedCount(), p.total(), true);
        }
        BillType bt = requireBillType(user, in.billTypeId());
        if (!user.canAccessSchool(bt.schoolId())) {
            throw ApiException.notFound("bill type not found/out of scope");
        }
        List<BulkStudent> students = repo.listStudentsForBulk(user.orgId(), schoolId);
        int created = 0;
        int skipped = 0;
        Instant now = Instant.now();
        for (BulkStudent st : students) {
            int amount = bt.defaultAmount();
            if (props.isAllowProrate() && st.enrolledAt() != null && period != null) {
                YearMonth pm = YearMonth.parse(period);
                YearMonth em = YearMonth.from(st.enrolledAt());
                if (em.equals(pm)) {
                    amount = FinanceRules.computeProratedAmount(bt.defaultAmount(), st.enrolledAt());
                }
            }
            StudentBill bill = new StudentBill(
                    UUID.randomUUID().toString(), user.orgId(), schoolId, st.id(), bt.id(), title,
                    amount, 0, 0, 0, due, period, "unpaid", null, now, now);
            if (repo.insertBillIfAbsent(bill)) {
                created++;
            } else {
                skipped++;
            }
        }
        BulkRun run = new BulkRun(
                UUID.randomUUID().toString(), user.orgId(), key, schoolId, bt.id(), title, due, period,
                students.size(), created, skipped, "completed", user.userId(), now);
        repo.insertBulkRun(run);
        return new BulkBillResult(created, skipped, students.size(), false);
    }

    public Payment recordPayment(AuthUser user, RecordPaymentInput in) {
        user.requirePermission("bill.write", "Anda tidak memiliki izin mencatat pembayaran");
        String billId = requireUuid(in.billId(), "student_bill_id");
        int amount = in.amount() == null ? 0 : in.amount();
        if (amount <= 0) {
            throw ApiException.badRequest("amount must be greater than 0");
        }
        StudentBill bill = repo.findBill(user.orgId(), billId)
                .orElseThrow(() -> ApiException.notFound("bill not found/out of scope"));
        if (!user.canAccessSchool(bill.schoolId())) {
            throw ApiException.notFound("bill not found/out of scope");
        }
        if ("void".equals(bill.status())) {
            throw ApiException.precondition("bill is void");
        }
        String method = trim(in.method());
        if (method.isEmpty()) {
            method = "transfer";
        }
        Instant now = Instant.now();
        Payment payment = new Payment(
                UUID.randomUUID().toString(), user.orgId(), bill.schoolId(), bill.id(), bill.studentId(),
                amount, method, emptyToNull(in.referenceNo()), "pending", null, null, now,
                emptyToNull(in.notes()), now);
        repo.insertPayment(payment);
        return payment;
    }

    public PaymentVerification verifyPayment(AuthUser user, VerifyPaymentInput in) {
        user.requirePermission("bill.write", "Anda tidak memiliki izin memverifikasi pembayaran");
        String paymentId = requireUuid(in.paymentId(), "payment_id");
        Payment payment = repo.findPayment(user.orgId(), paymentId)
                .orElseThrow(() -> ApiException.notFound("payment not found"));
        if (!user.canAccessSchool(payment.schoolId())) {
            throw ApiException.forbidden("out of scope");
        }
        if (!"pending".equals(payment.status())) {
            throw ApiException.conflict("payment already " + payment.status());
        }
        boolean approve = in.approve() != null && in.approve();
        Instant now = Instant.now();
        String newStatus;
        String notes = payment.notes();
        int unallocated = 0;
        if (approve) {
            StudentBill bill = repo.findBill(user.orgId(), payment.studentBillId())
                    .filter(b -> !"void".equals(b.status()))
                    .orElseThrow(() -> ApiException.precondition("bill not found or void"));
            PaymentAllocation alloc = FinanceRules.allocatePayment(
                    bill.amount(), bill.discountAmount(), bill.creditApplied(), bill.paidAmount(), payment.amount());
            repo.updateBillPayment(user.orgId(), bill.id(), alloc.newPaidAmount(), alloc.newStatus());
            int leftover = alloc.excessCredit();
            if (leftover > 0) {
                List<StudentBill> others = repo.findOtherUnpaidBills(user.orgId(), bill.studentId(), bill.id());
                for (StudentBill other : others) {
                    if (leftover <= 0) {
                        break;
                    }
                    PaymentAllocation second = FinanceRules.allocatePayment(
                            other.amount(), other.discountAmount(), other.creditApplied(), other.paidAmount(), leftover);
                    repo.updateBillPayment(user.orgId(), other.id(), second.newPaidAmount(), second.newStatus());
                    leftover -= (second.newPaidAmount() - other.paidAmount());
                }
            }
            unallocated = Math.max(0, leftover);
            if (unallocated > 0) {
                notes = (notes == null ? "" : notes) + " [unallocated credit: " + unallocated + "]";
            }
            repo.updatePaymentVerified(user.orgId(), payment.id(), user.userId(), now, notes == null ? "" : notes);
            newStatus = "verified";
        } else {
            String reason = trim(in.reason());
            if (reason.isEmpty()) {
                throw ApiException.badRequest("rejection reason required");
            }
            repo.updatePaymentRejected(user.orgId(), payment.id(), user.userId(), now, reason);
            notes = reason;
            newStatus = "rejected";
        }
        Payment updated = new Payment(
                payment.id(), payment.orgId(), payment.schoolId(), payment.studentBillId(), payment.studentId(),
                payment.amount(), payment.method(), payment.referenceNo(), newStatus,
                user.userId(), now, payment.paidAt(), notes, payment.createdAt());
        return new PaymentVerification(updated, unallocated);
    }

    public void voidBill(AuthUser user, String billId, String reason) {
        user.requirePermission("bill.void", "Anda tidak memiliki izin membatalkan tagihan");
        String id = requireUuid(billId, "student_bill_id");
        String cleaned = trim(reason);
        if (cleaned.isEmpty()) {
            throw ApiException.badRequest("void reason required");
        }
        StudentBill bill = repo.findBill(user.orgId(), id)
                .orElseThrow(() -> ApiException.notFound("bill not found/out of scope"));
        if (!user.canAccessSchool(bill.schoolId())) {
            throw ApiException.notFound("bill not found/out of scope");
        }
        if (bill.paidAmount() > 0) {
            throw ApiException.precondition("bill already has payments — refund instead of void");
        }
        String status = FinanceRules.computeBillStatus(0, 0, 0, 0, true);
        repo.voidBill(user.orgId(), id, status, cleaned);
    }


    private BillType requireBillType(AuthUser user, String billTypeId) {
        String id = requireUuid(billTypeId, "bill_type_id");
        return repo.findBillType(user.orgId(), id)
                .orElseThrow(() -> ApiException.notFound("bill type not found/out of scope"));
    }

    private int proratedAmount(AuthUser user, int base, LocalDate enrolledAt, String period, LocalDate due) {
        if (!props.isAllowProrate() || enrolledAt == null || period == null) {
            return base;
        }
        try {
            YearMonth pm = YearMonth.parse(period);
            YearMonth em = YearMonth.from(enrolledAt);
            if (em.equals(pm) && !(enrolledAt.getYear() == due.getYear()
                    && enrolledAt.getMonthValue() == due.getMonthValue()
                    && enrolledAt.getDayOfMonth() == 1)) {
                return FinanceRules.computeProratedAmount(base, enrolledAt);
            }
        } catch (Exception ignored) {
            return base;
        }
        return base;
    }

    public List<String> schoolScope(AuthUser user) {
        if (user.schools().isEmpty()) {
            return user.hasOrgRole() ? null : List.of();
        }
        return user.schools();
    }

    public static String requireUuid(String raw, String field) {
        String v = trim(raw).toLowerCase();
        try {
            UUID.fromString(v);
        } catch (Exception ex) {
            throw ApiException.validation(field + " tidak valid");
        }
        return v;
    }

    public static LocalDate parseDate(String raw, String field) {
        try {
            return LocalDate.parse(trim(raw));
        } catch (Exception ex) {
            throw ApiException.badRequest(field + " must be YYYY-MM-DD");
        }
    }

    public static String normalizePeriod(String raw) {
        String v = trim(raw);
        if (v.isEmpty()) {
            return null;
        }
        if (!v.matches("\\d{4}-\\d{2}")) {
            throw ApiException.badRequest("period_month must be YYYY-MM");
        }
        try {
            YearMonth.parse(v);
        } catch (Exception ex) {
            throw ApiException.badRequest("period_month must be YYYY-MM");
        }
        return v;
    }

    public static String trim(String raw) {
        return raw == null ? "" : raw.trim();
    }

    public static String emptyToNull(String raw) {
        String v = trim(raw);
        return v.isEmpty() ? null : v;
    }
}
