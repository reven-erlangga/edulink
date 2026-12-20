"""updateMyProfile e2e — EDULINK_DB_TESTS=1.

Login owner demo (pooled) → updateMyProfile (nama/HP/foto) → `me` mencerminkan;
validasi nama kosong & URL foto non-http ditolak VALIDATION_FAILED.
Data demo owner dipulihkan di finally.
"""
from __future__ import annotations

import os

import httpx
import pytest

pytestmark = pytest.mark.skipif(
    os.environ.get("EDULINK_DB_TESTS") != "1", reason="butuh DB (EDULINK_DB_TESTS=1)"
)
from app.main import app as fastapi_app  # noqa: E402

ME_Q = "query { me { fullName email phone photoUrl } }"
UPDATE_M = (
    "mutation($fn: String, $p: String, $ph: String) "
    "{ updateMyProfile(fullName: $fn, phone: $p, photoUrl: $ph) { fullName email phone photoUrl } }"
)


async def gql(query: str, token: str | None = None, variables: dict | None = None):
    h = {"Authorization": f"Bearer {token}"} if token else {}
    async with httpx.AsyncClient(transport=httpx.ASGITransport(app=fastapi_app), base_url="http://t") as client:
        payload = {"query": query}
        if variables:
            payload["variables"] = variables
        return (await client.post("/graphql", json=payload, headers=h)).json()


async def login_token(email: str, password: str, subdomain: str) -> str:
    res = await gql(
        "mutation($a: LoginArgs!) { authLogin(args: $a) { accessToken } }",
        variables={"a": {"subdomain": subdomain, "email": email, "password": password}},
    )
    assert "errors" not in res, res
    return res["data"]["authLogin"]["accessToken"]


@pytest.mark.asyncio
async def test_update_my_profile_roundtrip_and_validation():
    token = await login_token("owner@demo.sch.id", "demo-password", "demo")
    me0 = (await gql(ME_Q, token))["data"]["me"]
    assert me0["email"] == "owner@demo.sch.id"
    orig = {"fn": me0["fullName"], "p": me0["phone"] or "", "ph": me0["photoUrl"] or ""}
    try:
        # ubah nama + HP + foto
        res = await gql(UPDATE_M, token, {"fn": "Budi Uji Profil", "p": "0812000111", "ph": "https://example.com/budi.png"})
        assert "errors" not in res, res
        upd = res["data"]["updateMyProfile"]
        assert upd["fullName"] == "Budi Uji Profil"
        assert upd["phone"] == "0812000111"
        assert upd["photoUrl"] == "https://example.com/budi.png"
        # me mencerminkan perubahan
        me1 = (await gql(ME_Q, token))["data"]["me"]
        assert me1 == upd

        # validasi: nama kosong
        bad = await gql(UPDATE_M, token, {"fn": "   ", "p": None, "ph": None})
        assert bad["data"] is None
        assert bad["errors"][0]["extensions"]["code"] == "VALIDATION_FAILED"

        # validasi: URL foto non-http
        bad2 = await gql(UPDATE_M, token, {"fn": None, "p": None, "ph": "ftp://contoh/foto.png"})
        assert bad2["data"] is None
        assert bad2["errors"][0]["extensions"]["code"] == "VALIDATION_FAILED"

        # kosongkan HP + foto
        cleared = await gql(UPDATE_M, token, {"fn": None, "p": "", "ph": ""})
        assert "errors" not in cleared, cleared
        assert cleared["data"]["updateMyProfile"]["phone"] is None
        assert cleared["data"]["updateMyProfile"]["photoUrl"] is None
        # nama tidak berubah saat field lain saja yang dikirim
        assert cleared["data"]["updateMyProfile"]["fullName"] == "Budi Uji Profil"
    finally:
        restore = await gql(UPDATE_M, token, orig)
        assert "errors" not in restore, restore
