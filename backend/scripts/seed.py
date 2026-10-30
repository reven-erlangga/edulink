"""Seed dev — demo organization + 3 sekolah + owner/admin/it/guru.

Jalankan: make seed   (setelah make migrate)
"""
from __future__ import annotations

import asyncio

from argon2 import PasswordHasher
from sqlalchemy import text as sa_text
from sqlalchemy.ext.asyncio import async_sessionmaker, create_async_engine

from app.core.config import settings
from app.core.permissions import Role
from app.domains.tenant.models import EducationLevel, Organization, School, User, UserRole

ph = PasswordHasher()
ph_default = ph.hash("demo-password")


def bootstrap_session():
    """Seed jalan sebagai owner/bypass (RLS bypass) — BUKAN edulink_api.

    Bukti RLS aktif: pernah mencoba `make seed` memakai runtime role →
    "new row violates row-level security policy for table organizations".
    """
    url = settings().migration_url_tenant.replace("+psycopg", "+asyncpg")
    engine = create_async_engine(url)
    return async_sessionmaker(engine, expire_on_commit=False), engine


async def main() -> None:
    make_session, engine = bootstrap_session()
    session = make_session()
    try:
        async with session.begin():
            sudah = (
                await session.execute(sa_text("SELECT id FROM organizations WHERE slug = 'demo'"))
            ).scalar()
            if sudah:
                print(f"seed ok — sudah ada: org demo (id={sudah}); skip")
                return
            org = Organization(name="Yayasan Demo EduLink", slug="demo", subdomain="demo")
            session.add(org)
            await session.flush()

            session.add_all([
                EducationLevel(organization_id=org.id, code=c, name=n, sort_order=i)
                for i, (c, n) in enumerate([
                    ("SD", "Sekolah Dasar"),
                    ("SMP", "Sekolah Menengah Pertama"),
                    ("SMA", "Sekolah Menengah Atas"),
                ])
            ])
            await session.flush()

            schools = [
                School(
                    organization_id=org.id,
                    name=f"Demo {kode} School",
                    code=kode,
                    education_level_ids=[],
                )
                for kode in ("SD1", "SMP1", "SMA1")
            ]
            session.add_all(schools)
            await session.flush()

            owner = User(
                organization_id=org.id,
                email="owner@demo.sch.id",
                password_hash=ph_default,
                full_name="Budi (owner)",
            )
            admin = User(
                organization_id=org.id,
                email="admin@demo.sch.id",
                password_hash=ph_default,
                full_name="Sari (admin SMP1)",
            )
            it = User(
                organization_id=org.id,
                email="it@demo.sch.id",
                password_hash=ph_default,
                full_name="Raka (IT SMP1)",
            )
            guru = User(
                organization_id=org.id,
                email="guru@demo.sch.id",
                password_hash=ph_default,
                full_name="Wati (guru SMP1)",
            )
            session.add_all([owner, admin, it, guru])
            await session.flush()

            session.add_all([
                UserRole(organization_id=org.id, user_id=owner.id, role=Role.OWNER,
                         granted_by=owner.id),
                UserRole(organization_id=org.id, user_id=admin.id, role=Role.ADMIN,
                         school_id=schools[1].id, granted_by=owner.id),
                UserRole(organization_id=org.id, user_id=it.id, role=Role.IT,
                         school_id=schools[1].id, granted_by=owner.id),
                UserRole(organization_id=org.id, user_id=guru.id, role=Role.TEACHER,
                         school_id=schools[1].id, granted_by=owner.id),
            ])
        org_slug = org.slug
        org_id = org.id
        print(f"seed ok — org {org_slug} (id={org_id})")
    finally:
        await session.close()
        await engine.dispose()


if __name__ == "__main__":
    asyncio.run(main())
