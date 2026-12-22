"""Repository feature people — semua SQL feature ini tinggal di sini (plans/33 §4).

Teks SQL dipindah verbatim dari `app.features.people.api.resolvers`; hanya
lokasi yang berubah. Fungsi async menerima `AsyncConnection`, fungsi sync
(aktivasi kode, owner conn) menerima `Connection` sinkron.
"""
from __future__ import annotations

import uuid
from typing import Any

from sqlalchemy import Connection
from sqlalchemy import text as sa_text
from sqlalchemy.ext.asyncio import AsyncConnection

# ---------------------------------------------------------------- students --

async def fetch_students(
    conn: AsyncConnection,
    search: str | None,
    limit: int,
    scope_sql: str,
    scope_params: dict[str, Any],
    has_org_role: bool,
    accessible_school_ids: list[str],
) -> list[dict[str, Any]]:
    base = (
        "SELECT id, nis, full_name, current_school_id FROM students "
        "WHERE deleted_at IS NULL AND (CAST(:q AS text) IS NULL OR full_name ILIKE :pat OR nis ILIKE :pat)"
    )
    if scope_sql:
        # scope terbatas (teacher/student/parent) — school filter implisit di scope
        q = base + " AND " + scope_sql + " ORDER BY nis LIMIT :lim"
        params = {**scope_params, "q": search, "pat": f"%{search or ''}%", "lim": limit}
    elif has_org_role:
        # org-level: semua students dalam org (RLS org filter)
        q = base + " ORDER BY nis LIMIT :lim"
        params = {"q": search, "pat": f"%{search or ''}%", "lim": limit}
    else:
        # school-staff: batasi ke sekolah dalam snapshot
        q = base + " AND current_school_id = ANY(:sids) ORDER BY nis LIMIT :lim"
        params = {"sids": accessible_school_ids or ["00000000-0000-0000-0000-000000000000"],
                   "q": search, "pat": f"%{search or ''}%", "lim": limit}
    rows = (await conn.execute(sa_text(q), params)).mappings().all()
    return [dict(r) for r in rows]


async def fetch_students_for_export(
    conn: AsyncConnection, organization_id: str, school_id: str | None, school_ids: list[str]
) -> list[dict[str, Any]]:
    """Semua kolom yang bisa di-import kembali (round-trip export→import, plans/06 #9)."""
    if school_id:
        where = "s.current_school_id = CAST(:sc AS uuid)"
        params: dict[str, Any] = {"org": organization_id, "sc": school_id}
    else:
        where = "s.current_school_id = ANY(CAST(:sids AS uuid[]))"
        params = {"org": organization_id, "sids": school_ids or ["00000000-0000-0000-0000-0000-0000-000000000000"]}
    rows = (await conn.execute(
        sa_text(
            "SELECT s.nis, s.nisn, s.full_name, s.gender, s.birth_date, s.birth_place, s.address, "
            "s.religion, s.entry_year, c.name AS class_name, g.full_name AS guardian_name, "
            "g.phone AS guardian_phone, g.relationship AS guardian_relationship "
            "FROM students s "
            "LEFT JOIN LATERAL (SELECT cl.name FROM enrollments e JOIN classes cl ON cl.id = e.class_id "
            "  WHERE e.student_id = s.id ORDER BY e.enrolled_at DESC LIMIT 1) c ON true "
            "LEFT JOIN LATERAL (SELECT gd.full_name, gd.phone, gd.relationship FROM student_guardians sg "
            "  JOIN guardians gd ON gd.id = sg.guardian_id WHERE sg.student_id = s.id ORDER BY sg.is_primary DESC, sg.created_at LIMIT 1) g ON true "
            f"WHERE s.organization_id = :org AND s.deleted_at IS NULL AND {where} ORDER BY s.nis"
        ),
        params,
    )).mappings().all()
    return [dict(r) for r in rows]


async def fetch_guardians(conn: AsyncConnection) -> list[dict[str, Any]]:
    rows = (await conn.execute(
        sa_text(
            "SELECT id, full_name, phone, relationship FROM guardians "
            "WHERE deleted_at IS NULL ORDER BY full_name LIMIT 200"
        )
    )).mappings().all()
    return [dict(r) for r in rows]


async def fetch_teachers(
    conn: AsyncConnection,
    has_org_role: bool,
    accessible_school_ids: list[str],
) -> list[dict[str, Any]]:
    if has_org_role:
        q = (
            "SELECT t.id, t.user_id, u.full_name, u.email, t.nip FROM teachers t "
            "JOIN users u ON u.id = t.user_id WHERE t.is_active ORDER BY u.full_name LIMIT 200"
        )
        params: dict[str, object] = {}
    else:
        q = (
            "SELECT t.id, t.user_id, u.full_name, u.email, t.nip FROM teachers t "
            "JOIN users u ON u.id = t.user_id WHERE t.is_active AND EXISTS ("
            "SELECT 1 FROM user_roles ur WHERE ur.user_id = t.user_id AND ur.role = 'teacher' "
            "AND ur.school_id = ANY(:sids) AND ur.is_active) ORDER BY u.full_name LIMIT 200"
        )
        params = {"sids": accessible_school_ids or ["00000000-0000-0000-0000-000000000000"]}
    rows = (await conn.execute(sa_text(q), params)).mappings().all()
    return [dict(r) for r in rows]


async def fetch_guardian_links(conn: AsyncConnection, student_id: str) -> list[dict[str, Any]]:
    rows = (await conn.execute(
        sa_text(
            "SELECT g.id, g.full_name, g.phone, g.relationship "
            "FROM guardians g JOIN student_guardians sg ON sg.guardian_id = g.id "
            "WHERE sg.student_id = :s AND g.deleted_at IS NULL"
        ),
        {"s": student_id},
    )).mappings().all()
    return [dict(r) for r in rows]


async def fetch_student_detail_row(
    conn: AsyncConnection,
    student_id: str,
    scope_sql: str,
    scope_params: dict[str, Any],
) -> dict[str, Any] | None:
    q = ("SELECT id, nis, nisn, full_name, gender, birth_date, current_school_id, preferred_name FROM students "
         "WHERE id = :s AND deleted_at IS NULL")
    if scope_sql:
        q += " AND " + scope_sql
    row = (await conn.execute(sa_text(q), {"s": student_id, **scope_params})).mappings().first()
    return dict(row) if row is not None else None


async def fetch_student_enrollments(conn: AsyncConnection, student_id: str) -> list[dict[str, Any]]:
    rows = (await conn.execute(
        sa_text("SELECT e.id, e.student_id, s.nis, s.full_name, e.class_id, c.name, e.academic_year_id, e.status "
                "FROM enrollments e JOIN students s ON s.id = e.student_id "
                "JOIN classes c ON c.id = e.class_id WHERE e.student_id = :s ORDER BY e.enrolled_at DESC"),
        {"s": student_id},
    )).mappings().all()
    return [dict(r) for r in rows]


async def fetch_activation_codes(conn: AsyncConnection, status: str | None) -> list[dict[str, Any]]:
    params: dict[str, Any] = {}
    where = "TRUE"
    if status:
        where = "ac.status = :st"
        params["st"] = status
    rows = (await conn.execute(
        sa_text(
            f"SELECT ac.code, ac.role, ac.status, s.nis, ac.expires_at "
            f"FROM activation_codes ac LEFT JOIN students s ON s.id = ac.target_id "
            f"WHERE {where} ORDER BY ac.created_at DESC LIMIT 200"
        ),
        params,
    )).mappings().all()
    return [dict(r) for r in rows]


async def fetch_student_import_jobs(conn: AsyncConnection, limit: int) -> list[dict[str, Any]]:
    rows = (await conn.execute(
        sa_text("SELECT id, filename, status, total, created_count, updated_count, skipped_count, created_at "
                "FROM student_import_jobs ORDER BY created_at DESC LIMIT :lim"),
        {"lim": min(limit, 50)},
    )).mappings().all()
    return [dict(r) for r in rows]


async def fetch_my_children(conn: AsyncConnection, user_id: str) -> list[dict[str, Any]]:
    rows = (await conn.execute(
        sa_text("SELECT s.id, s.nis, s.full_name, s.current_school_id FROM students s "
                "JOIN student_guardians sg ON sg.student_id = s.id "
                "JOIN guardians g ON g.id = sg.guardian_id "
                "WHERE g.user_id = :u AND s.deleted_at IS NULL ORDER BY s.full_name"),
        {"u": user_id},
    )).mappings().all()
    return [dict(r) for r in rows]


async def student_nis_exists(conn: AsyncConnection, organization_id: str, nis: str) -> Any:
    return (await conn.execute(
        sa_text("SELECT 1 FROM students WHERE organization_id = :o AND nis = :n"),
        {"o": organization_id, "n": nis},
    )).scalar()


async def insert_student(
    conn: AsyncConnection,
    student_id: uuid.UUID,
    organization_id: str,
    school_id: str | None,
    nis: str,
    full_name: str,
    gender: str | None,
) -> None:
    await conn.execute(
        sa_text(
            "INSERT INTO students (id, organization_id, current_school_id, nis, full_name, gender) "
            "VALUES (:id, :o, :s, :n, :fn, :g)"
        ),
        {"id": student_id, "o": organization_id,
         "s": school_id, "n": nis,
         "fn": full_name, "g": gender},
    )


async def insert_guardian(
    conn: AsyncConnection,
    guardian_id: uuid.UUID,
    organization_id: str,
    full_name: str,
    phone: str | None,
    relationship: str | None,
    occupation: str | None,
) -> None:
    await conn.execute(
        sa_text(
            "INSERT INTO guardians (id, organization_id, full_name, phone, relationship, occupation) "
            "VALUES (:id, :o, :n, :p, :r, :oc)"
        ),
        {"id": guardian_id, "o": organization_id, "n": full_name,
         "p": phone, "r": relationship, "oc": occupation},
    )


async def fetch_student_school_row(conn: AsyncConnection, student_id: str) -> dict[str, Any] | None:
    row = (await conn.execute(
        sa_text("SELECT current_school_id FROM students WHERE id = :s"),
        {"s": student_id},
    )).mappings().first()
    return dict(row) if row is not None else None


async def fetch_guardian_organization_row(conn: AsyncConnection, guardian_id: str) -> dict[str, Any] | None:
    row = (await conn.execute(
        sa_text("SELECT organization_id FROM guardians WHERE id = :g"),
        {"g": guardian_id},
    )).mappings().first()
    return dict(row) if row is not None else None


async def insert_activation_code(
    conn: AsyncConnection,
    organization_id: str,
    school_id: Any,
    code: str,
    role: str,
    target_id: str | None,
    issued_by: str,
) -> None:
    await conn.execute(
        sa_text(
            "INSERT INTO activation_codes (id, organization_id, school_id, code, role, target_id, issued_by, expires_at) "
            "VALUES (:id, :o, :s, :c, :r, :t, :by, now() + interval '7 days')"
        ),
        {"id": uuid.uuid4(), "o": organization_id,
         "s": school_id, "c": code, "r": role,
         "t": target_id,
         "by": issued_by},
    )


async def upsert_student_guardian_link(
    conn: AsyncConnection,
    organization_id: str,
    student_id: str,
    guardian_id: str,
    is_primary: bool,
) -> None:
    await conn.execute(
        sa_text(
            "INSERT INTO student_guardians (id, organization_id, student_id, guardian_id, is_primary) "
            "VALUES (:id, :o, :s, :g, :p) ON CONFLICT (student_id, guardian_id) DO UPDATE SET is_primary = EXCLUDED.is_primary"
        ),
        {"id": uuid.uuid4(), "o": organization_id,
         "s": student_id, "g": guardian_id, "p": is_primary},
    )


async def delete_student_guardian_link(conn: AsyncConnection, student_id: str, guardian_id: str) -> None:
    await conn.execute(
        sa_text("DELETE FROM student_guardians WHERE student_id = :s AND guardian_id = :g"),
        {"s": student_id, "g": guardian_id},
    )


async def execute_update_student(conn: AsyncConnection, sets: list[str], params: dict[str, Any]) -> int:
    res = await conn.execute(
        sa_text(f"UPDATE students SET {', '.join(sets)}, updated_at = now() "
                f"WHERE id = :s AND organization_id = :o AND deleted_at IS NULL"),
        params,
    )
    return res.rowcount or 0


async def has_unpaid_student_bills(conn: AsyncConnection, student_id: str) -> Any:
    return (await conn.execute(
        sa_text("SELECT 1 FROM student_bills WHERE student_id = :s AND status IN ('unpaid','partial') LIMIT 1"),
        {"s": student_id},
    )).scalar()


async def soft_delete_student(conn: AsyncConnection, student_id: str, organization_id: str) -> int:
    res = await conn.execute(
        sa_text("UPDATE students SET deleted_at = now() WHERE id = :s AND organization_id = :o AND deleted_at IS NULL"),
        {"s": student_id, "o": organization_id},
    )
    return res.rowcount or 0


async def fetch_user_organization_row(conn: AsyncConnection, user_id: str) -> dict[str, Any] | None:
    row = (await conn.execute(
        sa_text("SELECT organization_id FROM users WHERE id = :u"),
        {"u": user_id},
    )).mappings().first()
    return dict(row) if row is not None else None


async def teacher_exists_by_user(conn: AsyncConnection, organization_id: str, user_id: str) -> Any:
    return (await conn.execute(
        sa_text("SELECT 1 FROM teachers WHERE organization_id = :o AND user_id = :u"),
        {"o": organization_id, "u": user_id},
    )).scalar()


async def teacher_exists_by_nip(conn: AsyncConnection, organization_id: str, nip: str) -> Any:
    return (await conn.execute(
        sa_text("SELECT 1 FROM teachers WHERE organization_id = :o AND nip = :n"),
        {"o": organization_id, "n": nip},
    )).scalar()


async def insert_teacher(
    conn: AsyncConnection,
    teacher_id: uuid.UUID,
    organization_id: str,
    user_id: str,
    nip: str | None,
) -> None:
    await conn.execute(
        sa_text("INSERT INTO teachers (id, organization_id, user_id, nip) VALUES (:id, :o, :u, :n)"),
        {"id": teacher_id, "o": organization_id, "u": user_id, "n": nip},
    )


async def fetch_existing_student_nis(conn: AsyncConnection, organization_id: str) -> list[dict[str, Any]]:
    rows = (await conn.execute(
        sa_text("SELECT nis FROM students WHERE organization_id = :o AND deleted_at IS NULL"),
        {"o": organization_id},
    )).mappings().all()
    return [dict(r) for r in rows]


async def fetch_academic_year_school_row(conn: AsyncConnection, academic_year_id: str) -> dict[str, Any] | None:
    row = (await conn.execute(
        sa_text("SELECT school_id FROM academic_years WHERE id = :a"),
        {"a": academic_year_id},
    )).mappings().first()
    return dict(row) if row is not None else None


async def fetch_classes_for_year(
    conn: AsyncConnection, school_id: str, academic_year_id: str
) -> list[dict[str, Any]]:
    rows = (await conn.execute(
        sa_text("SELECT id, lower(name) FROM classes WHERE school_id = :s AND academic_year_id = :a"),
        {"s": school_id, "a": academic_year_id},
    )).mappings().all()
    return [dict(r) for r in rows]


async def update_student_on_import(
    conn: AsyncConnection,
    organization_id: str,
    school_id: str,
    nis: str,
    full_name: str,
    gender: str | None,
    birth_date: Any,
    birth_place: str | None,
    address: str | None,
) -> None:
    await conn.execute(
        sa_text("UPDATE students SET full_name = :fn, gender = :g, birth_date = :bd, "
                "birth_place = :bp, address = :ad, current_school_id = :s, updated_at = now() "
                "WHERE organization_id = :o AND nis = :n AND deleted_at IS NULL"),
        {"fn": full_name, "g": gender, "bd": birth_date,
         "bp": birth_place, "ad": address,
         "s": school_id, "o": organization_id, "n": nis},
    )


async def insert_student_on_import(
    conn: AsyncConnection,
    student_id: uuid.UUID,
    organization_id: str,
    school_id: str,
    nis: str,
    full_name: str,
    gender: str | None,
    birth_date: Any,
    birth_place: str | None,
    address: str | None,
) -> None:
    await conn.execute(
        sa_text("INSERT INTO students (id, organization_id, current_school_id, nis, full_name, gender, "
                "birth_date, birth_place, address) VALUES (:id, :o, :s, :n, :fn, :g, :bd, :bp, :ad)"),
        {"id": student_id, "o": organization_id, "s": school_id,
         "n": nis, "fn": full_name, "g": gender,
         "bd": birth_date, "bp": birth_place, "ad": address},
    )


async def insert_enrollment_on_import(
    conn: AsyncConnection,
    school_id: str,
    student_id: uuid.UUID,
    class_id: str,
    academic_year_id: str,
) -> None:
    await conn.execute(
        sa_text("INSERT INTO enrollments (id, school_id, student_id, class_id, academic_year_id) "
                "VALUES (:id, :s, :st, :c, :a) "
                "ON CONFLICT (student_id, academic_year_id, school_id) DO UPDATE SET class_id = EXCLUDED.class_id"),
        {"id": uuid.uuid4(), "s": school_id, "st": student_id, "c": class_id, "a": academic_year_id},
    )


async def insert_guardian_on_import(
    conn: AsyncConnection,
    guardian_id: uuid.UUID,
    organization_id: str,
    full_name: str,
    phone: str | None,
    relationship: str | None,
) -> None:
    await conn.execute(
        sa_text("INSERT INTO guardians (id, organization_id, full_name, phone, relationship) "
                "VALUES (:id, :o, :n, :p, :r)"),
        {"id": guardian_id, "o": organization_id, "n": full_name,
         "p": phone, "r": relationship},
    )


async def insert_student_guardian_on_import(
    conn: AsyncConnection,
    organization_id: str,
    student_id: uuid.UUID,
    guardian_id: uuid.UUID,
) -> None:
    await conn.execute(
        sa_text("INSERT INTO student_guardians (id, organization_id, student_id, guardian_id, is_primary) "
                "VALUES (:id, :o, :s, :g, true) ON CONFLICT (student_id, guardian_id) DO NOTHING"),
        {"id": uuid.uuid4(), "o": organization_id, "s": student_id, "g": guardian_id},
    )


async def insert_import_job(
    conn: AsyncConnection,
    organization_id: str,
    school_id: str,
    academic_year_id: str,
    filename: str | None,
    total: int,
    created_count: int,
    updated_count: int,
    skipped_count: int,
    duplicate_mode: str,
    created_by: str,
) -> None:
    await conn.execute(
        sa_text("INSERT INTO student_import_jobs (id, organization_id, school_id, academic_year_id, filename, "
                "status, total, created_count, updated_count, skipped_count, duplicate_mode, errors_json, created_by) "
                "VALUES (:id, :o, :s, :a, :f, 'completed', :t, :c, :u, :sk, :dm, '[]', :by)"),
        {"id": uuid.uuid4(), "o": organization_id, "s": school_id,
         "a": academic_year_id, "f": filename, "t": total,
         "c": created_count, "u": updated_count, "sk": skipped_count, "dm": duplicate_mode, "by": created_by},
    )


# ------------------------------------------------- aktivasi kode (sync conn) --

def fetch_activation_code_by_code(conn: Connection, code: str) -> dict[str, Any] | None:
    row = conn.execute(
        sa_text(
            "SELECT organization_id, school_id, role, target_id, status, expires_at "
            "FROM activation_codes WHERE code = :c"
        ),
        {"c": code},
    ).mappings().first()
    return dict(row) if row is not None else None


def user_email_exists(conn: Connection, organization_id: str, email: str) -> Any:
    return conn.execute(
        sa_text("SELECT 1 FROM users WHERE organization_id = :o AND email = :e"),
        {"o": organization_id, "e": email},
    ).scalar()


def insert_user(
    conn: Connection,
    user_id: uuid.UUID,
    organization_id: str,
    email: str,
    password_hash: str,
    full_name: str,
    phone: str | None,
) -> None:
    conn.execute(
        sa_text(
            "INSERT INTO users (id, organization_id, email, password_hash, full_name, phone) "
            "VALUES (:id, :o, :e, :h, :n, :p)"
        ),
        {"id": user_id, "o": organization_id, "e": email,
         "h": password_hash, "n": full_name, "p": phone},
    )


def update_guardian_user(conn: Connection, user_id: uuid.UUID, phone: str | None, guardian_id: str | None) -> None:
    conn.execute(
        sa_text("UPDATE guardians SET user_id = :u, phone = COALESCE(:p, phone) WHERE id = :id"),
        {"u": user_id, "p": phone, "id": guardian_id},
    )


def fetch_student_school_id(conn: Connection, student_id: str) -> Any:
    return conn.execute(
        sa_text("SELECT current_school_id FROM students WHERE id = :id"),
        {"id": student_id},
    ).scalar()


def update_student_user(conn: Connection, user_id: uuid.UUID, student_id: str) -> None:
    conn.execute(
        sa_text("UPDATE students SET user_id = :u WHERE id = :id"),
        {"u": user_id, "id": student_id},
    )


def insert_parent_role(conn: Connection, organization_id: str, user_id: uuid.UUID) -> None:
    conn.execute(
        sa_text(
            "INSERT INTO user_roles (id, organization_id, user_id, school_id, role, granted_by) "
            "VALUES (:id, :o, :u, NULL, 'parent', :u)"
        ),
        {"id": uuid.uuid4(), "o": organization_id, "u": str(user_id)},
    )


def insert_student_role(conn: Connection, organization_id: str, user_id: uuid.UUID, school_id: Any) -> None:
    conn.execute(
        sa_text(
            "INSERT INTO user_roles (id, organization_id, user_id, school_id, role, granted_by) "
            "VALUES (:id, :o, :u, :s, 'student', :u)"
        ),
        {"id": uuid.uuid4(), "o": organization_id, "u": str(user_id), "s": school_id},
    )


def mark_activation_code_used(conn: Connection, user_id: uuid.UUID, code: str) -> None:
    conn.execute(
        sa_text(
            "UPDATE activation_codes SET user_id = :u, status = 'used', used_at = now() "
            "WHERE code = :c"
        ),
        {"u": str(user_id), "c": code},
    )


def insert_consent_record(
    conn: Connection,
    organization_id: str,
    user_id: uuid.UUID,
    student_id: str | None,
    consent_type: str,
    policy_version: str,
) -> None:
    conn.execute(
        sa_text(
            "INSERT INTO consent_records (id, organization_id, user_id, student_id, consent_type, policy_version) "
            "VALUES (:id, :o, :u, :s, :ct, :pv)"
        ),
        {"id": uuid.uuid4(), "o": organization_id, "u": str(user_id),
         "s": student_id,
         "ct": consent_type,
         "pv": policy_version},
    )
