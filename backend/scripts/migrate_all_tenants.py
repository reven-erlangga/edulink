"""Migrate fan-out ke SEMUA tenant DB + template — plans/22 §22.6 (PC-5).

Usage:
  python scripts/migrate_all_tenants.py             # migrate semuanya, lalu report
  python scripts/migrate_all_tenants.py --check     # tanpa migrate, cuma drift report
Exit: 0 jika semua di head; 1 jika ada drift/failed.
"""
from __future__ import annotations

import subprocess
import sys
from pathlib import Path

from sqlalchemy import create_engine, text

from app.core.config import settings

BACKEND_ROOT = Path(__file__).resolve().parents[1]
VENV_PY = BACKEND_ROOT.parent / ".venv" / "bin" / "python"


def head_of(db: str) -> str | None:
    engine = create_engine(settings().migration_url_tenant.rsplit("/", 1)[0] + f"/{db}")
    with engine.connect() as c:
        try:
            return c.execute(text("SELECT version_num FROM alembic_tenant")).scalar()
        finally:
            engine.dispose()


def head_of_template() -> str | None:
    return head_of("edulink_tenant_template")


def main() -> int:
    check_only = "--check" in sys.argv

    # target = template + pool + semua tenant catalog non-terminated
    targets: set[str] = {
        "edulink_tenant",
        "edulink_tenant_template",
    }
    pl = create_engine(settings().database_url_platform)
    with pl.connect() as c:
        rows = c.execute(
            text("SELECT subdomain, db_name, status FROM tenants WHERE status <> 'terminated'")
        ).all()
    pl.dispose()
    targets.update(r[1] for r in rows)

    # pastikan migrasi baseline sudah head di source of migrations
    subprocess.run([str(VENV_PY), "-m", "alembic", "-c",
                    str(BACKEND_ROOT / "migrations" / "alembic-tenant.ini"),
                    "upgrade", "head"], cwd=str(BACKEND_ROOT.parent), check=True)

    head = head_of("edulink_tenant")
    results: list[tuple[str, str, str]] = []  # (db, version, status)

    for db in sorted(targets):
        if not check_only:
            code = subprocess.run(
                [str(VENV_PY), str(BACKEND_ROOT / "scripts" / "migrate_tenant_db.py"), db],
                cwd=str(BACKEND_ROOT.parent), capture_output=True, text=True,
            ).returncode
            if code != 0:
                results.append((db, head_of(db) or "?", "FAILED"))
                continue
        ver = head_of(db)
        results.append((db, ver or "?", "OK" if ver == head else "DRIFT"))

    width = max(len(r[0]) for r in results)
    print(f"{'db'.ljust(width)}  version      status")
    failures = 0
    for db, ver, st in results:
        print(f"{db.ljust(width)}  {ver:.24}  {st}")
        if st != "OK":
            failures += 1
    print(f"\nhead: {head} · {len(results)} db · failed/drift: {failures}")
    return 1 if failures else 0


if __name__ == "__main__":
    raise SystemExit(main())
