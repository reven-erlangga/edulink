package com.edulink.finance.feature.finance.infrastructure;

import com.edulink.finance.feature.finance.application.FinanceRepository;
import com.edulink.finance.feature.finance.domain.FinanceModels.*;
import java.sql.Date;
import java.sql.ResultSet;
import java.sql.SQLException;
import java.sql.Timestamp;
import java.time.Instant;
import java.time.LocalDate;
import java.util.ArrayList;
import java.util.HashSet;
import java.util.List;
import java.util.Optional;
import java.util.Set;
import org.springframework.boot.autoconfigure.condition.ConditionalOnProperty;
import org.springframework.dao.DuplicateKeyException;
import org.springframework.jdbc.core.JdbcTemplate;
import org.springframework.stereotype.Repository;

@Repository
@ConditionalOnProperty(name = "finance.store", havingValue = "jdbc", matchIfMissing = true)
public class JdbcFinanceRepository implements FinanceRepository {
    private final JdbcTemplate jdbc;

    public JdbcFinanceRepository(JdbcTemplate jdbc) {
        this.jdbc = jdbc;
    }

    @Override
    public void ping() {
        jdbc.queryForObject("SELECT 1", Integer.class);
    }

    private static Instant instant(Timestamp ts) {
        return ts == null ? null : ts.toInstant();
    }

    private static Timestamp ts(Instant instant) {
        return instant == null ? null : Timestamp.from(instant);
    }

    private static String scopeSql(String column, List<String> schools, List<Object> args) {
        if (schools == null) {
            return "";
        }
        if (schools.isEmpty()) {
            return " AND FALSE";
        }
        StringBuilder sb = new StringBuilder(" AND ").append(column).append(" IN (");
        for (int i = 0; i < schools.size(); i++) {
            if (i > 0) sb.append(',');
            sb.append("?::uuid");
            args.add(schools.get(i));
        }
        sb.append(')');
        return sb.toString();
    }

    @Override
    public List<BillType> listBillTypes(String orgId, List<String> schools) {
        if (schools != null && schools.isEmpty()) return List.of();
        List<Object> args = new ArrayList<>();
        args.add(orgId);
        String sql = "SELECT id::text, org_id::text, school_id::text, code, name, default_amount, frequency, is_active, created_at "
                + "FROM bill_types WHERE org_id=?::uuid" + scopeSql("school_id", schools, args) + " ORDER BY name";
        return jdbc.query(sql, (rs, n) -> new BillType(
                rs.getString("id"), rs.getString("org_id"), rs.getString("school_id"), rs.getString("code"),
                rs.getString("name"), rs.getInt("default_amount"), rs.getString("frequency"),
                rs.getBoolean("is_active"), instant(rs.getTimestamp("created_at"))), args.toArray());
    }

    @Override
    public void insertBillType(BillType b) {
        try {
            jdbc.update("INSERT INTO bill_types (id, org_id, school_id, code, name, default_amount, frequency, is_active, created_at) "
                            + "VALUES (?::uuid,?::uuid,?::uuid,?,?,?,?,?,?)",
                    b.id(), b.orgId(), b.schoolId(), b.code(), b.name(), b.defaultAmount(), b.frequency(), b.isActive(), ts(b.createdAt()));
        } catch (DuplicateKeyException ex) {
            throw new com.edulink.finance.shared.ApiException(org.springframework.http.HttpStatus.CONFLICT, "CONFLICT", "kode jenis tagihan sudah ada");
        }
    }

    @Override
    public Optional<BillType> findBillType(String orgId, String id) {
        List<BillType> rows = jdbc.query("SELECT id::text, org_id::text, school_id::text, code, name, default_amount, frequency, is_active, created_at "
                        + "FROM bill_types WHERE org_id=?::uuid AND id=?::uuid",
                (rs, n) -> new BillType(rs.getString("id"), rs.getString("org_id"), rs.getString("school_id"),
                        rs.getString("code"), rs.getString("name"), rs.getInt("default_amount"),
                        rs.getString("frequency"), rs.getBoolean("is_active"), instant(rs.getTimestamp("created_at"))),
                orgId, id);
        return rows.stream().findFirst();
    }

    private static StudentBill mapBill(ResultSet rs, int n) throws SQLException {
        Date due = rs.getDate("due_date");
        return new StudentBill(
                rs.getString("id"), rs.getString("org_id"), rs.getString("school_id"),
                rs.getString("student_id"), rs.getString("bill_type_id"), rs.getString("title"),
                rs.getInt("amount"), rs.getInt("discount_amount"), rs.getInt("credit_applied"),
                rs.getInt("paid_amount"), due == null ? null : due.toLocalDate(),
                rs.getString("period_month"), rs.getString("status"), rs.getString("void_reason"),
                instant(rs.getTimestamp("created_at")), instant(rs.getTimestamp("updated_at")));
    }

    private static final String BILL_COLS = "id::text, org_id::text, school_id::text, student_id::text, bill_type_id::text, "
            + "title, amount, discount_amount, credit_applied, paid_amount, due_date, period_month, status, void_reason, created_at, updated_at";

    @Override
    public List<StudentBill> listBills(String orgId, List<String> schools, String status) {
        if (schools != null && schools.isEmpty()) return List.of();
        List<Object> args = new ArrayList<>();
        args.add(orgId);
        StringBuilder sql = new StringBuilder("SELECT " + BILL_COLS + " FROM bills WHERE org_id=?::uuid");
        sql.append(scopeSql("school_id", schools, args));
        if (status != null && !status.isBlank()) {
            sql.append(" AND status=?");
            args.add(status);
        }
        sql.append(" ORDER BY due_date DESC LIMIT 200");
        return jdbc.query(sql.toString(), JdbcFinanceRepository::mapBill, args.toArray());
    }

    @Override
    public Optional<StudentBill> findBill(String orgId, String id) {
        List<StudentBill> rows = jdbc.query("SELECT " + BILL_COLS + " FROM bills WHERE org_id=?::uuid AND id=?::uuid",
                JdbcFinanceRepository::mapBill, orgId, id);
        return rows.stream().findFirst();
    }

    @Override
    public boolean insertBillIfAbsent(StudentBill b) {
        try {
            jdbc.update("INSERT INTO bills (id, org_id, school_id, student_id, bill_type_id, title, amount, "
                            + "discount_amount, credit_applied, paid_amount, due_date, period_month, status, void_reason, created_at, updated_at) "
                            + "VALUES (?::uuid,?::uuid,?::uuid,?::uuid,?::uuid,?,?,?,?,?,?,?,?,?,?,?)",
                    b.id(), b.orgId(), b.schoolId(), b.studentId(), b.billTypeId(), b.title(), b.amount(),
                    b.discountAmount(), b.creditApplied(), b.paidAmount(), Date.valueOf(b.dueDate()),
                    b.periodMonth(), b.status(), b.voidReason(), ts(b.createdAt()), ts(b.updatedAt()));
            return true;
        } catch (DuplicateKeyException ex) {
            return false;
        }
    }

    @Override
    public void updateBillPayment(String orgId, String billId, int paidAmount, String status) {
        jdbc.update("UPDATE bills SET paid_amount=?, status=?, updated_at=now() WHERE org_id=?::uuid AND id=?::uuid",
                paidAmount, status, orgId, billId);
    }

    @Override
    public void voidBill(String orgId, String billId, String status, String reason) {
        jdbc.update("UPDATE bills SET status=?, void_reason=?, updated_at=now() WHERE org_id=?::uuid AND id=?::uuid",
                status, reason, orgId, billId);
    }

    private static Payment mapPayment(ResultSet rs, int n) throws SQLException {
        return new Payment(
                rs.getString("id"), rs.getString("org_id"), rs.getString("school_id"),
                rs.getString("student_bill_id"), rs.getString("student_id"), rs.getInt("amount"),
                rs.getString("method"), rs.getString("reference_no"), rs.getString("status"),
                rs.getString("verified_by"), instant(rs.getTimestamp("verified_at")),
                instant(rs.getTimestamp("paid_at")), rs.getString("notes"), instant(rs.getTimestamp("created_at")));
    }

    private static final String PAYMENT_COLS = "id::text, org_id::text, school_id::text, student_bill_id::text, student_id::text, "
            + "amount, method, reference_no, status, verified_by::text, verified_at, paid_at, notes, created_at";

    @Override
    public List<Payment> listPayments(String orgId, List<String> schools, String billId, String status, String paymentId) {
        if (schools != null && schools.isEmpty()) return List.of();
        List<Object> args = new ArrayList<>();
        args.add(orgId);
        StringBuilder sql = new StringBuilder("SELECT " + PAYMENT_COLS + " FROM payments WHERE org_id=?::uuid");
        sql.append(scopeSql("school_id", schools, args));
        if (billId != null) {
            sql.append(" AND student_bill_id=?::uuid");
            args.add(billId);
        }
        if (paymentId != null) {
            sql.append(" AND id=?::uuid");
            args.add(paymentId);
        }
        if (status != null) {
            sql.append(" AND status=?");
            args.add(status);
        }
        sql.append(" ORDER BY paid_at DESC");
        return jdbc.query(sql.toString(), JdbcFinanceRepository::mapPayment, args.toArray());
    }

    @Override
    public void insertPayment(Payment p) {
        jdbc.update("INSERT INTO payments (id, org_id, school_id, student_bill_id, student_id, amount, method, "
                        + "reference_no, status, verified_by, verified_at, paid_at, notes, created_at) "
                        + "VALUES (?::uuid,?::uuid,?::uuid,?::uuid,?::uuid,?,?,?,?,?::uuid,?,?,?,?)",
                p.id(), p.orgId(), p.schoolId(), p.studentBillId(), p.studentId(), p.amount(),
                p.method(), p.referenceNo(), p.status(), p.verifiedBy(), ts(p.verifiedAt()),
                ts(p.paidAt()), p.notes(), ts(p.createdAt()));
    }

    @Override
    public Optional<Payment> findPayment(String orgId, String id) {
        List<Payment> rows = jdbc.query("SELECT " + PAYMENT_COLS + " FROM payments WHERE org_id=?::uuid AND id=?::uuid",
                JdbcFinanceRepository::mapPayment, orgId, id);
        return rows.stream().findFirst();
    }

    @Override
    public void updatePaymentVerified(String orgId, String paymentId, String verifiedBy, Instant verifiedAt, String extraNote) {
        jdbc.update("UPDATE payments SET status='verified', verified_by=?::uuid, verified_at=?, "
                        + "notes=COALESCE(notes,'') || ? WHERE org_id=?::uuid AND id=?::uuid",
                verifiedBy, ts(verifiedAt), extraNote == null ? "" : extraNote, orgId, paymentId);
    }

    @Override
    public void updatePaymentRejected(String orgId, String paymentId, String verifiedBy, Instant verifiedAt, String reason) {
        jdbc.update("UPDATE payments SET status='rejected', verified_by=?::uuid, verified_at=?, notes=? "
                        + "WHERE org_id=?::uuid AND id=?::uuid",
                verifiedBy, ts(verifiedAt), reason, orgId, paymentId);
    }

    @Override
    public Optional<BulkRun> findBulkRun(String orgId, String idempotencyKey) {
        List<BulkRun> rows = jdbc.query("SELECT id::text, org_id::text, idempotency_key, school_id::text, bill_type_id::text, "
                        + "title, due_date, period_month, total, created_count, skipped_count, status, created_by::text, created_at "
                        + "FROM bulk_runs WHERE org_id=?::uuid AND idempotency_key=?",
                (rs, n) -> new BulkRun(rs.getString("id"), rs.getString("org_id"), rs.getString("idempotency_key"),
                        rs.getString("school_id"), rs.getString("bill_type_id"), rs.getString("title"),
                        rs.getDate("due_date").toLocalDate(), rs.getString("period_month"), rs.getInt("total"),
                        rs.getInt("created_count"), rs.getInt("skipped_count"), rs.getString("status"),
                        rs.getString("created_by"), instant(rs.getTimestamp("created_at"))),
                orgId, idempotencyKey);
        return rows.stream().findFirst();
    }

    @Override
    public void insertBulkRun(BulkRun r) {
        jdbc.update("INSERT INTO bulk_runs (id, org_id, idempotency_key, school_id, bill_type_id, title, due_date, "
                        + "period_month, total, created_count, skipped_count, status, created_by, created_at) "
                        + "VALUES (?::uuid,?::uuid,?,?::uuid,?::uuid,?,?,?,?,?,?,?,?::uuid,?) ON CONFLICT (idempotency_key) DO NOTHING",
                r.id(), r.orgId(), r.idempotencyKey(), r.schoolId(), r.billTypeId(), r.title(),
                Date.valueOf(r.dueDate()), r.periodMonth(), r.total(), r.createdCount(), r.skippedCount(),
                r.status(), r.createdBy(), ts(r.createdAt()));
    }

    @Override
    public List<BulkStudent> listStudentsForBulk(String orgId, String schoolId) {
        return jdbc.query("SELECT s.id::text, s.org_id::text, s.school_id::text, s.nis, s.full_name, "
                        + "(SELECT MIN(e.enrolled_at) FROM enrollment_refs e WHERE e.org_id=s.org_id "
                        + " AND e.school_id=s.school_id AND e.student_id=s.id AND e.status='active') AS enrolled_at "
                        + "FROM student_refs s WHERE s.org_id=?::uuid AND s.school_id=?::uuid AND s.deleted_at IS NULL ORDER BY s.nis",
                (rs, n) -> {
                    Date enr = rs.getDate("enrolled_at");
                    return new BulkStudent(rs.getString("id"), rs.getString("org_id"), rs.getString("school_id"),
                            rs.getString("nis"), rs.getString("full_name"), enr == null ? null : enr.toLocalDate());
                }, orgId, schoolId);
    }

    @Override
    public Set<String> existingBillStudents(String orgId, String schoolId, String billTypeId, String periodMonth) {
        return new HashSet<>(jdbc.queryForList("SELECT student_id::text FROM bills WHERE org_id=?::uuid AND school_id=?::uuid "
                + "AND bill_type_id=?::uuid AND period_month=?", String.class, orgId, schoolId, billTypeId, periodMonth));
    }

    @Override
    public List<StudentBill> findOtherUnpaidBills(String orgId, String studentId, String excludeBillId) {
        return jdbc.query("SELECT " + BILL_COLS + " FROM bills WHERE org_id=?::uuid AND student_id=?::uuid "
                        + "AND status IN ('unpaid','partial') AND id<>?::uuid ORDER BY due_date, created_at LIMIT 20",
                JdbcFinanceRepository::mapBill, orgId, studentId, excludeBillId);
    }

    @Override
    public List<StudentBill> listUnpaidBillsForStudents(String orgId, List<String> studentIds) {
        if (studentIds.isEmpty()) return List.of();
        List<Object> args = new ArrayList<>();
        args.add(orgId);
        StringBuilder sql = new StringBuilder("SELECT " + BILL_COLS + " FROM bills WHERE org_id=?::uuid AND status IN ('unpaid','partial') AND student_id IN (");
        for (int i = 0; i < studentIds.size(); i++) {
            if (i > 0) sql.append(',');
            sql.append("?::uuid");
            args.add(studentIds.get(i));
        }
        sql.append(") ORDER BY due_date NULLS LAST, title");
        return jdbc.query(sql.toString(), JdbcFinanceRepository::mapBill, args.toArray());
    }

    @Override
    public Optional<StudentRef> findStudentRef(String orgId, String studentId) {
        return jdbc.query("SELECT id::text, org_id::text, school_id::text, nis, full_name, user_id::text "
                        + "FROM student_refs WHERE org_id=?::uuid AND id=?::uuid",
                (rs, n) -> new StudentRef(rs.getString("id"), rs.getString("org_id"), rs.getString("school_id"),
                        rs.getString("nis"), rs.getString("full_name"), rs.getString("user_id")), orgId, studentId)
                .stream().findFirst();
    }

    @Override
    public Optional<String> findStudentIdByUserId(String orgId, String userId) {
        return jdbc.queryForList("SELECT id::text FROM student_refs WHERE org_id=?::uuid AND user_id=?::uuid AND deleted_at IS NULL LIMIT 1",
                String.class, orgId, userId).stream().findFirst();
    }

    @Override
    public boolean studentOwnedByUser(String orgId, String studentId, String userId) {
        Integer count = jdbc.queryForObject("SELECT count(*) FROM student_refs WHERE org_id=?::uuid AND id=?::uuid AND user_id=?::uuid",
                Integer.class, orgId, studentId, userId);
        return count != null && count > 0;
    }

    @Override
    public boolean guardianAccess(String orgId, String studentId, String userId) {
        Integer count = jdbc.queryForObject("SELECT count(*) FROM guardian_refs WHERE org_id=?::uuid AND student_id=?::uuid AND user_id=?::uuid",
                Integer.class, orgId, studentId, userId);
        return count != null && count > 0;
    }

    @Override
    public List<String> guardianStudentIds(String orgId, String userId) {
        return jdbc.queryForList("SELECT DISTINCT student_id::text FROM guardian_refs WHERE org_id=?::uuid AND user_id=?::uuid",
                String.class, orgId, userId);
    }

    @Override
    public List<String> listStudentIds(String orgId, List<String> schools) {
        if (schools != null && schools.isEmpty()) return List.of();
        List<Object> args = new ArrayList<>();
        args.add(orgId);
        String sql = "SELECT id::text FROM student_refs WHERE org_id=?::uuid AND deleted_at IS NULL"
                + scopeSql("school_id", schools, args) + " LIMIT 500";
        return jdbc.queryForList(sql, String.class, args.toArray());
    }

    @Override
    public FinanceSummary summary(String orgId, List<String> schools) {
        if (schools != null && schools.isEmpty()) return new FinanceSummary(0, 0, 0, 0, 0, 0);
        List<Object> args = new ArrayList<>();
        args.add(orgId);
        String where = "WHERE org_id=?::uuid" + scopeSql("school_id", schools, args);
        return jdbc.queryForObject("SELECT "
                        + "COALESCE(SUM(CASE WHEN status <> 'void' THEN amount - discount_amount - credit_applied ELSE 0 END),0), "
                        + "COALESCE(SUM(CASE WHEN status <> 'void' THEN paid_amount ELSE 0 END),0), "
                        + "COUNT(*) FILTER (WHERE status='unpaid'), COUNT(*) FILTER (WHERE status='partial'), "
                        + "COUNT(*) FILTER (WHERE status='paid') FROM bills " + where,
                (rs, n) -> new FinanceSummary(rs.getInt(1), rs.getInt(2), rs.getInt(1) - rs.getInt(2),
                        rs.getInt(3), rs.getInt(4), rs.getInt(5)), args.toArray());
    }

    @Override
    public List<StudentBill> billsForPaymentLink(String orgId, List<String> schools) {
        return listBills(orgId, schools, null).stream().filter(b -> !"void".equals(b.status())).toList();
    }

    @Override
    public Optional<GatewayCredentials> findGateway(String orgId) {
        List<GatewayCredentials> rows = jdbc.query("SELECT id::text, org_id::text, provider, environment, merchant_id, client_key, "
                        + "server_key_ciphertext, is_active, verified_at, last_error, created_by::text, updated_by::text, created_at, updated_at "
                        + "FROM gateway_credentials WHERE org_id=?::uuid AND provider='midtrans'",
                (rs, n) -> new GatewayCredentials(rs.getString("id"), rs.getString("org_id"), rs.getString("provider"),
                        rs.getString("environment"), rs.getString("merchant_id"), rs.getString("client_key"),
                        rs.getString("server_key_ciphertext"), rs.getBoolean("is_active"),
                        instant(rs.getTimestamp("verified_at")), rs.getString("last_error"),
                        rs.getString("created_by"), rs.getString("updated_by"),
                        instant(rs.getTimestamp("created_at")), instant(rs.getTimestamp("updated_at"))), orgId);
        return rows.stream().findFirst();
    }

    @Override
    public void upsertGateway(GatewayCredentials c) {
        jdbc.update("INSERT INTO gateway_credentials (id, org_id, provider, environment, merchant_id, client_key, "
                        + "server_key_ciphertext, is_active, verified_at, last_error, created_by, updated_by, created_at, updated_at) "
                        + "VALUES (?::uuid,?::uuid,'midtrans',?,?,?,?,?,?,NULL,?::uuid,?::uuid,?,?) "
                        + "ON CONFLICT (org_id, provider) DO UPDATE SET environment=EXCLUDED.environment, merchant_id=EXCLUDED.merchant_id, "
                        + "client_key=EXCLUDED.client_key, server_key_ciphertext=EXCLUDED.server_key_ciphertext, is_active=EXCLUDED.is_active, "
                        + "verified_at=EXCLUDED.verified_at, last_error=NULL, updated_by=EXCLUDED.updated_by, updated_at=EXCLUDED.updated_at",
                c.id(), c.orgId(), c.environment(), c.merchantId(), c.clientKey(), c.serverKeyCiphertext(),
                c.isActive(), ts(c.verifiedAt()), c.createdBy(), c.updatedBy(), ts(c.createdAt()), ts(c.updatedAt()));
    }

    @Override
    public Optional<StudentBill> findPaymentLinkBill(String orgId, String billId) {
        return findBill(orgId, billId).filter(b -> !"void".equals(b.status()));
    }

    @Override
    public boolean payerCanAccessBill(String orgId, String studentId, String userId) {
        return studentOwnedByUser(orgId, studentId, userId) || guardianAccess(orgId, studentId, userId);
    }

    @Override
    public void upsertStudentRef(StudentRef s) {
        jdbc.update("INSERT INTO student_refs (id, org_id, school_id, nis, full_name, user_id) "
                        + "VALUES (?::uuid,?::uuid,?::uuid,?,?,?::uuid) "
                        + "ON CONFLICT (id) DO UPDATE SET org_id=EXCLUDED.org_id, school_id=EXCLUDED.school_id, "
                        + "nis=EXCLUDED.nis, full_name=EXCLUDED.full_name, user_id=EXCLUDED.user_id",
                s.id(), s.orgId(), s.schoolId(), s.nis(), s.fullName(), s.userId());
    }

    @Override
    public void upsertEnrollmentRef(EnrollmentRef e) {
        jdbc.update("INSERT INTO enrollment_refs (id, org_id, school_id, student_id, status, enrolled_at) "
                        + "VALUES (?::uuid,?::uuid,?::uuid,?::uuid,?,?) "
                        + "ON CONFLICT (id) DO UPDATE SET org_id=EXCLUDED.org_id, school_id=EXCLUDED.school_id, "
                        + "student_id=EXCLUDED.student_id, status=EXCLUDED.status, enrolled_at=EXCLUDED.enrolled_at",
                e.id(), e.orgId(), e.schoolId(), e.studentId(), e.status(), e.enrolledAt() == null ? null : Date.valueOf(e.enrolledAt()));
    }

    @Override
    public void upsertGuardianRef(String orgId, String studentId, String userId) {
        jdbc.update("INSERT INTO guardian_refs (id, org_id, student_id, user_id) VALUES (gen_random_uuid(), ?::uuid, ?::uuid, ?::uuid)",
                orgId, studentId, userId);
    }

    @Override
    public void insertGatewayTransaction(GatewayTransaction t) {
        jdbc.update("INSERT INTO gateway_transactions (id, org_id, school_id, student_bill_id, provider, environment, "
                        + "order_id, gross_amount, snap_token, redirect_url, status, created_at, updated_at) "
                        + "VALUES (?::uuid,?::uuid,?::uuid,?::uuid,'midtrans',?,?,?,?,?,?,?,?)",
                t.id(), t.orgId(), t.schoolId(), t.studentBillId(), t.environment(), t.orderId(),
                t.grossAmount(), t.snapToken(), t.redirectUrl(), t.status(), ts(t.createdAt()), ts(t.updatedAt()));
    }

    @Override
    public Optional<GatewayTransaction> findGatewayTransactionByOrderId(String orderId) {
        List<GatewayTransaction> rows = jdbc.query(
                "SELECT id::text, org_id::text, school_id::text, student_bill_id::text, provider, environment, "
                        + "order_id, gross_amount, snap_token, redirect_url, status, created_at, updated_at "
                        + "FROM gateway_transactions WHERE order_id=?",
                (rs, n) -> new GatewayTransaction(rs.getString("id"), rs.getString("org_id"),
                        rs.getString("school_id"), rs.getString("student_bill_id"), rs.getString("provider"),
                        rs.getString("environment"), rs.getString("order_id"), rs.getInt("gross_amount"),
                        rs.getString("snap_token"), rs.getString("redirect_url"), rs.getString("status"),
                        instant(rs.getTimestamp("created_at")), instant(rs.getTimestamp("updated_at"))),
                orderId);
        return rows.stream().findFirst();
    }

    @Override
    public void updateGatewayTransactionStatus(String orgId, String transactionId, String status,
                                               String providerStatus, String paymentId) {
        jdbc.update("UPDATE gateway_transactions SET status=?, provider_status=?, "
                        + "payment_id=COALESCE(?::uuid, payment_id), updated_at=now() "
                        + "WHERE org_id=?::uuid AND id=?::uuid",
                status, providerStatus, paymentId, orgId, transactionId);
    }
}
