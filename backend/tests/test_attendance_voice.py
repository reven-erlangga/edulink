"""Fase 3/4 presensi suara (plans/31 §8): parser nama Indonesia, STT ringan, endpoint, privasi."""
from __future__ import annotations

import json
import os
import uuid

import httpx
import pytest
from argon2 import PasswordHasher
from sqlalchemy import create_engine, text as sa_text

from app.core.config import settings
from app.domains.tenant.services.attendance_voice import parse_attendance_transcript
from app.services.rate_limit import reset as reset_rate_limit
from app.services.speech import SpeechError, TranscriptResult, transcribe_audio

ph = PasswordHasher()
PWD = "fase3-voice-secret"
DB = os.environ.get("EDULINK_DB_TESTS") == "1"

ROSTER = [
    {"id": "s1", "full_name": "Budi Sutanto", "preferred_name": None},
    {"id": "s2", "full_name": "Siti Aminah", "preferred_name": None},
    {"id": "s3", "full_name": "Andi Pratama", "preferred_name": None},
    {"id": "s4", "full_name": "Dedi Kurniawan", "preferred_name": None},
    {"id": "s5", "full_name": "Muhammad Rizky", "preferred_name": "Rizky"},
]


def _by_id(result: dict) -> dict:
    return {p["studentId"]: p for p in result["proposals"]}


def test_parser_exceptions_default_and_collective():
    out = parse_attendance_transcript("Budi sakit, Siti izin, Andi alpa, sisanya hadir", ROSTER)
    m = _by_id(out)
    assert m["s1"]["status"] == "sakit"
    assert m["s2"]["status"] == "izin"
    assert m["s3"]["status"] == "alpa"
    assert m["s4"]["status"] == "hadir"
    assert m["s5"]["status"] == "hadir"
    assert out["unrecognized"] == [] and out["ambiguous"] == [] and out["conflicts"] == []

    all_hadir = _by_id(parse_attendance_transcript("semua hadir", ROSTER))
    assert set(all_hadir) == {"s1", "s2", "s3", "s4", "s5"}
    assert all(p["status"] == "hadir" for p in all_hadir.values())

    except_siti = _by_id(parse_attendance_transcript("semua hadir kecuali Siti", ROSTER))
    assert "s2" not in except_siti and set(except_siti) == {"s1", "s3", "s4", "s5"}

    # Explicit exception menang atas baseline collective
    mixed = _by_id(parse_attendance_transcript("Budi sakit, semua hadir", ROSTER))
    assert mixed["s1"]["status"] == "sakit"
    assert mixed["s2"]["status"] == "hadir"


def test_parser_shared_names_commas_and_conjunction():
    out = _by_id(parse_attendance_transcript("Budi dan Andi sakit", ROSTER))
    assert out["s1"]["status"] == "sakit" and out["s3"]["status"] == "sakit"

    out2 = _by_id(parse_attendance_transcript("Budi, Andi, Siti sakit", ROSTER))
    assert {k for k, v in out2.items() if v["status"] == "sakit"} == {"s1", "s2", "s3"}

    out3 = _by_id(parse_attendance_transcript("Budi sakit dan Siti izin", ROSTER))
    assert out3["s1"]["status"] == "sakit" and out3["s2"]["status"] == "izin"


def test_parser_first_name_fuzzy_note_and_preferred_name():
    out = _by_id(parse_attendance_transcript("Budi Su Tanto sakit demam", ROSTER))
    assert out["s1"]["studentName"] == "Budi Sutanto"
    assert out["s1"]["status"] == "sakit" and out["s1"]["note"] == "demam"
    assert out["s1"]["confidence"] >= 0.72

    out2 = _by_id(parse_attendance_transcript("rizky izin acara keluarga", ROSTER))
    assert out2["s5"]["status"] == "izin" and out2["s5"]["note"] == "acara keluarga"

    # phishing/typo ringan tetap cocok lewat fuzzy
    out3 = _by_id(parse_attendance_transcript("sity aminah hadir", ROSTER))
    assert out3["s2"]["status"] == "hadir"


def test_parser_ambiguous_same_first_name_not_guessed():
    roster = [
        {"id": "a", "full_name": "Budi Santoso", "preferred_name": None},
        {"id": "b", "full_name": "Budi Sutanto", "preferred_name": None},
        {"id": "c", "full_name": "Siti Aminah", "preferred_name": None},
    ]
    out = parse_attendance_transcript("Budi sakit", roster)
    assert out["proposals"] == []
    assert len(out["ambiguous"]) == 1
    amb = out["ambiguous"][0]
    assert amb["mention"] == "budi" and amb["status"] == "sakit"
    assert {c["studentId"] for c in amb["candidates"]} == {"a", "b"}


def test_parser_conflicts_duplicates_unrecognized_and_lexicon():
    conflict = parse_attendance_transcript("Budi hadir, Budi alpa", ROSTER)
    assert conflict["proposals"] == []
    assert len(conflict["conflicts"]) == 1
    assert conflict["conflicts"][0]["studentId"] == "s1"
    assert {o["status"] for o in conflict["conflicts"][0]["options"]} == {"hadir", "alpa"}

    dup = parse_attendance_transcript("Budi hadir, Budi hadir", ROSTER)
    assert len(dup["proposals"]) == 1 and dup["conflicts"] == []

    unknown = parse_attendance_transcript("Xyz sakit", ROSTER)
    assert unknown["proposals"] == [] and "xyz" in unknown["unrecognized"]

    phrases = parse_attendance_transcript("Budi tidak hadir, Siti masuk angin", ROSTER)
    pm = _by_id(phrases)
    assert pm["s1"]["status"] == "alpa" and pm["s2"]["status"] == "sakit"

    custom = parse_attendance_transcript(
        "Budi siap", ROSTER, lexicon={"hadir": ["siap"], "sakit": ["demam"]}
    )
    assert _by_id(custom)["s1"]["status"] == "hadir"

    pending = parse_attendance_transcript("Budi", ROSTER)
    assert pending["proposals"] == [] and any("budi" in x for x in pending["ignored"])

    empty = parse_attendance_transcript("", ROSTER)
    assert empty["proposals"] == [] and empty["transcript"] == ""


def test_speech_stub_and_validation(monkeypatch):
    monkeypatch.setenv("EDULINK_STT_PROVIDER", "stub")
    monkeypatch.setenv("EDULINK_STT_STUB_TEXT", "Budi sakit, sisanya hadir")
    settings.cache_clear()
    try:
        import asyncio

        res = asyncio.run(transcribe_audio(b"dummy-audio", "audio/webm", language="id-ID"))
        assert res.text == "Budi sakit, sisanya hadir" and res.provider == "stub"
        with pytest.raises(SpeechError) as exc:
            asyncio.run(transcribe_audio(b"", "audio/webm"))
        assert exc.value.code == "BAD_AUDIO"
    finally:
        settings.cache_clear()


def test_schema_and_voice_helpers_present():
    from app.api.graphql.tenant import _schema
    sdl = _schema.as_str()
    for field in ("attendanceVoiceConsent", "recordSchoolConsent", "updateStudent"):
        assert field in sdl, field
    assert "preferredName" in sdl
    item_input = sdl[sdl.index("input AttendanceItemInput"):sdl.index("input AttendanceItemInput") + 180]
    assert "source" in item_input, item_input


# ---------------------------------------------------------------------------
# E2E DB endpoint
# ---------------------------------------------------------------------------
async def _gql(query: str, token: str | None = None, variables: dict | None = None) -> dict:
    from app.main import app as fastapi_app

    headers = {"Authorization": f"Bearer {token}"} if token else {}
    payload: dict = {"query": query}
    if variables is not None:
        payload["variables"] = variables
    async with httpx.AsyncClient(transport=httpx.ASGITransport(app=fastapi_app), base_url="http://t") as client:
        return (await client.post("/graphql", json=payload, headers=headers)).json()


async def _login(subdomain: str, email: str) -> str:
    res = await _gql(
        "mutation($a: LoginArgs!) { authLogin(args: $a) { accessToken } }",
        variables={"a": {"subdomain": subdomain, "email": email, "password": PWD}},
    )
    assert "errors" not in res, res
    return res["data"]["authLogin"]["accessToken"]


async def _post_voice(token: str | None, class_id: str, *, text: bytes = b"fake-audio-bytes",
                      filename: str = "voice.webm", content_type: str = "audio/webm",
                      date_s: str = "2026-12-20"):
    from app.main import app as fastapi_app

    headers = {"Authorization": f"Bearer {token}"} if token else {}
    data = {"classId": class_id, "date": date_s}
    files = {"audio": (filename, text, content_type)}
    async with httpx.AsyncClient(transport=httpx.ASGITransport(app=fastapi_app), base_url="http://t") as client:
        return await client.post("/attendance/voice", data=data, files=files, headers=headers)


@pytest.mark.skipif(not DB, reason="butuh DB (EDULINK_DB_TESTS=1)")
@pytest.mark.asyncio
async def test_voice_endpoint_auth_scope_audio_consent_rate_limit_and_audit(monkeypatch):
    owner = create_engine(settings().migration_url_tenant)
    m = uuid.uuid4().hex[:8]
    ids = {k: uuid.uuid4() for k in ("school", "ay", "class", "subject", "cs", "stu1", "stu2", "u_owner", "u_teacher", "u_teacher2", "u_s1", "u_s2")}
    emails = {k: f"v-{k}-{m}@test.local" for k in ("owner", "teacher", "teacher2", "s1", "s2")}
    transcripts = iter([
        "Budi sakit, Siti izin, sisanya hadir",
        "Budi Su Tanto sakit demam",
    ])

    async def fake_transcribe(audio_bytes, content_type, *, language="id-ID", roster_hint=None, max_seconds=30):
        return TranscriptResult(text=next(transcripts), language=language, duration_ms=1234, provider="stub")

    reset_rate_limit()
    try:
        with owner.connect() as conn:
            org_row = conn.execute(sa_text("SELECT id, subdomain FROM organizations WHERE slug = 'demo'")).first()
            assert org_row, "jalankan make seed dulu"
            org_id, subdomain = org_row
        with owner.begin() as conn:
            conn.execute(sa_text("INSERT INTO schools (id, organization_id, name, code, is_active) VALUES (:i,:o,:n,:c,true)"),
                         {"i": ids["school"], "o": org_id, "n": f"Voice School {m}", "c": f"V{m}"})
            conn.execute(sa_text("INSERT INTO academic_years (id, school_id, name, is_active) VALUES (:i,:s,'2026/2027',true)"),
                         {"i": ids["ay"], "s": ids["school"]})
            conn.execute(sa_text("INSERT INTO classes (id, school_id, academic_year_id, name) VALUES (:i,:s,:a,'7A Voice')"),
                         {"i": ids["class"], "s": ids["school"], "a": ids["ay"]})
            conn.execute(sa_text("INSERT INTO subjects (id, organization_id, code, name) VALUES (:i,:o,:c,'Matematika')"),
                         {"i": ids["subject"], "o": org_id, "c": f"V{m}"[:10]})
            for key, email, role, sid in [
                ("u_owner", emails["owner"], "owner", None),
                ("u_teacher", emails["teacher"], "teacher", ids["school"]),
                ("u_teacher2", emails["teacher2"], "teacher", ids["school"]),
                ("u_s1", emails["s1"], "student", ids["school"]),
                ("u_s2", emails["s2"], "student", ids["school"]),
            ]:
                conn.execute(sa_text("INSERT INTO users (id, organization_id, email, password_hash, full_name) VALUES (:i,:o,:e,:p,:n)"),
                             {"i": ids[key], "o": org_id, "e": email, "p": ph.hash(PWD), "n": key})
                conn.execute(sa_text("INSERT INTO user_roles (id, organization_id, user_id, school_id, role) VALUES (gen_random_uuid(),:o,:u,:s,:r)"),
                             {"o": org_id, "u": ids[key], "s": sid, "r": role})
            conn.execute(sa_text("INSERT INTO class_subjects (id, school_id, class_id, subject_id, teacher_id) VALUES (:i,:s,:c,:sub,:t)"),
                         {"i": ids["cs"], "s": ids["school"], "c": ids["class"], "sub": ids["subject"], "t": ids["u_teacher"]})
            for stu_key, user_key, nis, full, pref, enr in [
                ("stu1", "u_s1", f"V{m}1", "Budi Sutanto", "Budi", True),
                ("stu2", "u_s2", f"V{m}2", "Siti Aminah", None, True),
            ]:
                conn.execute(
                    sa_text("INSERT INTO students (id, organization_id, current_school_id, nis, full_name, preferred_name, user_id) "
                            "VALUES (:i,:o,:s,:n,:f,:p,:u)"),
                    {"i": ids[stu_key], "o": org_id, "s": ids["school"], "n": nis, "f": full, "p": pref, "u": ids[user_key]},
                )
                if enr:
                    conn.execute(
                        sa_text("INSERT INTO enrollments (id, school_id, student_id, class_id, academic_year_id, status) "
                                "VALUES (gen_random_uuid(),:s,:st,:c,:a,'active')"),
                        {"s": ids["school"], "st": ids[stu_key], "c": ids["class"], "a": ids["ay"]},
                    )
        owner_tok = await _login(subdomain, emails["owner"])
        guru_tok = await _login(subdomain, emails["teacher"])
        guru2_tok = await _login(subdomain, emails["teacher2"])
        siswa_tok = await _login(subdomain, emails["s1"])

        monkeypatch.setattr("app.services.speech.transcribe_audio", fake_transcribe)

        # 401 / 403 guard
        r_unauth = await _post_voice(None, str(ids["class"]))
        assert r_unauth.status_code == 401
        r_student = await _post_voice(siswa_tok, str(ids["class"]))
        assert r_student.status_code == 403

        # Guru kelas lain ditolak
        r_other = await _post_voice(guru2_tok, str(ids["class"]))
        assert r_other.status_code == 403

        # Voice disabled default (sekolah) → 403
        r_off = await _post_voice(guru_tok, str(ids["class"]))
        assert r_off.status_code == 403 and "belum diaktifkan" in r_off.json()["detail"]

        # Enable voice + consent flag; tanpa consent ditolak
        for key, val in [("attendance.voice_enabled", "true"), ("attendance.voice_require_consent", "true"),
                         ("attendance.voice_rate_per_minute", "1"), ("attendance.voice_max_audio_mb", "1")]:
            res = await _gql(
                "mutation($k:String!,$v:String!,$s:ID!){ setConfigSetting(key:$k, valueJson:$v, scopeType:\"school\", schoolId:$s){ valueJson } }",
                owner_tok, {"k": key, "v": val, "s": str(ids["school"])},
            )
            assert "errors" not in res, res
        r_consent = await _post_voice(guru_tok, str(ids["class"]))
        assert r_consent.status_code == 403 and "Persetujuan" in r_consent.json()["detail"]

        # Catat consent sekolah (admin) → status consented
        rec = await _gql(
            "mutation($s:ID!){ recordSchoolConsent(schoolId:$s, policyVersion:\"v1\"){ schoolId consented policyVersion acceptedAt } }",
            owner_tok, {"s": str(ids["school"])},
        )
        assert "errors" not in rec and rec["data"]["recordSchoolConsent"]["consented"] is True
        status_q = await _gql(
            "query($s:ID!){ attendanceVoiceConsent(schoolId:$s){ consented policyVersion } }",
            owner_tok, {"s": str(ids["school"])},
        )
        assert status_q["data"]["attendanceVoiceConsent"]["consented"] is True
        # Guru kelas ini kini boleh MEMBACA status consent (teacher app menampilkan statusnya).
        consent_teacher = await _gql(
            "query($s:ID!){ attendanceVoiceConsent(schoolId:$s){ consented } }", guru_tok, {"s": str(ids["school"])}
        )
        assert "errors" not in consent_teacher, consent_teacher
        assert consent_teacher["data"]["attendanceVoiceConsent"]["consented"] is True

        # Bad type / too big
        r_type = await _post_voice(guru_tok, str(ids["class"]), content_type="text/plain")
        assert r_type.status_code == 400
        r_big = await _post_voice(guru_tok, str(ids["class"]), text=b"a" * (1024 * 1024 + 10))
        assert r_big.status_code == 413
        r_date = await _post_voice(guru_tok, str(ids["class"]), date_s="20-12-2026")
        assert r_date.status_code == 400

        # Sukses parse + review contract
        r_ok = await _post_voice(guru_tok, str(ids["class"]))
        assert r_ok.status_code == 200, r_ok.text
        body = r_ok.json()
        assert body["transcript"].startswith("Budi sakit")
        assert body["language"] == "id-ID" and body["provider"] == "stub" and body["durationMs"] == 1234
        props = {p["studentName"]: p for p in body["proposals"]}
        assert props["Budi Sutanto"]["status"] == "sakit"
        assert props["Siti Aminah"]["status"] == "izin"
        assert body["ambiguous"] == [] and body["conflicts"] == []

        # Rate limit 1/menit → permintaan berikut 429
        r_rate = await _post_voice(guru_tok, str(ids["class"]))
        assert r_rate.status_code == 429
        reset_rate_limit()

        # Error provider: too long 422 / unavailable 503 / timeout 504
        async def raise_err(code):
            async def _f(*a, **k):
                raise SpeechError(code, f"test {code}")
            return _f
        monkeypatch.setattr("app.services.speech.transcribe_audio", await raise_err("AUDIO_TOO_LONG"))
        r_long = await _post_voice(guru_tok, str(ids["class"]))
        assert r_long.status_code == 422
        reset_rate_limit()
        monkeypatch.setattr("app.services.speech.transcribe_audio", await raise_err("STT_UNAVAILABLE"))
        r_unav = await _post_voice(guru_tok, str(ids["class"]))
        assert r_unav.status_code == 503
        reset_rate_limit()
        monkeypatch.setattr("app.services.speech.transcribe_audio", await raise_err("STT_TIMEOUT"))
        r_timeout = await _post_voice(guru_tok, str(ids["class"]))
        assert r_timeout.status_code == 504
        reset_rate_limit()

        # Audit voice.parse tanpa transkrip/nama (no PII)
        with owner.connect() as conn:
            audits = conn.execute(
                sa_text("SELECT after::text FROM audit_logs WHERE action = 'attendance.voice.parse' AND actor_user_id = :u "),
                {"u": ids["u_teacher"]},
            ).all()
            assert len(audits) >= 1
            payload = audits[0][0]
            assert "proposals" in payload and "durationMs" in payload
            assert "Budi" not in payload and "sakit" not in payload.lower()

        # preferred_name: update via updateStudent → studentDetail, dan dipakai parser
        upd = await _gql(
            "mutation($id:ID!){ updateStudent(studentId:$id, preferredName:\"Budi S\") }", owner_tok, {"id": str(ids["stu1"])}
        )
        assert "errors" not in upd, upd
        detail = await _gql(
            "query($id:ID!){ studentDetail(studentId:$id){ id preferredName } }", owner_tok, {"id": str(ids["stu1"])}
        )
        assert detail["data"]["studentDetail"]["preferredName"] == "Budi S"
        parsed = parse_attendance_transcript("Budi S sakit", [{"id": "x", "full_name": "Budi Sutanto", "preferred_name": "Budi S"}])
        assert parsed["proposals"][0]["status"] == "sakit"

        # submitAttendance per-item source voice → tersimpan + audit apply + metrik produk tanpa PII
        ses = await _gql(
            "mutation($c:ID!,$d:String!){ createAttendanceSession(classId:$c, sessionDate:$d){ id } }",
            guru_tok, {"c": str(ids["class"]), "d": "2026-12-20"},
        )
        assert "errors" not in ses, ses
        sid = ses["data"]["createAttendanceSession"]["id"]
        items = [
            {"studentId": str(ids["stu1"]), "status": "sakit", "note": "demam", "source": "voice"},
            {"studentId": str(ids["stu2"]), "status": "hadir", "note": "", "source": "manual"},
        ]
        sub = await _gql(
            "mutation($s:ID!,$i:[AttendanceItemInput!]!){ submitAttendance(sessionId:$s, items:$i) }",
            guru_tok, {"s": sid, "i": items},
        )
        assert "errors" not in sub, sub
        with owner.connect() as conn:
            rows = conn.execute(sa_text(
                "SELECT student_id, source FROM attendance_records WHERE session_id = :s"
            ), {"s": sid}).all()
            src_map = {str(r[0]): r[1] for r in rows}
            assert src_map[str(ids["stu1"])] == "voice" and src_map[str(ids["stu2"])] == "manual"
            apply_audit = conn.execute(sa_text(
                "SELECT after::text FROM audit_logs WHERE action = 'attendance.voice.apply' "
                "AND actor_user_id = :u ORDER BY created_at DESC LIMIT 1"
            ), {"u": ids["u_teacher"]}).first()
            assert apply_audit and "count" in apply_audit[0]
        bad = await _gql(
            "mutation($s:ID!,$i:[AttendanceItemInput!]!){ submitAttendance(sessionId:$s, items:$i) }",
            guru_tok, {"s": sid, "i": [{"studentId": str(ids["stu1"]), "status": "hadir", "note": "", "source": "hacker"}]},
        )
        assert bad["errors"][0]["extensions"]["code"] == "BAD_REQUEST"

        plat = create_engine(settings().migration_url_platform)
        with plat.connect() as conn:
            ev = conn.execute(sa_text(
                "SELECT properties::text FROM product_events WHERE event = 'attendance.voice.parse' "
                "AND user_id = :u ORDER BY id DESC LIMIT 1"
            ), {"u": ids["u_teacher"]}).first()
            assert ev is not None, "metrik attendance.voice.parse harus tercatat"
            payload = ev[0]
            for key in ("duration_ms", "proposals", "ambiguous", "conflicts"):
                assert key in payload
            assert "Budi" not in payload and "sakit" not in payload.lower()
        plat.dispose()
    finally:
        reset_rate_limit()
        with owner.begin() as conn:
            conn.execute(sa_text("DELETE FROM attendance_records WHERE session_id IN (SELECT id FROM attendance_sessions WHERE class_id = :c)"), {"c": ids["class"]})
            conn.execute(sa_text("DELETE FROM attendance_sessions WHERE class_id = :c"), {"c": ids["class"]})
            conn.execute(sa_text("DELETE FROM consent_records WHERE school_id = :s"), {"s": ids["school"]})
            conn.execute(sa_text("DELETE FROM audit_logs WHERE actor_user_id = ANY(:u)"), {"u": [ids[k] for k in ("u_owner", "u_teacher", "u_teacher2", "u_s1", "u_s2")]})
            conn.execute(sa_text("DELETE FROM config_overrides WHERE school_id = :s"), {"s": ids["school"]})
            conn.execute(sa_text("DELETE FROM enrollments WHERE class_id = :c"), {"c": ids["class"]})
            conn.execute(sa_text("DELETE FROM class_subjects WHERE id = :i"), {"i": ids["cs"]})
            conn.execute(sa_text("DELETE FROM students WHERE id = ANY(ARRAY[:a,:b])"), {"a": ids["stu1"], "b": ids["stu2"]})
            conn.execute(sa_text("DELETE FROM classes WHERE id = :i"), {"i": ids["class"]})
            conn.execute(sa_text("DELETE FROM academic_years WHERE id = :i"), {"i": ids["ay"]})
            conn.execute(sa_text("DELETE FROM subjects WHERE id = :i"), {"i": ids["subject"]})
            conn.execute(sa_text("DELETE FROM user_sessions WHERE user_id = ANY(:u)"), {"u": [ids[k] for k in ("u_owner", "u_teacher", "u_teacher2", "u_s1", "u_s2")]})
            conn.execute(sa_text("DELETE FROM user_roles WHERE user_id = ANY(:u)"), {"u": [ids[k] for k in ("u_owner", "u_teacher", "u_teacher2", "u_s1", "u_s2")]})
            conn.execute(sa_text("DELETE FROM users WHERE id = ANY(:u)"), {"u": [ids[k] for k in ("u_owner", "u_teacher", "u_teacher2", "u_s1", "u_s2")]})
            conn.execute(sa_text("DELETE FROM schools WHERE id = :i"), {"i": ids["school"]})
        owner.dispose()
        plat_clean = create_engine(settings().migration_url_platform)
        with plat_clean.begin() as conn:
            conn.execute(sa_text("DELETE FROM product_events WHERE user_id = ANY(:u)"),
                         {"u": [ids[k] for k in ("u_owner", "u_teacher", "u_teacher2", "u_s1", "u_s2")]})
        plat_clean.dispose()
