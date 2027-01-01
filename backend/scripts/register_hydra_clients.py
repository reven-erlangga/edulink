"""Registrasi OAuth2 client EduLink ke Ory Hydra (plans/30 §5.2) — idempoten.

Jalankan setelah hydra jalan:
  HYDRA_ADMIN_URL=http://localhost:4445 ../.venv/bin/python scripts/register_hydra_clients.py

Client dibuat/di-update berdasarkan client_id. Secret dibaca dari env
(prod: secret store; dev: default compose). Redirect URI memakai pola
wildcard per subdomain tenant + entri localhost dev.
"""
from __future__ import annotations

import os
import sys

import httpx

ADMIN = os.environ.get("HYDRA_ADMIN_URL", "http://localhost:4445").rstrip("/")
AUDIENCE = "https://api.edulink.id"

CLIENTS = [
    {
        "client_id": "edulink-client",
        "name": "EduLink Client (admin BFF)",
        "secret_env": "HYDRA_CLIENT_SECRET",
        "secret_default": "dev-only-hydra-client-secret",
        "auth_method": "client_secret_basic",
        "redirect_uris": [
            "http://localhost:4321/api/auth/callback",
            "http://demo.localhost:4321/api/auth/callback",
            "http://yadika.localhost:4321/api/auth/callback",
            "https://*.edulink.com/api/auth/callback",
        ],
    },
    {
        "client_id": "edulink-teacher",
        "name": "EduLink Teacher (PWA Framework7)",
        # Public client SPA: tanpa secret, PKCE wajib dari aplikasi.
        "secret_env": "HYDRA_TEACHER_CLIENT_SECRET",
        "secret_default": "dev-only-hydra-teacher-secret",
        "auth_method": "none",
        "redirect_uris": [
            "http://localhost:4323/auth/callback",
            "http://demo.localhost:4323/auth/callback",
            "http://yadika.localhost:4323/auth/callback",
            "http://guru.demo.localhost:4323/auth/callback",
            "http://guru.yadika.localhost:4323/auth/callback",
            "https://*.edulink.com/teacher/auth/callback",
            "https://guru.*.edulink.com/auth/callback",
            # Dev: Hydra mewajibkan post_logout_redirect_uri satu port dengan
            # redirect_uri; tujuan logout ada di port client 4321. Callback
            # BFF admin ini menukar kode sebagai client admin (bukan guru),
            # jadi kode guru tidak bisa ditukar di sini.
            "http://localhost:4321/api/auth/callback",
            "http://demo.localhost:4321/api/auth/callback",
            "http://yadika.localhost:4321/api/auth/callback",
            "http://guru.demo.localhost:4321/api/auth/callback",
            "http://guru.yadika.localhost:4321/api/auth/callback",
        ],
        "post_logout_redirect_uris": [
            "http://localhost:4323/",
            "http://demo.localhost:4323/",
            "http://yadika.localhost:4323/",
            "http://guru.demo.localhost:4323/",
            "http://guru.yadika.localhost:4323/",
            "https://*.edulink.com/teacher/",
            "https://guru.*.edulink.com/",
            # Tujuan logout utama: langsung halaman login tenant (tanpa
            # layar perantara "sudah keluar" di dalam app).
            "http://localhost:4321/auth/login",
            "http://demo.localhost:4321/auth/login",
            "http://yadika.localhost:4321/auth/login",
            "http://guru.demo.localhost:4321/auth/login",
            "http://guru.yadika.localhost:4321/auth/login",
            "https://*.edulink.com/auth/login",
            "https://guru.*.edulink.com/auth/login",
        ],
        # Origin browser SPA untuk endpoint token/revoke (CORS Hydra per client).
        "allowed_cors_origins": [
            "http://localhost:4323",
            "http://demo.localhost:4323",
            "http://yadika.localhost:4323",
            "http://guru.demo.localhost:4323",
            "http://guru.yadika.localhost:4323",
            "https://*.edulink.com",
            "https://guru.*.edulink.com",
        ],
    },
    {
        "client_id": "edulink-education",
        "name": "EduLink Education (PWA Framework7)",
        "secret_env": "HYDRA_EDUCATION_CLIENT_SECRET",
        "secret_default": "dev-only-hydra-education-secret",
        "auth_method": "none",
        "redirect_uris": [
            "http://localhost:4324/auth/callback",
            "http://demo.localhost:4324/auth/callback",
            "http://yadika.localhost:4324/auth/callback",
            "http://belajar.demo.localhost:4324/auth/callback",
            "http://belajar.yadika.localhost:4324/auth/callback",
            "https://*.edulink.com/education/auth/callback",
            "https://belajar.*.edulink.com/auth/callback",
            # Dev: pasangan port 4321 untuk post_logout (lihat catatan guru).
            "http://localhost:4321/api/auth/callback",
            "http://demo.localhost:4321/api/auth/callback",
            "http://yadika.localhost:4321/api/auth/callback",
            "http://belajar.demo.localhost:4321/api/auth/callback",
            "http://belajar.yadika.localhost:4321/api/auth/callback",
        ],
        "post_logout_redirect_uris": [
            "http://localhost:4324/",
            "http://demo.localhost:4324/",
            "http://yadika.localhost:4324/",
            "http://belajar.demo.localhost:4324/",
            "http://belajar.yadika.localhost:4324/",
            "https://*.edulink.com/education/",
            "https://belajar.*.edulink.com/",
            # Tujuan logout utama: langsung halaman login tenant.
            "http://localhost:4321/auth/login",
            "http://demo.localhost:4321/auth/login",
            "http://yadika.localhost:4321/auth/login",
            "http://belajar.demo.localhost:4321/auth/login",
            "http://belajar.yadika.localhost:4321/auth/login",
            "https://*.edulink.com/auth/login",
            "https://belajar.*.edulink.com/auth/login",
        ],
        # Origin browser SPA untuk endpoint token/revoke (CORS Hydra per client).
        "allowed_cors_origins": [
            "http://localhost:4324",
            "http://demo.localhost:4324",
            "http://yadika.localhost:4324",
            "http://belajar.demo.localhost:4324",
            "http://belajar.yadika.localhost:4324",
            "https://*.edulink.com",
            "https://belajar.*.edulink.com",
        ],
    },
    {
        "client_id": "edulink-backend",
        "name": "EduLink Backend (introspection)",
        "secret_env": "HYDRA_BACKEND_CLIENT_SECRET",
        "secret_default": "dev-only-hydra-backend-secret",
        "auth_method": "client_secret_basic",
        "redirect_uris": [],
        "grants": ["client_credentials"],
    },
    {
        "client_id": "edulink-access",
        "name": "EduLink Access (introspection)",
        "secret_env": "HYDRA_ACCESS_CLIENT_SECRET",
        "secret_default": "dev-only-hydra-access-secret",
        "auth_method": "client_secret_basic",
        "redirect_uris": [],
        "grants": ["client_credentials"],
    },
]


def payload_for(spec: dict) -> dict:
    body = {
        "client_id": spec["client_id"],
        "client_name": spec["name"],
        "grant_types": spec.get("grants", ["authorization_code", "refresh_token"]),
        "response_types": ["code"] if not spec.get("grants") else [],
        "redirect_uris": spec["redirect_uris"],
        "post_logout_redirect_uris": spec.get("post_logout_redirect_uris", []),
        "allowed_cors_origins": spec.get("allowed_cors_origins", []),
        "scope": "openid offline_access",
        "audience": [AUDIENCE],
        "token_endpoint_auth_method": spec["auth_method"],
        "skip_consent": True,
        "skip_logout_consent": True,
    }
    if spec["auth_method"] == "client_secret_basic":
        body["client_secret"] = os.environ.get(spec["secret_env"], spec["secret_default"])
    return body


def find_existing(client: httpx.Client, client_id: str) -> str | None:
    # Hydra v26: endpoint client admin di /admin/clients (bukan /admin/oauth2/clients)
    resp = client.get("/admin/clients", params={"limit": 1000})
    resp.raise_for_status()
    for item in resp.json():
        if item.get("client_id") == client_id:
            # v26: list response tidak membawa id internal — client_id adalah kunci API-nya
            return item["client_id"]
    return None


def main() -> int:
    with httpx.Client(base_url=ADMIN, timeout=10) as client:
        for spec in CLIENTS:
            body = payload_for(spec)
            existing = find_existing(client, spec["client_id"])
            if existing:
                resp = client.put(f"/admin/clients/{existing}", json=body)
                action = "updated"
            else:
                resp = client.post("/admin/clients", json=body)
                action = "created"
            resp.raise_for_status()
            print(f"{action}: {spec['client_id']}")
    return 0


if __name__ == "__main__":
    sys.exit(main())
