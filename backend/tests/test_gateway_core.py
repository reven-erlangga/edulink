"""Unit tests for GatewayClient, adapters, and BatchLoader (plans/35 Phase 1)."""
from __future__ import annotations

import json
import uuid
from types import SimpleNamespace

import httpx
import pytest

from app.gateway.adapters import AccessServiceGateway, AuthServiceGateway
from app.gateway.client import GatewayClient
from app.gateway.config import domain_enabled, service_base_url
from app.gateway.loaders import BatchLoader

# Import the FastAPI app first so the GraphQL composition root initializes
# before feature resolver modules are imported by individual tests.
from app.main import app as _app  # noqa: F401
from app.shared.errors import AppError, ErrorCategory


def _client(handler, base_urls=None) -> GatewayClient:
    return GatewayClient(
        transport=httpx.MockTransport(handler),
        base_urls=base_urls or {"auth": "http://auth.test", "access": "http://access.test"},
    )


@pytest.mark.asyncio
async def test_gateway_client_forwards_context_and_parses_json():
    captured: dict = {}

    def handler(request: httpx.Request) -> httpx.Response:
        captured["method"] = request.method
        captured["url"] = str(request.url)
        captured["authorization"] = request.headers.get("authorization")
        captured["request_id"] = request.headers.get("x-request-id")
        captured["tenant"] = request.headers.get("x-tenant-host")
        captured["body"] = json.loads(request.content)
        return httpx.Response(200, json={"ok": True})

    client = _client(handler)
    out = await client.request(
        "auth",
        "POST",
        "/api/v1/auth/login",
        token="tok-1",
        request_headers={"x-request-id": "req-1", "x-tenant-host": "demo.sch.id"},
        json_body={"tenant": "demo", "identifier": "a@b.c", "password": "x"},
    )
    assert out == {"ok": True}
    assert captured["method"] == "POST"
    assert captured["url"] == "http://auth.test/api/v1/auth/login"
    assert captured["authorization"] == "Bearer tok-1"
    assert captured["request_id"] == "req-1"
    assert captured["tenant"] == "demo.sch.id"
    assert captured["body"]["tenant"] == "demo"


@pytest.mark.asyncio
async def test_gateway_client_maps_error_envelope_to_app_error():
    def handler(request: httpx.Request) -> httpx.Response:
        return httpx.Response(
            403,
            json={"error": {"code": "PERMISSION_DENIED", "message": "Akses ditolak"}},
        )

    client = _client(handler)
    with pytest.raises(AppError) as excinfo:
        await client.get_json("access", "/api/v1/access/roles", token="t")
    err = excinfo.value
    assert err.code == "PERMISSION_DENIED"
    assert err.message == "Akses ditolak"
    assert err.category is ErrorCategory.AUTHORIZATION
    assert err.to_graphql_extensions()["code"] == "PERMISSION_DENIED"


@pytest.mark.asyncio
async def test_gateway_client_maps_connection_failure_to_service_unavailable():
    def handler(request: httpx.Request) -> httpx.Response:
        raise httpx.ConnectError("down", request=request)

    client = _client(handler)
    with pytest.raises(AppError) as excinfo:
        await client.get_json("auth", "/api/v1/auth/me", token="t")
    assert excinfo.value.code == "SERVICE_UNAVAILABLE"
    assert excinfo.value.category is ErrorCategory.EXTERNAL


@pytest.mark.asyncio
async def test_auth_adapter_login_me_sessions_and_refresh():
    calls: list[tuple[str, str, dict]] = []

    def handler(request: httpx.Request) -> httpx.Response:
        body = json.loads(request.content) if request.content else None
        calls.append((request.method, request.url.path, body or {}))
        if request.url.path == "/api/v1/auth/login":
            return httpx.Response(200, json={"access_token": "at", "refresh_token": "rt"})
        if request.url.path == "/api/v1/auth/me":
            return httpx.Response(200, json={"id": "u1", "email": "a@b.c", "roles": ["owner"]})
        if request.url.path == "/api/v1/auth/sessions":
            return httpx.Response(200, json={"items": [{"id": "s1"}], "sessions": [{"id": "s1"}]})
        if request.url.path == "/api/v1/auth/refresh":
            return httpx.Response(200, json={"access_token": "at2", "refresh_token": "rt2"})
        return httpx.Response(404, json={"error": {"code": "NOT_FOUND", "message": "no"}})

    gw = AuthServiceGateway(_client(handler))
    login = await gw.login(tenant="Demo", identifier="a@b.c", password="pw")
    assert login["access_token"] == "at"
    me = await gw.me(token="tok")
    assert me["email"] == "a@b.c"
    sessions = await gw.sessions(token="tok")
    assert sessions == [{"id": "s1"}]
    refreshed = await gw.refresh(refresh_token="rt")
    assert refreshed["refresh_token"] == "rt2"
    assert calls[0] == (
        "POST",
        "/api/v1/auth/login",
        {"tenant": "demo", "identifier": "a@b.c", "password": "pw"},
    )
    assert calls[1][2] == {}
    assert calls[2][2] == {}


@pytest.mark.asyncio
async def test_access_adapter_roles_assign_and_permission_check():
    calls: list[tuple[str, str, dict]] = []

    def handler(request: httpx.Request) -> httpx.Response:
        body = json.loads(request.content) if request.content else {}
        calls.append((request.method, request.url.path, body))
        if request.url.path == "/api/v1/access/roles/default":
            return httpx.Response(200, json=[{"role": "owner", "permissions": ["role.assign"]}])
        if request.url.path == "/api/v1/access/roles/assign":
            return httpx.Response(200, json={"success": True, "message": "ok"})
        if request.url.path == "/api/v1/access/permissions/check":
            return httpx.Response(200, json={"allowed": True, "reason": None, "missing": []})
        return httpx.Response(404, json={"error": {"code": "NOT_FOUND", "message": "no"}})

    gw = AccessServiceGateway(_client(handler))
    roles = await gw.roles(token="tok", default=True)
    assert roles[0]["role"] == "owner"
    assert await gw.assign_role(token="tok", user_id="u1", role="teacher") is True
    check = await gw.check_permission(token="tok", user_id="u1", action="class.manage")
    assert check["allowed"] is True
    assert calls[0][1] == "/api/v1/access/roles/default"
    assert calls[1][2] == {"user_id": "u1", "role": "teacher"}
    assert calls[2][1] == "/api/v1/access/permissions/check"


@pytest.mark.asyncio
async def test_auth_adapter_users_invitations_and_admin_ops():
    calls: list[tuple[str, str, dict]] = []

    def handler(request: httpx.Request) -> httpx.Response:
        body = json.loads(request.content) if request.content else {}
        calls.append((request.method, request.url.path, body))
        path = request.url.path
        if path == "/api/v1/auth/users" and request.method == "GET":
            return httpx.Response(200, json={"items": [{"id": "u1", "full_name": "U", "email": "u@x.id", "is_active": True, "roles": ["teacher"]}]})
        if path == "/api/v1/auth/users/import":
            return httpx.Response(200, json={"created": 1, "failed": 1, "rows": [
                {"email": "a@x.id", "status": "created", "user_id": "u1"},
                {"email": "b@x.id", "status": "failed", "error": "email sudah terdaftar"},
            ]})
        if path == "/api/v1/auth/invitations" and request.method == "GET":
            return httpx.Response(200, json={"items": [{"id": "i1", "full_name": "Guru", "email": "g@x.id", "role": "teacher", "status": "pending", "expires_at": "2027-01-09T00:00:00Z", "created_at": "2027-01-02T00:00:00Z"}]})
        if path == "/api/v1/auth/invitations" and request.method == "POST":
            return httpx.Response(200, json={"id": "i2", "full_name": "Guru 2", "email": "g2@x.id", "role": "teacher", "status": "pending"})
        if path == "/api/v1/auth/invitations/accept":
            return httpx.Response(200, json={"user_id": "u9", "status": "ok"})
        if path.endswith("/request-password-reset"):
            return httpx.Response(200, json={"status": "ok", "token": "reset-tok"})
        if path == "/api/v1/auth/reset-password":
            return httpx.Response(200, json={"status": "ok"})
        if path.endswith("/invitations/i1/resend") or path.endswith("/invitations/i1/cancel"):
            return httpx.Response(200, json={"status": "ok"})
        if path.endswith("/deactivate") or path.endswith("/reactivate") or request.method == "PATCH":
            return httpx.Response(200, json={"status": "ok"})
        if path == "/api/v1/auth/activation/issue":
            return httpx.Response(200, json={"code": "EDU-ABCD-EFGH", "role": "student", "status": "unused"})
        if path == "/api/v1/auth/activation/accept":
            return httpx.Response(200, json={"user_id": "u10", "status": "ok"})
        return httpx.Response(404, json={"error": {"code": "NOT_FOUND", "message": "no"}})

    gw = AuthServiceGateway(_client(handler))
    users = await gw.users(token="t", search="u", limit=10, offset=5)
    assert users[0]["id"] == "u1"
    assert calls[0] == ("GET", "/api/v1/auth/users", {})
    # verify query params separately through request URL is handled by httpx client; check path/body list order
    invs = await gw.invitations(token="t", status="pending")
    assert invs[0]["id"] == "i1"
    created = await gw.create_invitation(
        token="t", full_name="Guru 2", email="g2@x.id", phone="0812", role="teacher", school_id="s1"
    )
    assert created["id"] == "i2"
    assert calls[2][2] == {
        "full_name": "Guru 2", "email": "g2@x.id", "phone": "0812",
        "role": "teacher", "school_id": "s1",
    }
    assert await gw.resend_invitation(token="t", invitation_id="i1") is True
    assert await gw.cancel_invitation(token="t", invitation_id="i1") is True
    assert await gw.update_user(token="t", user_id="u1", full_name="Baru", phone=None, email=None) is True
    assert calls[5][2] == {"full_name": "Baru"}
    assert await gw.deactivate_user(token="t", user_id="u1") is True
    assert await gw.reactivate_user(token="t", user_id="u1") is True
    assert await gw.request_password_reset(token="t", user_id="u1") == "reset-tok"
    assert await gw.reset_password(token_value="reset-tok", password="newpw") is True
    imported = await gw.import_users(token="t", users=[{"email": "a@x.id", "full_name": "A", "role": "student"}])
    assert imported["created"] == 1 and imported["rows"][1]["error"] == "email sudah terdaftar"
    accepted = await gw.accept_invitation(invitation_token="inv", password="pw", full_name="Nama")
    assert accepted["user_id"] == "u9"
    issued = await gw.issue_activation_code(
        token="t", role="student", school_id="s1", target_id="st1", target_nis="2026001"
    )
    assert issued["code"] == "EDU-ABCD-EFGH"
    act = await gw.accept_activation(code="EDU-ABCD-EFGH", password="pw", email="s@x.id", tenant="demo")
    assert act["user_id"] == "u10"


@pytest.mark.asyncio
async def test_identity_resolver_delegates_users_invitations_and_admin_when_enabled(monkeypatch):
    from app.features.identity_access.api import resolvers as idr
    from app.features.identity_access.api.types import ImportUserInput

    monkeypatch.setattr(idr, "domain_enabled", lambda name: name == "auth")

    class FakeAuthGateway:
        async def users(self, **kwargs):
            return [
                {"id": "u1", "full_name": "Guru", "email": "g@x.id", "phone": None, "is_active": True, "roles": ["teacher"]},
                {"id": "u2", "full_name": "Siswa", "email": "s@x.id", "phone": None, "is_active": False, "roles": ["student"]},
            ]

        async def invitations(self, **kwargs):
            return [{"id": "i1", "full_name": "Guru", "email": "g@x.id", "phone": None, "role": "teacher", "status": "pending"}]

        async def create_invitation(self, **kwargs):
            return {"id": "i2", "full_name": kwargs["full_name"], "email": kwargs["email"], "role": kwargs["role"], "status": "pending"}

        async def resend_invitation(self, **kwargs):
            return True

        async def cancel_invitation(self, **kwargs):
            return True

        async def update_user(self, **kwargs):
            return True

        async def deactivate_user(self, **kwargs):
            return True

        async def reactivate_user(self, **kwargs):
            return True

        async def request_password_reset(self, **kwargs):
            return "reset-tok"

        async def reset_password(self, **kwargs):
            return True

        async def import_users(self, **kwargs):
            return {"created": 1, "failed": 1, "rows": [
                {"email": "a@x.id", "status": "created"},
                {"email": "b@x.id", "status": "failed", "error": "email sudah terdaftar"},
            ]}

        async def accept_invitation(self, **kwargs):
            return {"user_id": "u9", "status": "ok"}

    monkeypatch.setattr(idr, "AuthServiceGateway", FakeAuthGateway)

    class FakeAccess:
        user_id = "00000000-0000-0000-0000-000000000101"
        organization_id = "00000000-0000-0000-0000-000000000001"
        permissions = frozenset({
            "user.read", "user.create", "user.update", "user.delete", "user.reset_password",
        })
        accessible_schools = set()
        roles = ["owner"]

    request = SimpleNamespace(headers={}, client=None, cookies={}, subdomain_hint=lambda: "demo")
    ctx = SimpleNamespace(
        request=request, db=None, _token=lambda: "tok",
        authenticate=lambda: None, subdomain_hint=lambda: "demo",
    )

    async def _auth():
        return FakeAccess()
    ctx.authenticate = _auth
    info = SimpleNamespace(context=ctx)

    users = await idr.IdentityQuery().users(info, role="teacher")
    assert [u.id for u in users] == ["u1"]
    invs = await idr.IdentityQuery().invitations(info)
    assert invs[0].id == "i1" and invs[0].status == "pending"
    inv = await idr.IdentityMutation().invite_user(
        info, full_name="Guru Baru", email="g2@x.id", role="owner"
    )
    assert inv.id == "i2"
    assert await idr.IdentityMutation().update_user(info, user_id="u1", full_name="Baru") is True
    assert await idr.IdentityMutation().request_password_reset(info, user_id="u1") == "reset-tok"
    assert await idr.IdentityMutation().reset_password(info, token="rt", new_password="pw") is True
    imp = await idr.IdentityMutation().import_users(info, records=[
        ImportUserInput(fullName="A", email="a@x.id"),
        ImportUserInput(fullName="B", email="b@x.id"),
    ])
    assert imp.created == 1 and imp.errors[0].reason == "email sudah terdaftar"
    ok = await idr.IdentityMutation().activate_invitation(info, token="inv", password="pw")
    assert ok.ok is True and ok.user_id == "u9"


@pytest.mark.asyncio
async def test_platform_and_academic_adapters():
    from app.gateway.adapters import AcademicServiceGateway, PlatformServiceGateway

    def handler(request: httpx.Request) -> httpx.Response:
        if request.url.path == "/api/v1/schools" and request.method == "GET":
            return httpx.Response(200, json={"items": [{"id": "s1", "name": "SMP", "code": "SMP1"}]})
        if request.url.path == "/api/v1/schools" and request.method == "POST":
            return httpx.Response(201, json={"item": {"id": "s2", "name": "SMA", "code": "SMA1"}})
        if request.url.path == "/api/v1/classes":
            assert request.url.params.get("school_id") == "s2"
            return httpx.Response(200, json={"items": [{"id": "c1", "name": "VII-A", "school_id": "s2", "academic_year_id": "ay1", "capacity": 30}]})
        return httpx.Response(404, json={"error": {"code": "NOT_FOUND", "message": "no"}})

    client = _client(handler, {"platform": "http://platform.test", "academic": "http://academic.test"})
    platform = PlatformServiceGateway(client)
    academic = AcademicServiceGateway(client)
    schools = await platform.schools(token="t")
    assert schools[0]["id"] == "s1"
    created = await platform.create_school(token="t", name="SMA", code="SMA1")
    assert created["id"] == "s2"
    classes = await academic.classes(token="t", school_id="s2")
    assert classes[0]["name"] == "VII-A"


@pytest.mark.asyncio
async def test_platform_adapter_people_operations_settings_and_tickets():
    from app.gateway.adapters import PlatformServiceGateway

    calls: list[tuple[str, str, dict]] = []

    def handler(request: httpx.Request) -> httpx.Response:
        body = json.loads(request.content) if request.content else {}
        calls.append((request.method, request.url.path, body))
        path = request.url.path
        if path == "/api/v1/users":
            return httpx.Response(200, json={"items": [
                {"id": "u1", "full_name": "Guru Satu", "email": "g@x.id"},
                {"id": "u2", "full_name": "Siswa Satu", "email": "s@x.id"},
            ]})
        if path == "/api/v1/students":
            return httpx.Response(200, json={"items": [{"id": "st1", "user_id": "u2", "nis": "2026001"}]})
        if path == "/api/v1/parents":
            return httpx.Response(200, json={"items": [{"id": "p1", "user_id": "u1", "relationship": "mother", "phone": "0812"}]})
        if path == "/api/v1/teachers":
            return httpx.Response(200, json={"items": [{"id": "t1", "user_id": "u1", "nip": "1990"}]})
        if path == "/api/v1/students/st1/guardians" and request.method == "GET":
            return httpx.Response(200, json={"items": [{"student_id": "st1", "guardian_id": "p1", "is_primary": True}]})
        if path == "/api/v1/students/st1/guardians" and request.method == "POST":
            return httpx.Response(201, json={"student_id": "st1", "guardian_id": "p1", "is_primary": True})
        if path == "/api/v1/students/st1/guardians/p1" and request.method == "DELETE":
            return httpx.Response(200, json={"ok": True})
        if path == "/api/v1/my-children":
            return httpx.Response(200, json={"items": [{"student_id": "st1", "nis": "2026001", "preferred_name": "Siswa"}]})
        if path == "/api/v1/ppdb/applications" and request.method == "GET":
            return httpx.Response(200, json={"items": [{"id": "a1", "registration_no": "PPDB-1", "full_name": "Calon", "parent_name": "Ortu", "parent_phone": "0812", "status": "submitted", "created_at": "2027-01-02T00:00:00Z"}]})
        if path == "/api/v1/ppdb/applications/a1/status":
            return httpx.Response(200, json={"id": "a1", "status": body.get("status")})
        if path == "/api/v1/staff-attendances" and request.method == "GET":
            return httpx.Response(200, json={"items": [{"id": "sa1", "user_id": "u1", "attendance_date": "2027-01-02", "status": "present", "notes": "ok"}]})
        if path == "/api/v1/staff-attendances" and request.method == "POST":
            return httpx.Response(200, json={"id": "sa2", "user_id": body.get("user_id"), "attendance_date": body.get("attendance_date"), "status": body.get("status")})
        if path == "/api/v1/teacher-leaves" and request.method == "GET":
            return httpx.Response(200, json={"items": [{"id": "l1", "user_id": "u1", "start_date": "2027-01-05", "end_date": "2027-01-06", "leave_type": "sakit", "status": "pending", "created_at": "2027-01-02T00:00:00Z"}]})
        if path == "/api/v1/teacher-leaves" and request.method == "POST":
            return httpx.Response(201, json={"id": "l2", "user_id": body.get("user_id"), "start_date": body.get("start_date"), "end_date": body.get("end_date"), "leave_type": body.get("leave_type"), "status": "pending"})
        if path == "/api/v1/teacher-leaves/l1/status":
            return httpx.Response(200, json={"id": "l1", "status": body.get("status")})
        if path == "/api/v1/extracurriculars" and request.method == "GET":
            return httpx.Response(200, json={"items": [{"id": "e1", "name": "Pramuka", "coach_user_id": "u1", "schedule": "Jumat", "created_at": "2027-01-02T00:00:00Z"}]})
        if path == "/api/v1/extracurriculars" and request.method == "POST":
            return httpx.Response(201, json={"id": "e2", "name": body.get("name"), "coach_user_id": body.get("coach_user_id"), "schedule": body.get("schedule"), "created_at": "2027-01-02T00:00:00Z"})
        if path == "/api/v1/staff-tasks" and request.method == "GET":
            return httpx.Response(200, json={"items": [{"id": "tk1", "title": "Tugas", "task_type": "administrative", "assignee_user_id": "u1", "status": "open", "created_at": "2027-01-02T00:00:00Z"}]})
        if path == "/api/v1/staff-tasks" and request.method == "POST":
            return httpx.Response(201, json={"id": "tk2", "title": body.get("title"), "task_type": body.get("task_type"), "assignee_user_id": body.get("assignee_user_id"), "status": "open", "created_at": "2027-01-02T00:00:00Z"})
        if path == "/api/v1/staff-tasks/tk1/status":
            return httpx.Response(200, json={"id": "tk1", "title": "Tugas", "task_type": "administrative", "assignee_user_id": "u1", "status": body.get("status"), "created_at": "2027-01-02T00:00:00Z"})
        if path == "/api/v1/staff-tasks/tk1" and request.method == "DELETE":
            return httpx.Response(200, json={"ok": True})
        if path == "/api/v1/my-tasks":
            return httpx.Response(200, json={"items": [{"id": "tk1", "title": "Tugas Saya", "task_type": "general", "assignee_user_id": "u1", "status": "open", "created_at": "2027-01-02T00:00:00Z"}]})
        if path == "/api/v1/school-settings/config" and request.method == "GET":
            return httpx.Response(200, json={"items": [{"key": "assessment.default_passing_grade", "value": 75, "scope": "organization", "value_type": "float", "default_value": 70.0, "label": "KKM", "group": "Academic", "description": None, "allowed_values": None, "min_value": None, "max_value": None, "scopes": ["organization", "school"]}]})
        if path == "/api/v1/school-settings/config/assessment.default_passing_grade" and request.method == "PUT":
            return httpx.Response(200, json={"key": "assessment.default_passing_grade", "value": body.get("value"), "scope": body.get("scope"), "value_type": "float", "default_value": 70.0, "label": "KKM", "group": "Academic"})
        if path.startswith("/api/v1/school-settings/geofence/") and request.method == "GET":
            return httpx.Response(200, json={"school_id": "s1", "school_name": "SMP", "latitude": -6.9, "longitude": 107.6, "radius_m": 100, "classes": [{"class_id": "c1", "class_name": "VII-A", "room_name": "R1", "latitude": None, "longitude": None, "radius_m": None}]})
        if path.startswith("/api/v1/school-settings/geofence/") and request.method == "PUT":
            return httpx.Response(200, json={"school_id": "s1", "school_name": "SMP", "latitude": body.get("latitude"), "longitude": body.get("longitude"), "radius_m": body.get("radius_m"), "classes": []})
        if path == "/api/v1/school-settings/classes/c1/geofence":
            return httpx.Response(200, json={"class_id": "c1", "class_name": "VII-A", "room_name": body.get("room_name"), "latitude": body.get("latitude"), "longitude": body.get("longitude"), "radius_m": body.get("radius_m")})
        if path.startswith("/api/v1/school-settings/voice-consent/") and request.method == "GET":
            return httpx.Response(200, json={"school_id": "s1", "consented": True, "policy_version": "v1", "accepted_at": "2027-01-02T00:00:00Z"})
        if path.startswith("/api/v1/school-settings/voice-consent/") and request.method == "POST":
            return httpx.Response(201, json={"school_id": "s1", "consented": True, "policy_version": body.get("policy_version"), "accepted_at": "2027-01-02T00:00:00Z"})
        if path == "/api/v1/school-settings/consent-overview":
            return httpx.Response(200, json={"records": [{"id": "cr1", "school_id": "s1", "school_name": "SMP", "user_id": "u1", "user_name": "Admin", "consent_type": "attendance_voice_policy", "policy_version": "v1", "accepted_at": "2027-01-02T00:00:00Z"}], "active_policies": [{"consent_type": "attendance_voice_policy", "policy_version": "v1", "record_count": 1, "latest_accepted_at": "2027-01-02T00:00:00Z"}], "schools": [{"school_id": "s1", "school_name": "SMP", "consented": True, "policy_version": "v1", "accepted_at": "2027-01-02T00:00:00Z", "record_count": 1}], "total_records": 1})
        if path == "/api/v1/school-settings/consents":
            return httpx.Response(200, json={"ok": True})
        if path == "/api/v1/tickets" and request.method == "GET":
            return httpx.Response(200, json={"items": [{"id": "ti1", "ticket_number": "TKT-1", "subject": "Help", "status": "TICKET_STATUS_OPEN"}]})
        if path == "/api/v1/tickets" and request.method == "POST":
            return httpx.Response(201, json={"ticket": {"id": "ti2", "subject": body.get("subject"), "status": "TICKET_STATUS_OPEN"}})
        if path.startswith("/api/v1/tickets/ti1") and request.method == "PUT":
            return httpx.Response(200, json={"ticket": {"id": "ti1", "subject": body.get("subject")}})
        if path.startswith("/api/v1/tickets/ti1") and request.method == "DELETE":
            return httpx.Response(200, json={"id": "ti1"})
        if path == "/api/v1/settings" and request.method == "GET":
            return httpx.Response(200, json={"items": [{"key": "portal.max_operators", "name": "Batas", "value": 25, "type": "int"}]})
        if path == "/api/v1/settings/portal.max_operators" and request.method == "GET":
            return httpx.Response(200, json={"key": "portal.max_operators", "name": "Batas", "value": 25, "type": "int"})
        if path == "/api/v1/settings" and request.method == "POST":
            return httpx.Response(201, json={"setting": {"key": body.get("key"), "name": body.get("name")}})
        if path == "/api/v1/settings/portal.max_operators" and request.method == "PUT":
            return httpx.Response(200, json={"setting": {"key": "portal.max_operators", "name": body.get("name")}})
        if path == "/api/v1/settings/portal.max_operators" and request.method == "DELETE":
            return httpx.Response(200, json={"key": "portal.max_operators"})
        return httpx.Response(404, json={"error": {"code": "NOT_FOUND", "message": f"no route {path}"}})

    gw = PlatformServiceGateway(_client(handler, {"platform": "http://platform.test"}))
    students = await gw.students(token="t", limit=10)
    assert students[0]["full_name"] == "Siswa Satu"
    parents = await gw.parents(token="t")
    assert parents[0]["full_name"] == "Guru Satu" and parents[0]["relationship"] == "mother"
    teachers = await gw.teachers(token="t")
    assert teachers[0]["email"] == "g@x.id" and teachers[0]["nip"] == "1990"
    links = await gw.guardian_links(token="t", student_id="st1")
    assert links[0]["full_name"] == "Guru Satu" and links[0]["phone"] == "0812"
    assert await gw.link_guardian(token="t", student_id="st1", guardian_id="p1", is_primary=True) == {"student_id": "st1", "guardian_id": "p1", "is_primary": True}
    assert await gw.unlink_guardian(token="t", student_id="st1", guardian_id="p1") is True
    assert (await gw.my_children(token="t"))[0]["preferred_name"] == "Siswa"
    ppdb = await gw.ppdb_applications(token="t", status="submitted")
    assert ppdb[0]["registration_no"] == "PPDB-1"
    assert (await gw.update_ppdb_status(token="t", application_id="a1", status="verified"))["status"] == "verified"
    assert (await gw.staff_attendances(token="t", attendance_date="2027-01-02"))[0]["status"] == "present"
    assert (await gw.record_staff_attendance(token="t", user_id="u1", attendance_date="2027-01-02"))["id"] == "sa2"
    assert (await gw.teacher_leaves(token="t"))[0]["id"] == "l1"
    assert (await gw.create_teacher_leave(token="t", user_id="u1", start_date="2027-01-05", end_date="2027-01-06", leave_type="sakit"))["id"] == "l2"
    assert (await gw.update_teacher_leave_status(token="t", leave_id="l1", status="approved"))["status"] == "approved"
    assert (await gw.extracurriculars(token="t"))[0]["name"] == "Pramuka"
    assert (await gw.create_extracurricular(token="t", name="Pramuka 2", coach_user_id="u1"))["name"] == "Pramuka 2"
    assert (await gw.staff_tasks(token="t"))[0]["id"] == "tk1"
    assert (await gw.my_tasks(token="t"))[0]["title"] == "Tugas Saya"
    assert (await gw.create_staff_task(token="t", title="Baru", task_type="general", assignee_user_id="u1"))["id"] == "tk2"
    assert (await gw.update_staff_task_status(token="t", task_id="tk1", status="done"))["status"] == "done"
    assert await gw.delete_staff_task(token="t", task_id="tk1") is True
    cfg = await gw.config_settings(token="t", school_id="s1")
    assert cfg[0]["key"] == "assessment.default_passing_grade"
    assert (await gw.set_config_setting(token="t", key="assessment.default_passing_grade", value=80, scope="organization"))["value"] == 80
    geo = await gw.geofence(token="t", school_id="s1")
    assert geo["classes"][0]["class_id"] == "c1"
    assert (await gw.set_school_geofence(token="t", school_id="s1", latitude=-6.9, longitude=107.6, radius_m=50))["radius_m"] == 50
    assert (await gw.set_class_geofence(token="t", class_id="c1", room_name="R2"))["room_name"] == "R2"
    assert (await gw.voice_consent(token="t", school_id="s1"))["consented"] is True
    assert (await gw.record_school_consent(token="t", school_id="s1", policy_version="v2"))["policy_version"] == "v2"
    overview = await gw.consent_overview(token="t", school_id="s1")
    assert overview["total_records"] == 1
    assert await gw.record_consent(token="t", consent_type="attendance_voice_policy", policy_version="v1") is True
    assert (await gw.tickets(token="t"))[0]["ticket_number"] == "TKT-1"
    assert (await gw.create_ticket(token="t", subject="Baru", description="Desc"))["id"] == "ti2"
    assert (await gw.update_ticket(token="t", ticket_id="ti1", body={"subject": "Ubah"}))["subject"] == "Ubah"
    assert await gw.delete_ticket(token="t", ticket_id="ti1") is True
    assert (await gw.settings(token="t"))[0]["key"] == "portal.max_operators"
    assert (await gw.setting(token="t", key="portal.max_operators"))["value"] == 25
    assert (await gw.create_setting(token="t", body={"key": "x", "name": "X"}))["key"] == "x"
    assert (await gw.update_setting(token="t", key="portal.max_operators", body={"name": "Baru"}))["name"] == "Baru"
    assert await gw.delete_setting(token="t", key="portal.max_operators") is True


@pytest.mark.asyncio
async def test_platform_resolver_delegation_people_operations_settings(monkeypatch):
    from app.features.operations.api import resolvers as opsr
    from app.features.people.api import resolvers as people_r
    from app.features.school_settings.api import resolvers as ssr

    for mod in (people_r, opsr, ssr):
        monkeypatch.setattr(mod, "domain_enabled", lambda name: name == "platform")

    school_id = "00000000-0000-0000-0000-000000000010"
    class_id = "00000000-0000-0000-0000-000000000020"

    class FakePlatformGateway:
        async def students(self, **kwargs):
            return [{"id": "st1", "nis": "2026001", "full_name": "Siswa Satu"}]

        async def parents(self, **kwargs):
            return [{"id": "p1", "full_name": "Wali", "phone": "0812", "relationship": "mother"}]

        async def teachers(self, **kwargs):
            return [{"id": "t1", "user_id": "u1", "full_name": "Guru", "email": "g@x.id", "nip": "1990"}]

        async def guardian_links(self, **kwargs):
            return [{"guardian_id": "p1", "full_name": "Wali", "phone": "0812", "relationship": "mother"}]

        async def my_children(self, **kwargs):
            return [{"student_id": "st1", "nis": "2026001", "preferred_name": "Siswa"}]

        async def link_guardian(self, **kwargs):
            return {"student_id": "st1", "guardian_id": "p1", "is_primary": True}

        async def unlink_guardian(self, **kwargs):
            return True

        async def ppdb_applications(self, **kwargs):
            return [{"id": "a1", "registration_no": "PPDB-1", "full_name": "Calon", "parent_name": "Ortu", "parent_phone": "0812", "status": "submitted", "created_at": "2027-01-02T00:00:00Z"}]

        async def update_ppdb_status(self, **kwargs):
            return {"id": "a1", "status": "verified"}

        async def staff_attendances(self, **kwargs):
            return [{"id": "sa1", "user_id": "u1", "attendance_date": "2027-01-02", "status": "present"}]

        async def record_staff_attendance(self, **kwargs):
            return {"id": "sa2", "user_id": "u1", "attendance_date": "2027-01-02", "status": "present"}

        async def teacher_leaves(self, **kwargs):
            return [{"id": "l1", "user_id": "u1", "start_date": "2027-01-05", "end_date": "2027-01-06", "leave_type": "sakit", "status": "pending", "created_at": "2027-01-02T00:00:00Z"}]

        async def create_teacher_leave(self, **kwargs):
            return {"id": "l2", "user_id": "u1", "start_date": "2027-01-05", "end_date": "2027-01-06", "leave_type": "sakit", "status": "pending"}

        async def update_teacher_leave_status(self, **kwargs):
            return {"id": "l1", "status": "approved"}

        async def extracurriculars(self, **kwargs):
            return [{"id": "e1", "name": "Pramuka", "coach_user_id": "u1", "schedule": "Jumat", "created_at": "2027-01-02T00:00:00Z"}]

        async def create_extracurricular(self, **kwargs):
            return {"id": "e2", "name": "Pramuka 2", "coach_user_id": "u1", "schedule": "Jumat", "created_at": "2027-01-02T00:00:00Z"}

        async def staff_tasks(self, **kwargs):
            return [{"id": "tk1", "title": "Tugas", "task_type": "general", "assignee_user_id": "u1", "status": "open", "created_at": "2027-01-02T00:00:00Z"}]

        async def my_tasks(self, **kwargs):
            return [{"id": "tk1", "title": "Tugas Saya", "task_type": "general", "assignee_user_id": "u1", "status": "open", "created_at": "2027-01-02T00:00:00Z"}]

        async def create_staff_task(self, **kwargs):
            return {"id": "tk2", "title": "Baru", "task_type": "general", "assignee_user_id": "u1", "status": "open", "created_at": "2027-01-02T00:00:00Z"}

        async def update_staff_task_status(self, **kwargs):
            return {"id": "tk1", "title": "Tugas", "task_type": "general", "assignee_user_id": "u1", "status": "done", "created_at": "2027-01-02T00:00:00Z"}

        async def delete_staff_task(self, **kwargs):
            return True

        async def config_settings(self, **kwargs):
            return [{"key": "assessment.default_passing_grade", "value": 75, "scope": "organization", "value_type": "float", "default_value": 70.0, "label": "KKM", "group": "Academic"}]

        async def set_config_setting(self, **kwargs):
            return {"key": kwargs["key"], "value": kwargs["value"], "scope": kwargs["scope"], "value_type": "float", "default_value": 70.0, "label": "KKM", "group": "Academic"}

        async def geofence(self, **kwargs):
            return {"school_id": school_id, "school_name": "SMP", "latitude": -6.9, "longitude": 107.6, "radius_m": 100, "classes": [{"class_id": class_id, "class_name": "VII-A", "room_name": "R1"}]}

        async def set_school_geofence(self, **kwargs):
            return {"school_id": school_id, "school_name": "SMP", "latitude": -6.9, "longitude": 107.6, "radius_m": kwargs.get("radius_m"), "classes": []}

        async def set_class_geofence(self, **kwargs):
            return {"class_id": class_id, "class_name": "VII-A", "room_name": kwargs.get("room_name"), "latitude": None, "longitude": None, "radius_m": None}

        async def voice_consent(self, **kwargs):
            return {"school_id": school_id, "consented": True, "policy_version": "v1", "accepted_at": "2027-01-02T00:00:00Z"}

        async def record_school_consent(self, **kwargs):
            return {"school_id": school_id, "consented": True, "policy_version": kwargs.get("policy_version"), "accepted_at": "2027-01-02T00:00:00Z"}

        async def consent_overview(self, **kwargs):
            return {"records": [{"id": "cr1", "school_id": school_id, "school_name": "SMP", "user_id": "u1", "consent_type": "attendance_voice_policy", "policy_version": "v1", "accepted_at": "2027-01-02T00:00:00Z"}], "active_policies": [{"consent_type": "attendance_voice_policy", "policy_version": "v1", "record_count": 1, "latest_accepted_at": "2027-01-02T00:00:00Z"}], "schools": [{"school_id": school_id, "school_name": "SMP", "consented": True, "policy_version": "v1", "accepted_at": "2027-01-02T00:00:00Z", "record_count": 1}], "total_records": 1}

        async def record_consent(self, **kwargs):
            return True

    for mod in (people_r, opsr, ssr):
        monkeypatch.setattr(mod, "PlatformServiceGateway", FakePlatformGateway)

    class FakeAccess:
        user_id = "00000000-0000-0000-0000-000000000101"
        organization_id = "00000000-0000-0000-0000-000000000001"
        permissions = frozenset({
            "student.read", "student.create", "student.update", "user.read",
            "assessment.write", "school.config.update", "org.config.update",
        })
        accessible_schools = {uuid.UUID(school_id)}
        roles = ["owner"]
        has_org_role = True

    async def _auth():
        return FakeAccess()

    ctx = SimpleNamespace(
        request=SimpleNamespace(headers={}, client=None, cookies={}),
        db=None, _token=lambda: "tok", authenticate=_auth,
    )
    info = SimpleNamespace(context=ctx)

    assert (await people_r.PeopleQuery().students(info))[0].full_name == "Siswa Satu"
    assert (await people_r.PeopleQuery().guardians(info))[0].full_name == "Wali"
    assert (await people_r.PeopleQuery().teachers(info))[0].nip == "1990"
    assert (await people_r.PeopleQuery().guardian_links(info, "st1"))[0].full_name == "Wali"
    assert (await people_r.PeopleQuery().my_children(info))[0].nis == "2026001"
    assert await people_r.PeopleMutation().link_guardian(info, "st1", "p1") is True
    assert await people_r.PeopleMutation().unlink_guardian(info, "st1", "p1") is True

    assert (await opsr.OperationsQuery().ppdb_applications(info))[0].registration_no == "PPDB-1"
    assert await opsr.OperationsMutation().update_ppdb_status(info, "a1", "verified") is True
    assert (await opsr.OperationsQuery().staff_attendances(info))[0].status == "present"
    assert (await opsr.OperationsMutation().record_staff_attendance(info, school_id, "2027-01-02")).id == "sa2"
    assert (await opsr.OperationsQuery().teacher_leaves(info))[0].id == "l1"
    assert (await opsr.OperationsMutation().create_teacher_leave(info, school_id, "2027-01-05", "2027-01-06", "sakit")).id == "l2"
    assert await opsr.OperationsMutation().update_teacher_leave_status(info, "l1", "approved") is True
    assert (await opsr.OperationsQuery().extracurriculars(info))[0].name == "Pramuka"
    assert (await opsr.OperationsMutation().create_extracurricular(info, "Pramuka 2")).id == "e2"
    assert (await opsr.OperationsQuery().staff_tasks(info))[0].title == "Tugas"
    assert (await opsr.OperationsQuery().my_tasks(info))[0].title == "Tugas Saya"
    assert (await opsr.OperationsMutation().assign_staff_task(info, "u1", "general", "Baru")).id == "tk2"
    assert (await opsr.OperationsMutation().update_staff_task_status(info, "tk1", "done")).status == "done"
    assert await opsr.OperationsMutation().delete_staff_task(info, "tk1") is True

    assert (await ssr.SchoolSettingsQuery().config_settings(info))[0].key == "assessment.default_passing_grade"
    assert (await ssr.SchoolSettingsQuery().attendance_geofence_settings(info, school_id)).school_name == "SMP"
    assert (await ssr.SchoolSettingsQuery().attendance_voice_consent(info, school_id)).consented is True
    assert (await ssr.SchoolSettingsQuery().consent_overview(info)).total_records == 1
    assert (await ssr.SchoolSettingsMutation().set_config_setting(info, "assessment.default_passing_grade", "80")).key == "assessment.default_passing_grade"
    assert (await ssr.SchoolSettingsMutation().set_school_geofence(info, school_id, -6.9, 107.6, 50)).radius_m == 50
    assert (await ssr.SchoolSettingsMutation().set_class_geofence(info, class_id, "R2")).room_name == "R2"
    assert (await ssr.SchoolSettingsMutation().record_school_consent(info, school_id, "v2")).policy_version == "v2"
    assert await ssr.SchoolSettingsMutation().record_consent(info, "attendance_voice_policy", "v1") is True


def test_gateway_config_flags_and_service_urls(monkeypatch):
    fake_settings = SimpleNamespace(
        gateway_domains="auth, access",
        auth_service_url="http://auth:8102/",
        access_service_url="http://access:8111",
        platform_service_url="http://platform:8104",
        academic_service_url="http://academic:8105",
        communication_service_url="http://comm:8106",
        messaging_service_url="http://msg:8107",
        finance_service_url="http://fin:8108",
        cbt_service_url="http://cbt:8109",
        media_service_url="http://media:8110",
        asset_service_url="http://asset:8103",
    )
    monkeypatch.setattr("app.gateway.config.settings", lambda: fake_settings)
    assert domain_enabled("auth") is True
    assert domain_enabled(" finance ") is False
    assert service_base_url("auth") == "http://auth:8102"
    with pytest.raises(ValueError):
        service_base_url("unknown")


@pytest.mark.asyncio
async def test_identity_resolver_delegates_login_and_me_when_domain_enabled(monkeypatch):
    # Importing app.main first initialises the GraphQL package composition root.
    from app.features.identity_access.api import resolvers as idr
    from app.features.identity_access.api.types import LoginArgs

    monkeypatch.setattr(idr, "domain_enabled", lambda name: name == "auth")

    captured: dict = {}

    class FakeAuthGateway:
        async def login(self, **kwargs):
            captured["login"] = kwargs
            return {"access_token": "at-gw", "refresh_token": "rt-gw"}

        async def me(self, **kwargs):
            captured["me"] = kwargs
            return {
                "id": "00000000-0000-0000-0000-000000000101",
                "organization_id": "00000000-0000-0000-0000-000000000001",
                "email": "owner@demo.sch.id",
                "full_name": "Demo owner",
                "roles": ["owner"],
                "permissions": ["school.read"],
                "accessible_school_ids": [],
            }

    monkeypatch.setattr(idr, "AuthServiceGateway", FakeAuthGateway)

    request = SimpleNamespace(headers={"x-request-id": "req-9"}, client=None, cookies={})
    info = SimpleNamespace(context=SimpleNamespace(request=request))
    payload = await idr.IdentityMutation().auth_login(
        info, LoginArgs(email="owner@demo.sch.id", password="pw", subdomain="demo")
    )
    assert payload.access_token == "at-gw"
    assert payload.refresh_token == "rt-gw"
    assert captured["login"]["tenant"] == "demo"
    assert captured["login"]["identifier"] == "owner@demo.sch.id"

    class FakeAccess:
        user_id = "00000000-0000-0000-0000-000000000101"
        organization_id = "00000000-0000-0000-0000-000000000001"

    class FakeContext:
        def __init__(self):
            self.request = request
            self.db = None
            self.access = FakeAccess()

        def _token(self):
            return "tok-gw"

        async def authenticate(self):
            return self.access

    me_info = SimpleNamespace(context=FakeContext())
    me = await idr._resolve_me(me_info)
    assert me.email == "owner@demo.sch.id"
    assert me.roles[0].role == "owner"
    assert captured["me"]["token"] == "tok-gw"


@pytest.mark.asyncio
async def test_batch_loader_coalesces_and_caches():
    batches: list[list[str]] = []

    async def batch_fn(keys: list[str]) -> dict[str, str]:
        batches.append(keys)
        return {k: k.upper() for k in keys}

    loader: BatchLoader[str, str] = BatchLoader(batch_fn, max_batch=2)
    a, b, c = await __import__("asyncio").gather(
        loader.load("a"), loader.load("b"), loader.load("c")
    )
    assert (a, b, c) == ("A", "B", "C")
    assert batches == [["a", "b"], ["c"]]
    # cached call does not hit the batch function again
    assert await loader.load("a") == "A"
    assert len(batches) == 2


@pytest.mark.asyncio
async def test_academic_adapter_covers_academics_attendance_assessments_assignments():
    from app.gateway.adapters import AcademicServiceGateway

    session_row = {
        "id": "s1", "class_id": "c1", "subject_id": "sub1", "session_date": "2027-01-02",
        "status": "draft", "checkin_enabled": True, "checkin_mode": "qr",
        "checkin_deadline": "2027-01-02T01:00:00Z", "opened_at": "2027-01-02T00:00:00Z",
        "closed_at": None, "checkin_count": 1, "geo_lat": -6.2, "geo_lng": 106.8,
        "geo_radius_m": 100, "timetable_slot_id": "", "period_start_at": None,
        "period_end_at": None, "submitted_at": None, "class_name": "VII-A",
        "subject_name": "Informatika", "phase": "unscheduled", "edit_requires_reason": False,
    }
    record_row = {
        "id": "r1", "session_id": "s1", "student_id": "st1", "status": "hadir",
        "note": "", "source": "manual", "arrived_at": "2027-01-02T00:05:00Z",
        "edited_at": None, "attachments": [], "history": [],
    }
    report_card_row = {
        "id": "rc1", "student_id": "st1", "academic_year_id": "ay1", "status": "draft",
        "final_average": 88.0, "payload_json": "{\"schema_version\":1}",
        "published_at": "",
    }
    assessment_row = {
        "id": "a1", "class_id": "c1", "subject_id": "sub1", "title": "UH 1",
        "assessment_type": "uh", "category": "daily", "max_score": 100,
        "academic_year_id": "ay1",
    }
    submission_row = {
        "id": "subm1", "assignment_id": "as1", "student_id": "st1",
        "student_name": "Siswa", "content": "Jawaban", "attachment_url": "",
        "score": 90, "feedback": "Bagus", "late": False,
        "submitted_at": "2027-01-02T00:00:00Z", "graded_at": "2027-01-02T01:00:00Z",
    }
    assignment_row = {
        "id": "as1", "class_id": "c1", "subject_id": "sub1", "title": "Tugas 1",
        "description": "Kerjakan", "due_at": "2027-01-10T00:00:00Z",
        "max_score": 100, "status": "published", "attachment_url": "",
        "teacher_id": "u1", "created_at": "2027-01-02T00:00:00Z",
    }
    material_row = {
        "id": "m1", "class_id": "c1", "subject_id": "sub1", "teacher_id": "u1",
        "title": "Slide", "description": "Materi", "url": "https://example.com/x",
        "created_at": "2027-01-02T00:00:00Z",
        "attachments": [{
            "id": "att1", "key": "materials/abc.pdf", "name": "abc.pdf",
            "mime": "application/pdf", "size_bytes": 10, "url": "http://media/abc.pdf",
        }],
    }
    video_row = {
        "id": "v1", "class_id": "c1", "subject_id": "sub1", "teacher_id": "u1",
        "title": "Video", "status": "ready", "size_bytes": 10, "segment_seconds": 6,
        "segments_count": 1, "embed_url": "http://embed", "watch_url": "http://watch",
        "embed_code": "<iframe></iframe>", "created_at": "2027-01-02T00:00:00Z",
        "updated_at": "2027-01-02T00:00:00Z", "renditions": [],
    }

    def handler(request: httpx.Request) -> httpx.Response:
        path = request.url.path
        method = request.method
        if path == "/api/v1/academic/context":
            return httpx.Response(200, json={"context": {
                "school_id": "sc1", "school_name": "SMP", "timezone": "Asia/Jakarta",
                "today": "2027-01-02", "local_time": "2027-01-02T08:00:00+07:00",
                "now_minutes": 480, "weekday": 5,
            }})
        if path == "/api/v1/curricula":
            return httpx.Response(200, json={"items": [{"code": "K13-SMP", "name": "K13", "is_active": True}]})
        if path == "/api/v1/subjects":
            return httpx.Response(200, json={"items": [{"id": "sub1", "code": "INF", "name": "Informatika", "is_active": True}]})
        if path == "/api/v1/academic-years":
            return httpx.Response(200, json={"items": [{"id": "ay1", "school_id": "sc1", "name": "2027/2028", "is_active": True}]})
        if path == "/api/v1/semesters":
            return httpx.Response(200, json={"items": [{"id": "sem1", "academic_year_id": "ay1", "name": "Ganjil", "is_active": True}]})
        if path == "/api/v1/classes/c1":
            return httpx.Response(200, json={"detail": {
                "id": "c1", "name": "VII-A", "school_id": "sc1", "academic_year_id": "ay1",
                "capacity": 32, "student_count": 5, "homeroom_teacher_name": "Guru",
            }})
        if path == "/api/v1/timetable-slots":
            return httpx.Response(200, json={"items": [{
                "id": "ts1", "school_id": "sc1", "class_id": "c1", "subject_id": "sub1",
                "teacher_id": "", "day_of_week": 1, "start_time": "07:00", "end_time": "08:30",
                "room": "R1", "semester_id": "sem1",
            }]})
        if path == "/api/v1/attendance/sessions" and method == "GET":
            return httpx.Response(200, json={"items": [session_row]})
        if path == "/api/v1/attendance/sessions" and method == "POST":
            return httpx.Response(201, json=session_row)
        if path == "/api/v1/attendance/sessions/s1" and method == "GET":
            return httpx.Response(200, json=session_row)
        if path == "/api/v1/attendance/sessions/s1/records" and method == "GET":
            return httpx.Response(200, json={"items": [record_row]})
        if path == "/api/v1/attendance/records/r1/history":
            return httpx.Response(200, json={"items": [{
                "id": "h1", "model_type": "attendance_record", "model_id": "r1",
                "action": "created", "changes_json": "{}", "meta_json": "{}",
                "reason": "", "actor_user_id": "u1", "created_at": "2027-01-02T00:00:00Z",
            }]})
        if path == "/api/v1/attendance/students/st1" or path == "/api/v1/attendance/students/me":
            return httpx.Response(200, json={"items": [{
                "session_id": "s1", "record_id": "r1", "session_date": "2027-01-02",
                "class_id": "c1", "class_name": "VII-A", "subject_id": "sub1",
                "subject_name": "Informatika", "status": "hadir", "note": "",
                "source": "manual", "attachments": [], "history": [],
            }]})
        if path == "/api/v1/attendance/students/st1/sessions/s1":
            return httpx.Response(200, json={
                "session_id": "s1", "record_id": "r1", "session_date": "2027-01-02",
                "class_id": "c1", "class_name": "VII-A", "status": "hadir",
                "attachments": [], "history": [],
            })
        if path == "/api/v1/attendance/sessions/s1/checkin-info":
            return httpx.Response(200, json={
                "session_id": "s1", "class_name": "VII-A", "student_name": "Siswa",
                "session_date": "2027-01-02", "checkin_mode": "qr", "checkin_active": True,
                "checkin_deadline": "2027-01-02T01:00:00Z", "already_checked_in": False,
            })
        if path == "/api/v1/attendance/sessions/s1/qr-token":
            return httpx.Response(200, json={
                "token": "qr-tok", "expires_at": "2027-01-02T00:01:00Z",
                "rotation_seconds": 20, "checkin_deadline": "2027-01-02T01:00:00Z",
            })
        if path == "/api/v1/attendance/sessions/s1/live":
            return httpx.Response(200, json={
                "session": session_row,
                "students": [{
                    "student_id": "st1", "student_name": "Siswa", "nis": "2026001",
                    "status": "hadir", "note": "", "source": "qr",
                    "checked_in_at": "2027-01-02T00:00:00Z", "checkin_method": "qr",
                }],
                "checkin_count": 1,
            })
        if path == "/api/v1/attendance/recap":
            return httpx.Response(200, json={"items": [{
                "nis": "2026001", "name": "Siswa", "hadir": 2, "terlambat": 0,
                "sakit": 0, "izin": 0, "alpa": 0,
            }]})
        if path == "/api/v1/attendance/sync":
            return httpx.Response(200, json={
                "idempotency_key": "idem-1", "status": "applied", "synced_count": 1,
                "conflict_count": 0, "conflicts_json": "[]",
            })
        if path == "/api/v1/attendance/sessions/s1/submit":
            return httpx.Response(200, json={"ok": True})
        if path == "/api/v1/attendance/sessions/s1/records" and method == "POST":
            return httpx.Response(200, json={"ok": True})
        if path == "/api/v1/attendance/records/r1/attachments":
            return httpx.Response(201, json={
                "id": "att1", "record_id": "r1", "storage_key": "attendance/a.jpg",
                "file_name": "a.jpg", "mime_type": "image/jpeg", "size_bytes": 5,
                "url": "http://media/attendance/a.jpg", "created_at": "2027-01-02T00:00:00Z",
            })
        if path == "/api/v1/attendance/attachments/att1":
            return httpx.Response(200, json={"ok": True})
        if path == "/api/v1/attendance/sessions/s1/start-checkin":
            return httpx.Response(200, json=session_row)
        if path == "/api/v1/attendance/sessions/s1/checkin":
            return httpx.Response(200, json={
                "status": "hadir", "message": "Hadir", "student_id": "st1",
                "student_name": "Siswa", "checked_in_at": "2027-01-02T00:00:00Z",
                "distance_m": 5, "already_checked_in": False,
            })
        if path == "/api/v1/assessments" and method == "GET":
            return httpx.Response(200, json={"items": [assessment_row]})
        if path == "/api/v1/assessments" and method == "POST":
            return httpx.Response(201, json={"item": assessment_row})
        if path == "/api/v1/assessments/a1/remedial":
            return httpx.Response(201, json={"item": {**assessment_row, "category": "remedial"}})
        if path == "/api/v1/assessments/a1/grades" and method == "GET":
            return httpx.Response(200, json={"items": [{
                "id": "g1", "assessment_id": "a1", "student_id": "st1",
                "score": 88, "comment": "Bagus",
            }]})
        if path == "/api/v1/assessments/a1/grades" and method == "POST":
            return httpx.Response(200, json={"saved": 1})
        if path == "/api/v1/assessments/a1/grades/st1":
            return httpx.Response(200, json={"ok": True})
        if path == "/api/v1/report-cards":
            return httpx.Response(200, json={"items": [report_card_row]})
        if path == "/api/v1/report-cards/generate":
            return httpx.Response(201, json={"item": report_card_row})
        if path == "/api/v1/report-cards/rc1/publish":
            return httpx.Response(200, json={"item": {**report_card_row, "status": "published"}})
        if path == "/api/v1/report-cards/rc1/pdf":
            return httpx.Response(200, json={"url": "http://media/reports/rc1.pdf"})
        if path == "/api/v1/students/st1/analytics":
            return httpx.Response(200, json={"json": "{\"student\":{\"id\":\"st1\"}}"})
        if path == "/api/v1/schools/sc1/export":
            return httpx.Response(200, json={"json": "{\"classes\":[]}"})
        if path == "/api/v1/assignments" and method == "GET":
            return httpx.Response(200, json={"items": [assignment_row]})
        if path == "/api/v1/assignments" and method == "POST":
            return httpx.Response(201, json={"item": assignment_row})
        if path == "/api/v1/students/st1/assignments":
            return httpx.Response(200, json={"items": [{
                "id": "as1", "class_id": "c1", "title": "Tugas 1", "description": "Kerjakan",
                "due_at": "2027-01-10T00:00:00Z", "max_score": 100, "status": "published",
                "submitted": True, "score": 90, "feedback": "Bagus",
                "submitted_at": "2027-01-02T00:00:00Z",
            }]})
        if path == "/api/v1/assignments/as1/submissions":
            return httpx.Response(200, json={"items": [submission_row]})
        if path == "/api/v1/my-submissions":
            return httpx.Response(200, json={"items": [submission_row]})
        if path == "/api/v1/assignments/as1/submit":
            return httpx.Response(201, json={"item": submission_row})
        if path == "/api/v1/submissions/subm1/grade":
            return httpx.Response(200, json={"item": submission_row})
        if path == "/api/v1/materials" and method == "GET":
            return httpx.Response(200, json={"items": [material_row]})
        if path == "/api/v1/materials" and method == "POST":
            return httpx.Response(201, json={"item": material_row})
        if path == "/api/v1/materials/m1" and method == "DELETE":
            return httpx.Response(200, json={"ok": True})
        if path == "/api/v1/learning-videos" and method == "GET":
            return httpx.Response(200, json={})
        if path == "/api/v1/learning-videos/v1" and method == "GET":
            return httpx.Response(200, json={"video": video_row})
        if path == "/api/v1/learning-videos/v1" and method == "PUT":
            return httpx.Response(200, json={"video": video_row})
        if path == "/api/v1/learning-videos/v1" and method == "DELETE":
            return httpx.Response(200, json={"ok": True})
        return httpx.Response(404, json={"error": {"code": "NOT_FOUND", "message": f"no {method} {path}"}})

    gw = AcademicServiceGateway(_client(handler, {"academic": "http://academic.test"}))
    ctx = await gw.academic_context(token="t", school_id="sc1")
    assert ctx["school_name"] == "SMP"
    assert (await gw.curricula(token="t"))[0]["code"] == "K13-SMP"
    assert (await gw.subjects(token="t"))[0]["name"] == "Informatika"
    assert (await gw.academic_years(token="t", school_id="sc1"))[0]["id"] == "ay1"
    assert (await gw.semesters(token="t", academic_year_id="ay1"))[0]["name"] == "Ganjil"
    assert (await gw.class_detail(token="t", class_id="c1"))["homeroom_teacher_name"] == "Guru"
    slots = await gw.timetable_slots(token="t", class_id="c1")
    assert slots[0]["subject_id"] == "sub1" and slots[0]["semester_id"] == "sem1"

    sessions = await gw.attendance_sessions(token="t", class_id="c1")
    assert sessions[0]["id"] == "s1"
    assert (await gw.attendance_session(token="t", session_id="s1"))["id"] == "s1"
    assert (await gw.attendance_records(token="t", session_id="s1"))[0]["id"] == "r1"
    assert (await gw.attendance_record_history(token="t", record_id="r1"))[0]["model_id"] == "r1"
    assert (await gw.student_attendance(token="t", student_id="st1"))[0]["session_id"] == "s1"
    assert (await gw.student_attendance(token="t"))[0]["record_id"] == "r1"
    assert (await gw.student_attendance_detail(token="t", session_id="s1", student_id="st1"))["status"] == "hadir"
    assert (await gw.attendance_checkin_info(token="t", session_id="s1"))["checkin_active"] is True
    assert (await gw.attendance_qr_token(token="t", session_id="s1"))["token"] == "qr-tok"
    assert (await gw.attendance_live(token="t", session_id="s1"))["checkin_count"] == 1
    assert (await gw.attendance_recap(token="t", year=2027, month=1))[0]["hadir"] == 2
    synced = await gw.sync_attendance(token="t", school_id="sc1", session_id="s1", idempotency_key="idem-1", items=[{"student_id": "st1", "status": "hadir", "recorded_at": "2027-01-02T00:00:00Z", "notes": ""}])
    assert synced["synced_count"] == 1
    assert (await gw.create_attendance_session(token="t", class_id="c1", session_date="2027-01-02"))["id"] == "s1"
    assert await gw.submit_attendance(token="t", session_id="s1", items=[{"student_id": "st1", "status": "hadir"}]) is True
    assert await gw.record_attendance(token="t", session_id="s1", student_id="st1", status="hadir") is True
    att = await gw.add_attendance_attachment(token="t", record_id="r1", storage_key="attendance/a.jpg")
    assert att["id"] == "att1"
    assert await gw.delete_attendance_attachment(token="t", attachment_id="att1") is True
    assert (await gw.start_attendance_checkin(token="t", session_id="s1"))["id"] == "s1"
    checked = await gw.check_in_attendance(token="t", session_id="s1", token_value="qr-tok")
    assert checked["status"] == "hadir"

    assert (await gw.assessments(token="t", class_id="c1"))[0]["title"] == "UH 1"
    assert (await gw.grades(token="t", assessment_id="a1"))[0]["score"] == 88
    assert (await gw.report_cards(token="t", student_id="st1"))[0]["id"] == "rc1"
    assert (await gw.generate_report_card(token="t", school_id="sc1", student_id="st1", academic_year_id="ay1"))["id"] == "rc1"
    assert (await gw.publish_report_card(token="t", report_card_id="rc1"))["status"] == "published"
    assert await gw.generate_report_card_pdf(token="t", report_card_id="rc1") == "http://media/reports/rc1.pdf"
    assert "student" in await gw.student_analytics(token="t", student_id="st1")
    assert "classes" in await gw.export_school_data(token="t", school_id="sc1")
    assert (await gw.create_assessment(token="t", class_id="c1", title="UH 1"))["id"] == "a1"
    assert (await gw.create_remedial(token="t", assessment_id="a1"))["category"] == "remedial"
    assert await gw.record_grades(token="t", assessment_id="a1", entries=[{"student_id": "st1", "score": 88}]) == 1
    assert await gw.record_grade(token="t", assessment_id="a1", student_id="st1", score=88) is True

    assert (await gw.assignments(token="t", class_id="c1"))[0]["id"] == "as1"
    assert (await gw.create_assignment(token="t", class_id="c1", title="Tugas 1"))["id"] == "as1"
    assert (await gw.student_assignments(token="t", student_id="st1"))[0]["submitted"] is True
    assert (await gw.assignment_submissions(token="t", assignment_id="as1"))[0]["id"] == "subm1"
    assert (await gw.my_submissions(token="t"))[0]["id"] == "subm1"
    assert (await gw.submit_assignment(token="t", assignment_id="as1", content="Jawaban"))["id"] == "subm1"
    assert (await gw.grade_submission(token="t", submission_id="subm1", score=90))["score"] == 90
    assert (await gw.materials(token="t", class_id="c1"))[0]["attachments"][0]["id"] == "att1"
    assert (await gw.create_material(token="t", class_id="c1", title="Slide"))["id"] == "m1"
    assert await gw.delete_material(token="t", material_id="m1") is True
    assert await gw.learning_videos(token="t") == []
    assert (await gw.learning_video(token="t", video_id="v1"))["id"] == "v1"
    assert (await gw.update_learning_video(token="t", video_id="v1", title="Baru"))["id"] == "v1"
    assert await gw.delete_learning_video(token="t", video_id="v1") is True


@pytest.mark.asyncio
async def test_academic_resolvers_delegate_when_domain_enabled(monkeypatch):
    from app.features.academics.api import resolvers as acr
    from app.features.assessments.api import resolvers as asr
    from app.features.assessments.api.types import GradeEntryInput
    from app.features.assignments.api import resolvers as asgr
    from app.features.attendance.api import resolvers as att
    from app.features.attendance.api.types import AttendanceItemInput, OfflineAttendanceItemInput

    for mod in (acr, att, asr, asgr):
        monkeypatch.setattr(mod, "domain_enabled", lambda name: name == "academic")

    school_id = "00000000-0000-0000-0000-000000000010"
    class_id = "00000000-0000-0000-0000-000000000020"
    subject_id = "00000000-0000-0000-0000-000000000030"
    year_id = "00000000-0000-0000-0000-000000000040"
    student_id = "00000000-0000-0000-0000-000000000050"
    session_id = "00000000-0000-0000-0000-000000000060"
    assignment_id = "00000000-0000-0000-0000-000000000070"
    assessment_id = "00000000-0000-0000-0000-000000000080"
    report_id = "00000000-0000-0000-0000-000000000090"
    submission_id = "00000000-0000-0000-0000-0000000000a0"
    material_id = "00000000-0000-0000-0000-0000000000b0"
    video_id = "00000000-0000-0000-0000-0000000000c0"

    session_row = {
        "id": session_id, "class_id": class_id, "subject_id": subject_id,
        "session_date": "2027-01-02", "status": "draft", "checkin_enabled": True,
        "checkin_mode": "qr", "checkin_deadline": "2027-01-02T01:00:00Z",
        "opened_at": "2027-01-02T00:00:00Z", "checkin_count": 1,
        "geo_lat": -6.2, "geo_lng": 106.8, "geo_radius_m": 100,
        "timetable_slot_id": "", "class_name": "VII-A", "subject_name": "Informatika",
        "phase": "unscheduled", "edit_requires_reason": False,
    }
    record_row = {
        "id": "r1", "session_id": session_id, "student_id": student_id,
        "status": "hadir", "note": "", "source": "manual",
        "arrived_at": "2027-01-02T00:05:00Z", "edited_at": None,
        "attachments": [], "history": [],
    }
    attendance_session_row = {
        "session_id": session_id, "record_id": "r1", "session_date": "2027-01-02",
        "class_id": class_id, "class_name": "VII-A", "subject_id": subject_id,
        "subject_name": "Informatika", "status": "hadir", "note": "",
        "source": "manual", "attachments": [], "history": [],
    }
    report_row = {
        "id": report_id, "student_id": student_id, "academic_year_id": year_id,
        "status": "draft", "final_average": 88.0,
        "payload_json": "{\"schema_version\":1}", "published_at": "",
    }
    assessment_row = {
        "id": assessment_id, "class_id": class_id, "subject_id": subject_id,
        "title": "UH 1", "assessment_type": "uh", "category": "daily",
        "max_score": 100, "academic_year_id": year_id,
    }
    submission_row = {
        "id": submission_id, "assignment_id": assignment_id, "student_id": student_id,
        "student_name": "Siswa", "content": "Jawaban", "attachment_url": "",
        "score": 90, "feedback": "Bagus", "late": False,
        "submitted_at": "2027-01-02T00:00:00Z", "graded_at": "2027-01-02T01:00:00Z",
    }
    assignment_row = {
        "id": assignment_id, "class_id": class_id, "subject_id": subject_id,
        "title": "Tugas 1", "description": "Kerjakan", "due_at": "2027-01-10T00:00:00Z",
        "max_score": 100, "status": "published", "attachment_url": "",
    }
    material_row = {
        "id": material_id, "class_id": class_id, "subject_id": subject_id,
        "teacher_id": "u1", "title": "Slide", "description": "Materi",
        "url": "https://example.com/x", "created_at": "2027-01-02T00:00:00Z",
        "attachments": [{
            "id": "att1", "key": "materials/abc.pdf", "name": "abc.pdf",
            "mime": "application/pdf", "size_bytes": 10,
        }],
    }
    video_row = {
        "id": video_id, "class_id": class_id, "subject_id": subject_id,
        "teacher_id": "u1", "title": "Video", "status": "ready", "size_bytes": 10,
        "segment_seconds": 6, "segments_count": 1, "embed_url": "http://embed",
        "watch_url": "http://watch", "embed_code": "<iframe></iframe>",
        "created_at": "2027-01-02T00:00:00Z", "updated_at": "2027-01-02T00:00:00Z",
        "renditions": [],
    }

    calls: list[tuple[str, dict]] = []

    class FakeAcademicGateway:
        async def academic_context(self, **kwargs):
            calls.append(("academic_context", kwargs))
            return {"school_id": school_id, "school_name": "SMP", "timezone": "Asia/Jakarta",
                    "today": "2027-01-02", "local_time": "2027-01-02T08:00:00+07:00",
                    "now_minutes": 480, "weekday": 5}

        async def subjects(self, **kwargs):
            return [{"id": subject_id, "code": "INF", "name": "Informatika", "is_active": True}]

        async def academic_years(self, **kwargs):
            return [{"id": year_id, "name": "2027/2028", "is_active": True}]

        async def semesters(self, **kwargs):
            return [{"id": "sem1", "academic_year_id": year_id, "name": "Ganjil", "is_active": True}]

        async def curricula(self, **kwargs):
            return [{"code": "K13-SMP", "name": "K13", "description": "SMP", "is_active": True}]

        async def class_detail(self, **kwargs):
            return {"id": class_id, "name": "VII-A", "school_id": school_id,
                    "academic_year_id": year_id, "capacity": 32, "student_count": 5,
                    "homeroom_teacher_name": "Guru"}

        async def timetable_slots(self, **kwargs):
            return [{"id": "ts1", "class_id": class_id, "subject_id": subject_id,
                     "teacher_id": "", "day_of_week": 1, "start_time": "07:00",
                     "end_time": "08:30", "room": "R1", "semester_id": "sem1"}]

        async def attendance_sessions(self, **kwargs):
            return [session_row]

        async def attendance_records(self, **kwargs):
            return [record_row]

        async def attendance_record_history(self, **kwargs):
            return [{"id": "h1", "model_type": "attendance_record", "model_id": "r1",
                     "action": "created", "changes_json": "{}", "meta_json": "{}",
                     "actor_user_id": "u1", "created_at": "2027-01-02T00:00:00Z"}]

        async def student_attendance(self, **kwargs):
            return [attendance_session_row]

        async def student_attendance_detail(self, **kwargs):
            return attendance_session_row

        async def attendance_session(self, **kwargs):
            return session_row

        async def attendance_checkin_info(self, **kwargs):
            return {"session_id": session_id, "class_name": "VII-A", "student_name": "Siswa",
                    "session_date": "2027-01-02", "checkin_mode": "qr", "checkin_active": True,
                    "checkin_deadline": "2027-01-02T01:00:00Z", "already_checked_in": False}

        async def attendance_qr_token(self, **kwargs):
            return {"token": "qr-tok", "expires_at": "2027-01-02T00:01:00Z",
                    "rotation_seconds": 20, "checkin_deadline": "2027-01-02T01:00:00Z"}

        async def attendance_live(self, **kwargs):
            return {"session": session_row, "students": [{
                "student_id": student_id, "student_name": "Siswa", "nis": "2026001",
                "status": "hadir", "source": "qr", "checked_in_at": "2027-01-02T00:00:00Z",
                "checkin_method": "qr",
            }], "checkin_count": 1}

        async def attendance_recap(self, **kwargs):
            return [{"nis": "2026001", "name": "Siswa", "hadir": 2, "terlambat": 0,
                     "sakit": 0, "izin": 0, "alpa": 0}]

        async def sync_attendance(self, **kwargs):
            return {"idempotency_key": kwargs["idempotency_key"], "status": "applied",
                    "synced_count": 1, "conflict_count": 0, "conflicts_json": "[]"}

        async def create_attendance_session(self, **kwargs):
            return session_row

        async def submit_attendance(self, **kwargs):
            return True

        async def record_attendance(self, **kwargs):
            return True

        async def add_attendance_attachment(self, **kwargs):
            return {"id": "att1", "record_id": "r1", "storage_key": "attendance/a.jpg",
                    "file_name": "a.jpg", "mime_type": "image/jpeg", "size_bytes": 5,
                    "url": "http://media/attendance/a.jpg", "created_at": "2027-01-02T00:00:00Z"}

        async def delete_attendance_attachment(self, **kwargs):
            return True

        async def start_attendance_checkin(self, **kwargs):
            return session_row

        async def check_in_attendance(self, **kwargs):
            return {"status": "hadir", "message": "Hadir", "student_id": student_id,
                    "student_name": "Siswa", "checked_in_at": "2027-01-02T00:00:00Z",
                    "distance_m": 5, "already_checked_in": False}

        async def report_cards(self, **kwargs):
            return [report_row]

        async def student_analytics(self, **kwargs):
            return "{\"student\":{\"id\":\"st1\"}}"

        async def export_school_data(self, **kwargs):
            return "{\"classes\":[]}"

        async def assessments(self, **kwargs):
            return [assessment_row]

        async def grades(self, **kwargs):
            return [{"id": "g1", "assessment_id": assessment_id, "student_id": student_id,
                     "score": 88, "comment": "Bagus"}]

        async def generate_report_card(self, **kwargs):
            return report_row

        async def publish_report_card(self, **kwargs):
            return {**report_row, "status": "published"}

        async def generate_report_card_pdf(self, **kwargs):
            return "http://media/reports/rc1.pdf"

        async def create_assessment(self, **kwargs):
            return assessment_row

        async def create_remedial(self, **kwargs):
            return {**assessment_row, "category": "remedial"}

        async def record_grades(self, **kwargs):
            return 1

        async def record_grade(self, **kwargs):
            return True

        async def assignments(self, **kwargs):
            return [assignment_row]

        async def student_assignments(self, **kwargs):
            return [{"id": assignment_id, "title": "Tugas 1", "description": "Kerjakan",
                     "due_at": "2027-01-10T00:00:00Z", "max_score": 100, "status": "published",
                     "submitted": True, "score": 90, "feedback": "Bagus",
                     "submitted_at": "2027-01-02T00:00:00Z"}]

        async def assignment_submissions(self, **kwargs):
            return [submission_row]

        async def my_submissions(self, **kwargs):
            return [submission_row]

        async def materials(self, **kwargs):
            return [material_row]

        async def learning_videos(self, **kwargs):
            return [video_row]

        async def learning_video(self, **kwargs):
            return video_row

        async def create_assignment(self, **kwargs):
            return assignment_row

        async def submit_assignment(self, **kwargs):
            return submission_row

        async def grade_submission(self, **kwargs):
            return submission_row

        async def create_material(self, **kwargs):
            return material_row

        async def delete_material(self, **kwargs):
            return True

        async def update_learning_video(self, **kwargs):
            return video_row

        async def delete_learning_video(self, **kwargs):
            return True

    for mod in (acr, att, asr, asgr):
        monkeypatch.setattr(mod, "AcademicServiceGateway", FakeAcademicGateway)

    class FakeAccess:
        user_id = "00000000-0000-0000-0000-000000000101"
        organization_id = "00000000-0000-0000-0000-000000000001"
        permissions = frozenset({
            "class.read", "class.manage", "subject.read", "subject.manage",
            "attendance.read", "attendance.write", "grade.read", "grade.write",
            "assessment.read", "assessment.write", "school.read",
        })
        accessible_schools = {uuid.UUID(school_id)}
        roles = ["owner", "student"]
        has_org_role = True

    async def _auth():
        return FakeAccess()

    ctx = SimpleNamespace(
        request=SimpleNamespace(headers={}, client=None, cookies={}),
        db=None, _token=lambda: "tok", authenticate=_auth,
    )
    info = SimpleNamespace(context=ctx)

    # Academics
    ac = await acr.AcademicsQuery().academic_context(info, school_id=school_id)
    assert ac.school_name == "SMP"
    assert (await acr.AcademicsQuery().subjects(info))[0].code == "INF"
    assert (await acr.AcademicsQuery().academic_years(info))[0].name == "2027/2028"
    assert (await acr.AcademicsQuery().semesters(info, year_id))[0].name == "Ganjil"
    assert (await acr.AcademicsQuery().curricula(info))[0].code == "K13-SMP"
    cd = await acr.AcademicsQuery().class_detail(info, class_id)
    assert cd.homeroom_teacher_name == "Guru" and cd.student_count == 5
    assert (await acr.AcademicsQuery().timetable_slots(info, class_id=class_id))[0].day_of_week == 1

    # Attendance
    s = await att.AttendanceQuery().attendance_sessions(info, class_id=class_id)
    assert s[0].id == session_id and s[0].class_name == "VII-A"
    recs = await att.AttendanceQuery().attendance_records(info, session_id)
    assert recs[0].status == "hadir"
    hist = await att.AttendanceQuery().attendance_record_history(info, "r1")
    assert hist[0].model_id == "r1"
    sa = await att.AttendanceQuery().student_attendance(info, student_id)
    assert sa[0].session_id == session_id
    sad = await att.AttendanceQuery().student_attendance_detail(info, session_id, student_id)
    assert sad.status == "hadir"
    assert (await att.AttendanceQuery().attendance_session(info, session_id)).status == "draft"
    ci = await att.AttendanceQuery().attendance_checkin_info(info, session_id)
    assert ci.checkin_active is True
    qr = await att.AttendanceQuery().attendance_session_qr_token(info, session_id)
    assert qr.token == "qr-tok"
    live = await att.AttendanceQuery().attendance_live(info, session_id)
    assert live.students[0].nis == "2026001" and live.checkin_count == 1
    recap = await att.AttendanceQuery().attendance_recap(info, class_id=class_id, year=2027, month=1)
    assert json.loads(recap[0])["hadir"] == 2
    sync = await att.AttendanceMutation().sync_attendance(
        info, school_id, session_id, "idem-1",
        [OfflineAttendanceItemInput(student_id=student_id, status="hadir", recorded_at="2027-01-02T00:00:00Z")],
    )
    assert sync.status == "applied" and sync.synced_count == 1
    created = await att.AttendanceMutation().create_attendance_session(info, class_id, "2027-01-02")
    assert created.id == session_id
    assert await att.AttendanceMutation().submit_attendance(
        info, session_id, [AttendanceItemInput(student_id=student_id, status="hadir")],
    ) is True
    assert await att.AttendanceMutation().record_attendance(info, session_id, student_id, "hadir") is True
    att_obj = await att.AttendanceMutation().add_attendance_attachment(info, "r1", "attendance/a.jpg")
    assert att_obj.id == "att1"
    assert await att.AttendanceMutation().delete_attendance_attachment(info, "att1") is True
    assert (await att.AttendanceMutation().start_attendance_checkin(info, session_id)).id == session_id
    chk = await att.AttendanceMutation().check_in_attendance(info, session_id, token="qr-tok")
    assert chk.status == "hadir" and chk.distance_m == 5

    # Assessments
    assert (await asr.AssessmentsQuery().assessments(info, class_id=class_id))[0].title == "UH 1"
    assert (await asr.AssessmentsQuery().grades(info, assessment_id))[0].score == 88.0
    assert (await asr.AssessmentsQuery().report_cards(info, student_id=student_id))[0].id == report_id
    assert "student" in await asr.AssessmentsQuery().student_analytics(info, student_id)
    assert "classes" in await asr.AssessmentsQuery().export_school_data(info, school_id)
    assert (await asr.AssessmentsMutation().create_assessment(info, class_id, "UH 1")).id == assessment_id
    assert (await asr.AssessmentsMutation().create_remedial(info, assessment_id)).category == "remedial"
    assert await asr.AssessmentsMutation().record_grades(
        info, assessment_id, [GradeEntryInput(student_id=student_id, score=88)],
    ) == 1
    assert await asr.AssessmentsMutation().record_grade(info, assessment_id, student_id, 88) is True
    assert (await asr.AssessmentsMutation().generate_report_card(info, school_id, student_id, year_id)).id == report_id
    assert (await asr.AssessmentsMutation().publish_report_card(info, report_id)).status == "published"
    assert await asr.AssessmentsMutation().generate_report_card_pdf(info, report_id) == "http://media/reports/rc1.pdf"

    # Assignments / materials / videos
    assert (await asgr.AssignmentsQuery().assignments(info, class_id=class_id))[0].title == "Tugas 1"
    assert (await asgr.AssignmentsQuery().student_assignments(info, student_id))[0].submitted is True
    assert (await asgr.AssignmentsQuery().assignment_submissions(info, assignment_id))[0].id == submission_id
    assert (await asgr.AssignmentsQuery().my_submissions(info, assignment_id))[0].id == submission_id
    mats = await asgr.AssignmentsQuery().materials(info, class_id=class_id)
    assert mats[0].attachments[0].id == "att1"
    assert (await asgr.AssignmentsQuery().learning_videos(info))[0].id == video_id
    assert (await asgr.AssignmentsQuery().learning_video(info, video_id)).id == video_id
    assert (await asgr.AssignmentsMutation().create_assignment(info, school_id, class_id, "Tugas 1")).id == assignment_id
    assert (await asgr.AssignmentsMutation().submit_assignment(info, assignment_id, content="Jawaban")).id == submission_id
    assert (await asgr.AssignmentsMutation().grade_submission(info, submission_id, 90)).score == 90.0
    assert (await asgr.AssignmentsMutation().create_material(info, class_id, "Slide")).id == material_id
    assert await asgr.AssignmentsMutation().delete_material(info, material_id) is True
    assert (await asgr.AssignmentsMutation().update_learning_video(info, video_id, title="Video")).id == video_id
    assert await asgr.AssignmentsMutation().delete_learning_video(info, video_id) is True

    # Gateway received request headers/token context at least for one call.
    assert calls and calls[0][1]["token"] == "tok"
    assert calls[0][1]["request_headers"] == {}


@pytest.mark.asyncio
async def test_phase5_gateway_adapters_cover_chat_messaging_finance_cbt_media_asset():
    from app.gateway.adapters import (
        AssetServiceGateway,
        CbtServiceGateway,
        CommunicationServiceGateway,
        FinanceServiceGateway,
        MediaServiceGateway,
        MessagingServiceGateway,
    )

    room = {
        "id": "r1", "type": "group", "name": "Grup", "title": "Grup",
        "members": [{"user_id": "u1", "name": "Owner", "role": "owner", "photo_url": None, "joined_at": "2027-01-02T00:00:00Z"}],
        "created_by": "u1", "created_at": "2027-01-02T00:00:00Z", "updated_at": "2027-01-02T00:00:00Z",
        "last_message": {"id": "m1", "sender_user_id": "u1", "sender_name": "Owner", "body": "Halo", "created_at": "2027-01-02T00:00:00Z"},
        "unread_count": 1,
    }
    message = {
        "id": "m1", "room_id": "r1", "sender_user_id": "u1", "sender_name": "Owner",
        "sender_role": "owner", "sender_photo_url": None, "body": "Halo",
        "created_at": "2027-01-02T00:00:00Z", "mine": True,
        "attachments": [{"id": "a1", "url": "http://media/a.png", "name": "a.png", "mime": "image/png", "size": 5}],
        "deleted": False,
    }
    notification = {
        "id": "n1", "title": "Info", "body": "Isi", "category": "system",
        "link": "/profil", "is_read": False, "created_at": "2027-01-02T00:00:00Z",
    }
    announcement = {
        "id": "an1", "school_id": None, "class_id": None, "author_id": "u1",
        "title": "Pengumuman", "body": "Isi", "audience": "all", "is_pinned": True,
        "published_at": "2027-01-02T00:00:00Z",
    }
    bill_type = {
        "id": "bt1", "school_id": "sc1", "code": "SPP", "name": "SPP Bulanan",
        "default_amount": 150000, "frequency": "monthly", "is_active": True,
    }
    bill = {
        "id": "b1", "school_id": "sc1", "student_id": "st1", "bill_type_id": "bt1",
        "title": "SPP Januari", "amount": 150000, "discount_amount": 0,
        "credit_applied": 0, "paid_amount": 0, "due_date": "2027-01-10",
        "period_month": "2027-01", "status": "unpaid", "void_reason": None,
    }
    payment = {
        "id": "pay1", "student_bill_id": "b1", "student_id": "st1", "amount": 150000,
        "method": "transfer", "reference_no": "TRX1", "status": "pending",
        "paid_at": None, "created_at": "2027-01-02T00:00:00Z",
    }
    gateway_settings = {
        "provider": "midtrans", "environment": "sandbox", "merchant_id": None,
        "client_key": "client", "has_server_key": True, "server_key_masked": "••••",
        "is_active": True, "verified_at": None, "last_error": None,
        "webhook_path": "/webhooks/midtrans/demo",
    }
    exam = {
        "id": "e1", "school_id": "sc1", "class_id": "c1", "class_name": "VII-A",
        "subject_id": "sub1", "subject_name": "Informatika", "title": "UTS",
        "description": None, "start_at": "2027-01-02T00:00:00Z", "end_at": "2027-01-02T01:00:00Z",
        "duration_minutes": 60, "shuffle_questions": False, "shuffle_options": False,
        "show_result": True, "proctoring_enabled": True, "tab_switch_detection": True,
        "fullscreen_required": False, "block_copy_paste": True, "max_violations": 3,
        "status": "draft", "question_count": 1, "total_points": 10.0,
        "attempt_count": 0, "submitted_count": 0, "created_at": "2027-01-02T00:00:00Z",
        "questions": [],
    }
    question = {
        "id": "q1", "question_type": "multiple_choice", "prompt": "Ibukota?",
        "points": 10.0, "position": 1,
        "options": [{"id": "o1", "label": "Jakarta", "is_correct": True, "position": 1}],
    }
    status_obj = {
        "attempt_id": "at1", "status": "in_progress", "remaining_seconds": 100,
        "expires_at": "2027-01-02T00:10:00Z", "server_time": "2027-01-02T00:00:00Z",
        "answered_count": 0, "question_count": 1, "violation_count": 0,
        "max_violations": 3, "auto_submitted": False, "submit_reason": None,
        "score": None, "max_score": 10.0,
    }
    attempt = {
        "id": "at1", "exam_id": "e1", "exam_title": "UTS", "class_name": "VII-A",
        "subject_name": "Informatika", "status": "in_progress",
        "started_at": "2027-01-02T00:00:00Z", "expires_at": "2027-01-02T01:00:00Z",
        "submitted_at": None, "server_time": "2027-01-02T00:00:00Z", "score": None,
        "max_score": 10.0, "show_result": True, "proctoring_enabled": True,
        "tab_switch_detection": True, "fullscreen_required": False, "block_copy_paste": True,
        "max_violations": 3, "arm_delay_ms": 1200, "heartbeat_seconds": 15, "grace_seconds": 20,
        "violation_count": 0, "submit_reason": None,
        "questions": [{
            "id": "q1", "prompt": "Ibukota?", "points": 10.0, "position": 1,
            "options": [{"id": "o1", "label": "Jakarta", "position": 1}],
            "selected_option_id": None, "is_correct": None, "correct_option_id": None,
        }],
    }
    video = {
        "id": "v1", "class_id": "c1", "subject_id": "sub1", "teacher_id": "u1",
        "school_id": "sc1", "title": "Video", "description": None, "status": "ready",
        "error_message": None, "original_filename": "a.mp4", "source_mime": "video/mp4",
        "size_bytes": 10, "duration_seconds": 1.0, "width": 10, "height": 10,
        "segment_seconds": 6, "segments_count": 1, "processing_ms": 5,
        "hls_url": "http://hls", "master_playlist_url": "http://hls/master.m3u8",
        "mp4_url": "http://mp4", "thumbnail_url": None, "embed_url": "http://embed",
        "watch_url": "http://watch", "embed_code": "<iframe></iframe>", "renditions": [],
        "created_at": "2027-01-02T00:00:00Z", "updated_at": "2027-01-02T00:00:00Z",
    }
    asset = {
        "id": "00000000-0000-0000-0000-000000000001", "code": "AST-1", "filename": "a.png",
        "media_kind": "image", "content_type": "image/png", "original_size_bytes": 10,
        "size_bytes": 8, "width": 1, "height": 1, "duration_seconds": None,
        "compressed": False, "content_url": "/api/v1/assets/AST-1/content",
        "created_at": "2027-01-02T00:00:00Z", "updated_at": "2027-01-02T00:00:00Z",
    }

    def handler(request: httpx.Request) -> httpx.Response:
        p = request.url.path
        m = request.method
        if p == "/api/v1/rooms" and m == "GET":
            return httpx.Response(200, json={"items": [room]})
        if p == "/api/v1/rooms/r1" and m == "GET":
            return httpx.Response(200, json=room)
        if p == "/api/v1/rooms/direct":
            return httpx.Response(201, json=room)
        if p == "/api/v1/rooms" and m == "POST":
            return httpx.Response(201, json=room)
        if p == "/api/v1/rooms/r1/members":
            return httpx.Response(200, json=room)
        if p == "/api/v1/rooms/r1/members/u2" and m == "DELETE":
            return httpx.Response(200, json={"ok": True})
        if p == "/api/v1/rooms/r1/messages" and m == "GET":
            return httpx.Response(200, json={"items": [message], "next_before": None})
        if p == "/api/v1/rooms/r1/messages" and m == "POST":
            return httpx.Response(201, json=message)
        if p == "/api/v1/rooms/r1/read":
            return httpx.Response(200, json={"ok": True})
        if p == "/api/v1/messages/m1" and m == "DELETE":
            return httpx.Response(200, json={"ok": True})
        if p == "/api/v1/search":
            return httpx.Response(200, json={"items": [{
                "id": "m1", "kind": "message", "room_id": "r1", "title": "Owner",
                "body": "Halo", "sender_id": "u1", "sender_name": "Owner",
                "created_at": "2027-01-02T00:00:00Z",
            }]})
        if p == "/api/v1/notifications" and m == "GET":
            return httpx.Response(200, json={"items": [notification]})
        if p == "/api/v1/notifications/unread-count":
            return httpx.Response(200, json={"unread_count": 2})
        if p == "/api/v1/notifications/n1/read":
            return httpx.Response(200, json={"ok": True})
        if p == "/api/v1/notifications/read-all":
            return httpx.Response(200, json={"ok": True})
        if p == "/api/v1/notifications" and m == "POST":
            return httpx.Response(201, json=notification)
        if p == "/api/v1/announcements" and m == "GET":
            return httpx.Response(200, json={"items": [announcement]})
        if p == "/api/v1/announcements" and m == "POST":
            return httpx.Response(201, json=announcement)
        if p == "/api/v1/finance/bill-types" and m == "GET":
            return httpx.Response(200, json=[bill_type])
        if p == "/api/v1/finance/bill-types" and m == "POST":
            return httpx.Response(201, json=bill_type)
        if p == "/api/v1/finance/bills":
            return httpx.Response(200, json=[bill])
        if p == "/api/v1/finance/payments":
            return httpx.Response(200, json=[payment])
        if p == "/api/v1/finance/summary":
            return httpx.Response(200, json={
                "total_billed": 150000, "total_paid": 0, "total_outstanding": 150000,
                "unpaid_count": 1, "partial_count": 0, "paid_count": 0,
            })
        if p == "/api/v1/finance/my-bills":
            return httpx.Response(200, json=[{
                "id": "b1", "title": "SPP Januari", "student_id": "st1",
                "student_name": "Siswa", "due": 150000, "due_date": "2027-01-10",
            }])
        if p == "/api/v1/finance/bills/bulk/preview":
            return httpx.Response(200, json={
                "total_students": 2, "to_create": 2, "skipped_existing": 0,
                "prorated_count": 0,
                "sample": [{"student_nis": "1", "student_name": "Siswa", "amount": 150000}],
            })
        if p == "/api/v1/finance/bills/bulk/generate":
            return httpx.Response(200, json={"created": 2, "skipped": 0, "total": 2, "duplicate": False})
        if p == "/api/v1/finance/bills/b1/payments":
            return httpx.Response(201, json=payment)
        if p == "/api/v1/finance/payments/pay1/verify":
            return httpx.Response(200, json={**payment, "status": "verified", "paid_at": "2027-01-02T01:00:00Z"})
        if p == "/api/v1/finance/bills/b1/void":
            return httpx.Response(200, json={"ok": True})
        if p == "/api/v1/finance/gateway/settings" and m == "GET":
            return httpx.Response(200, json=gateway_settings)
        if p == "/api/v1/finance/gateway/settings" and m == "PUT":
            return httpx.Response(200, json=gateway_settings)
        if p == "/api/v1/finance/gateway/test":
            return httpx.Response(200, json={"ok": True, "message": "terhubung"})
        if p == "/api/v1/finance/bills/b1/payment-link":
            return httpx.Response(200, json={
                "order_id": "EDU-1", "snap_token": "snap", "redirect_url": "http://pay",
                "gross_amount": 150000, "status": "pending",
            })
        if p == "/api/v1/cbt/config/defaults":
            return httpx.Response(200, json={
                "proctoring_enabled": True, "tab_switch_detection": True,
                "fullscreen_required": False, "block_copy_paste": True,
                "max_violations": 3, "debounce_seconds": 3, "arm_delay_ms": 1200,
                "heartbeat_seconds": 15, "grace_seconds": 20,
                "counted_events": ["tab_hidden", "copy"],
            })
        if p == "/api/v1/cbt/exams" and m == "GET":
            return httpx.Response(200, json=[exam])
        if p == "/api/v1/cbt/exams" and m == "POST":
            return httpx.Response(201, json=exam)
        if p == "/api/v1/cbt/exams/e1" and m == "GET":
            return httpx.Response(200, json={**exam, "questions": [question]})
        if p == "/api/v1/cbt/exams/e1" and m == "DELETE":
            return httpx.Response(200, json={"ok": True})
        if p == "/api/v1/cbt/exams/e1/questions":
            return httpx.Response(201, json=question)
        if p == "/api/v1/cbt/questions/q1" and m == "DELETE":
            return httpx.Response(200, json={"ok": True})
        if p == "/api/v1/cbt/exams/e1/publish" or p == "/api/v1/cbt/exams/e1/close":
            return httpx.Response(200, json={**exam, "status": "published"})
        if p == "/api/v1/cbt/exams/e1/attempts" and m == "GET":
            return httpx.Response(200, json=[{
                "attempt_id": "at1", "student_id": "st1", "student_name": "Siswa",
                "nis": "1", "status": "in_progress", "started_at": "2027-01-02T00:00:00Z",
                "expires_at": "2027-01-02T01:00:00Z", "submitted_at": None, "score": None,
                "max_score": 10.0, "violation_count": 0, "max_violations": 3,
                "last_seen_at": None, "event_count": 0, "counted_event_count": 0,
                "last_event_type": None, "last_event_at": None, "submit_reason": None,
            }])
        if p == "/api/v1/cbt/attempts/at1/events" and m == "GET":
            return httpx.Response(200, json=[{
                "id": "ev1", "event_type": "tab_hidden", "counted": True,
                "occurred_at": "2027-01-02T00:00:00Z", "client_ts": None,
            }])
        if p == "/api/v1/cbt/my-exams" or p == "/api/v1/cbt/my-exams/e1":
            payload = {
                "id": "e1", "title": "UTS", "description": None, "class_name": "VII-A",
                "subject_name": "Informatika", "start_at": "2027-01-02T00:00:00Z",
                "end_at": "2027-01-02T01:00:00Z", "duration_minutes": 60,
                "show_result": True, "proctoring_enabled": True, "tab_switch_detection": True,
                "fullscreen_required": False, "block_copy_paste": True, "max_violations": 3,
                "phase": "open", "can_start": True, "attempt_id": None,
                "attempt_status": None, "score": None, "max_score": None,
                "submitted_at": None, "violation_count": 0,
            }
            return httpx.Response(200, json=[payload] if p.endswith("my-exams") else payload)
        if p == "/api/v1/cbt/exams/e1/attempts" and m == "POST":
            return httpx.Response(201, json=attempt)
        if p == "/api/v1/cbt/attempts/at1" and m == "GET":
            return httpx.Response(200, json=attempt)
        if p == "/api/v1/cbt/attempts/at1/status":
            return httpx.Response(200, json=status_obj)
        if p == "/api/v1/cbt/attempts/at1/answers":
            return httpx.Response(200, json={**status_obj, "saved": True, "answered_count": 1})
        if p == "/api/v1/cbt/attempts/at1/submit":
            return httpx.Response(200, json={**status_obj, "status": "submitted", "auto_submitted": False})
        if p == "/api/v1/cbt/attempts/at1/events" and m == "POST":
            return httpx.Response(200, json={
                "attempt_id": "at1", "event_type": "tab_hidden", "counted": True,
                "violation_count": 1, "max_violations": 3, "remaining_warnings": 2,
                "auto_submitted": False, "status": "in_progress", "remaining_seconds": 90,
                "server_time": "2027-01-02T00:00:00Z", "message": "Pelanggaran tercatat.",
            })
        if p == "/uploads/avatar":
            return httpx.Response(200, json={"url": "http://media/avatars/x.png", "key": "avatars/x.png"})
        if p == "/api/v1/media/videos" and m == "GET":
            return httpx.Response(200, json=[video])
        if p == "/api/v1/media/videos/v1" and m == "GET":
            return httpx.Response(200, json=video)
        if p == "/api/v1/media/videos/v1" and m == "PUT":
            return httpx.Response(200, json=video)
        if p == "/api/v1/media/videos/v1" and m == "DELETE":
            return httpx.Response(200, json={"ok": True})
        if p == "/videos/v1/retry":
            return httpx.Response(202, json=video)
        if p == "/api/v1/assets/AST-1" and m == "GET":
            return httpx.Response(200, json=asset)
        if p == "/api/v1/assets/AST-1/compress":
            return httpx.Response(200, json={**asset, "compressed": True})
        return httpx.Response(404, json={"error": {"code": "NOT_FOUND", "message": f"no {m} {p}"}})

    client = _client(handler, {
        "communication": "http://comm.test", "messaging": "http://msg.test",
        "finance": "http://fin.test", "cbt": "http://cbt.test",
        "media": "http://media.test", "asset": "http://asset.test",
    })
    comm = CommunicationServiceGateway(client)
    assert (await comm.rooms(token="t"))[0]["id"] == "r1"
    assert (await comm.room(token="t", room_id="r1"))["title"] == "Grup"
    assert (await comm.create_direct_room(token="t", user_id="u2"))["id"] == "r1"
    assert (await comm.create_group_room(token="t", name="Grup", member_ids=["u2"]))["id"] == "r1"
    assert (await comm.add_room_members(token="t", room_id="r1", member_ids=["u2"]))["id"] == "r1"
    assert await comm.remove_room_member(token="t", room_id="r1", user_id="u2") is True
    assert (await comm.messages(token="t", room_id="r1"))[0]["body"] == "Halo"
    assert (await comm.send_message(token="t", room_id="r1", text="Halo"))["id"] == "m1"
    assert await comm.mark_room_read(token="t", room_id="r1") is True
    assert await comm.delete_message(token="t", message_id="m1") is True
    assert (await comm.search(token="t", q="Halo"))[0]["kind"] == "message"

    msg = MessagingServiceGateway(client)
    assert (await msg.notifications(token="t"))[0]["id"] == "n1"
    assert await msg.unread_count(token="t") == 2
    assert await msg.mark_notification_read(token="t", notification_id="n1") is True
    assert await msg.mark_all_notifications_read(token="t") is True
    assert (await msg.create_notification(token="t", user_id="u1", title="Info", body="Isi"))["id"] == "n1"
    assert (await msg.announcements(token="t"))[0]["id"] == "an1"
    assert (await msg.create_announcement(token="t", title="Pengumuman", body="Isi"))["id"] == "an1"

    fin = FinanceServiceGateway(client)
    assert (await fin.bill_types(token="t"))[0]["code"] == "SPP"
    assert (await fin.create_bill_type(token="t", school_id="sc1", code="SPP", name="SPP", default_amount=150000))["id"] == "bt1"
    assert (await fin.bills(token="t"))[0]["id"] == "b1"
    assert (await fin.payments(token="t"))[0]["id"] == "pay1"
    assert (await fin.summary(token="t"))["total_billed"] == 150000
    assert (await fin.my_bills(token="t"))[0]["id"] == "b1"
    assert (await fin.preview_bulk_bills(token="t", school_id="sc1", bill_type_id="bt1", title="SPP", due_date="2027-01-10"))["to_create"] == 2
    assert (await fin.generate_bulk_bills(token="t", school_id="sc1", bill_type_id="bt1", title="SPP", due_date="2027-01-10"))["created"] == 2
    assert (await fin.record_payment(token="t", student_bill_id="b1", amount=150000))["id"] == "pay1"
    assert (await fin.verify_payment(token="t", payment_id="pay1", approve=True))["status"] == "verified"
    assert await fin.void_bill(token="t", student_bill_id="b1", reason="salah") is True
    assert (await fin.gateway_settings(token="t"))["provider"] == "midtrans"
    assert (await fin.save_gateway_settings(token="t", environment="sandbox", client_key="client"))["provider"] == "midtrans"
    assert (await fin.test_gateway_connection(token="t"))["ok"] is True
    assert (await fin.create_payment_link(token="t", student_bill_id="b1"))["order_id"] == "EDU-1"

    cbt = CbtServiceGateway(client)
    assert (await cbt.exam_config_defaults(token="t"))["max_violations"] == 3
    assert (await cbt.exams(token="t"))[0]["id"] == "e1"
    assert (await cbt.create_exam(token="t", body={"class_id": "c1", "title": "UTS"}))["id"] == "e1"
    assert (await cbt.exam_detail(token="t", exam_id="e1"))["questions"][0]["id"] == "q1"
    assert await cbt.delete_exam(token="t", exam_id="e1") is True
    assert (await cbt.add_exam_question(token="t", exam_id="e1", prompt="Ibukota?", points=10, options=[{"label": "Jakarta", "is_correct": True}]))["id"] == "q1"
    assert await cbt.delete_exam_question(token="t", question_id="q1") is True
    assert (await cbt.publish_exam(token="t", exam_id="e1"))["status"] == "published"
    assert (await cbt.close_exam(token="t", exam_id="e1"))["id"] == "e1"
    assert (await cbt.exam_attempts(token="t", exam_id="e1"))[0]["attempt_id"] == "at1"
    assert (await cbt.exam_attempt_events(token="t", attempt_id="at1"))[0]["event_type"] == "tab_hidden"
    assert (await cbt.my_exams(token="t"))[0]["id"] == "e1"
    assert (await cbt.my_exam(token="t", exam_id="e1"))["id"] == "e1"
    assert (await cbt.start_exam_attempt(token="t", exam_id="e1"))["id"] == "at1"
    assert (await cbt.exam_attempt(token="t", attempt_id="at1"))["id"] == "at1"
    assert (await cbt.exam_attempt_status(token="t", attempt_id="at1"))["status"] == "in_progress"
    assert (await cbt.save_exam_answer(token="t", attempt_id="at1", question_id="q1", option_id="o1"))["saved"] is True
    assert (await cbt.submit_exam_attempt(token="t", attempt_id="at1"))["status"] == "submitted"
    assert (await cbt.record_exam_proctor_event(token="t", attempt_id="at1", event_type="tab_hidden"))["violation_count"] == 1

    media = MediaServiceGateway(client)
    assert (await media.upload_image(token="t", kind="avatar", data_url="data:image/png;base64,AA=="))["key"] == "avatars/x.png"
    assert (await media.videos(token="t"))[0]["id"] == "v1"
    assert (await media.video(token="t", video_id="v1"))["status"] == "ready"
    assert (await media.update_video(token="t", video_id="v1", title="Baru"))["id"] == "v1"
    assert await media.delete_video(token="t", video_id="v1") is True
    assert (await media.retry_video(token="t", video_id="v1"))["id"] == "v1"
    asset_gw = AssetServiceGateway(client)
    assert (await asset_gw.asset(token="t", code="AST-1"))["code"] == "AST-1"
    assert (await asset_gw.compress_asset(token="t", code="AST-1"))["compressed"] is True


@pytest.mark.asyncio
async def test_phase5_resolvers_delegate_when_domains_enabled(monkeypatch):
    from app.features.cbt.api import resolvers as cbr
    from app.features.communications.api import resolvers as comr
    from app.features.communications.api.types import ChatAttachmentInput, ChatMemberInput
    from app.features.finance.api import resolvers as finr
    from app.features.media_assets.api import resolvers as medr

    monkeypatch.setattr(comr, "domain_enabled", lambda name: name in {"messaging", "communication"})
    monkeypatch.setattr(finr, "domain_enabled", lambda name: name == "finance")
    monkeypatch.setattr(cbr, "domain_enabled", lambda name: name == "cbt")
    monkeypatch.setattr(medr, "domain_enabled", lambda name: name in {"media", "asset"})

    room = {
        "id": "r1", "type": "group", "name": "Grup", "title": "Grup",
        "members": [{"user_id": "u1", "name": "Owner", "role": "owner", "photo_url": None, "joined_at": "2027-01-02T00:00:00Z"}],
        "created_by": "u1", "created_at": "2027-01-02T00:00:00Z", "updated_at": "2027-01-02T00:00:00Z",
        "last_message": {"body": "Halo", "created_at": "2027-01-02T00:00:00Z"}, "unread_count": 1,
    }
    message = {
        "id": "m1", "room_id": "r1", "sender_user_id": "u1", "sender_name": "Owner",
        "sender_role": "owner", "sender_photo_url": None, "body": "Halo",
        "created_at": "2027-01-02T00:00:00Z", "mine": True,
        "attachments": [{"id": "a1", "url": "http://media/a.png", "name": "a.png", "mime": "image/png", "size": 5}],
    }
    notification = {"id": "n1", "title": "Info", "body": "Isi", "category": "system", "link": "/x", "is_read": False, "created_at": "2027-01-02T00:00:00Z"}
    announcement = {"id": "an1", "title": "Pengumuman", "body": "Isi", "audience": "all", "is_pinned": True, "published_at": "2027-01-02T00:00:00Z"}
    bill_type = {"id": "bt1", "school_id": "sc1", "code": "SPP", "name": "SPP", "default_amount": 150000, "frequency": "monthly", "is_active": True}
    bill = {"id": "b1", "school_id": "sc1", "student_id": "st1", "bill_type_id": "bt1", "title": "SPP", "amount": 150000, "discount_amount": 0, "credit_applied": 0, "paid_amount": 0, "due_date": "2027-01-10", "period_month": "2027-01", "status": "unpaid"}
    payment = {"id": "pay1", "student_bill_id": "b1", "student_id": "st1", "amount": 150000, "method": "transfer", "reference_no": "TRX", "status": "pending", "paid_at": "2027-01-02T00:00:00Z"}
    settings = {"provider": "midtrans", "environment": "sandbox", "merchant_id": None, "client_key": "client", "has_server_key": True, "server_key_masked": "••••", "is_active": True, "verified_at": None, "last_error": None, "webhook_path": "/webhooks/midtrans/demo"}
    question = {"id": "q1", "question_type": "multiple_choice", "prompt": "Ibukota?", "points": 10.0, "position": 1, "options": [{"id": "o1", "label": "Jakarta", "is_correct": True, "position": 1}]}
    exam = {"id": "e1", "school_id": "sc1", "class_id": "c1", "class_name": "VII-A", "subject_id": "sub1", "subject_name": "Informatika", "title": "UTS", "description": None, "start_at": "2027-01-02T00:00:00Z", "end_at": "2027-01-02T01:00:00Z", "duration_minutes": 60, "shuffle_questions": False, "shuffle_options": False, "show_result": True, "proctoring_enabled": True, "tab_switch_detection": True, "fullscreen_required": False, "block_copy_paste": True, "max_violations": 3, "status": "draft", "question_count": 1, "total_points": 10.0, "attempt_count": 0, "submitted_count": 0, "created_at": "2027-01-02T00:00:00Z", "questions": []}
    status_obj = {"attempt_id": "at1", "status": "in_progress", "remaining_seconds": 100, "expires_at": "2027-01-02T00:10:00Z", "server_time": "2027-01-02T00:00:00Z", "answered_count": 0, "question_count": 1, "violation_count": 0, "max_violations": 3, "auto_submitted": False, "submit_reason": None, "score": None, "max_score": 10.0}
    attempt = {"id": "at1", "exam_id": "e1", "exam_title": "UTS", "class_name": "VII-A", "subject_name": "Informatika", "status": "in_progress", "started_at": "2027-01-02T00:00:00Z", "expires_at": "2027-01-02T01:00:00Z", "submitted_at": None, "server_time": "2027-01-02T00:00:00Z", "score": None, "max_score": 10.0, "show_result": True, "proctoring_enabled": True, "tab_switch_detection": True, "fullscreen_required": False, "block_copy_paste": True, "max_violations": 3, "arm_delay_ms": 1200, "heartbeat_seconds": 15, "grace_seconds": 20, "violation_count": 0, "submit_reason": None, "questions": []}
    my_exam = {"id": "e1", "title": "UTS", "description": None, "class_name": "VII-A", "subject_name": "Informatika", "start_at": "2027-01-02T00:00:00Z", "end_at": "2027-01-02T01:00:00Z", "duration_minutes": 60, "show_result": True, "proctoring_enabled": True, "tab_switch_detection": True, "fullscreen_required": False, "block_copy_paste": True, "max_violations": 3, "phase": "open", "can_start": True, "attempt_id": None, "attempt_status": None, "score": None, "max_score": None, "submitted_at": None, "violation_count": 0}
    video = {"id": "v1", "class_id": "c1", "subject_id": "sub1", "teacher_id": "u1", "title": "Video", "description": None, "status": "ready", "size_bytes": 10, "segment_seconds": 6, "segments_count": 1, "embed_url": "http://embed", "watch_url": "http://watch", "embed_code": "<iframe></iframe>", "renditions": [], "created_at": "2027-01-02T00:00:00Z", "updated_at": "2027-01-02T00:00:00Z"}
    asset = {"id": "00000000-0000-0000-0000-000000000001", "code": "AST-1", "filename": "a.png", "media_kind": "image", "content_type": "image/png", "original_size_bytes": 10, "size_bytes": 8, "width": 1, "height": 1, "duration_seconds": None, "compressed": False, "content_url": "/api/v1/assets/AST-1/content", "created_at": "2027-01-02T00:00:00Z", "updated_at": "2027-01-02T00:00:00Z"}

    class FakeMessaging:
        async def notifications(self, **kwargs):
            return [notification]

        async def mark_notification_read(self, **kwargs):
            return True

        async def mark_all_notifications_read(self, **kwargs):
            return True

        async def create_announcement(self, **kwargs):
            return announcement

        async def announcements(self, **kwargs):
            return [announcement]

    class FakeCommunication:
        async def rooms(self, **kwargs):
            return [room]

        async def room(self, **kwargs):
            return room

        async def messages(self, **kwargs):
            return [message]

        async def search(self, **kwargs):
            return [{"id": "m1", "kind": "message", "room_id": "r1", "title": "Owner", "body": "Halo", "sender_id": "u1", "sender_name": "Owner", "created_at": "2027-01-02T00:00:00Z"}]

        async def create_direct_room(self, **kwargs):
            return room

        async def create_group_room(self, **kwargs):
            return room

        async def add_room_members(self, **kwargs):
            return room

        async def remove_room_member(self, **kwargs):
            return True

        async def send_message(self, **kwargs):
            return message

        async def delete_message(self, **kwargs):
            return True

        async def mark_room_read(self, **kwargs):
            return True

    class FakeFinance:
        async def bill_types(self, **kwargs):
            return [bill_type]

        async def bills(self, **kwargs):
            return [bill]

        async def payments(self, **kwargs):
            return [payment]

        async def summary(self, **kwargs):
            return {"total_billed": 150000, "total_paid": 0, "total_outstanding": 150000, "unpaid_count": 1, "partial_count": 0, "paid_count": 0}

        async def my_bills(self, **kwargs):
            return [{"id": "b1", "title": "SPP", "student_id": "st1", "student_name": "Siswa", "due": 150000, "due_date": "2027-01-10"}]

        async def create_bill_type(self, **kwargs):
            return bill_type

        async def preview_bulk_bills(self, **kwargs):
            return {"total_students": 2, "to_create": 2, "skipped_existing": 0, "prorated_count": 0, "sample": [{"student_nis": "1", "student_name": "Siswa", "amount": 150000}]}

        async def generate_bulk_bills(self, **kwargs):
            return {"created": 2, "skipped": 0, "total": 2, "duplicate": False}

        async def record_payment(self, **kwargs):
            return payment

        async def verify_payment(self, **kwargs):
            return {**payment, "status": "verified"}

        async def void_bill(self, **kwargs):
            return True

        async def gateway_settings(self, **kwargs):
            return settings

        async def save_gateway_settings(self, **kwargs):
            return settings

        async def test_gateway_connection(self, **kwargs):
            return {"ok": True, "message": "terhubung"}

        async def create_payment_link(self, **kwargs):
            return {"order_id": "EDU-1", "snap_token": "snap", "redirect_url": "http://pay", "gross_amount": 150000, "status": "pending"}

    class FakeCbt:
        async def exam_config_defaults(self, **kwargs):
            return {"proctoring_enabled": True, "tab_switch_detection": True, "fullscreen_required": False, "block_copy_paste": True, "max_violations": 3, "debounce_seconds": 3, "arm_delay_ms": 1200, "heartbeat_seconds": 15, "grace_seconds": 20, "counted_events": ["tab_hidden"]}

        async def exams(self, **kwargs):
            return [exam]

        async def exam_detail(self, **kwargs):
            return {**exam, "questions": [question]}

        async def exam_attempts(self, **kwargs):
            return [{"attempt_id": "at1", "student_id": "st1", "student_name": "Siswa", "nis": "1", "status": "in_progress", "started_at": "2027-01-02T00:00:00Z", "expires_at": "2027-01-02T01:00:00Z", "submitted_at": None, "score": None, "max_score": 10.0, "violation_count": 0, "max_violations": 3, "last_seen_at": None, "event_count": 0, "counted_event_count": 0, "last_event_type": None, "last_event_at": None, "submit_reason": None}]

        async def exam_attempt_events(self, **kwargs):
            return [{"id": "ev1", "event_type": "tab_hidden", "counted": True, "occurred_at": "2027-01-02T00:00:00Z", "client_ts": None}]

        async def my_exams(self, **kwargs):
            return [my_exam]

        async def my_exam(self, **kwargs):
            return my_exam

        async def exam_attempt(self, **kwargs):
            return attempt

        async def exam_attempt_status(self, **kwargs):
            return status_obj

        async def create_exam(self, **kwargs):
            return exam

        async def add_exam_question(self, **kwargs):
            return question

        async def delete_exam_question(self, **kwargs):
            return True

        async def publish_exam(self, **kwargs):
            return {**exam, "status": "published"}

        async def close_exam(self, **kwargs):
            return {**exam, "status": "closed"}

        async def delete_exam(self, **kwargs):
            return True

        async def start_exam_attempt(self, **kwargs):
            return attempt

        async def save_exam_answer(self, **kwargs):
            return {**status_obj, "saved": True}

        async def submit_exam_attempt(self, **kwargs):
            return {**status_obj, "status": "submitted"}

        async def record_exam_proctor_event(self, **kwargs):
            return {"attempt_id": "at1", "event_type": "tab_hidden", "counted": True, "violation_count": 1, "max_violations": 3, "remaining_warnings": 2, "auto_submitted": False, "status": "in_progress", "remaining_seconds": 90, "server_time": "2027-01-02T00:00:00Z", "message": "Pelanggaran tercatat."}

    class FakeMedia:
        async def videos(self, **kwargs):
            return [video]

        async def retry_video(self, **kwargs):
            return video

        async def delete_video(self, **kwargs):
            return True

    class FakeAsset:
        async def asset(self, **kwargs):
            return asset

        async def compress_asset(self, **kwargs):
            return {**asset, "compressed": True}

    monkeypatch.setattr(comr, "MessagingServiceGateway", FakeMessaging)
    monkeypatch.setattr(comr, "CommunicationServiceGateway", FakeCommunication)
    monkeypatch.setattr(finr, "FinanceServiceGateway", FakeFinance)
    monkeypatch.setattr(cbr, "CbtServiceGateway", FakeCbt)
    monkeypatch.setattr(medr, "MediaServiceGateway", FakeMedia)
    monkeypatch.setattr(medr, "AssetServiceGateway", FakeAsset)

    school_id = "00000000-0000-0000-0000-000000000010"
    class FakeAccess:
        user_id = "00000000-0000-0000-0000-000000000101"
        organization_id = "00000000-0000-0000-0000-000000000001"
        permissions = frozenset({
            "class.read", "assessment.write", "assessment.read", "bill.read",
            "bill.write", "bill.void", "payment.read",
        })
        accessible_schools = {uuid.UUID(school_id)}
        roles = ["owner"]
        has_org_role = True

    async def _auth():
        return FakeAccess()

    ctx = SimpleNamespace(
        request=SimpleNamespace(headers={}, client=None, cookies={}),
        db=None, _token=lambda: "tok", authenticate=_auth,
    )
    info = SimpleNamespace(context=ctx)

    # Messaging + chat
    assert (await comr.CommunicationsQuery().notifications(info))[0].id == "n1"
    assert (await comr.CommunicationsQuery().announcements(info))[0].id == "an1"
    assert await comr.CommunicationsMutation().mark_notification_read(info, "n1") is True
    assert await comr.CommunicationsMutation().mark_all_notifications_read(info) is True
    assert (await comr.CommunicationsMutation().create_announcement(info, "Pengumuman", "Isi")).id == "an1"
    assert (await comr.CommunicationsQuery().rooms(info))[0].title == "Grup"
    assert (await comr.CommunicationsQuery().room(info, "r1")).id == "r1"
    assert (await comr.CommunicationsQuery().messages(info, "r1"))[0].id == "m1"
    assert (await comr.CommunicationsQuery().search_messages(info, "Halo"))[0].kind == "message"
    assert (await comr.CommunicationsMutation().create_direct_room(info, "u2")).id == "r1"
    assert (await comr.CommunicationsMutation().create_group_room(info, "Grup", ["u2"], [ChatMemberInput(user_id="u2", name="Dua")])).id == "r1"
    assert (await comr.CommunicationsMutation().add_room_member(info, "r1", "u2")).id == "r1"
    assert await comr.CommunicationsMutation().remove_room_member(info, "r1", "u2") is True
    assert (await comr.CommunicationsMutation().send_message(info, "r1", "Halo", [ChatAttachmentInput(url="http://a", name="a", mime="image/png")])).id == "m1"
    assert await comr.CommunicationsMutation().delete_message(info, "m1") is True
    assert await comr.CommunicationsMutation().mark_room_read(info, "r1") is True

    # Finance
    assert (await finr.FinanceQuery().bill_types(info))[0].code == "SPP"
    assert (await finr.FinanceQuery().student_bills(info))[0].id == "b1"
    assert (await finr.FinanceQuery().bill_payments(info))[0].id == "pay1"
    assert (await finr.FinanceQuery().finance_summary(info)).total_billed == 150000
    assert (await finr.FinanceQuery().payment_gateway_settings(info)).provider == "midtrans"
    assert (await finr.FinanceQuery().my_bills(info))[0].id == "b1"
    assert (await finr.FinanceMutation().create_bill_type(info, school_id, "SPP", "SPP", 150000)).id == "bt1"
    assert (await finr.FinanceMutation().preview_bulk_bills(info, school_id, "bt1", "SPP", "2027-01-10")).to_create == 2
    assert (await finr.FinanceMutation().generate_bulk_bills(info, school_id, "bt1", "SPP", "2027-01-10")).created == 2
    assert (await finr.FinanceMutation().record_payment(info, "b1", 150000)).id == "pay1"
    assert (await finr.FinanceMutation().verify_payment(info, "pay1", True)).status == "verified"
    assert await finr.FinanceMutation().void_bill(info, "b1", "salah") is True
    assert (await finr.FinanceMutation().save_payment_gateway_settings(info, "sandbox", "client")).provider == "midtrans"
    assert (await finr.FinanceMutation().test_payment_gateway_connection(info)).ok is True
    assert (await finr.FinanceMutation().create_bill_payment_link(info, "b1")).order_id == "EDU-1"

    # CBT
    assert (await cbr.CbtQuery().exam_config_defaults(info)).max_violations == 3
    assert (await cbr.CbtQuery().exams(info))[0].id == "e1"
    assert (await cbr.CbtQuery().exam_detail(info, "e1")).questions[0].id == "q1"
    assert (await cbr.CbtQuery().exam_attempts(info, "e1"))[0].attempt_id == "at1"
    assert (await cbr.CbtQuery().exam_attempt_events(info, "at1"))[0].event_type == "tab_hidden"
    assert (await cbr.CbtQuery().my_exams(info))[0].id == "e1"
    assert (await cbr.CbtQuery().my_exam(info, "e1")).id == "e1"
    assert (await cbr.CbtQuery().exam_attempt(info, "at1")).id == "at1"
    assert (await cbr.CbtQuery().exam_attempt_status(info, "at1")).status == "in_progress"
    from app.features.cbt.api.resolvers import ExamOptionInput

    assert (await cbr.CbtMutation().create_exam(info, "c1", "UTS", "2027-01-02T00:00:00Z", "2027-01-02T01:00:00Z", 60)).id == "e1"
    assert (await cbr.CbtMutation().add_exam_question(info, "e1", "Ibukota?", 10, [ExamOptionInput(label="Jakarta", is_correct=True)])).id == "q1"
    assert await cbr.CbtMutation().delete_exam_question(info, "q1") is True
    assert (await cbr.CbtMutation().publish_exam(info, "e1")).status == "published"
    assert (await cbr.CbtMutation().close_exam(info, "e1")).status == "closed"
    assert await cbr.CbtMutation().delete_exam(info, "e1") is True
    assert (await cbr.CbtMutation().start_exam_attempt(info, "e1")).id == "at1"
    assert (await cbr.CbtMutation().save_exam_answer(info, "at1", "q1", "o1")).saved is True
    assert (await cbr.CbtMutation().submit_exam_attempt(info, "at1")).status == "submitted"
    assert (await cbr.CbtMutation().record_exam_proctor_event(info, "at1", "tab_hidden")).violation_count == 1

    # Media/assets
    assert (await medr.MediaAssetsQuery().videos(info))[0].id == "v1"
    assert (await medr.MediaAssetsQuery().asset(info, "AST-1")).code == "AST-1"
    assert (await medr.MediaAssetsMutation().retry_video_transcode(info, "v1")).id == "v1"
    assert await medr.MediaAssetsMutation().delete_video(info, "v1") is True
    assert (await medr.MediaAssetsMutation().compress_asset(info, "AST-1")).compressed is True


@pytest.mark.asyncio
async def test_shadow_compare_logs_only_field_paths_not_values(caplog):
    import logging

    from app.gateway.shadow import shadow_compare

    async def legacy():
        return {"user": {"email": "pii@example.com"}, "items": [1, 2]}

    async def gateway():
        return {"user": {"email": "other@example.com"}, "items": [1]}

    with caplog.at_level(logging.WARNING, logger="edulink.gateway.shadow"):
        result = await shadow_compare("profile", legacy, gateway)
    assert result.equal is False
    assert result.legacy_ok is True and result.gateway_ok is True
    assert "user.email" in result.mismatches
    assert "items" in result.mismatches
    text = "\n".join(rec.getMessage() for rec in caplog.records)
    assert "pii@example.com" not in text and "other@example.com" not in text

    async def same():
        return {"ok": True, "items": [1]}

    ok = await shadow_compare("same", same, same)
    assert ok.equal is True and ok.mismatches == ()

    async def boom():
        raise RuntimeError("secret value leak")

    failed = await shadow_compare("errors", boom, same)
    assert failed.equal is False and failed.legacy_ok is False
    assert failed.mismatches == ("legacy_error",)
    assert "secret value leak" not in "\n".join(rec.getMessage() for rec in caplog.records)


@pytest.mark.asyncio
async def test_activation_completion_bridge_notifies_platform(monkeypatch):
    from app.features.people.api import resolvers as people_r

    captured: dict = {}

    class FakeResponse:
        status_code = 200

    class FakeAsyncClient:
        def __init__(self, timeout=None):
            captured["timeout"] = timeout

        async def __aenter__(self):
            return self

        async def __aexit__(self, *args):
            return False

        async def post(self, url, json=None, headers=None):
            captured["url"] = url
            captured["json"] = json
            captured["headers"] = headers
            return FakeResponse()

    monkeypatch.setattr(people_r.httpx, "AsyncClient", FakeAsyncClient)
    monkeypatch.setenv("PLATFORM_INTERNAL_SECRET", "test-internal-secret")
    monkeypatch.setattr(
        "app.core.config.settings",
        lambda: SimpleNamespace(
            platform_internal_secret="",
            platform_service_url="http://platform.test:8104",
        ),
    )

    await people_r._notify_platform_activation_completed(
        "EDU-ABCD-EFGH", email="wali@example.com", full_name="Wali Satu",
    )
    assert captured["url"] == "http://platform.test:8104/api/v1/activation-codes/signal-completed"
    assert captured["json"] == {
        "code": "EDU-ABCD-EFGH", "email": "wali@example.com", "full_name": "Wali Satu",
    }
    assert captured["headers"] == {"X-Internal-Secret": "test-internal-secret"}

    # Without a configured secret the bridge is a no-op (activation unaffected).
    captured.clear()
    monkeypatch.delenv("PLATFORM_INTERNAL_SECRET", raising=False)
    await people_r._notify_platform_activation_completed("EDU-ABCD-EFGH", email="wali@example.com")
    assert captured == {}
