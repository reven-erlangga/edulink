"""Seed platform — superadmin internal (idempotent).

Jalankan: make seed-platform  (atau bagian `make up`)
"""
from __future__ import annotations

import asyncio
import uuid

from argon2 import PasswordHasher
from sqlalchemy import text as sa_text
from sqlalchemy.ext.asyncio import create_async_engine

from app.core.config import settings

ph = PasswordHasher()


async def main() -> None:
    engine = create_async_engine(settings().migration_url_platform.replace("+psycopg", "+asyncpg"))
    try:
        async with engine.begin() as conn:
            exists = (
                await conn.execute(
                    sa_text("SELECT 1 FROM platform_users WHERE email = 'super@edulink.id'")
                )
            ).scalar()
            if exists:
                print("seed-platform ok — sudah ada; skip")
                return
            await conn.execute(
                sa_text(
                    "INSERT INTO platform_users (id, email, password_hash, full_name, role) "
                    "VALUES (:id, 'super@edulink.id', :p, 'Platform Owner', 'superadmin')"
                ),
                {"id": uuid.uuid4(), "p": ph.hash("platform-password")},
            )
        print("seed-platform ok — super@edulink.id")
    finally:
        await engine.dispose()


if __name__ == "__main__":
    asyncio.run(main())
