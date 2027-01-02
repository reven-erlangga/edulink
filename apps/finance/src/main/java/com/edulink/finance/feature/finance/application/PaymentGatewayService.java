package com.edulink.finance.feature.finance.application;

import com.edulink.finance.config.FinanceProperties;
import com.edulink.finance.feature.finance.domain.FinanceModels.*;
import com.edulink.finance.feature.finance.domain.FinanceRules;
import com.edulink.finance.feature.finance.domain.MidtransSignature;
import com.edulink.finance.shared.ApiException;
import com.edulink.finance.shared.AuthUser;
import com.edulink.finance.shared.SecretCipher;
import com.fasterxml.jackson.annotation.JsonInclude;
import java.math.BigDecimal;
import java.time.Instant;
import java.util.Map;
import java.util.Optional;
import java.util.UUID;
import org.springframework.stereotype.Service;

@Service
public class PaymentGatewayService {
    private final FinanceRepository repo;
    private final FinanceProperties props;
    private final SecretCipher cipher;
    private final PaymentGatewayClient client;

    public PaymentGatewayService(FinanceRepository repo, FinanceProperties props, SecretCipher cipher, PaymentGatewayClient client) {
        this.repo = repo;
        this.props = props;
        this.cipher = cipher;
        this.client = client;
    }

    public record SaveSettingsInput(String environment, String clientKey, String serverKey, String merchantId, Boolean isActive) {}

    public GatewaySettingsView getSettings(AuthUser user, String subdomain) {
        user.requireOrgAdmin("hanya owner/admin yang dapat mengelola integrasi pembayaran");
        Optional<GatewayCredentials> opt = repo.findGateway(user.orgId());
        String webhookPath = props.getWebhookBasePath() + "/" + (subdomain == null || subdomain.isBlank() ? "tenant" : subdomain);
        if (opt.isEmpty()) {
            String globalKey = trim(props.getMidtrans().getServerKey());
            if (!globalKey.isEmpty()) {
                return new GatewaySettingsView(
                        "midtrans", normalizeEnvironment(props.getMidtrans().getEnvironment()),
                        emptyToNull(props.getMidtrans().getMerchantId()),
                        emptyToNull(props.getMidtrans().getClientKey()),
                        true, "••••••••", true, null, null, webhookPath);
            }
            return new GatewaySettingsView("midtrans", "sandbox", null, null,
                    false, "", false, null, null, webhookPath);
        }
        GatewayCredentials c = opt.get();
        return new GatewaySettingsView(
                c.provider(), c.environment(), c.merchantId(), c.clientKey(),
                c.serverKeyCiphertext() != null && !c.serverKeyCiphertext().isBlank(),
                c.serverKeyCiphertext() != null && !c.serverKeyCiphertext().isBlank() ? "••••••••" : "",
                c.isActive(), c.verifiedAt() == null ? null : c.verifiedAt().toString(),
                c.lastError(), webhookPath);
    }

    public GatewaySettingsView saveSettings(AuthUser user, SaveSettingsInput in, String subdomain) {
        user.requireOrgAdmin("hanya owner/admin yang dapat mengelola integrasi pembayaran");
        String env = FinanceService.trim(in.environment()).toLowerCase();
        if (env.isEmpty()) {
            env = "sandbox";
        }
        if (!env.equals("sandbox") && !env.equals("production")) {
            throw ApiException.badRequest("environment harus sandbox|production");
        }
        String clientKey = FinanceService.trim(in.clientKey());
        if (clientKey.isEmpty()) {
            throw ApiException.badRequest("Client key wajib diisi");
        }
        String serverKey = FinanceService.trim(in.serverKey());
        String ciphertext;
        Optional<GatewayCredentials> existing = repo.findGateway(user.orgId());
        if (!serverKey.isEmpty()) {
            String plain = serverKey;
            PaymentGatewayClient.ValidationResult res = client.validateServerKey(plain, env.equals("production"));
            if (!res.ok()) {
                throw ApiException.badRequest(res.message() == null || res.message().isBlank()
                        ? "Server key tidak valid" : res.message());
            }
            ciphertext = cipher.encrypt(plain, user.orgId(), "midtrans", env);
        } else if (existing.isPresent() && env.equals(existing.get().environment())) {
            String plain = cipher.decrypt(existing.get().serverKeyCiphertext(), user.orgId(), "midtrans", env);
            PaymentGatewayClient.ValidationResult res = client.validateServerKey(plain, env.equals("production"));
            if (!res.ok()) {
                throw ApiException.badRequest(res.message() == null || res.message().isBlank()
                        ? "Server key tidak valid" : res.message());
            }
            ciphertext = existing.get().serverKeyCiphertext();
        } else {
            throw ApiException.badRequest("Server key wajib diisi");
        }
        boolean active = in.isActive() == null || in.isActive();
        Instant now = Instant.now();
        GatewayCredentials creds = new GatewayCredentials(
                existing.map(GatewayCredentials::id).orElseGet(() -> UUID.randomUUID().toString()),
                user.orgId(), "midtrans", env,
                FinanceService.emptyToNull(in.merchantId()), clientKey, ciphertext, active,
                now, null, user.userId(), user.userId(),
                existing.map(GatewayCredentials::createdAt).orElse(now), now);
        repo.upsertGateway(creds);
        return getSettings(user, subdomain);
    }

    public PaymentTestResult testConnection(AuthUser user) {
        user.requireOrgAdmin("hanya owner/admin");
        Optional<GatewayCredentials> opt = repo.findGateway(user.orgId());
        String key;
        String env;
        if (opt.isPresent()) {
            GatewayCredentials c = opt.get();
            env = c.environment();
            key = cipher.decrypt(c.serverKeyCiphertext(), user.orgId(), "midtrans", env);
        } else {
            key = trim(props.getMidtrans().getServerKey());
            env = normalizeEnvironment(props.getMidtrans().getEnvironment());
            if (key.isEmpty()) {
                return new PaymentTestResult(false, "Kredensial Midtrans belum disimpan");
            }
        }
        PaymentGatewayClient.ValidationResult res = client.validateServerKey(key, "production".equals(env));
        return new PaymentTestResult(res.ok(), res.message());
    }

    public PaymentLink createPaymentLink(AuthUser user, String billId) {
        String id = FinanceService.requireUuid(billId, "student_bill_id");
        StudentBill bill = repo.findPaymentLinkBill(user.orgId(), id)
                .orElseThrow(() -> ApiException.notFound("tagihan tidak ditemukan"));
        if (!user.canAccessSchool(bill.schoolId())) {
            throw ApiException.notFound("tagihan tidak ditemukan");
        }
        int due = bill.remainingDue();
        if (due <= 0) {
            throw ApiException.precondition("tagihan sudah lunas");
        }
        boolean allowed = user.isOrgAdmin() || user.hasAnyRole("principal", "treasurer", "finance");
        if (!allowed) {
            allowed = repo.payerCanAccessBill(user.orgId(), bill.studentId(), user.userId());
        }
        if (!allowed) {
            throw ApiException.forbidden("tidak boleh membayar tagihan ini");
        }
        EffectiveGateway creds = effectiveGateway(user.orgId(), true)
                .orElseThrow(() -> ApiException.precondition("Payment gateway tenant belum aktif"));
        String orderId = "EDU-" + bill.id().substring(0, Math.min(8, bill.id().length())) + "-"
                + UUID.randomUUID().toString().replace("-", "").substring(0, 8);
        StudentRef student = repo.findStudentRef(user.orgId(), bill.studentId()).orElse(null);
        String customerName = student == null ? "Siswa" : student.fullName();
        try {
            Map<String, String> resp = client.createSnapTransaction(
                    creds.serverKey(), "production".equals(creds.environment()), orderId, due,
                    customerName, bill.title(), props.getFrontendUrl() + "/finance/bills");
            Instant now = Instant.now();
            GatewayTransaction txn = new GatewayTransaction(
                    UUID.randomUUID().toString(), user.orgId(), bill.schoolId(), bill.id(), "midtrans",
                    creds.environment(), orderId, due, resp.get("token"), resp.get("redirect_url"),
                    "pending", now, now);
            repo.insertGatewayTransaction(txn);
            return new PaymentLink(orderId, resp.get("token"), resp.get("redirect_url"), due, "pending");
        } catch (ApiException ex) {
            throw ex;
        } catch (Exception ex) {
            throw ApiException.badRequest("Gagal membuat transaksi Midtrans: " + ex.getMessage());
        }
    }

    /**
     * Midtrans payment notification webhook. Signature is verified against the
     * tenant's stored (AES-GCM encrypted) Midtrans server key or, when no
     * tenant credential exists, the DopBase-injected FINANCE_MIDTRANS_SERVER_KEY.
     * Captures/settlements record a verified payment and settle the bill;
     * duplicate settlements are idempotent.
     */
    @JsonInclude(JsonInclude.Include.NON_NULL)
    public record MidtransWebhookResult(String status, Boolean duplicate) {}

    public MidtransWebhookResult handleMidtransWebhook(String subdomain, Map<String, Object> body) {
        if (trim(subdomain).isEmpty()) {
            throw ApiException.badRequest("Subdomain tenant wajib diisi");
        }
        if (body == null) {
            throw ApiException.badRequest("Body tidak valid");
        }
        String orderId = text(body.get("order_id"));
        String statusCode = text(body.get("status_code"));
        String grossAmount = text(body.get("gross_amount"));
        String signature = text(body.get("signature_key"));
        String txStatus = text(body.get("transaction_status")).toLowerCase();
        if (orderId.isEmpty() || signature.isEmpty()) {
            throw ApiException.badRequest("Field wajib tidak lengkap");
        }
        GatewayTransaction txn = repo.findGatewayTransactionByOrderId(orderId)
                .orElseThrow(() -> ApiException.notFound("Transaksi tidak ditemukan"));
        String serverKey = resolveWebhookServerKey(txn.orgId());
        if (serverKey == null) {
            throw ApiException.notFound("Kredensial gateway belum ada");
        }
        if (!MidtransSignature.verify(orderId, statusCode, grossAmount, serverKey, signature)) {
            throw ApiException.forbidden("Signature tidak valid");
        }
        boolean settled = txStatus.equals("capture") || txStatus.equals("settlement");
        if ("paid".equals(txn.status()) && settled) {
            return new MidtransWebhookResult("ok", true);
        }
        try {
            if (new BigDecimal(grossAmount.trim()).compareTo(BigDecimal.valueOf(txn.grossAmount())) < 0) {
                throw ApiException.badRequest("Nominal tidak sesuai");
            }
        } catch (NumberFormatException ex) {
            throw ApiException.badRequest("Nominal tidak sesuai");
        }
        String newStatus = settled ? "paid"
                : (txStatus.equals("deny") || txStatus.equals("cancel")
                        || txStatus.equals("expire") || txStatus.equals("failure")) ? "failed" : "pending";
        String paymentId = null;
        if ("paid".equals(newStatus)) {
            int amount = txn.grossAmount();
            StudentBill bill = repo.findBill(txn.orgId(), txn.studentBillId()).orElse(null);
            if (bill != null) {
                Instant now = Instant.now();
                String id = UUID.randomUUID().toString();
                Payment payment = new Payment(id, txn.orgId(), bill.schoolId(), bill.id(), bill.studentId(),
                        amount, "midtrans", orderId, "verified", null, now, now,
                        "Midtrans " + orderId, now);
                repo.insertPayment(payment);
                paymentId = id;
                int newPaid = bill.paidAmount() + amount;
                String billStatus = FinanceRules.computeBillStatus(
                        bill.amount(), bill.discountAmount(), bill.creditApplied(), newPaid, false);
                repo.updateBillPayment(txn.orgId(), bill.id(), newPaid, billStatus);
            }
        }
        repo.updateGatewayTransactionStatus(txn.orgId(), txn.id(), newStatus,
                txStatus.isEmpty() ? null : txStatus, paymentId);
        return new MidtransWebhookResult("ok", null);
    }

    private record EffectiveGateway(String environment, String clientKey, String merchantId,
                                   String serverKey, boolean active) {}

    private Optional<EffectiveGateway> effectiveGateway(String orgId, boolean requireActive) {
        Optional<GatewayCredentials> stored = repo.findGateway(orgId);
        if (stored.isPresent()) {
            GatewayCredentials c = stored.get();
            if (requireActive && !c.isActive()) {
                return Optional.empty();
            }
            String plain = cipher.decrypt(c.serverKeyCiphertext(), orgId, "midtrans", c.environment());
            return Optional.of(new EffectiveGateway(c.environment(), c.clientKey(), c.merchantId(), plain, c.isActive()));
        }
        String globalKey = trim(props.getMidtrans().getServerKey());
        if (globalKey.isEmpty()) {
            return Optional.empty();
        }
        return Optional.of(new EffectiveGateway(
                normalizeEnvironment(props.getMidtrans().getEnvironment()),
                trim(props.getMidtrans().getClientKey()),
                trim(props.getMidtrans().getMerchantId()),
                globalKey, true));
    }

    private String resolveWebhookServerKey(String orgId) {
        Optional<GatewayCredentials> stored = repo.findGateway(orgId);
        if (stored.isPresent()) {
            GatewayCredentials c = stored.get();
            return cipher.decrypt(c.serverKeyCiphertext(), orgId, "midtrans", c.environment());
        }
        String globalKey = trim(props.getMidtrans().getServerKey());
        return globalKey.isEmpty() ? null : globalKey;
    }

    private static String normalizeEnvironment(String raw) {
        return "production".equalsIgnoreCase(trim(raw)) ? "production" : "sandbox";
    }

    private static String emptyToNull(String raw) {
        String v = trim(raw);
        return v.isEmpty() ? null : v;
    }

    private static String trim(String raw) {
        return raw == null ? "" : raw.trim();
    }

    private static String text(Object raw) {
        return raw == null ? "" : String.valueOf(raw);
    }
}
