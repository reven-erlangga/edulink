package com.edulink.finance.feature.finance.api;

import com.edulink.finance.feature.finance.application.FinanceService;
import com.edulink.finance.feature.finance.application.PaymentGatewayService;
import com.edulink.finance.feature.finance.domain.FinanceModels.*;
import com.edulink.finance.shared.AuthUser;
import jakarta.servlet.http.HttpServletRequest;
import jakarta.validation.Valid;
import jakarta.validation.constraints.NotBlank;
import jakarta.validation.constraints.NotNull;
import jakarta.validation.constraints.Positive;
import java.time.Instant;
import java.util.List;
import java.util.Map;
import org.springframework.http.HttpStatus;
import org.springframework.http.ResponseEntity;
import org.springframework.web.bind.annotation.*;

@RestController
@RequestMapping("/api/v1/finance")
public class BillingController {
    private final FinanceService service;
    private final PaymentGatewayService gatewayService;

    public BillingController(FinanceService service, PaymentGatewayService gatewayService) {
        this.service = service;
        this.gatewayService = gatewayService;
    }

    private AuthUser auth(HttpServletRequest request) {
        return (AuthUser) request.getAttribute(AuthUser.ATTR);
    }

    public record CreateBillTypeRequest(
            @NotBlank String schoolId, @NotBlank String code, @NotBlank String name,
            @NotNull Integer defaultAmount, String frequency) {}

    public record BulkBillRequest(
            @NotBlank String schoolId, @NotBlank String billTypeId, @NotBlank String title,
            @NotBlank String dueDate, String periodMonth, String idempotencyKey) {}

    public record RecordPaymentRequest(
            @NotNull @Positive Integer amount, String method, String referenceNo, String notes) {}

    public record VerifyPaymentRequest(@NotNull Boolean approve, String reason) {}

    public record VoidBillRequest(@NotBlank String reason) {}

    public record VerifyPaymentResponse(
            String id, String orgId, String schoolId, String studentBillId, String studentId,
            int amount, String method, String referenceNo, String status,
            String verifiedBy, Instant verifiedAt, Instant paidAt, String notes,
            Instant createdAt, int unallocatedCredit) {}

    @GetMapping("/bill-types")
    public List<BillType> listBillTypes(HttpServletRequest request) {
        return service.listBillTypes(auth(request));
    }

    @PostMapping("/bill-types")
    public ResponseEntity<BillType> createBillType(HttpServletRequest request, @Valid @RequestBody CreateBillTypeRequest body) {
        BillType created = service.createBillType(auth(request), new FinanceService.CreateBillTypeInput(
                body.schoolId(), body.code(), body.name(), body.defaultAmount(), body.frequency()));
        return ResponseEntity.status(HttpStatus.CREATED).body(created);
    }

    @GetMapping("/bills")
    public List<StudentBill> listBills(HttpServletRequest request, @RequestParam(required = false) String status) {
        return service.listBills(auth(request), status);
    }

    @GetMapping("/payments")
    public List<Payment> listPayments(HttpServletRequest request,
                                      @RequestParam(name = "student_bill_id", required = false) String billId,
                                      @RequestParam(required = false) String status,
                                      @RequestParam(name = "payment_id", required = false) String paymentId) {
        return service.listPayments(auth(request), billId, status, paymentId);
    }

    @GetMapping("/summary")
    public FinanceSummary summary(HttpServletRequest request) {
        return service.summary(auth(request));
    }

    @GetMapping("/my-bills")
    public List<EducationBill> myBills(HttpServletRequest request,
                                       @RequestParam(name = "student_id", required = false) String studentId) {
        return service.myBills(auth(request), studentId);
    }

    @PostMapping("/bills/bulk/preview")
    public BulkBillPreview previewBulk(HttpServletRequest request, @Valid @RequestBody BulkBillRequest body) {
        return service.previewBulkBills(auth(request), new FinanceService.BulkBillInput(
                body.schoolId(), body.billTypeId(), body.title(), body.dueDate(), body.periodMonth(), body.idempotencyKey()));
    }

    @PostMapping("/bills/bulk/generate")
    public BulkBillResult generateBulk(HttpServletRequest request, @Valid @RequestBody BulkBillRequest body) {
        return service.generateBulkBills(auth(request), new FinanceService.BulkBillInput(
                body.schoolId(), body.billTypeId(), body.title(), body.dueDate(), body.periodMonth(), body.idempotencyKey()));
    }

    @PostMapping("/bills/{id}/payments")
    public ResponseEntity<Payment> recordPayment(HttpServletRequest request, @PathVariable String id,
                                                 @Valid @RequestBody RecordPaymentRequest body) {
        Payment payment = service.recordPayment(auth(request), new FinanceService.RecordPaymentInput(
                id, body.amount(), body.method(), body.referenceNo(), body.notes()));
        return ResponseEntity.status(HttpStatus.CREATED).body(payment);
    }

    @PostMapping("/payments/{id}/verify")
    public VerifyPaymentResponse verifyPayment(HttpServletRequest request, @PathVariable String id,
                                               @Valid @RequestBody VerifyPaymentRequest body) {
        PaymentVerification result = service.verifyPayment(auth(request), new FinanceService.VerifyPaymentInput(
                id, body.approve(), body.reason()));
        Payment p = result.payment();
        return new VerifyPaymentResponse(p.id(), p.orgId(), p.schoolId(), p.studentBillId(), p.studentId(),
                p.amount(), p.method(), p.referenceNo(), p.status(), p.verifiedBy(), p.verifiedAt(),
                p.paidAt(), p.notes(), p.createdAt(), result.unallocatedCredit());
    }

    @PostMapping("/bills/{id}/void")
    public Map<String, Object> voidBill(HttpServletRequest request, @PathVariable String id,
                                        @Valid @RequestBody VoidBillRequest body) {
        service.voidBill(auth(request), id, body.reason());
        return Map.of("ok", true);
    }

    @PostMapping("/bills/{id}/payment-link")
    public PaymentLink createPaymentLink(HttpServletRequest request, @PathVariable String id) {
        return gatewayService.createPaymentLink(auth(request), id);
    }
}
