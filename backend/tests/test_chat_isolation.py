"""Isolasi membership chat grup kelas (negatif) — butuh DB (EDULINK_DB_TESTS=1)."""
from __future__ import annotations

import os
import uuid

import httpx
import pytest
from argon2 import PasswordHasher
from sqlalchemy import create_engine, text as s

pytestmark = pytest.mark.skipif(
    os.environ.get("EDULINK_DB_TESTS") != "1", reason="butuh DB (EDULINK_DB_TESTS=1)"
)
from app.core.config import settings  # noqa: E402
from app.main import app as fastapi_app  # noqa: E402

ph = PasswordHasher()
MARK = uuid.uuid4().hex[:6]


async def gql(query: str, token: str | None = None, variables: dict | None = None):
    headers = {"Authorization": f"Bearer {token}"} if token else {}
    async with httpx.AsyncClient(transport=httpx.ASGITransport(app=fastapi_app), base_url="http://t") as client:
        payload = {"query": query}
        if variables:
            payload["variables"] = variables
        return (await client.post("/graphql", json=payload, headers=headers)).json()


async def login(sub: str, email: str, password: str = "demo-password") -> str:
    res = await gql(
        "mutation($a: LoginArgs!) { authLogin(args: $a) { accessToken } }",
        variables={"a": {"subdomain": sub, "email": email, "password": password}},
    )
    assert "errors" not in res, res
    return res["data"]["authLogin"]["accessToken"]


@pytest.mark.asyncio
async def test_chat_membership_isolation_negative():
    _pl = create_engine(settings().migration_url_platform)
    with _pl.connect() as _c:
        _has = _c.execute(s("SELECT 1 FROM tenants WHERE subdomain='yadika'")).scalar()
    _pl.dispose()
    if not _has:
        pytest.skip("tenant yadika belum ter-provision di DB ini (dibuat manual via Laravel PC-1)")
    gtok = await login("yadika", "guru@yadika.sch.id")
    stok = await login("yadika", "siswa@yadika.sch.id")
    ptok = await login("yadika", "ortu@yadika.sch.id")

    rooms = await gql("query { classChatRooms { id audience className } }", gtok)
    assert "errors" not in rooms, rooms
    all_rooms = rooms["data"]["classChatRooms"]
    parent_room = next(r["id"] for r in all_rooms if r["audience"] == "parent")
    student_room = next(r["id"] for r in all_rooms if r["audience"] == "student")

    # Siswa tidak boleh membaca / menulis room orang tua.
    r1 = await gql("query($r: ID!) { classChatMessages(roomId: $r) { id } }", stok, {"r": parent_room})
    assert r1["errors"][0]["extensions"]["code"] == "PERMISSION_DENIED"
    r2 = await gql("mutation($r: ID!, $b: String!) { sendClassChatMessage(roomId: $r, body: $b) { id } }",
                   stok, {"r": parent_room, "b": "coba"})
    assert r2["errors"][0]["extensions"]["code"] == "PERMISSION_DENIED"

    # Orang tua tidak boleh membaca / menulis room siswa.
    r3 = await gql("query($r: ID!) { classChatMessages(roomId: $r) { id } }", ptok, {"r": student_room})
    assert r3["errors"][0]["extensions"]["code"] == "PERMISSION_DENIED"
    r4 = await gql("mutation($r: ID!, $b: String!) { sendClassChatMessage(roomId: $r, body: $b) { id } }",
                   ptok, {"r": student_room, "b": "coba"})
    assert r4["errors"][0]["extensions"]["code"] == "PERMISSION_DENIED"

    # Guru dari kelas lain (tanpa relasi kelas 7A) tidak boleh membuka room ini.
    pl = create_engine(settings().migration_url_tenant)
    uid = uuid.uuid4()
    email = f"guru-lain-{MARK}@yadika.sch.id"
    try:
        with pl.begin() as c:
            org = c.execute(s("SELECT id FROM organizations WHERE slug = 'yadika'")).scalar()
            school = c.execute(s("SELECT c.school_id FROM classes c JOIN schools s ON s.id = c.school_id WHERE s.organization_id = :o AND c.name = '7A Demo' LIMIT 1"), {"o": org}).scalar()
            assert school is not None, "kelas 7A Demo tidak ditemukan"
            c.execute(
                s("INSERT INTO users (id, organization_id, email, password_hash, full_name) "
                  "VALUES (:id, :o, :e, :p, :n)"),
                {"id": uid, "o": org, "e": email, "p": ph.hash("guru-lain-pass"), "n": "Guru Lain"},
            )
            c.execute(
                s("INSERT INTO user_roles (id, organization_id, user_id, school_id, role) "
                  "VALUES (gen_random_uuid(), :o, :u, :s, 'teacher')"),
                {"o": org, "u": uid, "s": school},
            )
        other = await login("yadika", email, "guru-lain-pass")
        r5 = await gql("query($r: ID!) { classChatMessages(roomId: $r) { id } }", other, {"r": parent_room})
        assert r5["errors"][0]["extensions"]["code"] == "PERMISSION_DENIED"
        own_rooms = await gql("query { classChatRooms { id className } }", other)
        assert "errors" not in own_rooms, own_rooms
        assert all(r["className"] != "7A Demo" for r in own_rooms["data"]["classChatRooms"])
    finally:
        with pl.begin() as c:
            c.execute(s("DELETE FROM user_sessions WHERE user_id = :u"), {"u": uid})
            c.execute(s("DELETE FROM user_roles WHERE user_id = :u"), {"u": uid})
            c.execute(s("DELETE FROM users WHERE id = :u"), {"u": uid})
