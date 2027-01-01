package com.edulink.finance.feature.finance.application;

import com.edulink.finance.config.FinanceProperties;
import com.edulink.finance.feature.finance.domain.FinanceModels.*;
import com.edulink.finance.shared.ApiException;
import com.edulink.finance.shared.AuthUser;
import com.edulink.finance.shared.SecretCipher;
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
        if (opt.isEmpty()) {
            return new PaymentTestResult(false, "Kredensial Midtrans belum disimpan");
        }
        GatewayCredentials c = opt.get();
        String key = cipher.decrypt(c.serverKeyCiphertext(), user.orgId(), "midtrans", c.environment());
        PaymentGatewayClient.ValidationResult res = client.validateServerKey(key, "production".equals(c.environment()));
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
        GatewayCredentials creds = repo.findGateway(user.orgId())
                .filter(GatewayCredentials::isActive)
                .orElseThrow(() -> ApiException.precondition("Payment gateway tenant belum aktif"));
        String serverKey = cipher.decrypt(creds.serverKeyCiphertext(), user.orgId(), "midtrans", creds.environment());
        String orderId = "EDU-" + bill.id().substring(0, Math.min(8, bill.id().length())) + "-"
                + UUID.randomUUID().toString().replace("-", "").substring(0, 8);
        StudentRef student = repo.findStudentRef(user.orgId(), bill.studentId()).orElse(null);
        String customerName = student == null ? "Siswa" : student.fullName();
        try {
            Map<String, String> resp = client.createSnapTransaction(
                    serverKey, "production".equals(creds.environment()), orderId, due,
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
}
