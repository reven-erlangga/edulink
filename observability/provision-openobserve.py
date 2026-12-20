"""Apply semua dashboard EduLink ke OpenObserve — idempotent.

Struktur folder yang didukung (di bawah DASHBOARDS_DIR):
  app/       → dashboard aplikasi (Backend, Frontend, Portal)
  infra/     → dashboard infrastruktur (Tolgee, RabbitMQ, Temporal)
  database/  → dashboard basis data (PostgreSQL, Redis)

Service sekali-jalan (openobserve-init) saat compose up:
- tunggu OpenObserve siap,
- pastikan folder dashboard ada (create bila belum),
- untuk setiap file JSON: create bila judul belum ada, update (PUT) bila sudah.
"""
from __future__ import annotations

import base64
import glob
import json
import os
import sys
import time
import urllib.error
import urllib.request

OO_URL = os.environ.get("OPENOBSERVE_URL", "http://openobserve:5080").rstrip("/")
ORG = os.environ.get("OPENOBSERVE_ORG", "default")
USER = os.environ.get("ZO_ROOT_USER_EMAIL", "root@edulink.local")
PASSWORD = os.environ.get("ZO_ROOT_USER_PASSWORD", "Dev-only-change-me-root1!")
DASHBOARDS_DIR = os.environ.get("DASHBOARDS_DIR", "/dashboards")
AUTH = "Basic " + base64.b64encode(f"{USER}:{PASSWORD}".encode()).decode()

FOLDER_NAMES = {
    "app": "app",
    "infra": "infra",
    "database": "Database",
}
FOLDER_DESCRIPTIONS = {
    "app": "Dashboard aplikasi EduLink",
    "infra": "Dashboard infrastruktur pendukung",
    "database": "Dashboard basis data",
}


def request(method: str, path: str, body: dict | None = None, timeout: int = 15) -> dict:
    data = json.dumps(body).encode() if body is not None else None
    req = urllib.request.Request(
        OO_URL + path,
        data=data,
        headers={"Content-Type": "application/json", "Authorization": AUTH},
        method=method,
    )
    with urllib.request.urlopen(req, timeout=timeout) as resp:
        raw = resp.read()
        return json.loads(raw) if raw else {}


def wait_ready(attempts: int = 60) -> None:
    for _ in range(attempts):
        try:
            with urllib.request.urlopen(OO_URL + "/healthz", timeout=3) as resp:
                if resp.status < 500:
                    return
        except Exception:
            time.sleep(1)
    sys.exit(f"OpenObserve tidak merespons di {OO_URL}")


def ensure_folders() -> dict[str, str]:
    """Kembalikan mapping dir-name → folderId, membuat folder yang belum ada."""
    try:
        listing = request("GET", f"/api/v2/{ORG}/folders/dashboards")
    except urllib.error.HTTPError as exc:
        sys.exit(f"Gagal list folder: {exc.code} {exc.read()[:300]!r}")
    by_name = {f.get("name"): f.get("folderId") for f in listing.get("list", [])}
    result: dict[str, str] = {}
    for key, display in FOLDER_NAMES.items():
        folder_id = by_name.get(display)
        if folder_id is None:
            try:
                created = request(
                    "POST",
                    f"/api/v2/{ORG}/folders/dashboards",
                    {"name": display, "description": FOLDER_DESCRIPTIONS[key]},
                )
            except urllib.error.HTTPError as exc:
                sys.exit(f"Gagal buat folder {display}: {exc.code} {exc.read()[:300]!r}")
            folder_id = created.get("folderId")
            print(f"folder created: {display} ({folder_id})")
        result[key] = folder_id
    return result


def main() -> None:
    wait_ready()
    folders = ensure_folders()

    files = sorted(glob.glob(os.path.join(DASHBOARDS_DIR, "**", "*.json"), recursive=True))
    if not files:
        sys.exit(f"Tidak ada file dashboard di {DASHBOARDS_DIR}")

    existing_cache: dict[str, dict[str, dict]] = {}
    for path in files:
        rel = os.path.relpath(path, DASHBOARDS_DIR)
        folder_key = rel.split(os.sep)[0] if os.sep in rel else "app"
        if folder_key not in folders:
            print(f"skip (folder tidak dikenal {folder_key}): {rel}")
            continue
        folder_id = folders[folder_key]

        if folder_id not in existing_cache:
            listing = request("GET", f"/api/{ORG}/dashboards?folder={folder_id}")
            existing_cache[folder_id] = {
                d.get("title"): d for d in listing.get("dashboards", [])
            }

        with open(path, encoding="utf-8") as fh:
            dashboard = json.load(fh)
        title = dashboard.get("title")
        if not title:
            print(f"skip (tanpa title): {rel}")
            continue
        existing = existing_cache[folder_id].get(title)
        try:
            if existing:
                dashboard_id = existing["dashboard_id"]
                hash_value = existing.get("hash", "")
                request(
                    "PUT",
                    f"/api/{ORG}/dashboards/{dashboard_id}?folder={folder_id}&hash={hash_value}",
                    dashboard,
                )
                print(f"dashboard updated: [{folder_key}] {title} ({dashboard_id})")
            else:
                created = request(
                    "POST", f"/api/{ORG}/dashboards?folder={folder_id}", dashboard
                )
                dashboard_id = created.get("dashboard_id") or created.get("v8", {}).get("dashboardId")
                existing_cache[folder_id][title] = {
                    "dashboard_id": dashboard_id,
                    "hash": created.get("hash", ""),
                }
                print(f"dashboard created: [{folder_key}] {title} ({dashboard_id})")
        except urllib.error.HTTPError as exc:
            sys.exit(f"Gagal apply dashboard {title}: {exc.code} {exc.read()[:300]!r}")


if __name__ == "__main__":
    main()
