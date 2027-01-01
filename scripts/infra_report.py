#!/usr/bin/env python3
"""Laporan akun & URL layanan infra EduLink (dev/prod).

Dipakai oleh `make build`, `make build-prod`, `make report`.
Pada mode prod nilainya disembunyikan (ambil dari DopBase / secret manager).
"""
from __future__ import annotations

import argparse
import os
import re
import subprocess
import sys


def _docker_logs_password(container: str = "edulink-dopbase") -> str | None:
    try:
        out = subprocess.run(
            ["docker", "logs", container],
            capture_output=True, text=True, timeout=5,
        )
        text = (out.stdout or "") + (out.stderr or "")
        m = re.search(r"Password \(shown once\):\s*(\S+)", text)
        return m.group(1) if m else None
    except Exception:
        return None


def _dotenv_has(key: str) -> bool:
    root = os.path.dirname(os.path.dirname(os.path.abspath(__file__)))
    path = os.path.join(root, ".env")
    try:
        with open(path, encoding="utf-8") as fh:
            for line in fh:
                line = line.strip()
                if line.startswith(f"{key}=") and line.split("=", 1)[1].strip():
                    return True
    except OSError:
        pass
    return False


def _container_status() -> list[tuple[str, str]]:
    try:
        out = subprocess.run(
            ["docker", "ps", "-a", "--filter", "name=edulink-",
             "--format", "{{.Names}}|{{.Status}}"],
            capture_output=True, text=True, timeout=5,
        )
        rows = []
        for line in out.stdout.splitlines():
            if "|" in line:
                name, status = line.split("|", 1)
                rows.append((name.strip(), status.strip()))
        return rows
    except Exception:
        return []


def main() -> None:
    ap = argparse.ArgumentParser()
    ap.add_argument("--env", choices=["dev", "prod"], default="dev")
    args = ap.parse_args()
    env = args.env
    is_dev = env == "dev"
    hide = "(disembunyikan — lihat DopBase / secret manager)" if not is_dev else ""

    def secret(value: str) -> str:
        return value if is_dev else hide

    print()
    print("=" * 72)
    print(f"  EduLink — Infra Accounts Report  [{'DEV' if is_dev else 'PRODUCTION'}]")
    print("=" * 72)

    print("\n[URLs]")
    rows = [
        ("Backend API / GraphQL", "http://localhost:8101/graphql  (/docs, /healthz)"),
        ("Client (sekolah)", "http://localhost:4323/auth/login"),
        ("Portal (super-admin)", "http://localhost:4324/admin"),
        ("OpenObserve", "http://localhost:5080/web/dashboards?org_identifier=default&folder=default"),
        ("Tolgee (localization)", "http://localhost:8085"),
        ("DopBase (secrets)", "http://localhost:8840"),
        ("Auth service (Kratos)", "http://localhost:8102  (profile sso, SSO Hydra)"),
        ("Gateway (Pingap)", "http://localhost:3002  (admin 127.0.0.1:3018, profile gateway)"),
        ("ReportPortal", "http://localhost:8090/ui/  (profile reporting; default / 1q2w3e)"),
        ("Temporal (workflow)", "http://localhost:8083  (gRPC temporal:7233)"),
        ("PostgreSQL backend", "localhost:5435  (container backend-postgres:5432)"),
        ("PostgreSQL portal", "localhost:5436  (container portal-postgres:5432)"),
        ("Redis backend", "localhost:6380  (container backend-redis:6379)"),
        ("Redis portal", "localhost:6381  (container portal-redis:6379)"),
    ]
    for name, url in rows:
        print(f"  {name:<24} {url}")

    print("\n[ACCOUNTS — infra & DopBase]")

    # DopBase
    root_email = os.environ.get("DOPBASE_ROOT_EMAIL", "root@edulink.local")
    root_pass = _docker_logs_password() if is_dev else None
    if is_dev:
        pw_note = root_pass or "dev-only-change-me-dopbase (dev default; reset via admin reset-password bila beda)"
    else:
        pw_note = hide
    print("  DopBase (secret manager)")
    print(f"    URL / Console   : http://localhost:8840")
    print(f"    Root account    : {root_email}")
    print(f"    Password        : {pw_note}")
    print("    Projects/env    :")
    for proj, count, token_env in (
        ("edulink-backend", 17, "DOPBASE_BACKEND_TOKEN"),
        ("edulink-client", 9, "DOPBASE_CLIENT_TOKEN"),
        ("edulink-portal", 26, "DOPBASE_PORTAL_TOKEN"),
    ):
        if is_dev:
            token_state = "ada di .env" if _dotenv_has(token_env) else "TIDAK ADA di .env"
        else:
            token_state = "dari env production"
        print(f"      - {proj}/development  ({count} secrets, runner token {token_env}: {token_state})")
    print("    Catatan         : password root hanya muncul sekali saat boot; reset via UI atau")
    print("                      `dopbase admin reset-password <email>` di container.")

    # Tolgee
    print("  Tolgee (localization)")
    print(f"    URL             : http://localhost:8085")
    print(f"    Admin account   : admin")
    print(f"    Password        : {secret('admin')}")

    # OpenObserve
    print("  OpenObserve (observability)")
    print(f"    UI              : http://localhost:5080")
    print(f"    Root account    : root@edulink.local")
    print(f"    Password        : {secret('Dev-only-change-me-root1!')}")

    # Portal user
    print("  Portal super-admin (Filament)")
    print(f"    Account         : super@edulink.id / {secret('platform-password')}")

    # Temporal
    print("  Temporal (workflow engine)")
    print("    Web UI          : http://localhost:8083")
    print("    Frontend (gRPC) : temporal:7233 (host localhost:7233)")
    print(f"    Postgres        : temporal / {secret(os.environ.get('TEMPORAL_POSTGRES_PASSWORD', 'temporal'))} (internal, tanpa port host)")

    # Postgres roles/db (database-per-service)
    print("  PostgreSQL backend (edulink-backend-postgres)")
    print("    Databases       : edulink_tenant, edulink_platform")
    print("    Roles           : edulink (owner/migrasi), edulink_api (RLS tenant app),")
    print("                      edulink_api_bypass, edulink_portal (platform)")
    print(f"    Password dev    : {secret('edulink/edulink · edulink_api/edulink-api · edulink_portal/edulink-portal')}")
    print("  PostgreSQL portal (edulink-portal-postgres)")
    print("    Database        : edulink_platform")
    print(f"    Password dev    : {secret('edulink/edulink · edulink_portal/edulink-portal')}")
    print("  PostgreSQL tolgee (edulink-tolgee-postgres)")
    print("    Database        : tolgee")
    print(f"    Password dev    : {secret('tolgee/tolgee')}")

    # Redis
    print("  Redis backend")
    print("    Endpoint        : redis:6379 (host 6380), tanpa password (dev)")
    print("  Redis portal")
    print("    Endpoint        : portal-redis:6379 (host 6381), tanpa password (dev)")

    print("\n[APP SECRETS SOURCE — DopBase]")
    print("  backend : DOPBASE_ENV=edulink-backend/development  (17 secrets)")
    print("  client  : DOPBASE_ENV=edulink-client/development   (9 secrets)")
    print("  portal  : DOPBASE_ENV=edulink-portal/development   (26 secrets)")
    print("  Semua service menjalankan `dopbase run $DOPBASE_ENV -- <cmd>` saat start;")
    print("  compose hanya berisi DOPBASE_SERVER, DOPBASE_ENV, DOPBASE_TOKEN.")

    if not is_dev:
        print("\n[PRODUCTION]")
        print("  Pastikan semua nilai dev di DopBase sudah diganti, gunakan environment")
        print("  production terpisah, TLS/reverse proxy aktif, dan port internal tidak terekspos.")

    status = _container_status()
    if status:
        print("\n[CONTAINER STATUS]")
        for name, st in status:
            print(f"  {name:<28} {st}")

    print("=" * 72)
    print()


if __name__ == "__main__":
    main()
