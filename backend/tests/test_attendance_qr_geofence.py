"""Fase 1 presensi otomatis (plans/31 §6): QR dinamis, geofence, live Sync.

Unit selalu jalan; E2E DB di-gate EDULINK_DB_TESTS=1.
"""
from __future__ import annotations

import json
import os
import uuid
from datetime import datetime, timezone

import httpx
import pytest
from argon2 import PasswordHasher
from sqlalchemy import create_engine, text as sa_text

from app.core.config import settings
from app.domains.tenant.services import attendance_qr as qr
from app.domains.tenant.services.geo import check_geofence, haversine_m, valid_coordinates

ph = PasswordHasher()
PWD = "fase1-attendance-secret"
DB = os.environ.get("EDULINK_DB_TESTS") == "1"


# ---------------------------------------------------------------------------
# Unit — QR token & geofence
# ---------------------------------------------------------------------------
def test_qr_token_roundtrip_rotation_and_rejection():
    sid = str(uuid.uuid4())
    secret = qr.new_qr_secret()
    now = 1_800_000_000.0
    rotation = 20
    bucket = qr.bucket_for(now, rotation)
    token = qr.make_qr_token(sid, secret, bucket)
    assert token.startswith(f"v1|{sid}|{bucket}|")
    assert len(token) < 120
    assert qr.parse_qr_token(token) == (sid, bucket)

    assert qr.verify_qr_token(token, sid, secret, now_ts=now, rotation_seconds=rotation, grace_buckets=1) == (True, "OK")
    # Masih dalam grace bucket berikutnya (satu bucket setelah terbit) → valid
    assert qr.verify_qr_token(
        token, sid, secret, now_ts=now + rotation, rotation_seconds=rotation, grace_buckets=1
    ) == (True, "OK")
    # Lewat grace → expired
    assert qr.verify_qr_token(
        token, sid, secret, now_ts=now + 2 * rotation + 1, rotation_seconds=rotation, grace_buckets=1
    ) == (False, "QR_EXPIRED")
    # Signature salah / session lain / format rusak
    bad = token[:-1] + ("A" if token[-1] != "A" else "B")
    assert qr.verify_qr_token(bad, sid, secret, now_ts=now, rotation_seconds=rotation)[1] == "QR_INVALID"
    assert qr.verify_qr_token(token, str(uuid.uuid4()), secret, now_ts=now, rotation_seconds=rotation)[1] == "QR_INVALID"
    assert qr.verify_qr_token("not-a-token", sid, secret, now_ts=now)[1] == "QR_INVALID"
    assert qr.verify_qr_token(token, sid, None, now_ts=now)[1] == "QR_INVALID"

    exp = qr.token_expires_at(now, rotation, grace_buckets=1)
    assert exp.tzinfo is not None
    # bucket sekarang + grace 1 + 1 bucket berjalan → (B + 2) * rotation
    assert int(exp.timestamp()) == (bucket + 2) * rotation


def test_geofence_haversine_and_limits():
    center = (-6.200000, 106.800000)
    assert haversine_m(*center, *center) == 0.0
    within = check_geofence(
        center_lat=center[0], center_lng=center[1], radius_m=100,
        latitude=-6.2004, longitude=106.8000, accuracy_m=12, max_accuracy_m=100,
    )
    assert within.ok and within.reason is None and within.distance_m is not None and within.distance_m <= 100
    outside = check_geofence(
        center_lat=center[0], center_lng=center[1], radius_m=100,
        latitude=-6.2050, longitude=106.8000, accuracy_m=12, max_accuracy_m=100,
    )
    assert not outside.ok and outside.reason == "OUTSIDE_GEOFENCE" and outside.distance_m and outside.distance_m > 100
    inaccurate = check_geofence(
        center_lat=center[0], center_lng=center[1], radius_m=100,
        latitude=-6.2004, longitude=106.8000, accuracy_m=150, max_accuracy_m=100,
    )
    assert inaccurate.reason == "LOCATION_INACCURATE"
    missing = check_geofence(
        center_lat=center[0], center_lng=center[1], radius_m=100,
        latitude=None, longitude=None, accuracy_m=None, max_accuracy_m=100,
    )
    assert missing.reason == "LOCATION_REQUIRED"
    invalid = check_geofence(
        center_lat=center[0], center_lng=center[1], radius_m=100,
        latitude=200, longitude=106.8, accuracy_m=10, max_accuracy_m=100,
    )
    assert invalid.reason == "LOCATION_REQUIRED"
    assert not valid_coordinates(95, 0) and valid_coordinates(-6.2, 106.8)


def test_schema_has_fase1_fields():
    from app.api.graphql.tenant import _schema
    sdl = _schema.as_str()
    for field in (
        "attendanceSessionQrToken", "checkInAttendance", "startAttendanceCheckin",
        "attendanceLive", "attendanceCheckinInfo", "attendanceGeofenceSettings", "setSchoolGeofence", "setClassGeofence",
    ):
        assert field in sdl, field
    for typ in ("AttendanceQrTokenGql", "AttendanceCheckinResultGql", "AttendanceLiveGql", "AttendanceGeofenceGql"):
        assert typ in sdl, typ


# ---------------------------------------------------------------------------
# E2E DB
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


@pytest.mark.skipif(not DB, reason="butuh DB (EDULINK_DB_TESTS=1)")
@pytest.mark.asyncio
async def test_qr_geofence_checkin_sync_and_negative_cases(monkeypatch):
    owner = create_engine(settings().migration_url_tenant)
    m = uuid.uuid4().hex[:8]
    push_calls: list[dict] = []

    def fake_schedule_push(subs, title, body, url="/"):
        push_calls.append({
            "endpoints": [s["endpoint"] for s in subs],
            "title": title, "body": body, "url": url,
        })

    monkeypatch.setattr("app.services.push.schedule_push", fake_schedule_push)
    ids = {k: uuid.uuid4() for k in (
        "school", "ay", "class", "subject", "cs", "stu1", "stu2", "stu3", "ses", "u_owner", "u_teacher", "u_teacher2",
        "u_s1", "u_s2", "u_s3",
    )}
    emails = {k: f"{k}-{m}@test.local" for k in ("owner", "teacher", "teacher2", "s1", "s2", "s3")}
    center_lat, center_lng = -6.200000, 106.800000
    try:
        with owner.connect() as conn:
            org_row = conn.execute(sa_text("SELECT id, subdomain FROM organizations WHERE slug = 'demo'")).first()
            assert org_row, "jalankan make seed dulu"
            org_id, subdomain = org_row
        with owner.begin() as conn:
            # temp school
            conn.execute(
                sa_text("INSERT INTO schools (id, organization_id, name, code, is_active) VALUES (:i, :o, :n, :c, true)"),
                {"i": ids["school"], "o": org_id, "n": f"F1 School {m}", "c": f"F1{m}"},
            )
            conn.execute(
                sa_text("INSERT INTO academic_years (id, school_id, name, is_active) VALUES (:i, :s, '2026/2027', true)"),
                {"i": ids["ay"], "s": ids["school"]},
            )
            conn.execute(
                sa_text("INSERT INTO classes (id, school_id, academic_year_id, name) VALUES (:i, :s, :a, '7A F1')"),
                {"i": ids["class"], "s": ids["school"], "a": ids["ay"]},
            )
            conn.execute(
                sa_text("INSERT INTO subjects (id, organization_id, code, name) VALUES (:i, :o, :c, 'Matematika')"),
                {"i": ids["subject"], "o": org_id, "c": f"M{m}"[:10]},
            )
            # users: owner(org), teacher, teacher2, students
            for key, email, role, sid in [
                ("u_owner", emails["owner"], "owner", None),
                ("u_teacher", emails["teacher"], "teacher", ids["school"]),
                ("u_teacher2", emails["teacher2"], "teacher", ids["school"]),
                ("u_s1", emails["s1"], "student", ids["school"]),
                ("u_s2", emails["s2"], "student", ids["school"]),
                ("u_s3", emails["s3"], "student", ids["school"]),
            ]:
                conn.execute(
                    sa_text("INSERT INTO users (id, organization_id, email, password_hash, full_name) "
                            "VALUES (:i, :o, :e, :p, :n)"),
                    {"i": ids[key], "o": org_id, "e": email, "p": ph.hash(PWD), "n": key},
                )
                conn.execute(
                    sa_text("INSERT INTO user_roles (id, organization_id, user_id, school_id, role) "
                            "VALUES (gen_random_uuid(), :o, :u, :s, :r)"),
                    {"o": org_id, "u": ids[key], "s": sid, "r": role},
                )
            conn.execute(
                sa_text("INSERT INTO class_subjects (id, school_id, class_id, subject_id, teacher_id) "
                        "VALUES (:i, :s, :c, :sub, :t)"),
                {"i": ids["cs"], "s": ids["school"], "c": ids["class"], "sub": ids["subject"], "t": ids["u_teacher"]},
            )
            for stu_key, user_key, nis, enr in [
                ("stu1", "u_s1", f"S{m}1", True),
                ("stu2", "u_s2", f"S{m}2", True),
                ("stu3", "u_s3", f"S{m}3", False),  # tidak terdaftar di kelas
            ]:
                conn.execute(
                    sa_text("INSERT INTO students (id, organization_id, current_school_id, nis, full_name, user_id) "
                            "VALUES (:i, :o, :s, :n, :f, :u)"),
                    {"i": ids[stu_key], "o": org_id, "s": ids["school"], "n": nis,
                     "f": f"Siswa {stu_key}", "u": ids[user_key]},
                )
                if enr:
                    conn.execute(
                        sa_text("INSERT INTO enrollments (id, school_id, student_id, class_id, academic_year_id, status) "
                                "VALUES (gen_random_uuid(), :s, :st, :c, :a, 'active')"),
                        {"s": ids["school"], "st": ids[stu_key], "c": ids["class"], "a": ids["ay"]},
                    )
        with owner.begin() as conn:
            for user_key, ep_suffix in [("u_s2", "s2"), ("u_s3", "s3")]:
                conn.execute(
                    sa_text("INSERT INTO push_subscriptions (id, organization_id, user_id, endpoint, p256dh, auth) "
                            "VALUES (gen_random_uuid(), :o, :u, :e, 'p256dh-test', 'auth-test')"),
                    {"o": org_id, "u": ids[user_key], "e": f"https://push.test/{m}/{ep_suffix}"},
                )
        owner_tok = await _login(subdomain, emails["owner"])
        guru_tok = await _login(subdomain, emails["teacher"])
        guru2_tok = await _login(subdomain, emails["teacher2"])
        s1_tok = await _login(subdomain, emails["s1"])
        s2_tok = await _login(subdomain, emails["s2"])
        s3_tok = await _login(subdomain, emails["s3"])

        # Geofence settings API (admin sekolah/owner)
        geo_set = await _gql(
            "mutation($s:ID!, $lat:Float, $lng:Float, $r:Int){ setSchoolGeofence(schoolId:$s, latitude:$lat, longitude:$lng, radiusM:$r) { schoolId latitude longitude radiusM classes { classId className } } }",
            owner_tok, {"s": str(ids["school"]), "lat": center_lat, "lng": center_lng, "r": 100},
        )
        assert "errors" not in geo_set, geo_set
        assert geo_set["data"]["setSchoolGeofence"]["latitude"] == center_lat
        assert len(geo_set["data"]["setSchoolGeofence"]["classes"]) == 1
        cls_geo = await _gql(
            "mutation($c:ID!, $lat:Float, $lng:Float, $r:Int){ setClassGeofence(classId:$c, roomName:\"Ruang 7A\", latitude:$lat, longitude:$lng, radiusM:$r){ classId className roomName latitude longitude radiusM } }",
            owner_tok, {"c": str(ids["class"]), "lat": center_lat, "lng": center_lng, "r": 50},
        )
        assert "errors" not in cls_geo, cls_geo
        assert cls_geo["data"]["setClassGeofence"]["roomName"] == "Ruang 7A"
        assert cls_geo["data"]["setClassGeofence"]["radiusM"] == 50
        # Kosongkan override kelas agar sesi memakai titik/radius sekolah (100m)
        cls_clear = await _gql(
            "mutation($c:ID!){ setClassGeofence(classId:$c, roomName:\"\", latitude:null, longitude:null, radiusM:null){ roomName latitude longitude radiusM } }",
            owner_tok, {"c": str(ids["class"])},
        )
        assert "errors" not in cls_clear, cls_clear
        assert cls_clear["data"]["setClassGeofence"]["latitude"] is None
        # Guru kelas ini kini boleh MEMBACA geofence (teacher app menampilkan titik kelas);
        # guru sekolah lain tetap ditolak.
        geo_guru = await _gql(
            "query($s:ID!){ attendanceGeofenceSettings(schoolId:$s){ schoolId } }", guru_tok, {"s": str(ids["school"])}
        )
        assert "errors" not in geo_guru, geo_guru
        geo_denied = await _gql(
            "query($s:ID!){ attendanceGeofenceSettings(schoolId:$s){ schoolId } }", guru2_tok, {"s": str(ids["school"])}
        )
        assert geo_denied["errors"][0]["extensions"]["code"] == "PERMISSION_DENIED"

        # Config: checkin flag sekolah off → start ditolak; lalu owner aktifkan (school scope)
        off = await _gql(
            "mutation($k:String!, $v:String!, $s:ID!){ setConfigSetting(key:$k, valueJson:$v, scopeType:\"school\", schoolId:$s){ valueJson } }",
            owner_tok, {"k": "attendance.checkin_enabled", "v": "false", "s": str(ids["school"])},
        )
        assert "errors" not in off, off

        ses_res = await _gql(
            "mutation($c:ID!, $d:String!){ createAttendanceSession(classId:$c, sessionDate:$d){ id status } }",
            guru_tok, {"c": str(ids["class"]), "d": "2026-12-20"},
        )
        assert "errors" not in ses_res, ses_res
        session_id = ses_res["data"]["createAttendanceSession"]["id"]
        ids["ses"] = uuid.UUID(session_id)
        denied_start = await _gql(
            "mutation($s:ID!){ startAttendanceCheckin(sessionId:$s, mode:\"qr\"){ id } }", guru_tok, {"s": session_id}
        )
        assert denied_start["errors"][0]["extensions"]["code"] == "PRECONDITION_FAILED"

        on = await _gql(
            "mutation($k:String!, $v:String!, $s:ID!){ setConfigSetting(key:$k, valueJson:$v, scopeType:\"school\", schoolId:$s){ valueJson } }",
            owner_tok, {"k": "attendance.checkin_enabled", "v": "true", "s": str(ids["school"])},
        )
        assert "errors" not in on, on

        # Guru kelas lain (tak mengajar/ wali) tidak boleh start/ token/ live
        other_start = await _gql(
            "mutation($s:ID!){ startAttendanceCheckin(sessionId:$s, mode:\"qr\"){ id } }", guru2_tok, {"s": session_id}
        )
        assert other_start["errors"][0]["extensions"]["code"] == "PERMISSION_DENIED"

        started = await _gql(
            "mutation($s:ID!){ startAttendanceCheckin(sessionId:$s, mode:\"qr\"){ id status checkinEnabled checkinMode checkinDeadline checkinCount geoLat geoLng geoRadiusM } }",
            guru_tok, {"s": session_id},
        )
        assert "errors" not in started, started
        st = started["data"]["startAttendanceCheckin"]
        assert st["checkinEnabled"] is True and st["checkinMode"] == "qr"
        assert st["geoLat"] == center_lat and st["geoRadiusM"] == 100 and st["checkinDeadline"]

        tok_res = await _gql(
            "query($s:ID!){ attendanceSessionQrToken(sessionId:$s){ token expiresAt rotationSeconds checkinDeadline } }",
            guru_tok, {"s": session_id},
        )
        assert "errors" not in tok_res, tok_res
        qr1 = tok_res["data"]["attendanceSessionQrToken"]
        assert qr1["rotationSeconds"] == 20 and qr1["token"].startswith(f"v1|{session_id}|")
        tok_denied = await _gql(
            "query($s:ID!){ attendanceSessionQrToken(sessionId:$s){ token } }", guru2_tok, {"s": session_id}
        )
        assert tok_denied["errors"][0]["extensions"]["code"] == "PERMISSION_DENIED"
        tok_student = await _gql(
            "query($s:ID!){ attendanceSessionQrToken(sessionId:$s){ token } }", s1_tok, {"s": session_id}
        )
        assert tok_student["errors"][0]["extensions"]["code"] == "PERMISSION_DENIED"

        live0 = await _gql(
            "query($s:ID!){ attendanceLive(sessionId:$s){ checkinCount session { id } students { studentId studentName status source checkedInAt } } }",
            guru_tok, {"s": session_id},
        )
        assert "errors" not in live0, live0
        assert live0["data"]["attendanceLive"]["checkinCount"] == 0
        assert len(live0["data"]["attendanceLive"]["students"]) == 2
        live_s_denied = await _gql(
            "query($s:ID!){ attendanceLive(sessionId:$s){ checkinCount } }", s1_tok, {"s": session_id}
        )
        assert live_s_denied["errors"][0]["extensions"]["code"] == "PERMISSION_DENIED"

        # Non-student tidak boleh check-in
        teacher_checkin = await _gql(
            "mutation($s:ID!, $t:String!){ checkInAttendance(sessionId:$s, method:\"qr\", token:$t, latitude:-6.2001, longitude:106.8, accuracyM:10){ status } }",
            guru_tok, {"s": session_id, "t": qr1["token"]},
        )
        assert teacher_checkin["errors"][0]["extensions"]["code"] == "PERMISSION_DENIED"

        # Student terdaftar check-in sukses (geo dalam radius)
        ok = await _gql(
            "mutation($s:ID!, $t:String!){ checkInAttendance(sessionId:$s, method:\"qr\", token:$t, latitude:-6.2002, longitude:106.8000, accuracyM:12){ status message studentId alreadyCheckedIn distanceM checkedInAt } }",
            s1_tok, {"s": session_id, "t": qr1["token"]},
        )
        assert "errors" not in ok, ok
        res_c = ok["data"]["checkInAttendance"]
        assert res_c["status"] == "hadir" and res_c["alreadyCheckedIn"] is False
        assert res_c["distanceM"] is not None and 0 < res_c["distanceM"] < 100
        assert res_c["message"] == "Hadir — tercatat"

        # Duplikat check-in → idempotent alreadyCheckedIn
        dup = await _gql(
            "mutation($s:ID!, $t:String!){ checkInAttendance(sessionId:$s, method:\"qr\", token:$t, latitude:-6.2002, longitude:106.8000, accuracyM:12){ status alreadyCheckedIn message } }",
            s1_tok, {"s": session_id, "t": qr1["token"]},
        )
        assert "errors" not in dup, dup
        assert dup["data"]["checkInAttendance"]["alreadyCheckedIn"] is True
        assert dup["data"]["checkInAttendance"]["status"] == "hadir"

        # Siswa di luar radius ditolak; lokasi hilang / akurasi buruk ditolak
        outside = await _gql(
            "mutation($s:ID!, $t:String!){ checkInAttendance(sessionId:$s, method:\"qr\", token:$t, latitude:-6.2050, longitude:106.8000, accuracyM:12){ status } }",
            s2_tok, {"s": session_id, "t": qr1["token"]},
        )
        assert outside["errors"][0]["extensions"]["code"] == "OUTSIDE_GEOFENCE"
        missing_loc = await _gql(
            "mutation($s:ID!, $t:String!){ checkInAttendance(sessionId:$s, method:\"qr\", token:$t){ status } }",
            s2_tok, {"s": session_id, "t": qr1["token"]},
        )
        assert missing_loc["errors"][0]["extensions"]["code"] == "LOCATION_REQUIRED"
        bad_acc = await _gql(
            "mutation($s:ID!, $t:String!){ checkInAttendance(sessionId:$s, method:\"qr\", token:$t, latitude:-6.2002, longitude:106.8, accuracyM:500){ status } }",
            s2_tok, {"s": session_id, "t": qr1["token"]},
        )
        assert bad_acc["errors"][0]["extensions"]["code"] == "LOCATION_INACCURATE"

        # Token rusak / expired / siswa tak terdaftar
        with owner.connect() as conn:
            secret = conn.execute(sa_text("SELECT qr_secret FROM attendance_sessions WHERE id = :s"), {"s": session_id}).scalar()
            old_bucket = qr.bucket_for(__import__("time").time(), 20) - 5
            expired_token = qr.make_qr_token(session_id, secret, old_bucket)
        expired = await _gql(
            "mutation($s:ID!, $t:String!){ checkInAttendance(sessionId:$s, method:\"qr\", token:$t, latitude:-6.2002, longitude:106.8, accuracyM:12){ status } }",
            s2_tok, {"s": session_id, "t": expired_token},
        )
        assert expired["errors"][0]["extensions"]["code"] == "QR_EXPIRED"
        forged = await _gql(
            "mutation($s:ID!, $t:String!){ checkInAttendance(sessionId:$s, method:\"qr\", token:$t, latitude:-6.2002, longitude:106.8, accuracyM:12){ status } }",
            s2_tok, {"s": session_id, "t": qr1["token"][:-2] + "xx"},
        )
        assert forged["errors"][0]["extensions"]["code"] == "QR_INVALID"
        not_enrolled = await _gql(
            "mutation($s:ID!, $t:String!){ checkInAttendance(sessionId:$s, method:\"qr\", token:$t, latitude:-6.2002, longitude:106.8, accuracyM:12){ status } }",
            s3_tok, {"s": session_id, "t": qr1["token"]},
        )
        assert not_enrolled["errors"][0]["extensions"]["code"] == "PERMISSION_DENIED"

        # Live Sync guru: siswa 1 sudah hadir source qr; siswa 2 belum
        live1 = await _gql(
            "query($s:ID!){ attendanceLive(sessionId:$s){ checkinCount session { checkinEnabled } students { studentId studentName status source checkedInAt } } }",
            guru_tok, {"s": session_id},
        )
        assert "errors" not in live1, live1
        lv = live1["data"]["attendanceLive"]
        assert lv["checkinCount"] == 1 and lv["session"]["checkinEnabled"] is True
        by_stu = {x["studentId"]: x for x in lv["students"]}
        assert by_stu[str(ids["stu1"])]["status"] == "hadir" and by_stu[str(ids["stu1"])]["source"] == "qr"
        assert by_stu[str(ids["stu1"])]["checkedInAt"]
        assert by_stu[str(ids["stu2"])]["status"] is None

        # ── Fase 2: push check-in + deep link info siswa ──
        info_before = await _gql(
            "query($s:ID!){ attendanceCheckinInfo(sessionId:$s){ sessionId className sessionDate checkinMode checkinActive checkinDeadline alreadyCheckedIn myStatus myCheckedInAt } }",
            s2_tok, {"s": session_id},
        )
        assert "errors" not in info_before, info_before
        ib = info_before["data"]["attendanceCheckinInfo"]
        assert ib["className"] == "7A F1" and ib["checkinActive"] is True and ib["checkinMode"] == "qr"
        assert ib["alreadyCheckedIn"] is False and ib["myStatus"] is None
        info_teacher = await _gql(
            "query($s:ID!){ attendanceCheckinInfo(sessionId:$s){ sessionId } }", guru_tok, {"s": session_id}
        )
        assert info_teacher["errors"][0]["extensions"]["code"] == "PERMISSION_DENIED"

        # Flag push sekolah masih off → start mode push ditolak & tidak mengirim push
        push_off = await _gql(
            "mutation($s:ID!){ startAttendanceCheckin(sessionId:$s, mode:\"push\"){ id } }",
            guru_tok, {"s": session_id},
        )
        assert push_off["errors"][0]["extensions"]["code"] == "PRECONDITION_FAILED"
        assert push_calls == []

        push_on = await _gql(
            "mutation($k:String!, $v:String!, $s:ID!){ setConfigSetting(key:$k, valueJson:$v, scopeType:\"school\", schoolId:$s){ valueJson } }",
            owner_tok, {"k": "attendance.push_checkin_enabled", "v": "true", "s": str(ids["school"])},
        )
        assert "errors" not in push_on, push_on

        push_start = await _gql(
            "mutation($s:ID!){ startAttendanceCheckin(sessionId:$s, mode:\"push\"){ id checkinMode checkinEnabled checkinDeadline } }",
            guru_tok, {"s": session_id},
        )
        assert "errors" not in push_start, push_start
        assert push_start["data"]["startAttendanceCheckin"]["checkinMode"] == "push"
        assert len(push_calls) == 1, push_calls
        call0 = push_calls[0]
        assert call0["endpoints"] == [f"https://push.test/{m}/s2"], call0  # s3 tidak terdaftar di kelas
        assert "7A F1" in call0["title"] and "berlaku s.d." in call0["body"]
        assert call0["url"] == f"/attendance/checkin/{session_id}"
        assert "qr_secret" not in json.dumps(call0) and "token" not in json.dumps(call0)

        # Panggil ulang saat jendela push masih aktif → tidak spam push
        push_again = await _gql(
            "mutation($s:ID!){ startAttendanceCheckin(sessionId:$s, mode:\"push\"){ id checkinMode } }",
            guru_tok, {"s": session_id},
        )
        assert "errors" not in push_again, push_again
        assert len(push_calls) == 1

        # Mode push → token QR tidak tersedia; check-in QR ditolak
        no_qr_token = await _gql(
            "query($s:ID!){ attendanceSessionQrToken(sessionId:$s){ token } }", guru_tok, {"s": session_id}
        )
        assert no_qr_token["errors"][0]["extensions"]["code"] == "PRECONDITION_FAILED"
        qr_in_push = await _gql(
            "mutation($s:ID!, $t:String!){ checkInAttendance(sessionId:$s, method:\"qr\", token:$t, latitude:-6.2002, longitude:106.8, accuracyM:12){ status } }",
            s1_tok, {"s": session_id, "t": qr1["token"]},
        )
        assert qr_in_push["errors"][0]["extensions"]["code"] == "PRECONDITION_FAILED"

        # Push check-in: tanpa token, tetap wajib login + enrollment + jendela + geofence
        push_out = await _gql(
            "mutation($s:ID!){ checkInAttendance(sessionId:$s, method:\"push\", latitude:-6.2050, longitude:106.8, accuracyM:12){ status } }",
            s2_tok, {"s": session_id},
        )
        assert push_out["errors"][0]["extensions"]["code"] == "OUTSIDE_GEOFENCE"
        push_ok = await _gql(
            "mutation($s:ID!){ checkInAttendance(sessionId:$s, method:\"push\", latitude:-6.2002, longitude:106.8000, accuracyM:12){ status message alreadyCheckedIn distanceM checkedInAt } }",
            s2_tok, {"s": session_id},
        )
        assert "errors" not in push_ok, push_ok
        pc = push_ok["data"]["checkInAttendance"]
        assert pc["status"] == "hadir" and pc["alreadyCheckedIn"] is False and pc["message"] == "Hadir — tercatat"
        assert pc["distanceM"] is not None and 0 < pc["distanceM"] < 100
        push_dup = await _gql(
            "mutation($s:ID!){ checkInAttendance(sessionId:$s, method:\"push\", latitude:-6.2002, longitude:106.8000, accuracyM:12){ status alreadyCheckedIn } }",
            s2_tok, {"s": session_id},
        )
        assert push_dup["data"]["checkInAttendance"]["alreadyCheckedIn"] is True

        info_after = await _gql(
            "query($s:ID!){ attendanceCheckinInfo(sessionId:$s){ checkinMode checkinActive alreadyCheckedIn myStatus myCheckedInAt } }",
            s2_tok, {"s": session_id},
        )
        ia = info_after["data"]["attendanceCheckinInfo"]
        assert ia["alreadyCheckedIn"] is True and ia["myStatus"] == "hadir" and ia["myCheckedInAt"]
        info_s3 = await _gql(
            "query($s:ID!){ attendanceCheckinInfo(sessionId:$s){ sessionId } }", s3_tok, {"s": session_id}
        )
        assert info_s3["errors"][0]["extensions"]["code"] == "PERMISSION_DENIED"
        live_push = await _gql(
            "query($s:ID!){ attendanceLive(sessionId:$s){ checkinCount students { studentId status source checkedInAt checkinMethod } } }",
            guru_tok, {"s": session_id},
        )
        lvp = {x["studentId"]: x for x in live_push["data"]["attendanceLive"]["students"]}
        assert lvp[str(ids["stu2"])]["status"] == "hadir" and lvp[str(ids["stu2"])]["source"] == "push"
        assert lvp[str(ids["stu2"])]["checkinMethod"] == "push"
        assert live_push["data"]["attendanceLive"]["checkinCount"] == 2

        # Submit manual guru: status check-in yang sama mempertahankan source qr; siswa 2 alpa manual
        sub = await _gql(
            "mutation($s:ID!, $items:[AttendanceItemInput!]!){ submitAttendance(sessionId:$s, items:$items, source:\"manual\") }",
            guru_tok, {"s": session_id, "items": [
                {"studentId": str(ids["stu1"]), "status": "hadir", "note": ""},
                {"studentId": str(ids["stu2"]), "status": "alpa", "note": "tanpa keterangan"},
            ]},
        )
        assert "errors" not in sub, sub
        with owner.connect() as conn:
            rows = conn.execute(
                sa_text("SELECT student_id, status, source FROM attendance_records WHERE session_id = :s"),
                {"s": session_id},
            ).all()
            src = {str(r[0]): (r[1], r[2]) for r in rows}
            assert src[str(ids["stu1"])] == ("hadir", "qr")
            assert src[str(ids["stu2"])] == ("alpa", "manual")
            chk = conn.execute(
                sa_text("SELECT count(*), max(distance_m), bool_and(geo_ok) FROM attendance_checkins WHERE session_id = :s"),
                {"s": session_id},
            ).first()
            assert int(chk[0]) == 2 and chk[1] is not None and chk[2] is True
            methods = {r[0] for r in conn.execute(
                sa_text("SELECT method FROM attendance_checkins WHERE session_id = :s"), {"s": session_id}
            ).all()}
            assert methods == {"qr", "push"}

        # Setelah submit, check-in ditutup & token gagal dibuat
        closed = await _gql(
            "mutation($s:ID!, $t:String!){ checkInAttendance(sessionId:$s, method:\"qr\", token:$t, latitude:-6.2002, longitude:106.8, accuracyM:12){ status } }",
            s2_tok, {"s": session_id, "t": qr1["token"]},
        )
        assert closed["errors"][0]["extensions"]["code"] == "SESSION_CLOSED"
        no_tok = await _gql(
            "query($s:ID!){ attendanceSessionQrToken(sessionId:$s){ token } }", guru_tok, {"s": session_id}
        )
        assert no_tok["errors"][0]["extensions"]["code"] == "PRECONDITION_FAILED"
    finally:
        with owner.begin() as conn:
            conn.execute(sa_text("DELETE FROM audit_logs WHERE actor_user_id = ANY(:u)"), {"u": list(ids.values()) if False else [ids[k] for k in ("u_owner", "u_teacher", "u_teacher2", "u_s1", "u_s2", "u_s3")]})
            conn.execute(sa_text("DELETE FROM attendance_checkins WHERE session_id = :s OR student_id = ANY(ARRAY[:a, :b, :c])"),
                         {"s": ids["ses"], "a": ids["stu1"], "b": ids["stu2"], "c": ids["stu3"]})
            conn.execute(sa_text("DELETE FROM attendance_records WHERE session_id = :s OR student_id = ANY(ARRAY[:a, :b, :c])"),
                         {"s": ids["ses"], "a": ids["stu1"], "b": ids["stu2"], "c": ids["stu3"]})
            conn.execute(sa_text("DELETE FROM attendance_sessions WHERE id = :s"), {"s": ids["ses"]})
            conn.execute(sa_text("DELETE FROM attendance_sessions WHERE class_id = :c"), {"c": ids["class"]})
            conn.execute(sa_text("DELETE FROM enrollments WHERE class_id = :c OR student_id = ANY(ARRAY[:a, :b, :c])"),
                         {"c": ids["class"], "a": ids["stu1"], "b": ids["stu2"], "c": ids["stu3"]})
            conn.execute(sa_text("DELETE FROM class_subjects WHERE id = :i"), {"i": ids["cs"]})
            conn.execute(sa_text("DELETE FROM students WHERE id = ANY(ARRAY[:a, :b, :c])"),
                         {"a": ids["stu1"], "b": ids["stu2"], "c": ids["stu3"]})
            conn.execute(sa_text("DELETE FROM classes WHERE id = :i"), {"i": ids["class"]})
            conn.execute(sa_text("DELETE FROM academic_years WHERE id = :i"), {"i": ids["ay"]})
            conn.execute(sa_text("DELETE FROM subjects WHERE id = :i"), {"i": ids["subject"]})
            conn.execute(sa_text("DELETE FROM push_subscriptions WHERE user_id = ANY(:u)"), {"u": [ids[k] for k in ("u_owner", "u_teacher", "u_teacher2", "u_s1", "u_s2", "u_s3")]})
            conn.execute(sa_text("DELETE FROM config_overrides WHERE config_key = ANY(ARRAY['attendance.checkin_enabled','attendance.push_checkin_enabled']) AND school_id = :s"), {"s": ids["school"]})
            conn.execute(sa_text("DELETE FROM user_sessions WHERE user_id = ANY(:u)"), {"u": [ids[k] for k in ("u_owner", "u_teacher", "u_teacher2", "u_s1", "u_s2", "u_s3")]})
            conn.execute(sa_text("DELETE FROM user_roles WHERE user_id = ANY(:u)"), {"u": [ids[k] for k in ("u_owner", "u_teacher", "u_teacher2", "u_s1", "u_s2", "u_s3")]})
            conn.execute(sa_text("DELETE FROM users WHERE id = ANY(:u)"), {"u": [ids[k] for k in ("u_owner", "u_teacher", "u_teacher2", "u_s1", "u_s2", "u_s3")]})
            conn.execute(sa_text("DELETE FROM schools WHERE id = :i"), {"i": ids["school"]})
        owner.dispose()
