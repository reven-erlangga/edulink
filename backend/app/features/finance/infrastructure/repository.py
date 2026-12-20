"""Repository feature finance — semua SQL feature ini tinggal di sini (plans/33 §4)."""
from __future__ import annotations

from datetime import date, datetime
from typing import Any

from sqlalchemy import text as sa_text
from sqlalchemy.ext.asyncio import AsyncConnection


async def fetch_bill_types(conn: AsyncConnection) -> list[tuple[Any, ...]]:
    rows = (
        await conn.execute(
            sa_text("SELECT id, school_id, code, name, default_amount, frequency, is_active FROM bill_types ORDER BY name")
        )
    ).all()
    return [tuple(r) for r in rows]


async def fetch_student_bills(conn: AsyncConnection, where: str, params: dict[str, Any]) -> list[tuple[Any, ...]]:
    rows = (
        await conn.execute(
            sa_text(
                f"SELECT id, school_id, student_id, bill_type_id, title, amount, discount_amount, "
                f"credit_applied, paid_amount, due_date, period_month, status, void_reason "
                f"FROM student_bills WHERE {where} ORDER BY due_date DESC LIMIT 200"
            ),
            params,
        )
    ).all()
    return [tuple(r) for r in rows]


async def fetch_bill_payments(conn: AsyncConnection, where: str, params: dict[str, Any]) -> list[tuple[Any, ...]]:
    rows = (await conn.execute(
        sa_text(f"SELECT id, student_bill_id, student_id, amount, method, reference_no, status, paid_at "
                f"FROM payments WHERE {where} ORDER BY paid_at DESC"),
        params,
    )).all()
    return [tuple(r) for r in rows]


async def fetch_finance_summary(conn: AsyncConnection) -> tuple[Any, ...] | None:
    row = (
        await conn.execute(
            sa_text(
                "SELECT "
                "COALESCE(SUM(CASE WHEN status != 'void' THEN amount - discount_amount - credit_applied ELSE 0 END), 0), "
                "COALESCE(SUM(CASE WHEN status != 'void' THEN paid_amount ELSE 0 END), 0), "
                "COUNT(*) FILTER (WHERE status = 'unpaid'), "
                "COUNT(*) FILTER (WHERE status = 'partial'), "
                "COUNT(*) FILTER (WHERE status = 'paid') "
                "FROM student_bills"
            )
        )
    ).first()
    return tuple(row) if row is not None else None


async def fetch_payment_gateway_settings_row(conn: AsyncConnection, organization_id: str) -> tuple[Any, ...] | None:
    r = (await conn.execute(
        sa_text(
            "SELECT provider, environment, merchant_id, client_key, server_key_ciphertext IS NOT NULL, is_active, verified_at, last_error "
            "FROM payment_gateway_credentials WHERE organization_id = :org AND provider = 'midtrans'"
        ),
        {"org": organization_id},
    )).first()
    return tuple(r) if r is not None else None


async def fetch_student_bill_access_by_student_id(conn: AsyncConnection, student_id: str, user_id: str) -> tuple[Any, ...] | None:
    ok = (await conn.execute(sa_text("SELECT 1 FROM students WHERE id = :s AND user_id = :u"), {"s": student_id, "u": user_id})).first()
    return tuple(ok) if ok is not None else None


async def fetch_student_bill_access_by_guardian(conn: AsyncConnection, student_id: str, user_id: str) -> tuple[Any, ...] | None:
    ok = (await conn.execute(sa_text("SELECT 1 FROM student_guardians sg JOIN guardians g ON g.id = sg.guardian_id WHERE sg.student_id = :s AND g.user_id = :u"), {"s": student_id, "u": user_id})).first()
    return tuple(ok) if ok is not None else None


async def fetch_guardian_student_ids(conn: AsyncConnection, user_id: str) -> list[tuple[Any, ...]]:
    rows = (await conn.execute(sa_text("SELECT DISTINCT sg.student_id FROM student_guardians sg JOIN guardians g ON g.id = sg.guardian_id WHERE g.user_id = :u"), {"u": user_id})).all()
    return [tuple(r) for r in rows]


async def fetch_student_id_by_user_id(conn: AsyncConnection, user_id: str) -> Any:
    sid = (await conn.execute(sa_text("SELECT id FROM students WHERE user_id = :u AND deleted_at IS NULL LIMIT 1"), {"u": user_id})).scalar()
    return sid


async def fetch_student_ids_limited(conn: AsyncConnection) -> list[tuple[Any, ...]]:
    rows = (await conn.execute(sa_text("SELECT id FROM students WHERE deleted_at IS NULL LIMIT 500"))).all()
    return [tuple(r) for r in rows]


async def fetch_unpaid_bills_for_students(conn: AsyncConnection, ids: list[str]) -> list[tuple[Any, ...]]:
    rows = (await conn.execute(
        sa_text(
            "SELECT b.id, b.title, b.student_id, st.full_name, GREATEST(b.amount - b.discount_amount - b.credit_applied - b.paid_amount, 0) AS due, b.due_date "
            "FROM student_bills b JOIN students st ON st.id = b.student_id "
            "WHERE b.student_id = ANY(CAST(:ids AS uuid[])) AND b.status IN ('unpaid','partial') "
            "ORDER BY b.due_date NULLS LAST, b.title"
        ),
        {"ids": ids},
    )).all()
    return [tuple(r) for r in rows]


async def insert_bill_type(
    conn: AsyncConnection,
    bill_type_id: str,
    school_id: str,
    code: str,
    name: str,
    default_amount: int,
    frequency: str,
) -> None:
    await conn.execute(
        sa_text(
            "INSERT INTO bill_types (id, school_id, code, name, default_amount, frequency) "
            "VALUES (:id, :sc, :c, :n, :amt, :freq)"
        ),
        {"id": bill_type_id, "sc": school_id, "c": code, "n": name, "amt": default_amount, "freq": frequency},
    )


async def fetch_bill_type_amount_and_school(conn: AsyncConnection, bill_type_id: str) -> tuple[Any, ...] | None:
    bt = (await conn.execute(
        sa_text("SELECT default_amount, school_id FROM bill_types WHERE id = :id"),
        {"id": bill_type_id},
    )).first()
    return tuple(bt) if bt is not None else None


async def fetch_students_with_enrollment_for_preview(conn: AsyncConnection, school_id: str) -> list[tuple[Any, ...]]:
    rows = (await conn.execute(
        sa_text("SELECT s.id, s.nis, s.full_name, e.enrolled_at FROM students s "
                "LEFT JOIN enrollments e ON e.student_id = s.id AND e.school_id = :sc AND e.status = 'active' "
                "WHERE s.current_school_id = :sc AND s.deleted_at IS NULL ORDER BY s.nis"),
        {"sc": school_id},
    )).all()
    return [tuple(r) for r in rows]


async def fetch_existing_bill_student_ids(conn: AsyncConnection, school_id: str, bill_type_id: str, period_month: str) -> list[tuple[Any, ...]]:
    ex = (await conn.execute(
        sa_text("SELECT student_id FROM student_bills WHERE school_id = :s AND bill_type_id = :bt AND period_month = :pm"),
        {"s": school_id, "bt": bill_type_id, "pm": period_month},
    )).all()
    return [tuple(r) for r in ex]


async def fetch_bulk_bill_run_by_key(conn: AsyncConnection, key: str) -> tuple[Any, ...] | None:
    prev = (await conn.execute(
        sa_text("SELECT created_count, skipped_count, total FROM bulk_bill_runs WHERE idempotency_key = :k"),
        {"k": key},
    )).first()
    return tuple(prev) if prev is not None else None


async def fetch_students_with_enrollment_for_bulk(conn: AsyncConnection, school_id: str) -> list[tuple[Any, ...]]:
    rows = (await conn.execute(
        sa_text("SELECT s.id, s.nis, e.enrolled_at FROM students s "
                "LEFT JOIN enrollments e ON e.student_id = s.id AND e.school_id = :sc AND e.status = 'active' "
                "WHERE s.current_school_id = :sc AND s.deleted_at IS NULL ORDER BY s.nis"),
        {"sc": school_id},
    )).all()
    return [tuple(r) for r in rows]


async def insert_generated_student_bill(
    conn: AsyncConnection,
    bill_id: str,
    school_id: str,
    student_id: str,
    bill_type_id: str,
    title: str,
    amount: int,
    due_date: date,
    period_month: str | None,
) -> None:
    await conn.execute(
        sa_text(
            "INSERT INTO student_bills (id, school_id, student_id, bill_type_id, title, amount, due_date, period_month, status) "
            "VALUES (:id, :sc, :st, :bt, :t, :amt, :due, :pm, 'unpaid')"
        ),
        {"id": bill_id, "sc": school_id, "st": student_id,
         "bt": bill_type_id, "t": title, "amt": amount,
         "due": due_date, "pm": period_month},
    )


async def insert_bulk_bill_run(
    conn: AsyncConnection,
    run_id: str,
    key: str,
    school_id: str,
    bill_type_id: str,
    title: str,
    due_date: date,
    period_month: str | None,
    total: int,
    created_count: int,
    skipped_count: int,
    created_by: str,
) -> None:
    await conn.execute(
        sa_text("INSERT INTO bulk_bill_runs (id, idempotency_key, school_id, bill_type_id, title, due_date, period_month, total, created_count, skipped_count, status, created_by) "
                "VALUES (:id, :k, :s, :bt, :t, :due, :pm, :tot, :c, :sk, 'completed', :by) "
                "ON CONFLICT (idempotency_key) DO NOTHING"),
        {"id": run_id, "k": key, "s": school_id, "bt": bill_type_id,
         "t": title, "due": due_date, "pm": period_month, "tot": total,
         "c": created_count, "sk": skipped_count, "by": created_by},
    )


async def fetch_bill_school_student_status(conn: AsyncConnection, bill_id: str) -> tuple[Any, ...] | None:
    bill = (await conn.execute(
        sa_text("SELECT school_id, student_id, status FROM student_bills WHERE id = :id"),
        {"id": bill_id},
    )).first()
    return tuple(bill) if bill is not None else None


async def insert_payment(
    conn: AsyncConnection,
    payment_id: str,
    school_id: str,
    student_bill_id: str,
    student_id: str,
    amount: int,
    method: str,
    reference_no: str | None,
    paid_at: datetime,
    notes: str | None,
) -> None:
    await conn.execute(
        sa_text(
            "INSERT INTO payments (id, school_id, student_bill_id, student_id, amount, method, reference_no, status, paid_at, notes) "
            "VALUES (:id, :sc, :bid, :st, :amt, :m, :ref, 'pending', :now, :n)"
        ),
        {"id": payment_id, "sc": school_id, "bid": student_bill_id,
         "st": student_id, "amt": amount, "m": method, "ref": reference_no,
         "now": paid_at, "n": notes},
    )


async def fetch_payment_by_id(conn: AsyncConnection, payment_id: str) -> tuple[Any, ...] | None:
    p = (await conn.execute(
        sa_text("SELECT id, school_id, student_bill_id, student_id, amount, method, reference_no, status, paid_at "
                "FROM payments WHERE id = :id"),
        {"id": payment_id},
    )).first()
    return tuple(p) if p is not None else None


async def fetch_bill_amounts_by_id(conn: AsyncConnection, bill_id: str) -> tuple[Any, ...] | None:
    bill = (await conn.execute(
        sa_text("SELECT amount, discount_amount, credit_applied, paid_amount, status "
                "FROM student_bills WHERE id = :id"),
        {"id": bill_id},
    )).first()
    return tuple(bill) if bill is not None else None


async def update_student_bill_paid_amount(conn: AsyncConnection, paid_amount: int, status: str, bill_id: str) -> None:
    await conn.execute(
        sa_text("UPDATE student_bills SET paid_amount = :paid, status = :st, updated_at = now() WHERE id = :id"),
        {"paid": paid_amount, "st": status, "id": bill_id},
    )


async def fetch_other_unpaid_bills_for_student(conn: AsyncConnection, student_id: str, current_bill_id: str) -> list[tuple[Any, ...]]:
    others = (await conn.execute(
        sa_text("SELECT id, amount, discount_amount, credit_applied, paid_amount FROM student_bills "
                "WHERE student_id = :st AND status IN ('unpaid','partial') AND id <> :cur "
                "ORDER BY due_date, created_at LIMIT 20"),
        {"st": student_id, "cur": current_bill_id},
    )).all()
    return [tuple(r) for r in others]


async def update_payment_verified(conn: AsyncConnection, user_id: str, verified_at: datetime, payment_id: str, extra: str) -> None:
    await conn.execute(
        sa_text("UPDATE payments SET status = 'verified', verified_by = :u, verified_at = :now, "
                "notes = COALESCE(notes,'') || :extra WHERE id = :id"),
        {"u": user_id, "now": verified_at, "id": payment_id,
         "extra": extra},
    )


async def update_payment_rejected(conn: AsyncConnection, user_id: str, verified_at: datetime, reason: str, payment_id: str) -> None:
    await conn.execute(
        sa_text("UPDATE payments SET status = 'rejected', verified_by = :u, verified_at = :now, notes = :r WHERE id = :id"),
        {"u": user_id, "now": verified_at, "r": reason, "id": payment_id},
    )


async def fetch_bill_school_and_paid(conn: AsyncConnection, bill_id: str) -> tuple[Any, ...] | None:
    b = (await conn.execute(
        sa_text("SELECT school_id, paid_amount FROM student_bills WHERE id = :id"),
        {"id": bill_id},
    )).first()
    return tuple(b) if b is not None else None


async def void_student_bill(conn: AsyncConnection, status: str, reason: str, bill_id: str) -> None:
    await conn.execute(
        sa_text("UPDATE student_bills SET status = :st, void_reason = :r, updated_at = now() WHERE id = :id"),
        {"st": status, "r": reason, "id": bill_id},
    )


async def fetch_gateway_server_key_and_environment(conn: AsyncConnection, organization_id: str) -> tuple[Any, ...] | None:
    existing = (await conn.execute(
        sa_text("SELECT server_key_ciphertext, environment FROM payment_gateway_credentials WHERE organization_id = :org AND provider = 'midtrans'"),
        {"org": organization_id},
    )).first()
    return tuple(existing) if existing is not None else None


async def upsert_payment_gateway_credentials(
    conn: AsyncConnection,
    credential_id: str,
    organization_id: str,
    environment: str,
    merchant_id: str | None,
    client_key: str,
    server_key_ciphertext: str,
    is_active: bool,
    verified_at: datetime,
    user_id: str,
) -> None:
    await conn.execute(
        sa_text(
            "INSERT INTO payment_gateway_credentials (id, organization_id, provider, environment, merchant_id, client_key, "
            "server_key_ciphertext, is_active, verified_at, last_error, created_by, updated_by, created_at, updated_at) "
            "VALUES (:id, :org, 'midtrans', :env, :mid, :ck, :cipher, :active, :now, NULL, :u, :u, :now, :now) "
            "ON CONFLICT (organization_id, provider) DO UPDATE SET environment = EXCLUDED.environment, merchant_id = EXCLUDED.merchant_id, "
            "client_key = EXCLUDED.client_key, server_key_ciphertext = EXCLUDED.server_key_ciphertext, is_active = EXCLUDED.is_active, "
            "verified_at = EXCLUDED.verified_at, last_error = NULL, updated_by = EXCLUDED.updated_by, updated_at = EXCLUDED.updated_at"
        ),
        {"id": credential_id, "org": organization_id, "env": environment, "mid": merchant_id,
         "ck": client_key, "cipher": server_key_ciphertext, "active": is_active, "now": verified_at, "u": user_id},
    )


async def fetch_gateway_environment_and_server_key(conn: AsyncConnection, organization_id: str) -> tuple[Any, ...] | None:
    row = (await conn.execute(
        sa_text("SELECT environment, server_key_ciphertext FROM payment_gateway_credentials WHERE organization_id = :org AND provider = 'midtrans'"),
        {"org": organization_id},
    )).first()
    return tuple(row) if row is not None else None


async def fetch_bill_for_payment_link(conn: AsyncConnection, bill_id: str) -> tuple[Any, ...] | None:
    bill = (await conn.execute(
        sa_text(
            "SELECT b.id, b.school_id, b.student_id, b.title, "
            "GREATEST(b.amount - b.discount_amount - b.credit_applied - b.paid_amount, 0) AS due, "
            "st.full_name FROM student_bills b JOIN students st ON st.id = b.student_id "
            "WHERE b.id = :id AND b.status <> 'void'"
        ),
        {"id": bill_id},
    )).first()
    return tuple(bill) if bill is not None else None


async def fetch_bill_payer_access(conn: AsyncConnection, student_id: str, user_id: str) -> tuple[Any, ...] | None:
    own = (await conn.execute(
        sa_text("SELECT 1 FROM students WHERE id = :st AND user_id = :u UNION ALL "
                "SELECT 1 FROM student_guardians sg JOIN guardians g ON g.id = sg.guardian_id "
                "WHERE sg.student_id = :st AND g.user_id = :u LIMIT 1"),
        {"st": student_id, "u": user_id},
    )).first()
    return tuple(own) if own is not None else None


async def fetch_gateway_credentials_for_link(conn: AsyncConnection, organization_id: str) -> tuple[Any, ...] | None:
    cred = (await conn.execute(
        sa_text("SELECT environment, server_key_ciphertext, is_active FROM payment_gateway_credentials WHERE organization_id = :org AND provider = 'midtrans'"),
        {"org": organization_id},
    )).first()
    return tuple(cred) if cred is not None else None


async def insert_payment_gateway_transaction(
    conn: AsyncConnection,
    transaction_id: str,
    school_id: str,
    organization_id: str,
    student_bill_id: str,
    environment: str,
    order_id: str,
    gross_amount: int,
    snap_token: str | None,
    redirect_url: str | None,
) -> None:
    await conn.execute(
        sa_text(
            "INSERT INTO payment_gateway_transactions (id, school_id, organization_id, student_bill_id, provider, environment, order_id, gross_amount, snap_token, redirect_url, status, created_at, updated_at) "
            "VALUES (:id, :sc, :org, :bill, 'midtrans', :env, :oid, :amt, :tok, :url, 'pending', now(), now())"
        ),
        {"id": transaction_id, "sc": school_id, "org": organization_id, "bill": student_bill_id,
         "env": environment, "oid": order_id, "amt": gross_amount, "tok": snap_token, "url": redirect_url},
    )
