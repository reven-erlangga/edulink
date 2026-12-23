"""Hierarki pengumuman: SaaS→foundation, yayasan→school_admin,
admin sekolah→staff, guru→siswa/orang tua kelas diajar (+ visibilitas)."""
from __future__ import annotations

import os
import uuid

import httpx
import pytest
from argon2 import PasswordHasher
from sqlalchemy import create_engine
from sqlalchemy import text as sa_text

from app.core.config import settings

ph = PasswordHasher()
PWD = "announce-secret"
DB = os.environ.get("EDULINK_DB_TESTS") == "1"


async def _gql(query: str, token: str | None = None, variables: dict | None = None, path: str = "/graphql") -> dict:
    from app.main import app as fastapi_app

    headers = {"Authorization": f"Bearer {token}"} if token else {}
    payload: dict = {"query": query}
    if variables is not None:
        payload["variables"] = variables
    async with httpx.AsyncClient(transport=httpx.ASGITransport(app=fastapi_app), base_url="http://t") as client:
        return (await client.post(path, json=payload, headers=headers)).json()


async def _login(subdomain: str, email: str) -> str:
    res = await _gql(
        "mutation($a: LoginArgs!) { authLogin(args: $a) { accessToken } }",
        variables={"a": {"subdomain": subdomain, "email": email, "password": PWD}},
    )
    assert "errors" not in res, res
    return res["data"]["authLogin"]["accessToken"]


@pytest.mark.skipif(not DB, reason="butuh DB (EDULINK_DB_TESTS=1)")
@pytest.mark.asyncio
async def test_announcement_hierarchy_flow():
    owner = create_engine(settings().migration_url_tenant)
    m = uuid.uuid4().hex[:8]
    keys = ("school", "ay", "class1", "class2", "subject", "cs1",
            "stu1", "stu2", "u_owner", "u_principal", "u_teacher", "u_teacher2",
            "u_s1", "u_s2", "u_parent", "u_finance", "guardian")
    ids = {k: uuid.uuid4() for k in keys}
    org_id = None
    try:
        with owner.connect() as conn:
            org_row = conn.execute(sa_text("SELECT id, subdomain FROM organizations WHERE slug = 'demo'")).first()
            assert org_row, "jalankan make seed dulu"
            org_id, subdomain = org_row
        with owner.begin() as conn:
            conn.execute(sa_text("INSERT INTO schools (id, organization_id, name, code, is_active) VALUES (:i,:o,:n,:c,true)"),
                         {"i": ids["school"], "o": org_id, "n": f"Ann School {m}", "c": f"A{m}"})
            conn.execute(sa_text("INSERT INTO academic_years (id, school_id, name, is_active) VALUES (:i,:s,'2026/2027',true)"),
                         {"i": ids["ay"], "s": ids["school"]})
            for ck, nm in (("class1", "7A Ann"), ("class2", "7B Ann")):
                conn.execute(sa_text("INSERT INTO classes (id, school_id, academic_year_id, name) VALUES (:i,:s,:a,:n)"),
                             {"i": ids[ck], "s": ids["school"], "a": ids["ay"], "n": nm})
            conn.execute(sa_text("INSERT INTO subjects (id, organization_id, code, name) VALUES (:i,:o,:c,'IPA')"),
                         {"i": ids["subject"], "o": org_id, "c": f"A{m}"[:10]})
            for key, email, role, sid in [
                ("u_owner", f"ao-{m}@t.local", "owner", None),
                ("u_principal", f"ap-{m}@t.local", "principal", ids["school"]),
                ("u_teacher", f"at-{m}@t.local", "teacher", ids["school"]),
                ("u_teacher2", f"at2-{m}@t.local", "teacher", ids["school"]),
                ("u_s1", f"as1-{m}@t.local", "student", ids["school"]),
                ("u_s2", f"as2-{m}@t.local", "student", ids["school"]),
                ("u_parent", f"apar-{m}@t.local", "parent", None),
                ("u_finance", f"af-{m}@t.local", "finance", ids["school"]),
            ]:
                conn.execute(sa_text("INSERT INTO users (id, organization_id, email, password_hash, full_name) VALUES (:i,:o,:e,:p,:n)"),
                             {"i": ids[key], "o": org_id, "e": email, "p": ph.hash(PWD), "n": key})
                conn.execute(sa_text("INSERT INTO user_roles (id, organization_id, user_id, school_id, role) VALUES (gen_random_uuid(),:o,:u,:s,:r)"),
                             {"o": org_id, "u": ids[key], "s": sid, "r": role})
            for sk, nis, uname, ukey in (("stu1", f"AN{m}1", "Siswa Ann 1", "u_s1"), ("stu2", f"AN{m}2", "Siswa Ann 2", "u_s2")):
                conn.execute(sa_text("INSERT INTO students (id, organization_id, current_school_id, nis, full_name, gender, user_id) VALUES (:i,:o,:s,:n,:nm,'L',:u)"),
                             {"i": ids[sk], "o": org_id, "s": ids["school"], "n": nis, "nm": uname, "u": ids[ukey]})
            conn.execute(sa_text("INSERT INTO enrollments (id, school_id, student_id, class_id, academic_year_id, status, enrolled_at) VALUES (gen_random_uuid(),:s,:st,:c,:a,'active', now())"),
                         {"s": ids["school"], "st": ids["stu1"], "c": ids["class1"], "a": ids["ay"]})
            conn.execute(sa_text("INSERT INTO enrollments (id, school_id, student_id, class_id, academic_year_id, status, enrolled_at) VALUES (gen_random_uuid(),:s,:st,:c,:a,'active', now())"),
                         {"s": ids["school"], "st": ids["stu2"], "c": ids["class2"], "a": ids["ay"]})
            conn.execute(sa_text("INSERT INTO class_subjects (id, school_id, class_id, subject_id, teacher_id) VALUES (:i,:s,:c,:sub,:t)"),
                         {"i": ids["cs1"], "s": ids["school"], "c": ids["class1"], "sub": ids["subject"], "t": ids["u_teacher"]})
            conn.execute(sa_text("INSERT INTO guardians (id, organization_id, full_name, user_id) VALUES (:i,:o,:n,:u)"),
                         {"i": ids["guardian"], "o": org_id, "n": "Wali Ann", "u": ids["u_parent"]})
            conn.execute(sa_text("INSERT INTO student_guardians (id, organization_id, student_id, guardian_id, is_primary) VALUES (gen_random_uuid(),:o,:s,:g,true)"),
                         {"o": org_id, "s": ids["stu1"], "g": ids["guardian"]})

        tok_owner = await _login(subdomain, f"ao-{m}@t.local")
        tok_principal = await _login(subdomain, f"ap-{m}@t.local")
        tok_teacher = await _login(subdomain, f"at-{m}@t.local")
        tok_s1 = await _login(subdomain, f"as1-{m}@t.local")
        tok_parent = await _login(subdomain, f"apar-{m}@t.local")
        C1, C2, S = str(ids["class1"]), str(ids["class2"]), str(ids["school"])
        CREATE = ("mutation($t:String!,$b:String!,$a:String!,$s:ID,$c:ID){ createAnnouncement("
                  "title:$t,body:$b,audience:$a,schoolId:$s,classId:$c){ id audience schoolId classId } }")

        def has_notif(uid_key: str, title: str) -> bool:
            with owner.connect() as conn:
                return conn.execute(
                    sa_text("SELECT 1 FROM notifications WHERE user_id = :u AND title = :t"),
                    {"u": ids[uid_key], "t": title},
                ).scalar() is not None

        # 1) Guru → siswa kelas diajar: siswa+wali kelas itu kena, kelas lain tidak.
        r1 = await _gql(CREATE, tok_teacher, {"t": "PR IPA besok", "b": "kerjakan bab 3", "a": "student", "s": S, "c": C1})
        assert "errors" not in r1, r1
        assert r1["data"]["createAnnouncement"]["classId"] == C1
        assert has_notif("u_s1", "PR IPA besok") is True
        assert has_notif("u_s2", "PR IPA besok") is False
        # Wali (audiens parent) dari guru yang sama.
        r2 = await _gql(CREATE, tok_teacher, {"t": "Info wali kelas", "b": "rapat Jumat", "a": "parent", "s": S, "c": C1})
        assert "errors" not in r2, r2
        assert has_notif("u_parent", "Info wali kelas") is True

        # 2) Guru ke kelas yang bukan diajar → FORBIDDEN; guru audiens staff → FORBIDDEN.
        bad1 = await _gql(CREATE, tok_teacher, {"t": "Nyasar", "b": "x", "a": "student", "s": S, "c": C2})
        assert bad1["errors"][0]["extensions"]["code"] == "FORBIDDEN", bad1
        bad2 = await _gql(CREATE, tok_teacher, {"t": "Staf?", "b": "x", "a": "staff", "s": S, "c": C1})
        assert bad2["errors"][0]["extensions"]["code"] == "FORBIDDEN", bad2

        # 3) Admin sekolah (principal) → staff satu sekolah.
        r3 = await _gql(CREATE, tok_principal, {"t": "Rapat guru", "b": "Senin 07.00", "a": "staff", "s": S})
        assert "errors" not in r3, r3
        assert has_notif("u_teacher", "Rapat guru") is True
        assert has_notif("u_finance", "Rapat guru") is True
        assert has_notif("u_s1", "Rapat guru") is False

        # 4) Yayasan (owner) → school_admin; dan foundation hanya via platform.
        r4 = await _gql(CREATE, tok_owner, {"t": "Instruksi yayasan", "b": "laporan Jumat", "a": "school_admin"})
        assert "errors" not in r4, r4
        assert has_notif("u_principal", "Instruksi yayasan") is True
        assert has_notif("u_teacher", "Instruksi yayasan") is False
        bad3 = await _gql(CREATE, tok_owner, {"t": "Foundation palsu", "b": "x", "a": "foundation"})
        assert bad3["errors"][0]["extensions"]["code"] == "FORBIDDEN", bad3

        # 5) Siswa tidak bisa membuat pengumuman.
        bad4 = await _gql(CREATE, tok_s1, {"t": "Aksi", "b": "x", "a": "all", "s": S})
        assert bad4["errors"][0]["extensions"]["code"] == "FORBIDDEN", bad4

        # 6) Visibilitas daftar: siswa melihat student+all, bukan staff/school_admin.
        lst = await _gql("query { announcements { title audience } }", tok_s1)
        titles = {a["title"] for a in lst["data"]["announcements"]}
        assert "PR IPA besok" in titles and "Info wali kelas" not in titles, titles
        assert "Rapat guru" not in titles and "Instruksi yayasan" not in titles, titles
        # Wali: parent+all, bukan student-audience.
        lst_p = await _gql("query { announcements { title audience } }", tok_parent)
        titles_p = {a["title"] for a in lst_p["data"]["announcements"]}
        assert "Info wali kelas" in titles_p and "PR IPA besok" not in titles_p, titles_p

        # 7) SaaS admin (platform) → foundation untuk tenant ini.
        plat = await _gql(
            'mutation { platformLogin(email: "super@edulink.id", password: "platform-password") }',
            path="/admin/graphql",
        )
        assert "errors" not in plat, plat
        ptok = plat["data"]["platformLogin"]
        r5 = await _gql(
            "mutation($t:String!){ createPlatformAnnouncement(tenantId:$t,title:\"Info SaaS\",body:\"pemeliharaan Ahad\",isPinned:true) }",
            ptok, {"t": str(org_id)}, path="/admin/graphql",
        )
        assert r5["data"]["createPlatformAnnouncement"] is True, r5
        assert has_notif("u_owner", "Info SaaS") is True
        lst_o = await _gql("query { announcements { title audience } }", tok_owner)
        assert any(a["title"] == "Info SaaS" and a["audience"] == "foundation" for a in lst_o["data"]["announcements"]), lst_o
    finally:
        if org_id is not None:
            with owner.begin() as conn:
                conn.execute(sa_text("DELETE FROM notifications WHERE organization_id = :o AND school_id = :s"), {"o": org_id, "s": ids["school"]})
                conn.execute(sa_text("DELETE FROM notifications WHERE user_id = ANY(:u)"), {"u": [ids[k] for k in keys if k.startswith("u_")]})
                conn.execute(sa_text("DELETE FROM announcements WHERE organization_id = :o AND school_id = :s"), {"o": org_id, "s": ids["school"]})
                conn.execute(sa_text("DELETE FROM announcements WHERE organization_id = :o AND audience = 'foundation' AND title = 'Info SaaS'"), {"o": org_id})
                conn.execute(sa_text("DELETE FROM announcements WHERE author_id = ANY(:u)"), {"u": [ids[k] for k in keys if k.startswith("u_")]})
                conn.execute(sa_text("DELETE FROM student_guardians WHERE guardian_id = :g"), {"g": ids["guardian"]})
                conn.execute(sa_text("DELETE FROM guardians WHERE id = :g"), {"g": ids["guardian"]})
                conn.execute(sa_text("DELETE FROM enrollments WHERE school_id = :s"), {"s": ids["school"]})
                conn.execute(sa_text("DELETE FROM students WHERE current_school_id = :s"), {"s": ids["school"]})
                conn.execute(sa_text("DELETE FROM class_subjects WHERE id = :i"), {"i": ids["cs1"]})
                conn.execute(sa_text("DELETE FROM classes WHERE school_id = :s"), {"s": ids["school"]})
                conn.execute(sa_text("DELETE FROM academic_years WHERE school_id = :s"), {"s": ids["school"]})
                conn.execute(sa_text("DELETE FROM subjects WHERE id = :i"), {"i": ids["subject"]})
                conn.execute(sa_text("DELETE FROM notifications WHERE user_id = ANY(:u)"), {"u": [ids[k] for k in keys if k.startswith("u_")]})
                conn.execute(sa_text("DELETE FROM audit_logs WHERE actor_user_id = ANY(:u)"), {"u": [ids[k] for k in keys if k.startswith("u_")]})
                conn.execute(sa_text("DELETE FROM user_sessions WHERE user_id = ANY(:u)"), {"u": [ids[k] for k in keys if k.startswith("u_")]})
                conn.execute(sa_text("DELETE FROM user_roles WHERE user_id = ANY(:u)"), {"u": [ids[k] for k in keys if k.startswith("u_")]})
                conn.execute(sa_text("DELETE FROM users WHERE id = ANY(:u)"), {"u": [ids[k] for k in keys if k.startswith("u_")]})
                conn.execute(sa_text("DELETE FROM schools WHERE id = :i"), {"i": ids["school"]})
        owner.dispose()
