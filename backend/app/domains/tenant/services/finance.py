"""Finance business-rule services: prorate, void, credit, payment status (plans/07 §7.5)."""
from __future__ import annotations

from dataclasses import dataclass
from datetime import date
from decimal import Decimal, ROUND_HALF_UP
import calendar


def compute_prorated_amount(
    *,
    monthly_amount: int,
    enrollment_date: date,
) -> int:
    """Prorate monthly fee based on remaining days in the enrollment month."""
    if monthly_amount <= 0:
        return 0
    days_in_month = calendar.monthrange(enrollment_date.year, enrollment_date.month)[1]
    remaining_days = max(1, days_in_month - enrollment_date.day + 1)
    ratio = Decimal(remaining_days) / Decimal(days_in_month)
    prorated = (Decimal(monthly_amount) * ratio).quantize(Decimal("1"), rounding=ROUND_HALF_UP)
    return int(prorated)


def compute_bill_net_due(
    *,
    amount: int,
    discount_amount: int = 0,
    credit_applied: int = 0,
) -> int:
    """Net payable amount after discount and credit (never negative)."""
    return max(0, amount - max(0, discount_amount) - max(0, credit_applied))


def compute_bill_status(
    *,
    amount: int,
    discount_amount: int,
    credit_applied: int,
    paid_amount: int,
    is_void: bool = False,
) -> str:
    """Determine canonical bill status: void | paid | partial | unpaid."""
    if is_void:
        return "void"
    net_due = compute_bill_net_due(
        amount=amount,
        discount_amount=discount_amount,
        credit_applied=credit_applied,
    )
    if paid_amount >= net_due:
        return "paid"
    if paid_amount > 0:
        return "partial"
    return "unpaid"


@dataclass(frozen=True)
class PaymentAllocation:
    applied_to_bill: int
    excess_credit: int
    new_paid_amount: int
    new_status: str


def allocate_payment(
    *,
    amount: int,
    discount_amount: int,
    credit_applied: int,
    current_paid: int,
    payment_amount: int,
) -> PaymentAllocation:
    """Apply a payment to a bill; any overpayment becomes student credit."""
    if payment_amount <= 0:
        raise ValueError("payment amount must be greater than 0")
    net_due = compute_bill_net_due(
        amount=amount,
        discount_amount=discount_amount,
        credit_applied=credit_applied,
    )
    remaining = max(0, net_due - current_paid)
    applied = min(payment_amount, remaining)
    excess = max(0, payment_amount - remaining)
    new_paid = current_paid + applied
    new_status = compute_bill_status(
        amount=amount,
        discount_amount=discount_amount,
        credit_applied=credit_applied,
        paid_amount=new_paid,
    )
    return PaymentAllocation(
        applied_to_bill=applied,
        excess_credit=excess,
        new_paid_amount=new_paid,
        new_status=new_status,
    )
