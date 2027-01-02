package com.edulink.finance.unit;

import static org.junit.jupiter.api.Assertions.*;

import com.edulink.finance.feature.finance.domain.FinanceModels.PaymentAllocation;
import com.edulink.finance.feature.finance.domain.FinanceRules;
import java.time.LocalDate;
import org.junit.jupiter.api.Test;

class FinanceRulesTest {
    @Test
    void proratesMidMonthUsingRemainingDays() {
        // February 2027 has 28 days; enrolled on the 15th -> 14 remaining days.
        assertEquals(50000, FinanceRules.computeProratedAmount(100000, LocalDate.of(2027, 2, 15)));
        assertEquals(100000, FinanceRules.computeProratedAmount(100000, LocalDate.of(2027, 2, 1)));
        assertEquals(0, FinanceRules.computeProratedAmount(0, LocalDate.of(2027, 2, 15)));
    }

    @Test
    void computesNetDueAndStatus() {
        assertEquals(75000, FinanceRules.computeBillNetDue(100000, 5000, 20000));
        assertEquals(0, FinanceRules.computeBillNetDue(10000, 20000, 5000));
        assertEquals("void", FinanceRules.computeBillStatus(100, 0, 0, 0, true));
        assertEquals("paid", FinanceRules.computeBillStatus(100000, 5000, 20000, 75000, false));
        assertEquals("partial", FinanceRules.computeBillStatus(100000, 0, 0, 20000, false));
        assertEquals("unpaid", FinanceRules.computeBillStatus(100000, 0, 0, 0, false));
    }

    @Test
    void allocatesPaymentAndExcessCredit() {
        PaymentAllocation partial = FinanceRules.allocatePayment(100000, 0, 0, 10000, 30000);
        assertEquals(30000, partial.appliedToBill());
        assertEquals(0, partial.excessCredit());
        assertEquals(40000, partial.newPaidAmount());
        assertEquals("partial", partial.newStatus());

        PaymentAllocation over = FinanceRules.allocatePayment(100000, 0, 0, 80000, 50000);
        assertEquals(20000, over.appliedToBill());
        assertEquals(30000, over.excessCredit());
        assertEquals(100000, over.newPaidAmount());
        assertEquals("paid", over.newStatus());

        assertThrows(IllegalArgumentException.class, () -> FinanceRules.allocatePayment(100, 0, 0, 0, 0));
    }
}
