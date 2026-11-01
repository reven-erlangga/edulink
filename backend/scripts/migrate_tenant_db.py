"""Run tenant migrations against a DB secara eksplisit (PC-1/PC-5 helper).

Usage:
  python scripts/migrate_tenant_db.py <db_name> [--template]

Menyalin mekanisme migrate-tenant (env override) per database — dipakai:
  - setelah `creating template` jika skema berubah
  - per-tenant fan-out PC-5 (loop `tenants` catalog di portal)
"""
from __future__ import annotations

import os
import subprocess
import sys
from pathlib import Path

BACKEND_ROOT = Path(__file__).resolve().parents[1]
INI_PATH = BACKEND_ROOT / "migrations" / "alembic-tenant.ini"


def main() -> int:
    if len(sys.argv) < 2:
        print(__doc__)
        return 2
    db = sys.argv[1]
    base = os.environ.get("EDULINK_MIGRATION_URL_TENANT")
    if not base:
        # fallback: default settings URL di .env — read via python env module
        from app.core.config import settings  # noqa

        base = settings().migration_url_tenant
    url = base.rsplit("/", 1)[0] + f"/{db}"
    env = os.environ.copy()
    env["EDULINK_MIGRATION_URL_TENANT"] = url
    result = subprocess.run(
        [str(BACKEND_ROOT.parent / ".venv" / "bin" / "python"),
         "-m", "alembic", "-c", str(INI_PATH), "upgrade", "head"],
        env=env, cwd=str(BACKEND_ROOT.parent),
    )
    return result.returncode


if __name__ == "__main__":
    raise SystemExit(main())
