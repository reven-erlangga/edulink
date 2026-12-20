"""Onboarding service — plans/10 §10.2 (Wizard A organization, Wizard B sekolah).

- `create_organization()` — TIER: dilakukan platform (Portal, `/admin/graphql`),
  audit di `platform_audit_logs` (`10` §10.5). Membuat:
      organization + subdomain             (tenant DB)
      + owner user + role owner (tepat 1)  (tenant DB)
      + organization_settings              (tenant DB)
- `create_school()` — dilakukan org (TIER-2, `/graphql`, guard org.school.create):
      school + onboarding_state.

NB: wizard B detail lengkap (TA→kelas→mapel→guru→siswa) milik Fase 2
(data master trial); core CRUD ini sesuai Fase 1 plan.
"""
from __future__ import annotations

import re
import uuid
from typing import cast
from uuid import UUID

from sqlalchemy import create_engine, text as sa_text

from app.core.config import settings
from app.domains.tenant.services.audit import audit, audit_platform
from argon2 import PasswordHasher
from app.domains.tenant.services.auth import ph as password_hasher


def _pooled_db_name() -> str:
    return settings().database_url_tenant.rsplit("/", 1)[1].strip()


def create_organization(
    name: str,
    subdomain: str,
    owner_email: str,
    owner_password: str,
    full_name: str,
    actor_platform_user_id: UUID | None = None,
    plan_code: str | None = None,
) -> tuple[uuid.UUID, uuid.UUID, uuid.UUID, None]:
    """Wizard A (inti) → organization + owner + settings.

    Balik (org_id, owner_user_id, role_id, None).
    """
    subdomain = re.sub(r"[^a-z0-9-]", "", subdomain.lower().strip())
    slug = subdomain
    owner_email = owner_email.strip().lower()
    engine = create_engine(settings().migration_url_tenant)
    try:
        with engine.begin() as conn:
            dup = conn.execute(
                sa_text("SELECT slug FROM organizations WHERE slug = :s"),
                {"s": slug},
            ).first()
            if dup:
                raise ValueError(f"subdomain `{subdomain}` sudah digunakan")
            org_id = cast(uuid.UUID, conn.execute(
                sa_text(
                    "INSERT INTO organizations (id, name, slug, subdomain, is_active) "
                    "VALUES (:id, :n, :s, :s, true) RETURNING id"
                ),
                {"id": uuid.uuid4(), "n": name, "s": slug},
            ).scalar())
            owner_id = cast(uuid.UUID, conn.execute(
                sa_text(
                    "INSERT INTO users (id, organization_id, email, password_hash, full_name) "
                    "VALUES (:id, :o, :e, :p, :n) RETURNING id"
                ),
                {"id": uuid.uuid4(), "o": org_id, "e": owner_email,
                 "p": password_hasher.hash(owner_password), "n": full_name},
            ).scalar())
            role_id = cast(uuid.UUID, conn.execute(
                sa_text(
                    "INSERT INTO user_roles (id, organization_id, user_id, school_id, role, granted_by) "
                    "VALUES (:id, :o, :u, CAST(NULL as uuid), 'owner', :u) RETURNING id"
                ),
                {"id": uuid.uuid4(), "o": org_id, "u": owner_id},
            ).scalar())
            conn.execute(
                sa_text(
                    "INSERT INTO organization_settings (id, organization_id) VALUES (:id, :o)"
                ),
                {"id": uuid.uuid4(), "o": org_id},
            )
        audit_platform(
            action="organization.create",
            actor_platform_user_id=actor_platform_user_id,
            target_type="organization",
            target_id=org_id,
            reason=f"Wizard A — {name} ({plan_code or 'no-plan'})",
            payload={"subdomain": subdomain, "owner_email": owner_email},
        )

        # PC-3: org yang dibuat FastAPI jatuh ke pooled DB — discoverable:
        # wajib punya catalog row supaya TenantRouter bisa resolve (R10 hybrid).
        _register_catalog_row(org_id, subdomain, name, owner_email, plan_code or "enterprise")
        return org_id, owner_id, role_id, None
    finally:
        engine.dispose()


def _register_catalog_row(org_id: UUID, subdomain: str, name: str, owner_email: str, plan_code: str) -> None:
    from sqlalchemy import create_engine, text as sa_text

    pl = create_engine(settings().database_url_platform)
    try:
        with pl.begin() as c:
            c.execute(
                sa_text(
                    "INSERT INTO tenants (id, subdomain, name, db_name, plan_code, status, owner_email, provisioned_at) "
                    "VALUES (:i, :sd, :n, :db, :p, 'active', :oe, now()) "
                    "ON CONFLICT (id) DO NOTHING"
                ),
                {"i": str(org_id), "sd": subdomain, "n": name,
                 "db": _pooled_db_name(), "p": plan_code, "oe": owner_email},
            )
    finally:
        pl.dispose()


def check_school_quota(organization_id: UUID, current_count: int) -> None:
    """Cek kuota jumlah sekolah berdasarkan paket langganan organization (plans/17 §17.4)."""
    engine_plat = create_engine(settings().migration_url_platform)
    try:
        with engine_plat.connect() as conn:
            row = conn.execute(
                sa_text(
                    """
                    SELECT p.name, p.max_schools
                    FROM tenants t
                    JOIN plans p ON p.code = t.plan_code
                    WHERE t.id = :id
                    """
                ),
                {"id": organization_id},
            ).mappings().first()
            if row and row["max_schools"] is not None:
                max_s = int(row["max_schools"])
                if current_count >= max_s:
                    raise ValueError(
                        f"Batas jumlah sekolah untuk paket {row['name']} telah tercapai "
                        f"(maksimal {max_s} sekolah). Silakan upgrade paket Anda untuk menambah sekolah."
                    )
    finally:
        engine_plat.dispose()


def create_school(
    organization_id: UUID,
    name: str,
    code: str,
    actor_user_id: UUID | None = None,
) -> uuid.UUID:
    """Wizard B (inti) — 1 sekolah; dibatasi kuota plan (plans/17 §17.4 plans.max_schools)."""
    engine = create_engine(settings().migration_url_tenant)
    try:
        with engine.begin() as conn:
            current_count = conn.execute(
                sa_text("SELECT COUNT(*) FROM schools WHERE organization_id = :o"),
                {"o": organization_id},
            ).scalar() or 0
            check_school_quota(organization_id, current_count)

            dup = conn.execute(
                sa_text(
                    "SELECT 1 FROM schools WHERE organization_id = :o AND code = :c"
                ),
                {"o": organization_id, "c": code},
            ).scalar()
            if dup:
                raise ValueError(f"kode sekolah `{code}` sudah digunakan")
            school_id = cast(uuid.UUID, conn.execute(
                sa_text(
                    "INSERT INTO schools (id, organization_id, name, code, onboarding_state, is_active) "
                    "VALUES (:id, :o, :n, :c, 'new', true) RETURNING id"
                ),
                {"id": uuid.uuid4(), "o": organization_id, "n": name, "c": code},
            ).scalar())
        audit(
            action="school.create",
            actor_user_id=actor_user_id,
            organization_id=organization_id,
            school_id=school_id,
            entity_type="schools",
            entity_id=school_id,
            after={"name": name, "code": code},
        )
        return school_id
    finally:
        engine.dispose()
