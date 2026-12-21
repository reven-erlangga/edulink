#!/usr/bin/env python3
"""Seed project Tolgee untuk semua app (teacher/education/admin/ui) — endpoint REST Tolgee v3 asli.

Memastikan tiap project ada dengan bahasa `id` (base) + `en`, lalu
mengisi seluruh key & terjemahan dari `src/i18n/id.json` + `en.json` masing-masing app
(sumber yang sama dengan runtime app). Idempotent: aman dijalankan berulang.

Env:
  TOLGEE_URL           default http://localhost:8085
  TOLGEE_ADMIN_USER    default admin
  TOLGEE_ADMIN_PASS    default admin
  TOLGEE_API_KEY       opsional — JWT/PAT, menggantikan login admin
  TOLGEE_PROJECT_NAME  default edulink-teacher
"""
from __future__ import annotations

import json
import os
import sys
import time
import urllib.error
import urllib.request
from pathlib import Path

_HERE = Path(__file__).resolve()
ROOT = _HERE.parents[2] if len(_HERE.parents) > 2 else _HERE.parent
APP_I18N_DIRS = {
    "teacher": ROOT / "frontend" / "app" / "teacher" / "src" / "i18n",
    "education": ROOT / "frontend" / "app" / "education" / "src" / "i18n",
    "admin": ROOT / "frontend" / "client" / "src" / "i18n",
    "ui": ROOT / "frontend" / "packages" / "ui" / "src" / "i18n",
}
BASE = os.environ.get("TOLGEE_URL", "http://localhost:8085").rstrip("/")
ADMIN_USER = os.environ.get("TOLGEE_ADMIN_USER", "admin")
ADMIN_PASS = os.environ.get("TOLGEE_ADMIN_PASS", "admin")
API_KEY = os.environ.get("TOLGEE_API_KEY", "").strip()


def _req(method: str, path: str, *, body: object | None = None, token: str | None = None):
    url = BASE + path
    data = None
    headers = {"Accept": "application/json"}
    if token:
        headers["Authorization"] = f"Bearer {token}"
    if body is not None:
        data = json.dumps(body).encode()
        headers["Content-Type"] = "application/json"
    req = urllib.request.Request(url, data=data, method=method, headers=headers)
    try:
        with urllib.request.urlopen(req, timeout=20) as res:
            raw = res.read()
            if not raw:
                return res.status, None
            try:
                return res.status, json.loads(raw)
            except ValueError:
                return res.status, raw.decode(errors="replace")
    except urllib.error.HTTPError as exc:
        raw = exc.read()
        try:
            return exc.code, json.loads(raw) if raw else None
        except ValueError:
            return exc.code, raw.decode(errors="replace")


def wait_ready(attempts: int = 60) -> bool:
    for _ in range(attempts):
        try:
            status, _ = _req("GET", "/v3/api-docs")
            if status == 200:
                return True
        except Exception:
            pass
        try:
            status, _ = _req("GET", "/")
            if status < 500:
                return True
        except Exception:
            pass
        time.sleep(2)
    return False


def login() -> str | None:
    if API_KEY:
        return API_KEY
    status, data = _req(
        "POST", "/api/public/generatetoken",
        body={"username": ADMIN_USER, "password": ADMIN_PASS},
    )
    if status == 200 and isinstance(data, dict) and data.get("accessToken"):
        return str(data["accessToken"])
    print(f"[tolgee] login gagal ({status}): {data}")
    return None


def find_or_create_project(token: str, project_name: str = "edulink-teacher") -> int | None:
    status, data = _req("GET", "/v2/projects?size=100", token=token)
    projects: list = []
    if status == 200 and isinstance(data, dict):
        projects = data.get("_embedded", {}).get("projects", []) or data.get("projects", []) or []
    elif status == 200 and isinstance(data, list):
        projects = data
    # Endpoint berbasis API key/PAT membatasi ke project yang boleh diakses user.
    if isinstance(data, dict) and data.get("page") is not None and not projects and status == 200:
        # Coba endpoint publik yang mengembalikan project milik user.
        s2, d2 = _req("GET", "/v2/projects/with-stats", token=token)
        if s2 == 200 and isinstance(d2, dict):
            projects = d2.get("_embedded", {}).get("projects", []) or []
    for p in projects:
        if p.get("name") == project_name:
            return int(p["id"])
    # organizationId wajib di Tolgee v3 — ambil organisasi milik user admin.
    org_id = int(os.environ.get("TOLGEE_ORG_ID", "0") or 0)
    if not org_id:
        s_org, d_org = _req("GET", "/v2/user/single-owned-organizations", token=token)
        orgs = ((d_org or {}).get("_embedded", {}).get("organizations", []) if isinstance(d_org, dict) else [])
        if not orgs:
            s_org, d_org = _req("GET", "/v2/organizations?size=10", token=token)
            orgs = ((d_org or {}).get("_embedded", {}).get("organizations", []) if isinstance(d_org, dict) else [])
        if orgs:
            org_id = int(orgs[0]["id"])
    if not org_id:
        print("[tolgee] organizationId tidak ditemukan")
        return None
    status, created = _req(
        "POST", "/v2/projects", token=token,
        body={
            "name": project_name,
            "organizationId": org_id,
            "baseLanguageTag": "id",
            "languages": [
                {"name": "Indonesian", "originalName": "Bahasa Indonesia", "tag": "id"},
                {"name": "English", "originalName": "English", "tag": "en"},
            ],
        },
    )
    if status in (200, 201) and isinstance(created, dict) and created.get("id"):
        return int(created["id"])
    print(f"[tolgee] gagal membuat project {project_name} ({status}): {created}")
    return None


def _i18n_dir(app: str) -> Path:
    local = APP_I18N_DIRS.get(app, ROOT / app / "src" / "i18n")
    if local.exists():
        return local
    alt = Path("/i18n") / app
    if alt.exists():
        return alt
    return Path("/i18n")


def seed_project(token: str, project_name: str, app: str) -> bool:
    d = _i18n_dir(app)
    id_path, en_path = d / "id.json", d / "en.json"
    if not id_path.exists() or not en_path.exists():
        print(f"[tolgee] kamus {app} tidak ditemukan di {d}")
        return False
    id_map = json.loads(id_path.read_text())
    en_map = json.loads(en_path.read_text())
    project_id = find_or_create_project(token, project_name)
    if not project_id:
        return False
    ok = 0
    failed: list[tuple[str, int, object]] = []
    # Lewati key yang sudah ada (run berulang melanjutkan sisa, bukan mengulang dari awal).
    existing: set[str] = set()
    _s, _d = _req("GET", f"/v2/projects/{project_id}/keys?size=5000", token=token)
    if _s == 200 and isinstance(_d, dict):
        _keys = (_d.get("_embedded") or {}).get("keys") or []
        for _k in _keys:
            if isinstance(_k, dict) and isinstance(_k.get("name"), str):
                existing.add(_k["name"])
    if not existing:
        _s, _d = _req("GET", f"/v2/projects/{project_id}/translations/id,en", token=token)
        if _s == 200 and isinstance(_d, dict):
            for _lang in ("id", "en"):
                if isinstance(_d.get(_lang), dict):
                    existing |= {k for k, v in _d[_lang].items() if isinstance(v, str)}
    if existing:
        print(f"[tolgee] {project_name}: {len(existing)} key sudah ada, dilewati")
    for key, id_val in id_map.items():
        if key in existing:
            ok += 1
            continue
        status, resp = 0, None
        for _attempt in range(8):
            status, resp = _req(
                "POST", f"/v2/projects/{project_id}/translations", token=token,
                body={"key": key, "translations": {"id": id_val, "en": en_map.get(key, id_val)}},
            )
            if status in (200, 201, 204):
                break
            if status in (429, 444):
                retry = 5
                if isinstance(resp, dict):
                    try:
                        retry = min(int(resp.get("retryAfter") or 5), 30)
                    except (TypeError, ValueError):
                        retry = 5
                print(f"[tolgee] rate-limited di {key}, tunggu {retry}s lalu coba lagi")
                time.sleep(retry)
                continue
            break
        if status in (200, 201, 204):
            ok += 1
        else:
            failed.append((key, status, resp))
    print(f"[tolgee] {project_name}: {ok}/{len(id_map)} key+terjemahan terpasang (id={project_id})")
    if failed:
        print(f"[tolgee] {project_name}: {len(failed)} gagal, contoh: {failed[:2]}")
        return False
    status, data = _req("GET", f"/v2/projects/{project_id}/translations/id,en", token=token)
    if status != 200 or not isinstance(data, dict):
        print(f"[tolgee] {project_name}: verifikasi GET translations -> {status}")
        return False

    def _count(node) -> int:
        if isinstance(node, dict):
            return sum((1 if isinstance(v, str) else _count(v)) for v in node.values())
        return 0

    for lang in ("id", "en"):
        print(f"[tolgee] {project_name} verifikasi {lang}: {_count(data.get(lang, {}))} key+terjemahan")
    return True


def main() -> int:
    if not wait_ready():
        print(f"[tolgee] server {BASE} belum siap")
        return 1
    token = login()
    if not token:
        return 1
    ok_all = True
    only = {s.strip() for s in os.environ.get("TOLGEE_ONLY", "").split(",") if s.strip()}
    for project_name, app in (
        ("edulink-teacher", "teacher"),
        ("edulink-education", "education"),
        ("edulink-admin", "admin"),
        ("edulink-ui", "ui"),
    ):
        if only and app not in only:
            continue
        ok_all = seed_project(token, project_name, app) and ok_all
    return 0 if ok_all else 2


if __name__ == "__main__":
    sys.exit(main())
