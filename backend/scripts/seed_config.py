"""Seed config_registry + plans (idempotent).

Jalankan: make seed-config   (setelah make migrate)
Registry keys mengikuti plans/17 §17.3 (core, ditambah bila fitur dibangun),
RBAC delegasi dari plans/21 §21.3. Angka bisnis HIDUP DI DB — bukan di kode.
"""
from __future__ import annotations

import asyncio
import uuid

from sqlalchemy import text as sa_text
from sqlalchemy.ext.asyncio import create_async_engine

from app.core.config import settings
from app.services.config_repo import seed_registry

REGISTRY_KEYS: list[dict] = [
    # --- org governance (plans/08 §8.4 configurable) ---
    {"key": "org.teacher_multi_school", "value_type": "bool", "default": True,
     "label": "Guru boleh ajar di >1 sekolah", "group": "Organisasi"},
    {"key": "org.parent_multi_school", "value_type": "bool", "default": True,
     "label": "Orang tua boleh dengan 2 anak beda sekolah", "group": "Organisasi"},
    {"key": "org.admin_multi_school", "value_type": "bool", "default": False,
     "label": "Admin sekolah selalu 1 sekolah", "group": "Organisasi"},
    {"key": "org.teacher_single_subject_across_levels", "value_type": "bool", "default": True,
     "label": "1 guru 1 mapel yang sama di 2 jenjang", "group": "Organisasi"},
    {"key": "org.cross_school_consolidated_reports", "value_type": "bool", "default": True,
     "label": "Laporan gabungan lintas sekolah (owner/admin)", "group": "Organisasi"},
    {"key": "org.branding_scope", "value_type": "enum", "default": "organization",
     "allowed_values": ["organization", "school"], "label": "Branding milik yayasan/sekolah",
     "group": "Organisasi"},
    {"key": "org.student_transfer_allowed", "value_type": "bool", "default": True,
     "label": "Transfer siswa antar sekolah dalam yayasan", "group": "Organisasi"},

    # --- akademik (plans/07 §7.2) ---
    {"key": "assessment.default_passing_grade", "value_type": "float", "default": 70.0,
     "label": "KKM default (per kelas/mapel bisa override)", "group": "Akademik"},
    {"key": "assessment.autosave_grades", "value_type": "bool", "default": True,
     "label": "Autosave nilai saat input", "group": "Akademik",
     "description": "Keputusan dari `09` §9.11 D3"},
    {"key": "attendance.allow_empty_submit", "value_type": "bool", "default": True,
     "label": "Absensi boleh submit tanpa siswa yang dibaca", "group": "Absensi",
     "description": "Keputusan dari `09` §9.11 D2"},

    # --- keuangan (plans/07 §7.5) ---
    {"key": "billing.allow_prorate", "value_type": "bool", "default": True,
     "label": "Pitungan prorate tagihan masuk tengah bulan", "group": "Keuangan"},
    {"key": "billing.allow_overpayment_credit", "value_type": "bool", "default": True,
     "label": "Lebih bayar jadi kredit (07 §7.5.4)", "group": "Keuangan"},

    # --- RBAC delegasi `it` (plans/21 §21.3) — pindahkan dari konstanta iline default ---
    {"key": "school.it_assignable_roles", "value_type": "enum", "default": "teacher,staff,librarian,finance",
     "label": "Role yang boleh ditugaskan `it` (dipisah koma)", "group": "Keamanan",
     "description": "dibaca engine rbac.py dari config (bukan konstanta)"},
    {"key": "school.it_can_manage_admins", "value_type": "bool", "default": False,
     "label": "`it` boleh menugaskan `admin`?", "group": "Keamanan"},
    {"key": "school.rbac_audit_retention_days", "value_type": "int", "default": 90,
     "label": "Retensi log perubahan akses (hari)", "group": "Keamanan"},

    # --- platform-level read-only (tenant lihat saja) ---
    {"key": "platform.trial_days", "value_type": "int", "default": 14,
     "label": "Hari trial default", "group": "Platform"},
    {"key": "platform.max_upload_mb", "value_type": "int", "default": 25,
     "label": "Ukuran max upload per file (MB)", "group": "Platform",
     "description": "dari `14` NFR; yapı sebelum provider berjalan mengetahui jumlah upload tersisa"},
]

PLANS: list[dict] = [
    {"code": "basic", "name": "Basic", "price_monthly": 1_500_000, "price_yearly": 7_500_000,
     "trial_days": 14, "max_schools": 1, "max_students": 300, "max_teacher_users": 50},
    {"code": "standard", "name": "Standard", "price_monthly": 3_500_000, "price_yearly": 17_500_000,
     "trial_days": 14, "max_schools": 2, "max_students": 800, "max_teacher_users": 120},
    {"code": "premium", "name": "Premium", "price_monthly": 7_500_000, "price_yearly": 37_500_000,
     "trial_days": 14, "max_schools": 3, "max_students": None, "max_teacher_users": None},
    {"code": "enterprise", "name": "Enterprise", "price_monthly": None, "price_yearly": None,
     "trial_days": 14, "max_schools": None, "max_students": None, "max_teacher_users": None,
     "retention_days_after_terminate": 90},
]


async def seed_tenant() -> int:
    engine = create_async_engine(settings().migration_url_tenant.replace("+psycopg", "+asyncpg"))
    try:
        async with engine.begin() as conn:
            inserted = await seed_registry(conn, REGISTRY_KEYS)
        return inserted
    finally:
        await engine.dispose()


async def seed_platform() -> int:
    engine = create_async_engine(settings().migration_url_platform.replace("+psycopg", "+asyncpg"))
    try:
        async with engine.begin() as conn:
            n = 0
            for p in PLANS:
                res = await conn.execute(
                    sa_text(
                        "INSERT INTO plans (id, code, name, description, price_monthly, "
                        "price_yearly, trial_days, max_schools, max_students, max_teacher_users) "
                        "VALUES (:id, :code, :name, :dsc, :pm, :py, :td, :ms, :mi, :mt) "
                        "ON CONFLICT (code) DO UPDATE SET "
                        "  name = EXCLUDED.name, price_monthly = EXCLUDED.price_monthly, "
                        "  price_yearly = EXCLUDED.price_yearly, trial_days = EXCLUDED.trial_days, "
                        "  max_schools = EXCLUDED.max_schools, max_students = EXCLUDED.max_students, "
                        "  max_teacher_users = EXCLUDED.max_teacher_users"
                    ),
                    {
                        "id": uuid.uuid4(), **{k: v for k, v in p.items()},
                        "dsc": f"Paket {p['name']} — {p['price_monthly'] or 'custom'}",
                        "pm": p["price_monthly"], "py": p["price_yearly"],
                        "td": p["trial_days"], "ms": p["max_schools"],
                        "mi": p["max_students"], "mt": p["max_teacher_users"],
                    },
                )
                n += res.rowcount or 0
        return n
    finally:
        await engine.dispose()


async def main() -> None:
    r_i = await seed_tenant()
    p_i = await seed_platform()
    print(f"seed-config ok — registry:{r_i} keys, plans:{p_i} rows")


if __name__ == "__main__":
    asyncio.run(main())
