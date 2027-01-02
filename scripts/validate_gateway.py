#!/usr/bin/env python3
"""Validate the Pingap API gateway routing table and cross-service smoke flow.

Runs against the local EduLink stack (Pingap on :3002 by default):

  1. Health/route reachability for every Pingap location (no gateway 502/503/504).
  2. Login + normalized introspection + RBAC permission check.
  3. Cross-service calls through the gateway with sample payloads:
     platform, academic (incl. academic->platform lookup), communication
     (Mongo + Meilisearch + asset gRPC), messaging, finance, cbt
     (cbt->messaging notification), media (MinIO + STT stub), asset, backend
     GraphQL.

Usage:
    backend/.venv/bin/python scripts/validate_gateway.py
    python3 scripts/validate_gateway.py --gateway http://127.0.0.1:3002

Exit code 0 when every check passes, 1 otherwise. The script is idempotent and
leaves the local dev stack running.
"""
from __future__ import annotations

import argparse
import base64
import io
import json
import os
import sys
import time
import urllib.error
import urllib.parse
import urllib.request
import uuid
import wave
from datetime import datetime, timedelta, timezone

OWNER_ID = "00000000-0000-0000-0000-000000000101"
ORG_ID = "00000000-0000-0000-0000-000000000001"
TEACHER_ID = "00000000-0000-0000-0000-000000000109"
STUDENT_ID = "00000000-0000-0000-0000-000000000110"
STUDENT_PROFILE_ID = "00000000-0000-0000-0000-000000000303"
# CBT read-model fixtures seeded in edulink_cbt (class_ref/subject_ref/student_ref/enroll_ref)
CBT_CLASS_ID = os.environ.get("GW_CBT_CLASS_ID", "342418da-17fd-4e60-b61e-ab4e09e0cb93")
CBT_SUBJECT_ID = os.environ.get("GW_CBT_SUBJECT_ID", "44961159-6801-4c79-8d93-24f4356a91eb")

PIXEL_PNG = base64.b64decode(
    "iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mP8Xw8AAwMCAO+ip1sAAAAASUVORK5CYII="
)

results: list[tuple[bool, str, str]] = []


def record(ok: bool, name: str, detail: str = "") -> bool:
    results.append((ok, name, detail))
    print(f"{'PASS' if ok else 'FAIL'}  {name}" + (f" — {detail}" if detail else ""))
    return ok


def request(
    base: str,
    method: str,
    path: str,
    *,
    token: str | None = None,
    json_body: object | None = None,
    raw_body: bytes | None = None,
    content_type: str | None = None,
    headers: dict[str, str] | None = None,
    timeout: float = 20,
    stream: bool = False,
):
    url = base.rstrip("/") + path
    hdrs = dict(headers or {})
    if token:
        hdrs["Authorization"] = f"Bearer {token}"
    data = None
    if json_body is not None:
        data = json.dumps(json_body).encode()
        hdrs.setdefault("Content-Type", "application/json")
    elif raw_body is not None:
        data = raw_body
        if content_type:
            hdrs.setdefault("Content-Type", content_type)
    req = urllib.request.Request(url, data=data, headers=hdrs, method=method)
    try:
        with urllib.request.urlopen(req, timeout=timeout) as resp:
            if stream:
                return resp.status, dict(resp.headers), b"", None
            body = resp.read()
            return resp.status, dict(resp.headers), body, None
    except urllib.error.HTTPError as exc:
        return exc.code, dict(exc.headers), exc.read(), None
    except Exception as exc:  # noqa: BLE001
        return 0, {}, b"", exc


def json_of(body: bytes):
    try:
        return json.loads(body.decode() or "null")
    except Exception:  # noqa: BLE001
        return None


def multipart(fields: dict[str, str], files: dict[str, tuple[str, bytes, str]]):
    boundary = "----edulink" + uuid.uuid4().hex
    chunks: list[bytes] = []
    for k, v in fields.items():
        chunks.append(
            f"--{boundary}\r\nContent-Disposition: form-data; name=\"{k}\"\r\n\r\n{v}\r\n".encode()
        )
    for key, (filename, content, mime) in files.items():
        chunks.append(
            (
                f"--{boundary}\r\nContent-Disposition: form-data; name=\"{key}\"; "
                f"filename=\"{filename}\"\r\nContent-Type: {mime}\r\n\r\n"
            ).encode()
            + content
            + b"\r\n"
        )
    chunks.append(f"--{boundary}--\r\n".encode())
    return b"".join(chunks), f"multipart/form-data; boundary={boundary}"


def gateway_failure(status: int, hdrs: dict[str, str]) -> bool:
    # Pingap emits X-Pingap-EType on its own error pages (upstream missing, etc.).
    return status in (502, 504) or "x-pingap-etype" in {k.lower() for k in hdrs}


def shadow_diff_paths(legacy, gateway, prefix: str = "") -> list[str]:
    """Compare two JSON-like values and return structural mismatch paths only."""
    if type(legacy) is not type(gateway):
        return [prefix or "$"]
    if isinstance(legacy, dict):
        out: list[str] = []
        for key in sorted(set(legacy) | set(gateway), key=str):
            path = f"{prefix}.{key}" if prefix else str(key)
            if key not in legacy or key not in gateway:
                out.append(path)
            else:
                out.extend(shadow_diff_paths(legacy[key], gateway[key], path))
        return out
    if isinstance(legacy, list):
        if len(legacy) != len(gateway):
            return [prefix or "$"]
        out = []
        for idx, (a, b) in enumerate(zip(legacy, gateway)):
            out.extend(shadow_diff_paths(a, b, f"{prefix}[{idx}]"))
        return out
    return [] if legacy == gateway else [prefix or "$"]


def main() -> int:
    ap = argparse.ArgumentParser()
    ap.add_argument("--gateway", default=os.environ.get("EDULINK_GATEWAY_URL", "http://127.0.0.1:3002"))
    args = ap.parse_args()
    gw = args.gateway.rstrip("/")
    suffix = uuid.uuid4().hex[:6]

    # Internal service addresses (compose host port defaults; override via env).
    svc = {
        "auth": os.environ.get("EDULINK_AUTH_INTERNAL_URL", "http://127.0.0.1:8102").rstrip("/"),
        "access": os.environ.get("EDULINK_ACCESS_INTERNAL_URL", "http://127.0.0.1:8111").rstrip("/"),
        "platform": os.environ.get("EDULINK_PLATFORM_INTERNAL_URL", "http://127.0.0.1:8104").rstrip("/"),
        "academic": os.environ.get("EDULINK_ACADEMIC_INTERNAL_URL", "http://127.0.0.1:8105").rstrip("/"),
        "communication": os.environ.get("EDULINK_COMMUNICATION_INTERNAL_URL", "http://127.0.0.1:8106").rstrip("/"),
        "messaging": os.environ.get("EDULINK_MESSAGING_INTERNAL_URL", "http://127.0.0.1:8107").rstrip("/"),
        "finance": os.environ.get("EDULINK_FINANCE_INTERNAL_URL", "http://127.0.0.1:8108").rstrip("/"),
        "cbt": os.environ.get("EDULINK_CBT_INTERNAL_URL", "http://127.0.0.1:8109").rstrip("/"),
        "media": os.environ.get("EDULINK_MEDIA_INTERNAL_URL", "http://127.0.0.1:8110").rstrip("/"),
        "asset": os.environ.get("EDULINK_ASSET_INTERNAL_URL", "http://127.0.0.1:8103").rstrip("/"),
    }

    # --- 1. Login / introspection through the internal auth service ----------
    # Phase 6 hides service REST from Pingap; internal services remain reachable
    # on the private network/loopback for gateway and validator smoke checks.
    login = {}
    status, err = 0, None
    for attempt in range(3):
        status, _, body, err = request(
            svc["auth"],
            "POST",
            "/api/v1/auth/login",
            json_body={
                "tenant": "demo",
                "identifier": "owner@demo.sch.id",
                "password": "demo-password",
                "role": "owner",
            },
        )
        login = json_of(body) or {}
        if status == 200 and login.get("access_token"):
            break
        time.sleep(1.5)
    token = login.get("access_token")
    record(status == 200 and bool(token), "login owner via internal auth service", f"status={status} err={err}")

    status, _, body, _ = request(svc["auth"], "POST", "/api/v1/auth/introspect", json_body={"token": token})
    intro = json_of(body) or {}
    record(intro.get("active") is True and intro.get("tenant") == "demo" and intro.get("role") == "owner",
           "auth introspect normalized claims (internal)", f"roles={intro.get('roles')}")

    # Phase 6 public surface: all migrated service REST routes are hidden via
    # Pingap guard; only retained GraphQL/media/upload/export/webhook exceptions
    # remain public.
    blocked_paths = [
        "/api/v1/auth/login",
        "/api/v1/auth/me",
        "/api/v1/auth/introspect",
        "/api/v1/auth/internal/roles/sync",
        "/api/v1/access/roles",
        "/api/v1/me",
        "/api/v1/schools",
        "/api/v1/platform/schools",
        "/api/v1/classes",
        "/api/v1/academic/context",
        "/api/v1/attendance/sessions",
        "/api/v1/assessments",
        "/api/v1/report-cards",
        "/api/v1/assignments",
        "/api/v1/materials",
        "/api/v1/timetable-slots",
        f"/api/v1/students/{STUDENT_PROFILE_ID}/analytics",
        f"/api/v1/students/{STUDENT_PROFILE_ID}/assignments",
        "/api/v1/rooms",
        "/api/v1/chat/rooms",
        "/api/v1/search?q=smoke",
        "/api/v1/notifications",
        "/api/v1/announcements",
        "/api/v1/finance/bill-types",
        "/api/v1/finance/summary",
        "/api/v1/cbt/config/defaults",
        "/api/v1/cbt/exams",
        "/api/v1/media/videos",
        "/api/v1/assets/AST-NOPE",
        "/api/v1/student-imports/preview",
    ]
    blocked_status = {}
    blocked_bad_gateway = False
    for blocked_path in blocked_paths:
        st_block, hdrs_block, _, _ = request(gw, "GET", blocked_path, token=token, timeout=8)
        blocked_status[blocked_path] = st_block
        if gateway_failure(st_block, hdrs_block):
            blocked_bad_gateway = True
    record(
        not blocked_bad_gateway and all(st in (403, 404) for st in blocked_status.values()),
        "migrated service REST hidden via public gateway",
        f"blocked={len(blocked_status)} statuses={sorted(set(blocked_status.values()))}",
    )

    # --- 2. Public retained route matrix + internal service reachability -----
    public_routes = [
        ("backend /healthz", "GET", "/healthz", None, {200}),
        ("backend /readyz", "GET", "/readyz", None, {200}),
        ("backend /graphql", "POST", "/graphql", {"query": "{ __schema { queryType { fields { name } } } }"}, {200}),
        ("backend /admin/graphql", "POST", "/admin/graphql", {"query": "{ __schema { mutationType { fields { name } } } }"}, {200}),
        ("backend /telemetry/client-error", "POST", "/telemetry/client-error", {"message": "gateway-smoke"}, {200, 202}),
        ("backend /events/chat (SSE)", "GET", "/events/chat", None, {200}),
        ("backend /docs", "GET", "/docs", None, {200}),
        ("backend /openapi.json", "GET", "/openapi.json", None, {200}),
        ("retained media /media/object (not found)", "GET", "/media/object/avatars/nope.png", None, {404}),
        ("retained exports /api/v1/student-imports/template", "GET", "/api/v1/student-imports/template", None, {200}),
        ("retained exports /api/v1/schools/{id}/export", "GET", f"/api/v1/schools/{ORG_ID}/export", None, {200}),
        ("finance /webhooks/midtrans", "POST", "/webhooks/midtrans/demo", {"order_id": "x", "transaction_status": "settlement", "gross_amount": "0", "signature_key": "bad"}, {400, 404}),
    ]
    for name, method, path, payload, expected in public_routes:
        is_sse = path == "/events/chat"
        st, hdrs, body, err = request(gw, method, path, token=token, json_body=payload, timeout=8, stream=is_sse)
        ok = st in expected and not gateway_failure(st, hdrs)
        if is_sse:
            ct = {k.lower(): v for k, v in hdrs.items()}.get("content-type", "")
            ok = ok and "text/event-stream" in ct
        detail = f"status={st}"
        if not ok and body:
            j = json_of(body)
            detail += " " + json.dumps(j or body[:120].decode(errors="replace"))[:160]
        if err:
            detail += f" err={err}"
        record(ok, f"public route {name}", detail)

    internal_routes = [
        ("auth", "GET", "/api/v1/auth/me", {200}),
        ("access", "GET", "/api/v1/access/roles", {200}),
        ("platform", "GET", "/api/v1/me", {200}),
        ("platform", "GET", "/api/v1/schools", {200}),
        ("platform", "GET", "/api/v1/settings", {200}),
        ("platform", "GET", "/api/v1/classes", {200}),
        ("academic", "GET", "/api/v1/academic/context", {200}),
        ("academic", "GET", "/api/v1/curricula", {200}),
        ("academic", "GET", "/api/v1/classes", {200}),
        ("academic", "GET", "/api/v1/subjects", {200}),
        ("academic", "GET", "/api/v1/attendance/sessions", {200}),
        ("academic", "GET", "/api/v1/attendance/recap", {200}),
        ("academic", "GET", "/api/v1/assessments", {200}),
        ("academic", "GET", "/api/v1/report-cards", {200}),
        ("academic", "GET", "/api/v1/assignments", {200}),
        ("academic", "GET", "/api/v1/materials", {200}),
        ("academic", "GET", "/api/v1/learning-videos", {200}),
        ("academic", "GET", "/api/v1/timetable-slots", {200}),
        ("academic", "GET", "/api/v1/my-submissions", {200}),
        ("communication", "GET", "/api/v1/rooms", {200}),
        ("communication", "GET", "/api/v1/search?q=smoke", {200}),
        ("messaging", "GET", "/api/v1/notifications", {200}),
        ("messaging", "GET", "/api/v1/notifications/unread-count", {200}),
        ("messaging", "GET", "/api/v1/announcements", {200}),
        ("finance", "GET", "/api/v1/finance/bill-types", {200}),
        ("finance", "GET", "/api/v1/finance/bills", {200}),
        ("finance", "GET", "/api/v1/finance/payments", {200}),
        ("finance", "GET", "/api/v1/finance/my-bills", {200}),
        ("finance", "GET", "/api/v1/finance/gateway/settings", {200}),
        ("finance", "GET", "/api/v1/finance/summary", {200}),
        ("cbt", "GET", "/api/v1/cbt/config/defaults", {200}),
        ("cbt", "GET", "/api/v1/cbt/exams", {200}),
        ("media", "GET", "/api/v1/media/videos", {200}),
        ("asset", "GET", "/api/v1/assets/AST-NOPE", {404}),
    ]
    for svc_name, method, path, expected in internal_routes:
        st, hdrs, body, err = request(svc[svc_name], method, path, token=token, timeout=8)
        ok = st in expected
        detail = f"status={st}"
        if err:
            detail += f" err={err}"
        record(ok, f"internal route {svc_name} {path}", detail)

    # --- 3. RBAC check: owner assigns teacher -> access -> auth sync ---------
    st, _, body, _ = request(svc["access"], "GET", "/api/v1/access/roles", token=token)
    roles = json_of(body) or []
    record(st == 200 and {r.get("role") for r in roles} >= {"owner", "teacher", "student", "parent"},
           "access role catalog", f"roles={sorted(r.get('role') for r in roles)}")

    # Ensure teacher 109 has teacher role in access (idempotent in dev seed).
    st, _, body, _ = request(svc["access"], "GET", f"/api/v1/access/permissions/check?user_id={TEACHER_ID}&action=class.manage", token=token)
    allowed = (json_of(body) or {}).get("allowed")
    if allowed is not True:
        request(svc["access"], "POST", "/api/v1/access/roles/assign", token=token, json_body={"user_id": TEACHER_ID, "role": "teacher"})
        st, _, body, _ = request(svc["access"], "GET", f"/api/v1/access/permissions/check?user_id={TEACHER_ID}&action=class.manage", token=token)
        allowed = (json_of(body) or {}).get("allowed")
    record(st == 200 and allowed is True, "RBAC teacher allowed class.manage", json.dumps(json_of(body)))

    st, _, body, _ = request(svc["access"], "GET", f"/api/v1/access/permissions/check?user_id={STUDENT_ID}&action=class.manage", token=token)
    denied = (json_of(body) or {}).get("allowed")
    record(st == 200 and denied is False, "RBAC student denied class.manage", json.dumps(json_of(body)))

    # access assign -> auth internal/roles/sync -> login reflects role, then restore.
    st, _, body, _ = request(svc["access"], "POST", "/api/v1/access/roles/assign", token=token, json_body={"user_id": STUDENT_ID, "role": "teacher"})
    synced = False
    try:
        if st == 200:
            st2, _, b2, _ = request(
                svc["auth"], "POST", "/api/v1/auth/login",
                json_body={"tenant": "demo", "identifier": "student@demo.sch.id", "password": "demo-password", "role": "teacher"},
            )
            synced = st2 == 200 and bool((json_of(b2) or {}).get("access_token"))
            record(synced, "access -> auth role sync (assign teacher to student, login teacher)", f"login_status={st2}")
    finally:
        request(svc["access"], "POST", "/api/v1/access/roles/revoke", token=token, json_body={"user_id": STUDENT_ID, "role": "teacher"})
        # If the student base role was not present in access, ensure auth still has student.
        st_restore, _, b_restore, _ = request(
            svc["auth"], "POST", "/api/v1/auth/login",
            json_body={"tenant": "demo", "identifier": "student@demo.sch.id", "password": "demo-password", "role": "student"},
        )
        if st_restore != 200:
            # restore via internal sync endpoint (dev-only fixture repair)
            request(
                svc["auth"], "POST", "/api/v1/auth/internal/roles/sync",
                headers={"X-Internal-Secret": "dev-only-auth-internal-secret-change-me"},
                json_body={"user_id": STUDENT_ID, "organization_id": ORG_ID, "roles": ["student"]},
            )

    # --- 4. Cross-service sample payloads ------------------------------------
    # Internal services still own domain storage; public callers use GraphQL.
    # Platform: create school with unique code, read detail.
    st, _, body, _ = request(svc["platform"], "GET", "/api/v1/schools", token=token)
    schools = (json_of(body) or {}).get("items") or []
    school_id = schools[0]["id"] if schools else None
    st, _, body, _ = request(svc["platform"], "POST", "/api/v1/schools", token=token, json_body={
        "name": f"SMA Gateway {suffix}", "code": f"GW-{suffix.upper()}", "education_level": "SMA",
    })
    created_school = (json_of(body) or {}).get("item") or json_of(body) or {}
    if st in (200, 201) and created_school.get("id"):
        school_id = created_school["id"]
    record(bool(school_id) and st in (200, 201), "platform create school (sample payload, internal)", f"status={st} id={school_id}")

    st, _, body, _ = request(svc["platform"], "GET", f"/api/v1/classes?school_id={school_id}", token=token)
    record(st == 200, "platform classes lookup (internal)", f"status={st}")

    # Academic: year -> subject -> class (homeroom teacher lookup via platform).
    st_ay, _, body_ay, _ = request(svc["academic"], "POST", "/api/v1/academic-years", token=token, json_body={
        "school_id": school_id, "name": f"2027/2028-{suffix}", "is_active": True,
    })
    ay_id = ((json_of(body_ay) or {}).get("item") or {}).get("id")
    st_sub, _, body_sub, _ = request(svc["academic"], "POST", "/api/v1/subjects", token=token, json_body={
        "code": f"GW{suffix[:4].upper()}", "name": f"Informatika Gateway {suffix}",
    })
    subj_id = ((json_of(body_sub) or {}).get("item") or {}).get("id")
    st_cls, _, body_cls, _ = request(svc["academic"], "POST", "/api/v1/classes", token=token, json_body={
        "school_id": school_id, "name": f"X-GW-{suffix}",
        "academic_year_id": ay_id, "homeroom_teacher_id": TEACHER_ID, "capacity": 32,
    })
    class_id = ((json_of(body_cls) or {}).get("item") or {}).get("id")
    st_detail, _, body_detail, _ = request(svc["academic"], "GET", f"/api/v1/classes/{class_id}", token=token)
    detail = (json_of(body_detail) or {}).get("detail") or {}
    record(
        st_ay == 201 and st_sub == 201 and st_cls == 201 and detail.get("homeroom_teacher_name") == "Demo teacher",
        "academic create year/subject/class + academic->platform teacher lookup",
        f"year={st_ay} subject={st_sub} class={st_cls} detail_status={st_detail} teacher={detail.get('homeroom_teacher_name')}",
    )

    # Retained public downloads still work via gateway (auth token from auth service).
    st_ex, _, body_ex, _ = request(gw, "GET", f"/api/v1/schools/{school_id}/export", token=token)
    st_tpl, _, body_tpl, _ = request(gw, "GET", "/api/v1/student-imports/template", token=token)
    record(
        st_ex == 200 and bool(json_of(body_ex)) and st_tpl == 200 and bool(body_tpl),
        "retained exports public via gateway (school export + student import template)",
        f"export={st_ex} template={st_tpl}",
    )

    # Finance: snake_case payload.
    st, _, body, _ = request(svc["finance"], "POST", "/api/v1/finance/bill-types", token=token, json_body={
        "school_id": school_id, "code": f"SPP-{suffix.upper()}", "name": "SPP Bulanan",
        "default_amount": 150000, "frequency": "monthly",
    })
    bill_type = json_of(body) or {}
    record(st == 201 and bill_type.get("id"), "finance create bill-type (snake_case payload, internal)", f"status={st} id={bill_type.get('id')}")

    # Asset: multipart upload + content through public retained gateway; metadata via internal service.
    mp_body, mp_ct = multipart({}, {"file": ("pixel.png", PIXEL_PNG, "image/png")})
    st, _, body, _ = request(gw, "POST", "/api/v1/assets", token=token, raw_body=mp_body, content_type=mp_ct)
    asset = json_of(body) or {}
    asset_code = asset.get("code")
    st_meta, _, _, _ = request(svc["asset"], "GET", f"/api/v1/assets/{asset_code}", token=token)
    st_content, hdrs_content, content, _ = request(gw, "GET", f"/api/v1/assets/{asset_code}/content", token=token)
    record(
        st == 201 and bool(asset_code) and st_meta == 200 and st_content == 200 and content == PIXEL_PNG,
        "retained asset upload/content via gateway + metadata internal",
        f"upload={st} code={asset_code} meta={st_meta} content={st_content}",
    )

    # Communication: internal room/message/search; attachment upload is retained HTTP via gateway.
    st, _, body, _ = request(svc["communication"], "POST", "/api/v1/rooms", token=token, json_body={
        "name": f"Grup Gateway {suffix}", "member_ids": [TEACHER_ID],
    })
    room = json_of(body) or {}
    room_id = room.get("id")
    st_msg, _, body_msg, _ = request(svc["communication"], "POST", f"/api/v1/rooms/{room_id}/messages", token=token, json_body={
        "text": f"Halo gateway {suffix}", "attachments": [],
    })
    msg_id = (json_of(body_msg) or {}).get("id")
    mp_body, mp_ct = multipart({}, {"file": ("chat.png", PIXEL_PNG, "image/png")})
    st_att, _, body_att, _ = request(gw, "POST", f"/api/v1/rooms/{room_id}/attachments", token=token, raw_body=mp_body, content_type=mp_ct)
    att = json_of(body_att) or {}
    att_code = att.get("code")
    st_att_msg = 0
    if att_code:
        st_att_msg, _, _, _ = request(svc["communication"], "POST", f"/api/v1/rooms/{room_id}/messages", token=token, json_body={
            "text": "Lampiran via asset", "attachments": [{"code": att_code}],
        })
    # Meilisearch indexing is asynchronous; poll briefly.
    search_hit = False
    for _ in range(10):
        st_search, _, body_search, _ = request(svc["communication"], "GET", f"/api/v1/search?q={suffix}&limit=10", token=token)
        hits = (json_of(body_search) or {}).get("items") or []
        if any(h.get("id") == msg_id for h in hits):
            search_hit = True
            break
        time.sleep(0.5)
    record(
        st == 201 and bool(room_id) and st_msg == 201 and st_att == 201 and bool(att_code) and st_att_msg == 201 and search_hit,
        "communication room/message internal + retained attachment upload + asset gRPC + Meilisearch search",
        f"room={st} msg={st_msg} attachment={st_att} code={att_code} att_msg={st_att_msg} search_hit={search_hit}",
    )

    # Messaging: create notification for owner and read it back (internal).
    title = f"Smoke gateway {suffix}"
    st, _, body, _ = request(svc["messaging"], "POST", "/api/v1/notifications", token=token, json_body={
        "user_id": OWNER_ID, "title": title, "body": "Notifikasi uji gateway",
        "category": "system", "link": "/profil", "school_id": school_id,
    })
    notif = json_of(body) or {}
    notif_id = notif.get("id")
    st_list, _, body_list, _ = request(svc["messaging"], "GET", "/api/v1/notifications?limit=50", token=token)
    items = (json_of(body_list) or {}).get("items") or []
    found = any(n.get("id") == notif_id or n.get("title") == title for n in items)
    record(st in (200, 201) and found and st_list == 200, "messaging create + list notification (internal)", f"create={st} list={st_list} found={found}")

    # Media: avatar data URL -> object proxy; speech STT stub with raw WAV.
    data_url = "data:image/png;base64," + base64.b64encode(PIXEL_PNG).decode()
    st, _, body, _ = request(gw, "POST", "/uploads/avatar", token=token, json_body={"dataUrl": data_url})
    avatar = json_of(body) or {}
    obj_path = "/media/object/" + avatar.get("key", "")
    st_obj = 0
    if avatar.get("key"):
        st_obj, hdrs_obj, obj_body, _ = request(gw, "GET", obj_path)
    record(st == 200 and st_obj == 200 and obj_body == PIXEL_PNG if avatar.get("key") else False,
           "media upload avatar (dataUrl) + object proxy",
           f"upload={st} key={avatar.get('key')} proxy={st_obj}")

    wav_buf = io.BytesIO()
    with wave.open(wav_buf, "wb") as wf:
        wf.setnchannels(1)
        wf.setsampwidth(2)
        wf.setframerate(16000)
        wf.writeframes(b"\x00\x00" * 1600)
    st, _, body, _ = request(gw, "POST", "/api/v1/media/speech/transcribe", token=token,
                             raw_body=wav_buf.getvalue(), content_type="audio/wav")
    transcript = json_of(body) or {}
    record(st == 200 and transcript.get("provider") == "stub" and transcript.get("text"),
           "media speech transcribe (raw audio/wav, STT stub)",
           f"status={st} provider={transcript.get('provider')} text={transcript.get('text')}")

    # CBT: create draft exam -> question -> publish -> messaging notification to enrolled student.
    now = datetime.now(timezone.utc)
    start = (now - timedelta(minutes=5)).isoformat().replace("+00:00", "Z")
    end = (now + timedelta(hours=1)).isoformat().replace("+00:00", "Z")
    exam_title = f"UTS Gateway {suffix}"
    st, _, body, _ = request(svc["cbt"], "POST", "/api/v1/cbt/exams", token=token, json_body={
        "class_id": CBT_CLASS_ID, "subject_id": CBT_SUBJECT_ID, "title": exam_title,
        "duration_minutes": 60, "start_at": start, "end_at": end,
    })
    exam = json_of(body) or {}
    exam_id = exam.get("id")
    st_q, st_pub = 0, 0
    if exam_id:
        st_q, _, _, _ = request(svc["cbt"], "POST", f"/api/v1/cbt/exams/{exam_id}/questions", token=token, json_body={
            "prompt": "Ibukota Indonesia?", "points": 10,
            "options": [
                {"label": "Jakarta", "is_correct": True},
                {"label": "Bandung", "is_correct": False},
                {"label": "Surabaya", "is_correct": False},
            ],
        })
        st_pub, _, _, _ = request(svc["cbt"], "POST", f"/api/v1/cbt/exams/{exam_id}/publish", token=token, json_body={})
    cbt_notified = False
    if st_pub == 200:
        st_slogin, _, body_slogin, _ = request(svc["auth"], "POST", "/api/v1/auth/login", json_body={
            "tenant": "demo", "identifier": "student@demo.sch.id", "password": "demo-password", "role": "student",
        })
        stok = (json_of(body_slogin) or {}).get("access_token")
        if st_slogin == 200 and stok:
            st_n, _, body_n, _ = request(svc["messaging"], "GET", "/api/v1/notifications?limit=50", token=stok)
            notes = (json_of(body_n) or {}).get("items") or []
            cbt_notified = any(n.get("link") == f"/exams/{exam_id}" for n in notes)
    record(
        st == 201 and bool(exam_id) and st_q == 201 and st_pub == 200 and cbt_notified,
        "cbt create/question/publish -> cbt->messaging notification to student",
        f"exam={st} question={st_q} publish={st_pub} notified={cbt_notified}",
    )

    # Backend GraphQL legacy endpoint through gateway (seeded demo tenant).
    st, _, body, _ = request(gw, "POST", "/graphql", json_body={
        "query": "mutation($a: LoginArgs!) { authLogin(args: $a) { accessToken refreshToken } }",
        "variables": {"a": {"subdomain": "demo", "email": "owner@demo.sch.id", "password": "demo-password"}},
    })
    gql_login = json_of(body) or {}
    gql_token = ((gql_login.get("data") or {}).get("authLogin") or {}).get("accessToken")
    gql_me_ok = False
    if gql_token:
        st_me, _, body_me, _ = request(gw, "POST", "/graphql", token=gql_token,
                                       json_body={"query": "query { me { userId email roles { role } } schools { id name code } }"})
        me_data = ((json_of(body_me) or {}).get("data") or {})
        gql_me_ok = st_me == 200 and me_data.get("me", {}).get("email") == "owner@demo.sch.id" and len(me_data.get("schools") or []) >= 1
    record(st == 200 and bool(gql_token) and gql_me_ok, "backend GraphQL authLogin + me + schools via gateway", f"login={st} me_ok={gql_me_ok}")

    # plans/35 Phase 4: academic GraphQL read contract via gateway.
    academic_gql_ok = False
    if gql_token:
        st_ac, _, body_ac, _ = request(
            gw, "POST", "/graphql", token=gql_token,
            json_body={"query": (
                "query { academicContext { schoolName timezone today } "
                "subjects { id code name } classes { id name } "
                "assessments { id title } reportCards { id status } "
                "assignments(limit: 1) { id title } materials { id title } }"
            )},
        )
        ac_data = ((json_of(body_ac) or {}).get("data") or {})
        ctx_data = ac_data.get("academicContext") or {}
        academic_gql_ok = (
            st_ac == 200
            and bool(ctx_data.get("timezone"))
            and isinstance(ac_data.get("subjects"), list)
            and isinstance(ac_data.get("assignments"), list)
            and isinstance(ac_data.get("assessments"), list)
            and isinstance(ac_data.get("reportCards"), list)
            and isinstance(ac_data.get("materials"), list)
        )
    record(academic_gql_ok, "GraphQL academic context/classes/subjects/assessments/reports/assignments via gateway",
           f"ok={academic_gql_ok}")

    # plans/35 Phase 5: communication/messaging/finance/CBT GraphQL contract via gateway.
    phase5_gql_ok = False
    if gql_token:
        st_p5, _, body_p5, _ = request(
            gw, "POST", "/graphql", token=gql_token,
            json_body={"query": (
                "query { notifications { id title } announcements { id title } "
                "billTypes { id code } financeSummary { totalBilled totalOutstanding } "
                "exams { id title } examConfigDefaults { maxViolations } }"
            )},
        )
        p5_data = ((json_of(body_p5) or {}).get("data") or {})
        phase5_gql_ok = (
            st_p5 == 200
            and isinstance(p5_data.get("notifications"), list)
            and isinstance(p5_data.get("announcements"), list)
            and isinstance(p5_data.get("billTypes"), list)
            and isinstance(p5_data.get("financeSummary"), dict)
            and isinstance(p5_data.get("exams"), list)
            and isinstance(p5_data.get("examConfigDefaults"), dict)
        )
    record(phase5_gql_ok,
           "GraphQL notifications/announcements/finance-summary/bill-types/CBT defaults+exams via gateway",
           f"ok={phase5_gql_ok}")

    # plans/35 Phase 6: dual-run/shadow compare of critical reads (legacy GraphQL
    # default path vs owning internal service REST). Only field paths are logged.
    if gql_token:
        st_sh, _, body_sh, _ = request(
            gw, "POST", "/graphql", token=gql_token,
            json_body={"query": (
                "query { me { email roles { role } } "
                "academicContext { timezone } "
                "financeSummary { totalBilled totalOutstanding unpaidCount } "
                "examConfigDefaults { maxViolations armDelayMs graceSeconds } }"
            )},
        )
        sh_data = ((json_of(body_sh) or {}).get("data") or {}) if st_sh == 200 else {}

        st_auth_me, _, body_auth_me, _ = request(svc["auth"], "GET", "/api/v1/auth/me", token=token)
        auth_me = json_of(body_auth_me) or {}
        legacy_me = sh_data.get("me") or {}
        diff_me = shadow_diff_paths(
            {
                "email": legacy_me.get("email"),
                "roles": sorted((r or {}).get("role") for r in (legacy_me.get("roles") or [])),
            },
            {
                "email": auth_me.get("email"),
                "roles": sorted(auth_me.get("roles") or []),
            },
        )
        record(st_auth_me == 200 and not diff_me, "dual-run compare auth me (GraphQL vs auth service)",
               f"fields={diff_me}")

        st_ac_ctx, _, body_ac_ctx, _ = request(svc["academic"], "GET", "/api/v1/academic/context", token=token)
        ac_ctx = ((json_of(body_ac_ctx) or {}).get("context") or {})
        diff_ac = shadow_diff_paths(
            {"timezone": (sh_data.get("academicContext") or {}).get("timezone")},
            {"timezone": ac_ctx.get("timezone")},
        )
        record(st_ac_ctx == 200 and not diff_ac, "dual-run compare academic context timezone (GraphQL vs academic)",
               f"fields={diff_ac}")

        st_fin_sum, _, body_fin_sum, _ = request(svc["finance"], "GET", "/api/v1/finance/summary", token=token)
        fin_sum = json_of(body_fin_sum) or {}
        legacy_fin = sh_data.get("financeSummary") or {}
        diff_fin = shadow_diff_paths(
            {
                "totalBilled": legacy_fin.get("totalBilled"),
                "totalOutstanding": legacy_fin.get("totalOutstanding"),
                "unpaidCount": legacy_fin.get("unpaidCount"),
            },
            {
                "totalBilled": fin_sum.get("total_billed"),
                "totalOutstanding": fin_sum.get("total_outstanding"),
                "unpaidCount": fin_sum.get("unpaid_count"),
            },
        )
        record(st_fin_sum == 200 and not diff_fin, "dual-run compare finance summary (GraphQL vs finance)",
               f"fields={diff_fin}")

        st_cbt_def, _, body_cbt_def, _ = request(svc["cbt"], "GET", "/api/v1/cbt/config/defaults", token=token)
        cbt_def = json_of(body_cbt_def) or {}
        legacy_cbt = sh_data.get("examConfigDefaults") or {}
        diff_cbt = shadow_diff_paths(
            {
                "maxViolations": legacy_cbt.get("maxViolations"),
                "armDelayMs": legacy_cbt.get("armDelayMs"),
                "graceSeconds": legacy_cbt.get("graceSeconds"),
            },
            {
                "maxViolations": cbt_def.get("max_violations"),
                "armDelayMs": cbt_def.get("arm_delay_ms"),
                "graceSeconds": cbt_def.get("grace_seconds"),
            },
        )
        record(st_cbt_def == 200 and not diff_cbt, "dual-run compare CBT defaults (GraphQL vs cbt service)",
               f"fields={diff_cbt}")

    # plans/35: GraphQL presigned upload -> HTTP PUT -> media object proxy.
    upload_ok = put_ok = proxy_ok = False
    if gql_token:
        st_u, _, body_u, _ = request(
            gw, "POST", "/graphql", token=gql_token,
            json_body={"query": (
                'mutation { requestUpload(kind:"avatar", contentType:"image/png", '
                'filename:"validator.png") { uploadUrl assetCode key expiresAt } }'
            )},
        )
        upload = (((json_of(body_u) or {}).get("data") or {}).get("requestUpload")) or {}
        upload_ok = st_u == 200 and bool(upload.get("uploadUrl")) and bool(upload.get("key"))
        if upload.get("uploadUrl"):
            put_req = urllib.request.Request(
                str(upload["uploadUrl"]), data=PIXEL_PNG, method="PUT",
                headers={"Content-Type": "image/png"},
            )
            try:
                with urllib.request.urlopen(put_req, timeout=10) as resp:
                    put_ok = resp.status == 200
            except Exception:  # noqa: BLE001
                put_ok = False
        if upload.get("key"):
            st_proxy, _, proxy_body, _ = request(gw, "GET", "/media/object/" + str(upload["key"]))
            proxy_ok = st_proxy == 200 and proxy_body == PIXEL_PNG
    record(upload_ok and put_ok and proxy_ok, "GraphQL presigned upload -> HTTP PUT -> media proxy",
           f"upload={upload_ok} put={put_ok} proxy={proxy_ok}")

    # --- summary -------------------------------------------------------------
    failed = [r for r in results if not r[0]]
    passed = len(results) - len(failed)
    print(f"\nSUMMARY: {passed}/{len(results)} checks passed, {len(failed)} failed")
    if failed:
        for _, name, detail in failed:
            print(f"  FAILED: {name} — {detail}")
        return 1
    return 0


if __name__ == "__main__":
    sys.exit(main())
