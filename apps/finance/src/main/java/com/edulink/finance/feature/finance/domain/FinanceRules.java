package com.edulink.finance.feature.finance.domain;

import java.math.BigDecimal;
import java.math.RoundingMode;
import java.time.LocalDate;
import java.time.YearMonth;

public final class FinanceRules {
    private FinanceRules() {}

    public static int computeProratedAmount(int monthlyAmount, LocalDate enrollmentDate) {
        if (monthlyAmount <= 0) {
            return 0;
        }
        int daysInMonth = YearMonth.from(enrollmentDate).lengthOfMonth();
        int remainingDays = Math.max(1, daysInMonth - enrollmentDate.getDayOfMonth() + 1);
        BigDecimal ratio = BigDecimal.valueOf(remainingDays)
                .divide(BigDecimal.valueOf(daysInMonth), 10, RoundingMode.HALF_UP);
        return BigDecimal.valueOf(monthlyAmount)
                .multiply(ratio)
                .setScale(0, RoundingMode.HALF_UP)
                .intValue();
    }

    public static int computeBillNetDue(int amount, int discountAmount, int creditApplied) {
        return Math.max(0, amount - Math.max(0, discountAmount) - Math.max(0, creditApplied));
    }

    public static String computeBillStatus(int amount, int discountAmount, int creditApplied,
                                           int paidAmount, boolean isVoid) {
        if (isVoid) {
            return "void";
        }
        int netDue = computeBillNetDue(amount, discountAmount, creditApplied);
        if (paidAmount >= netDue) {
            return "paid";
        }
        if (paidAmount > 0) {
            return "partial";
        }
        return "unpaid";
    }

    public static FinanceModels.PaymentAllocation allocatePayment(
            int amount, int discountAmount, int creditApplied, int currentPaid, int paymentAmount) {
        if (paymentAmount <= 0) {
            throw new IllegalArgumentException("payment amount must be greater than 0");
        }
        int netDue = computeBillNetDue(amount, discountAmount, creditApplied);
        int remaining = Math.max(0, netDue - currentPaid);
        int applied = Math.min(paymentAmount, remaining);
        int excess = Math.max(0, paymentAmount - remaining);
        int newPaid = currentPaid + applied;
        String newStatus = computeBillStatus(amount, discountAmount, creditApplied, newPaid, false);
        return new FinanceModels.PaymentAllocation(applied, excess, newPaid, newStatus);
    }
}
