"""Test pembatasan kuota paket (Plan Builder & Quota Limits) — plans/17 §17.4."""
from __future__ import annotations

import os
import uuid
import pytest
from sqlalchemy import create_engine, text as sa_text

from app.core.config import settings
from app.domains.tenant.services import onboarding

pytestmark = pytest.mark.skipif(
    os.getenv("EDULINK_DB_TESTS") != "1",
    reason="perlu database fisik (make db-test)",
)


def test_plan_max_schools_enforcement():
    """Tenant dengan paket basic (max_schools=1) tidak boleh menambah sekolah kedua."""
    subdomain = f"testplan{uuid.uuid4().hex[:6]}"
    # 1. Buat organization dengan plan basic
    org_id, owner_id, _, _ = onboarding.create_organization(
        name="Yayasan Kuota Test",
        subdomain=subdomain,
        owner_email=f"owner@{subdomain}.sch.id",
        owner_password="secretpassword123",
        full_name="Owner Test",
        plan_code="basic",
    )

    # 2. Sekolah pertama -> Berhasil
    s1 = onboarding.create_school(
        organization_id=org_id,
        name="Sekolah Pertama",
        code="SMP1",
        actor_user_id=owner_id,
    )
    assert s1 is not None

    # 3. Sekolah kedua -> Harus ditolak karena paket Basic max_schools = 1
    with pytest.raises(ValueError) as exc:
        onboarding.create_school(
            organization_id=org_id,
            name="Sekolah Kedua",
            code="SMA1",
            actor_user_id=owner_id,
        )
    assert "Batas jumlah sekolah untuk paket Basic telah tercapai" in str(exc.value)
    assert "maksimal 1 sekolah" in str(exc.value)

    # 4. Upgrade plan ke standard (max_schools=2) di catalog platform
    engine_plat = create_engine(settings().migration_url_platform)
    with engine_plat.begin() as conn:
        conn.execute(
            sa_text("UPDATE tenants SET plan_code = 'standard' WHERE id = :id"),
            {"id": org_id},
        )
    engine_plat.dispose()

    # 5. Sekarang sekolah kedua -> Berhasil
    s2 = onboarding.create_school(
        organization_id=org_id,
        name="Sekolah Kedua",
        code="SMA1",
        actor_user_id=owner_id,
    )
    assert s2 is not None

    # 6. Sekolah ketiga -> Harus ditolak (Standard max 2 sekolah)
    with pytest.raises(ValueError) as exc2:
        onboarding.create_school(
            organization_id=org_id,
            name="Sekolah Ketiga",
            code="SD1",
            actor_user_id=owner_id,
        )
    assert "Batas jumlah sekolah untuk paket Standard telah tercapai" in str(exc2.value)
