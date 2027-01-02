"""Service adapters used by GraphQL resolvers during domain strangler rollout.

Adapters translate between the stable GraphQL resolver inputs and the internal
REST contracts of apps/auth and apps/access. They do not own storage; the
owning service remains the source of truth.
"""
from __future__ import annotations

from typing import Any, Mapping

from app.gateway.client import GatewayClient


class AuthServiceGateway:
    """Internal REST adapter for apps/auth."""

    def __init__(self, client: GatewayClient | None = None) -> None:
        self.client = client or GatewayClient()

    async def login(
        self,
        *,
        tenant: str | None,
        identifier: str,
        password: str,
        role: str | None = None,
        device: str | None = None,
        request_headers: Mapping[str, str] | None = None,
    ) -> dict[str, Any]:
        body: dict[str, Any] = {
            "tenant": (tenant or "").strip().lower(),
            "identifier": identifier,
            "password": password,
        }
        if role:
            body["role"] = role
        if device:
            body["device"] = device
        out = await self.client.post_json(
            "auth", "/api/v1/auth/login", json_body=body, request_headers=request_headers
        )
        return dict(out or {})

    async def refresh(
        self,
        *,
        refresh_token: str,
        request_headers: Mapping[str, str] | None = None,
    ) -> dict[str, Any]:
        out = await self.client.post_json(
            "auth",
            "/api/v1/auth/refresh",
            json_body={"refresh_token": refresh_token},
            request_headers=request_headers,
        )
        return dict(out or {})

    async def logout(
        self,
        *,
        refresh_token: str,
        access_token: str | None = None,
        request_headers: Mapping[str, str] | None = None,
    ) -> dict[str, Any]:
        body: dict[str, Any] = {"refresh_token": refresh_token}
        if access_token:
            body["access_token"] = access_token
        out = await self.client.post_json(
            "auth", "/api/v1/auth/logout", json_body=body, request_headers=request_headers
        )
        return dict(out or {})

    async def me(
        self,
        *,
        token: str,
        request_headers: Mapping[str, str] | None = None,
    ) -> dict[str, Any]:
        out = await self.client.get_json(
            "auth", "/api/v1/auth/me", token=token, request_headers=request_headers
        )
        return dict(out or {})

    async def sessions(
        self,
        *,
        token: str,
        request_headers: Mapping[str, str] | None = None,
    ) -> list[dict[str, Any]]:
        out = await self.client.get_json(
            "auth", "/api/v1/auth/sessions", token=token, request_headers=request_headers
        )
        items = out.get("items") if isinstance(out, dict) else out
        return [dict(i) for i in (items or [])]

    async def change_password(
        self,
        *,
        token: str,
        old_password: str,
        new_password: str,
        request_headers: Mapping[str, str] | None = None,
    ) -> bool:
        await self.client.post_json(
            "auth",
            "/api/v1/auth/change-password",
            token=token,
            json_body={"old_password": old_password, "new_password": new_password},
            request_headers=request_headers,
        )
        return True

    async def revoke_session(
        self,
        *,
        token: str,
        session_id: str,
        request_headers: Mapping[str, str] | None = None,
    ) -> bool:
        out = await self.client.post_json(
            "auth",
            f"/api/v1/auth/sessions/{session_id}/revoke",
            token=token,
            json_body={},
            request_headers=request_headers,
        )
        return bool((out or {}).get("revoked", True)) if isinstance(out, dict) else True

    async def revoke_all_sessions(
        self,
        *,
        token: str,
        request_headers: Mapping[str, str] | None = None,
    ) -> bool:
        await self.client.post_json(
            "auth",
            "/api/v1/auth/sessions/revoke-all",
            token=token,
            json_body={},
            request_headers=request_headers,
        )
        return True

    # ── Users ────────────────────────────────────────────────────────────────
    async def users(
        self,
        *,
        token: str,
        search: str | None = None,
        limit: int = 50,
        offset: int = 0,
        request_headers: Mapping[str, str] | None = None,
    ) -> list[dict[str, Any]]:
        params: dict[str, Any] = {"limit": limit, "offset": offset}
        if search:
            params["search"] = search
        out = await self.client.get_json(
            "auth",
            "/api/v1/auth/users",
            token=token,
            params=params,
            request_headers=request_headers,
        )
        items = out.get("items") if isinstance(out, dict) else out
        return [dict(u) for u in (items or [])]

    async def update_user(
        self,
        *,
        token: str,
        user_id: str,
        full_name: str | None = None,
        phone: str | None = None,
        email: str | None = None,
        request_headers: Mapping[str, str] | None = None,
    ) -> bool:
        body: dict[str, Any] = {}
        if full_name is not None:
            body["full_name"] = full_name
        if phone is not None:
            body["phone"] = phone
        if email is not None:
            body["email"] = email
        await self.client.request(
            "auth",
            "PATCH",
            f"/api/v1/auth/users/{user_id}",
            token=token,
            json_body=body,
            request_headers=request_headers,
        )
        return True

    async def deactivate_user(
        self,
        *,
        token: str,
        user_id: str,
        request_headers: Mapping[str, str] | None = None,
    ) -> bool:
        await self.client.post_json(
            "auth",
            f"/api/v1/auth/users/{user_id}/deactivate",
            token=token,
            json_body={},
            request_headers=request_headers,
        )
        return True

    async def reactivate_user(
        self,
        *,
        token: str,
        user_id: str,
        request_headers: Mapping[str, str] | None = None,
    ) -> bool:
        await self.client.post_json(
            "auth",
            f"/api/v1/auth/users/{user_id}/reactivate",
            token=token,
            json_body={},
            request_headers=request_headers,
        )
        return True

    async def request_password_reset(
        self,
        *,
        token: str,
        user_id: str,
        request_headers: Mapping[str, str] | None = None,
    ) -> str:
        out = await self.client.post_json(
            "auth",
            f"/api/v1/auth/users/{user_id}/request-password-reset",
            token=token,
            json_body={},
            request_headers=request_headers,
        )
        return str((out or {}).get("token") or "") if isinstance(out, dict) else ""

    async def reset_password(
        self,
        *,
        token_value: str,
        password: str,
        request_headers: Mapping[str, str] | None = None,
    ) -> bool:
        await self.client.post_json(
            "auth",
            "/api/v1/auth/reset-password",
            json_body={"token": token_value, "password": password},
            request_headers=request_headers,
        )
        return True

    async def import_users(
        self,
        *,
        token: str,
        users: list[dict[str, Any]],
        request_headers: Mapping[str, str] | None = None,
    ) -> dict[str, Any]:
        out = await self.client.post_json(
            "auth",
            "/api/v1/auth/users/import",
            token=token,
            json_body={"users": users},
            request_headers=request_headers,
        )
        return dict(out or {})

    # ── Invitations ──────────────────────────────────────────────────────────
    async def invitations(
        self,
        *,
        token: str,
        status: str | None = None,
        request_headers: Mapping[str, str] | None = None,
    ) -> list[dict[str, Any]]:
        params = {"status": status} if status else None
        out = await self.client.get_json(
            "auth",
            "/api/v1/auth/invitations",
            token=token,
            params=params,
            request_headers=request_headers,
        )
        items = out.get("items") if isinstance(out, dict) else out
        return [dict(i) for i in (items or [])]

    async def create_invitation(
        self,
        *,
        token: str,
        full_name: str,
        email: str,
        phone: str | None = None,
        role: str = "teacher",
        school_id: str | None = None,
        request_headers: Mapping[str, str] | None = None,
    ) -> dict[str, Any]:
        body: dict[str, Any] = {
            "full_name": full_name,
            "email": email,
            "role": role,
        }
        if phone:
            body["phone"] = phone
        if school_id:
            body["school_id"] = school_id
        out = await self.client.post_json(
            "auth",
            "/api/v1/auth/invitations",
            token=token,
            json_body=body,
            request_headers=request_headers,
        )
        return dict(out or {})

    async def resend_invitation(
        self,
        *,
        token: str,
        invitation_id: str,
        request_headers: Mapping[str, str] | None = None,
    ) -> bool:
        await self.client.post_json(
            "auth",
            f"/api/v1/auth/invitations/{invitation_id}/resend",
            token=token,
            json_body={},
            request_headers=request_headers,
        )
        return True

    async def cancel_invitation(
        self,
        *,
        token: str,
        invitation_id: str,
        request_headers: Mapping[str, str] | None = None,
    ) -> bool:
        await self.client.post_json(
            "auth",
            f"/api/v1/auth/invitations/{invitation_id}/cancel",
            token=token,
            json_body={},
            request_headers=request_headers,
        )
        return True

    async def accept_invitation(
        self,
        *,
        invitation_token: str,
        password: str,
        full_name: str | None = None,
        phone: str | None = None,
        email: str | None = None,
        request_headers: Mapping[str, str] | None = None,
    ) -> dict[str, Any]:
        body: dict[str, Any] = {"token": invitation_token, "password": password}
        if full_name is not None:
            body["full_name"] = full_name
        if phone is not None:
            body["phone"] = phone
        if email is not None:
            body["email"] = email
        out = await self.client.post_json(
            "auth",
            "/api/v1/auth/invitations/accept",
            json_body=body,
            request_headers=request_headers,
        )
        return dict(out or {})

    # ── Activation codes (auth service contract) ─────────────────────────────
    async def issue_activation_code(
        self,
        *,
        token: str,
        role: str,
        school_id: str,
        target_id: str | None = None,
        target_nis: str | None = None,
        full_name: str | None = None,
        email: str | None = None,
        expires_in_days: int | None = None,
        request_headers: Mapping[str, str] | None = None,
    ) -> dict[str, Any]:
        body: dict[str, Any] = {"role": role, "school_id": school_id}
        if target_id:
            body["target_id"] = target_id
        if target_nis:
            body["target_nis"] = target_nis
        if full_name:
            body["full_name"] = full_name
        if email:
            body["email"] = email
        if expires_in_days:
            body["expires_in_days"] = expires_in_days
        out = await self.client.post_json(
            "auth",
            "/api/v1/auth/activation/issue",
            token=token,
            json_body=body,
            request_headers=request_headers,
        )
        return dict(out or {})

    async def accept_activation(
        self,
        *,
        code: str,
        password: str,
        email: str | None = None,
        full_name: str | None = None,
        tenant: str | None = None,
        request_headers: Mapping[str, str] | None = None,
    ) -> dict[str, Any]:
        body: dict[str, Any] = {"code": code, "password": password}
        if email:
            body["email"] = email
        if full_name:
            body["full_name"] = full_name
        if tenant:
            body["tenant"] = tenant
        out = await self.client.post_json(
            "auth",
            "/api/v1/auth/activation/accept",
            json_body=body,
            request_headers=request_headers,
        )
        return dict(out or {})


class AccessServiceGateway:
    """Internal REST adapter for apps/access."""

    def __init__(self, client: GatewayClient | None = None) -> None:
        self.client = client or GatewayClient()

    async def roles(
        self,
        *,
        token: str,
        default: bool = False,
        request_headers: Mapping[str, str] | None = None,
    ) -> list[dict[str, Any]]:
        path = "/api/v1/access/roles/default" if default else "/api/v1/access/roles"
        out = await self.client.get_json(
            "access", path, token=token, request_headers=request_headers
        )
        return [dict(r) for r in (out or [])]

    async def assign_role(
        self,
        *,
        token: str,
        user_id: str,
        role: str,
        request_headers: Mapping[str, str] | None = None,
    ) -> bool:
        out = await self.client.post_json(
            "access",
            "/api/v1/access/roles/assign",
            token=token,
            json_body={"user_id": user_id, "role": role},
            request_headers=request_headers,
        )
        return bool((out or {}).get("success", True)) if isinstance(out, dict) else True

    async def revoke_role(
        self,
        *,
        token: str,
        user_id: str,
        role: str,
        request_headers: Mapping[str, str] | None = None,
    ) -> bool:
        out = await self.client.post_json(
            "access",
            "/api/v1/access/roles/revoke",
            token=token,
            json_body={"user_id": user_id, "role": role},
            request_headers=request_headers,
        )
        return bool((out or {}).get("success", True)) if isinstance(out, dict) else True

    async def check_permission(
        self,
        *,
        token: str,
        user_id: str,
        action: str,
        request_headers: Mapping[str, str] | None = None,
    ) -> dict[str, Any]:
        out = await self.client.get_json(
            "access",
            "/api/v1/access/permissions/check",
            token=token,
            params={"user_id": user_id, "action": action},
            request_headers=request_headers,
        )
        return dict(out or {})

    async def users_by_role(
        self,
        *,
        token: str,
        role: str,
        request_headers: Mapping[str, str] | None = None,
    ) -> list[dict[str, Any]]:
        out = await self.client.get_json(
            "access",
            f"/api/v1/access/users/by-role/{role}",
            token=token,
            request_headers=request_headers,
        )
        return [dict(u) for u in (out or [])]


def _items(out: Any) -> list[dict[str, Any]]:
    items = out.get("items") if isinstance(out, dict) else out
    return [dict(r) for r in (items or [])]


def _envelope(out: Any, key: str) -> dict[str, Any]:
    if isinstance(out, dict) and isinstance(out.get(key), dict):
        return dict(out[key])
    return dict(out or {}) if isinstance(out, dict) else {}


class PlatformServiceGateway:
    """Internal REST adapter for apps/platform (people, settings, operations)."""

    def __init__(self, client: GatewayClient | None = None) -> None:
        self.client = client or GatewayClient()

    async def users(
        self,
        *,
        token: str,
        page: int = 1,
        page_size: int = 100,
        search: str | None = None,
        request_headers: Mapping[str, str] | None = None,
    ) -> list[dict[str, Any]]:
        params: dict[str, Any] = {"page": page, "page_size": page_size}
        if search:
            params["search"] = search
        out = await self.client.get_json(
            "platform", "/api/v1/users", token=token, params=params,
            request_headers=request_headers,
        )
        return _items(out)

    async def _user_map(
        self, *, token: str, request_headers: Mapping[str, str] | None = None
    ) -> dict[str, dict[str, Any]]:
        out = await self.users(token=token, page=1, page_size=100, request_headers=request_headers)
        return {str(u.get("id")): u for u in out if u.get("id")}

    async def schools(
        self,
        *,
        token: str,
        request_headers: Mapping[str, str] | None = None,
    ) -> list[dict[str, Any]]:
        out = await self.client.get_json(
            "platform", "/api/v1/schools", token=token, request_headers=request_headers
        )
        return _items(out)

    async def create_school(
        self,
        *,
        token: str,
        name: str,
        code: str,
        request_headers: Mapping[str, str] | None = None,
    ) -> dict[str, Any]:
        out = await self.client.post_json(
            "platform",
            "/api/v1/schools",
            token=token,
            json_body={"name": name, "code": code},
            request_headers=request_headers,
        )
        if isinstance(out, dict) and isinstance(out.get("item"), dict):
            return dict(out["item"])
        return dict(out or {})

    # ── People ───────────────────────────────────────────────────────────────
    async def students(
        self,
        *,
        token: str,
        search: str | None = None,
        limit: int = 50,
        request_headers: Mapping[str, str] | None = None,
    ) -> list[dict[str, Any]]:
        params: dict[str, Any] = {"page": 1, "page_size": min(max(limit, 1), 100)}
        if search:
            params["search"] = search
        out = await self.client.get_json(
            "platform", "/api/v1/students", token=token, params=params,
            request_headers=request_headers,
        )
        users = await self._user_map(token=token, request_headers=request_headers)
        rows = _items(out)
        for row in rows:
            user = users.get(str(row.get("user_id") or ""), {})
            row["full_name"] = str(user.get("full_name") or row.get("preferred_name") or "")
        return rows

    async def parents(
        self,
        *,
        token: str,
        request_headers: Mapping[str, str] | None = None,
    ) -> list[dict[str, Any]]:
        out = await self.client.get_json(
            "platform", "/api/v1/parents", token=token, params={"page": 1, "page_size": 100},
            request_headers=request_headers,
        )
        users = await self._user_map(token=token, request_headers=request_headers)
        rows = _items(out)
        for row in rows:
            user = users.get(str(row.get("user_id") or ""), {})
            row["full_name"] = str(user.get("full_name") or "")
            row["email"] = user.get("email") or ""
        return rows

    async def teachers(
        self,
        *,
        token: str,
        request_headers: Mapping[str, str] | None = None,
    ) -> list[dict[str, Any]]:
        out = await self.client.get_json(
            "platform", "/api/v1/teachers", token=token, params={"page": 1, "page_size": 100},
            request_headers=request_headers,
        )
        users = await self._user_map(token=token, request_headers=request_headers)
        rows = _items(out)
        for row in rows:
            user = users.get(str(row.get("user_id") or ""), {})
            row["full_name"] = str(user.get("full_name") or "")
            row["email"] = str(user.get("email") or "")
        return rows

    async def guardian_links(
        self,
        *,
        token: str,
        student_id: str,
        request_headers: Mapping[str, str] | None = None,
    ) -> list[dict[str, Any]]:
        out = await self.client.get_json(
            "platform",
            f"/api/v1/students/{student_id}/guardians",
            token=token,
            request_headers=request_headers,
        )
        rows = _items(out)
        parents = await self.parents(token=token, request_headers=request_headers)
        by_id = {str(p.get("id")): p for p in parents}
        for row in rows:
            parent = by_id.get(str(row.get("guardian_id") or ""), {})
            row["full_name"] = str(parent.get("full_name") or "")
            row["phone"] = parent.get("phone")
            row["relationship"] = parent.get("relationship")
        return rows

    async def my_children(
        self,
        *,
        token: str,
        request_headers: Mapping[str, str] | None = None,
    ) -> list[dict[str, Any]]:
        out = await self.client.get_json(
            "platform", "/api/v1/my-children", token=token, request_headers=request_headers
        )
        return _items(out)

    async def link_guardian(
        self,
        *,
        token: str,
        student_id: str,
        guardian_id: str,
        is_primary: bool = False,
        request_headers: Mapping[str, str] | None = None,
    ) -> dict[str, Any]:
        out = await self.client.post_json(
            "platform",
            f"/api/v1/students/{student_id}/guardians",
            token=token,
            json_body={"guardian_id": guardian_id, "is_primary": is_primary},
            request_headers=request_headers,
        )
        return dict(out or {})

    async def unlink_guardian(
        self,
        *,
        token: str,
        student_id: str,
        guardian_id: str,
        request_headers: Mapping[str, str] | None = None,
    ) -> bool:
        await self.client.delete_json(
            "platform",
            f"/api/v1/students/{student_id}/guardians/{guardian_id}",
            token=token,
            request_headers=request_headers,
        )
        return True

    # ── Operations ───────────────────────────────────────────────────────────
    async def ppdb_applications(
        self,
        *,
        token: str,
        status: str | None = None,
        request_headers: Mapping[str, str] | None = None,
    ) -> list[dict[str, Any]]:
        params = {"status": status} if status else None
        out = await self.client.get_json(
            "platform", "/api/v1/ppdb/applications", token=token, params=params,
            request_headers=request_headers,
        )
        return _items(out)

    async def update_ppdb_status(
        self,
        *,
        token: str,
        application_id: str,
        status: str,
        request_headers: Mapping[str, str] | None = None,
    ) -> dict[str, Any]:
        out = await self.client.request(
            "platform", "PATCH", f"/api/v1/ppdb/applications/{application_id}/status",
            token=token, json_body={"status": status}, request_headers=request_headers,
        )
        return dict(out or {})

    async def staff_attendances(
        self,
        *,
        token: str,
        attendance_date: str | None = None,
        request_headers: Mapping[str, str] | None = None,
    ) -> list[dict[str, Any]]:
        params = {"date": attendance_date} if attendance_date else None
        out = await self.client.get_json(
            "platform", "/api/v1/staff-attendances", token=token, params=params,
            request_headers=request_headers,
        )
        return _items(out)

    async def record_staff_attendance(
        self,
        *,
        token: str,
        user_id: str,
        attendance_date: str,
        status: str = "present",
        is_checkout: bool = False,
        notes: str | None = None,
        request_headers: Mapping[str, str] | None = None,
    ) -> dict[str, Any]:
        out = await self.client.post_json(
            "platform",
            "/api/v1/staff-attendances",
            token=token,
            json_body={
                "user_id": user_id,
                "attendance_date": attendance_date,
                "is_checkout": is_checkout,
                "status": status,
                "notes": notes or "",
            },
            request_headers=request_headers,
        )
        return dict(out or {})

    async def teacher_leaves(
        self,
        *,
        token: str,
        status: str | None = None,
        request_headers: Mapping[str, str] | None = None,
    ) -> list[dict[str, Any]]:
        params = {"status": status} if status else None
        out = await self.client.get_json(
            "platform", "/api/v1/teacher-leaves", token=token, params=params,
            request_headers=request_headers,
        )
        return _items(out)

    async def create_teacher_leave(
        self,
        *,
        token: str,
        user_id: str,
        start_date: str,
        end_date: str,
        leave_type: str,
        reason: str | None = None,
        substitute_teacher_id: str | None = None,
        request_headers: Mapping[str, str] | None = None,
    ) -> dict[str, Any]:
        body: dict[str, Any] = {
            "user_id": user_id,
            "start_date": start_date,
            "end_date": end_date,
            "leave_type": leave_type,
            "reason": reason or "",
        }
        if substitute_teacher_id:
            body["substitute_teacher_id"] = substitute_teacher_id
        out = await self.client.post_json(
            "platform", "/api/v1/teacher-leaves", token=token, json_body=body,
            request_headers=request_headers,
        )
        return dict(out or {})

    async def update_teacher_leave_status(
        self,
        *,
        token: str,
        leave_id: str,
        status: str,
        request_headers: Mapping[str, str] | None = None,
    ) -> dict[str, Any]:
        out = await self.client.request(
            "platform", "PATCH", f"/api/v1/teacher-leaves/{leave_id}/status",
            token=token, json_body={"status": status}, request_headers=request_headers,
        )
        return dict(out or {})

    async def extracurriculars(
        self,
        *,
        token: str,
        request_headers: Mapping[str, str] | None = None,
    ) -> list[dict[str, Any]]:
        out = await self.client.get_json(
            "platform", "/api/v1/extracurriculars", token=token, request_headers=request_headers
        )
        return _items(out)

    async def create_extracurricular(
        self,
        *,
        token: str,
        name: str,
        coach_user_id: str | None = None,
        schedule: str | None = None,
        description: str | None = None,
        request_headers: Mapping[str, str] | None = None,
    ) -> dict[str, Any]:
        out = await self.client.post_json(
            "platform",
            "/api/v1/extracurriculars",
            token=token,
            json_body={
                "name": name,
                "coach_user_id": coach_user_id or "",
                "schedule": schedule or "",
                "description": description or "",
            },
            request_headers=request_headers,
        )
        return dict(out or {})

    async def staff_tasks(
        self,
        *,
        token: str,
        status: str | None = None,
        request_headers: Mapping[str, str] | None = None,
    ) -> list[dict[str, Any]]:
        params = {"status": status} if status else None
        out = await self.client.get_json(
            "platform", "/api/v1/staff-tasks", token=token, params=params,
            request_headers=request_headers,
        )
        return _items(out)

    async def my_tasks(
        self,
        *,
        token: str,
        request_headers: Mapping[str, str] | None = None,
    ) -> list[dict[str, Any]]:
        out = await self.client.get_json(
            "platform", "/api/v1/my-tasks", token=token, request_headers=request_headers
        )
        return _items(out)

    async def create_staff_task(
        self,
        *,
        token: str,
        title: str,
        task_type: str,
        assignee_user_id: str,
        description: str | None = None,
        due_date: str | None = None,
        request_headers: Mapping[str, str] | None = None,
    ) -> dict[str, Any]:
        out = await self.client.post_json(
            "platform",
            "/api/v1/staff-tasks",
            token=token,
            json_body={
                "title": title,
                "description": description or "",
                "task_type": task_type,
                "assignee_user_id": assignee_user_id,
                "due_date": due_date or "",
            },
            request_headers=request_headers,
        )
        return dict(out or {})

    async def update_staff_task_status(
        self,
        *,
        token: str,
        task_id: str,
        status: str,
        request_headers: Mapping[str, str] | None = None,
    ) -> dict[str, Any]:
        out = await self.client.request(
            "platform", "PATCH", f"/api/v1/staff-tasks/{task_id}/status",
            token=token, json_body={"status": status}, request_headers=request_headers,
        )
        return dict(out or {})

    async def delete_staff_task(
        self,
        *,
        token: str,
        task_id: str,
        request_headers: Mapping[str, str] | None = None,
    ) -> bool:
        await self.client.delete_json(
            "platform", f"/api/v1/staff-tasks/{task_id}", token=token,
            request_headers=request_headers,
        )
        return True

    # ── School settings ──────────────────────────────────────────────────────
    async def config_settings(
        self,
        *,
        token: str,
        school_id: str | None = None,
        request_headers: Mapping[str, str] | None = None,
    ) -> list[dict[str, Any]]:
        params = {"school_id": school_id} if school_id else None
        out = await self.client.get_json(
            "platform", "/api/v1/school-settings/config", token=token, params=params,
            request_headers=request_headers,
        )
        return _items(out)

    async def set_config_setting(
        self,
        *,
        token: str,
        key: str,
        value: Any,
        scope: str = "organization",
        school_id: str | None = None,
        request_headers: Mapping[str, str] | None = None,
    ) -> dict[str, Any]:
        body: dict[str, Any] = {"value": value, "scope": scope}
        if school_id:
            body["school_id"] = school_id
        out = await self.client.put_json(
            "platform", f"/api/v1/school-settings/config/{key}", token=token,
            json_body=body, request_headers=request_headers,
        )
        return _envelope(out, "item")

    async def geofence(
        self,
        *,
        token: str,
        school_id: str,
        request_headers: Mapping[str, str] | None = None,
    ) -> dict[str, Any]:
        out = await self.client.get_json(
            "platform", f"/api/v1/school-settings/geofence/{school_id}",
            token=token, request_headers=request_headers,
        )
        return dict(out or {})

    async def set_school_geofence(
        self,
        *,
        token: str,
        school_id: str,
        latitude: float | None = None,
        longitude: float | None = None,
        radius_m: int | None = None,
        request_headers: Mapping[str, str] | None = None,
    ) -> dict[str, Any]:
        out = await self.client.put_json(
            "platform", f"/api/v1/school-settings/geofence/{school_id}", token=token,
            json_body={"latitude": latitude, "longitude": longitude, "radius_m": radius_m},
            request_headers=request_headers,
        )
        return dict(out or {})

    async def set_class_geofence(
        self,
        *,
        token: str,
        class_id: str,
        room_name: str | None = None,
        latitude: float | None = None,
        longitude: float | None = None,
        radius_m: int | None = None,
        request_headers: Mapping[str, str] | None = None,
    ) -> dict[str, Any]:
        out = await self.client.put_json(
            "platform", f"/api/v1/school-settings/classes/{class_id}/geofence", token=token,
            json_body={
                "room_name": room_name,
                "latitude": latitude,
                "longitude": longitude,
                "radius_m": radius_m,
            },
            request_headers=request_headers,
        )
        return dict(out or {})

    async def voice_consent(
        self,
        *,
        token: str,
        school_id: str,
        request_headers: Mapping[str, str] | None = None,
    ) -> dict[str, Any]:
        out = await self.client.get_json(
            "platform", f"/api/v1/school-settings/voice-consent/{school_id}",
            token=token, request_headers=request_headers,
        )
        return dict(out or {})

    async def record_school_consent(
        self,
        *,
        token: str,
        school_id: str,
        policy_version: str = "v1",
        request_headers: Mapping[str, str] | None = None,
    ) -> dict[str, Any]:
        out = await self.client.post_json(
            "platform",
            f"/api/v1/school-settings/voice-consent/{school_id}",
            token=token,
            json_body={"policy_version": policy_version},
            request_headers=request_headers,
        )
        return dict(out or {})

    async def consent_overview(
        self,
        *,
        token: str,
        school_id: str | None = None,
        request_headers: Mapping[str, str] | None = None,
    ) -> dict[str, Any]:
        params = {"school_id": school_id} if school_id else None
        out = await self.client.get_json(
            "platform", "/api/v1/school-settings/consent-overview", token=token,
            params=params, request_headers=request_headers,
        )
        return dict(out or {})

    async def record_consent(
        self,
        *,
        token: str,
        consent_type: str,
        policy_version: str,
        student_id: str | None = None,
        request_headers: Mapping[str, str] | None = None,
    ) -> bool:
        body: dict[str, Any] = {
            "consent_type": consent_type,
            "policy_version": policy_version,
        }
        if student_id:
            body["student_id"] = student_id
        await self.client.post_json(
            "platform", "/api/v1/school-settings/consents", token=token,
            json_body=body, request_headers=request_headers,
        )
        return True

    # ── Platform tickets & settings ──────────────────────────────────────────
    async def tickets(
        self,
        *,
        token: str,
        status: str | None = None,
        search: str | None = None,
        page: int = 1,
        page_size: int = 20,
        request_headers: Mapping[str, str] | None = None,
    ) -> list[dict[str, Any]]:
        params: dict[str, Any] = {"page": page, "page_size": page_size}
        if status:
            params["status"] = status
        if search:
            params["search"] = search
        out = await self.client.get_json(
            "platform", "/api/v1/tickets", token=token, params=params,
            request_headers=request_headers,
        )
        return _items(out)

    async def create_ticket(
        self,
        *,
        token: str,
        subject: str,
        description: str,
        category: str = "TICKET_CATEGORY_TECHNICAL",
        priority: str = "TICKET_PRIORITY_NORMAL",
        request_headers: Mapping[str, str] | None = None,
    ) -> dict[str, Any]:
        out = await self.client.post_json(
            "platform",
            "/api/v1/tickets",
            token=token,
            json_body={
                "subject": subject,
                "description": description,
                "category": category,
                "priority": priority,
            },
            request_headers=request_headers,
        )
        return _envelope(out, "ticket")

    async def update_ticket(
        self,
        *,
        token: str,
        ticket_id: str,
        body: Mapping[str, Any],
        request_headers: Mapping[str, str] | None = None,
    ) -> dict[str, Any]:
        out = await self.client.put_json(
            "platform", f"/api/v1/tickets/{ticket_id}", token=token,
            json_body=dict(body), request_headers=request_headers,
        )
        return _envelope(out, "ticket")

    async def delete_ticket(
        self,
        *,
        token: str,
        ticket_id: str,
        request_headers: Mapping[str, str] | None = None,
    ) -> bool:
        await self.client.delete_json(
            "platform", f"/api/v1/tickets/{ticket_id}", token=token,
            request_headers=request_headers,
        )
        return True

    async def settings(
        self,
        *,
        token: str,
        search: str | None = None,
        page: int = 1,
        page_size: int = 20,
        request_headers: Mapping[str, str] | None = None,
    ) -> list[dict[str, Any]]:
        params: dict[str, Any] = {"page": page, "page_size": page_size}
        if search:
            params["search"] = search
        out = await self.client.get_json(
            "platform", "/api/v1/settings", token=token, params=params,
            request_headers=request_headers,
        )
        return _items(out)

    async def setting(
        self,
        *,
        token: str,
        key: str,
        request_headers: Mapping[str, str] | None = None,
    ) -> dict[str, Any]:
        out = await self.client.get_json(
            "platform", f"/api/v1/settings/{key}", token=token,
            request_headers=request_headers,
        )
        return dict(out or {})

    async def create_setting(
        self,
        *,
        token: str,
        body: Mapping[str, Any],
        request_headers: Mapping[str, str] | None = None,
    ) -> dict[str, Any]:
        out = await self.client.post_json(
            "platform", "/api/v1/settings", token=token, json_body=dict(body),
            request_headers=request_headers,
        )
        return _envelope(out, "setting")

    async def update_setting(
        self,
        *,
        token: str,
        key: str,
        body: Mapping[str, Any],
        request_headers: Mapping[str, str] | None = None,
    ) -> dict[str, Any]:
        out = await self.client.put_json(
            "platform", f"/api/v1/settings/{key}", token=token, json_body=dict(body),
            request_headers=request_headers,
        )
        return _envelope(out, "setting")

    async def delete_setting(
        self,
        *,
        token: str,
        key: str,
        request_headers: Mapping[str, str] | None = None,
    ) -> bool:
        await self.client.delete_json(
            "platform", f"/api/v1/settings/{key}", token=token,
            request_headers=request_headers,
        )
        return True


class AcademicServiceGateway:
    """Internal REST adapter for apps/academic (academics, attendance, assessments, assignments)."""

    def __init__(self, client: GatewayClient | None = None) -> None:
        self.client = client or GatewayClient()

    # ── Academics ───────────────────────────────────────────────────────────
    async def academic_context(
        self,
        *,
        token: str,
        school_id: str | None = None,
        academic_year_id: str | None = None,
        semester_id: str | None = None,
        request_headers: Mapping[str, str] | None = None,
    ) -> dict[str, Any]:
        params: dict[str, str] = {}
        if school_id:
            params["school_id"] = school_id
        if academic_year_id:
            params["academic_year_id"] = academic_year_id
        if semester_id:
            params["semester_id"] = semester_id
        out = await self.client.get_json(
            "academic", "/api/v1/academic/context", token=token,
            params=params or None, request_headers=request_headers,
        )
        return _envelope(out, "context")

    async def curricula(
        self, *, token: str, request_headers: Mapping[str, str] | None = None,
    ) -> list[dict[str, Any]]:
        out = await self.client.get_json(
            "academic", "/api/v1/curricula", token=token,
            request_headers=request_headers,
        )
        return _items(out)

    async def academic_years(
        self,
        *,
        token: str,
        school_id: str | None = None,
        request_headers: Mapping[str, str] | None = None,
    ) -> list[dict[str, Any]]:
        params = {"school_id": school_id} if school_id else None
        out = await self.client.get_json(
            "academic", "/api/v1/academic-years", token=token,
            params=params, request_headers=request_headers,
        )
        return _items(out)

    async def create_academic_year(
        self,
        *,
        token: str,
        name: str,
        is_active: bool = False,
        school_id: str | None = None,
        request_headers: Mapping[str, str] | None = None,
    ) -> dict[str, Any]:
        body: dict[str, Any] = {"name": name, "is_active": is_active}
        if school_id:
            body["school_id"] = school_id
        out = await self.client.post_json(
            "academic", "/api/v1/academic-years", token=token, json_body=body,
            request_headers=request_headers,
        )
        return _envelope(out, "item")

    async def create_academic_year_period(
        self,
        *,
        token: str,
        start_date: str,
        end_date: str,
        curriculum_code: str,
        school_id: str | None = None,
        auto_years: int = 1,
        make_active: bool = False,
        request_headers: Mapping[str, str] | None = None,
    ) -> list[dict[str, Any]]:
        body: dict[str, Any] = {
            "start_date": start_date,
            "end_date": end_date,
            "curriculum_code": curriculum_code,
            "auto_years": auto_years,
            "make_active": make_active,
        }
        if school_id:
            body["school_id"] = school_id
        out = await self.client.post_json(
            "academic", "/api/v1/academic-years/period", token=token,
            json_body=body, request_headers=request_headers,
        )
        return _items(out)

    async def update_academic_year_period(
        self,
        *,
        token: str,
        academic_year_id: str,
        start_date: str,
        end_date: str,
        curriculum_code: str | None = None,
        force: bool = False,
        request_headers: Mapping[str, str] | None = None,
    ) -> dict[str, Any]:
        body: dict[str, Any] = {
            "start_date": start_date,
            "end_date": end_date,
            "force": force,
        }
        if curriculum_code is not None:
            body["curriculum_code"] = curriculum_code
        out = await self.client.put_json(
            "academic", f"/api/v1/academic-years/{academic_year_id}/period",
            token=token, json_body=body, request_headers=request_headers,
        )
        return _envelope(out, "item")

    async def set_active_academic_year(
        self,
        *,
        token: str,
        academic_year_id: str,
        force: bool = False,
        request_headers: Mapping[str, str] | None = None,
    ) -> bool:
        out = await self.client.post_json(
            "academic", f"/api/v1/academic-years/{academic_year_id}/activate",
            token=token, json_body={"force": force}, request_headers=request_headers,
        )
        return bool((out or {}).get("ok", True)) if isinstance(out, dict) else True

    async def semesters(
        self,
        *,
        token: str,
        academic_year_id: str,
        request_headers: Mapping[str, str] | None = None,
    ) -> list[dict[str, Any]]:
        out = await self.client.get_json(
            "academic", "/api/v1/semesters", token=token,
            params={"academic_year_id": academic_year_id},
            request_headers=request_headers,
        )
        return _items(out)

    async def create_semester(
        self,
        *,
        token: str,
        academic_year_id: str,
        name: str,
        is_active: bool = False,
        request_headers: Mapping[str, str] | None = None,
    ) -> dict[str, Any]:
        out = await self.client.post_json(
            "academic", "/api/v1/semesters", token=token,
            json_body={
                "academic_year_id": academic_year_id,
                "name": name,
                "is_active": is_active,
            },
            request_headers=request_headers,
        )
        return _envelope(out, "item")

    async def subjects(
        self, *, token: str, request_headers: Mapping[str, str] | None = None,
    ) -> list[dict[str, Any]]:
        out = await self.client.get_json(
            "academic", "/api/v1/subjects", token=token,
            request_headers=request_headers,
        )
        return _items(out)

    async def create_subject(
        self,
        *,
        token: str,
        code: str,
        name: str,
        request_headers: Mapping[str, str] | None = None,
    ) -> dict[str, Any]:
        out = await self.client.post_json(
            "academic", "/api/v1/subjects", token=token,
            json_body={"code": code, "name": name},
            request_headers=request_headers,
        )
        return _envelope(out, "item")

    async def update_subject(
        self,
        *,
        token: str,
        subject_id: str,
        name: str | None = None,
        is_active: bool | None = None,
        request_headers: Mapping[str, str] | None = None,
    ) -> bool:
        body: dict[str, Any] = {}
        if name is not None:
            body["name"] = name
        if is_active is not None:
            body["is_active"] = is_active
        out = await self.client.put_json(
            "academic", f"/api/v1/subjects/{subject_id}", token=token,
            json_body=body, request_headers=request_headers,
        )
        return bool((out or {}).get("ok", True)) if isinstance(out, dict) else True

    async def classes(
        self,
        *,
        token: str,
        academic_year_id: str | None = None,
        school_id: str | None = None,
        request_headers: Mapping[str, str] | None = None,
    ) -> list[dict[str, Any]]:
        params: dict[str, str] = {}
        if academic_year_id:
            params["academic_year_id"] = academic_year_id
        if school_id:
            params["school_id"] = school_id
        out = await self.client.get_json(
            "academic",
            "/api/v1/classes",
            token=token,
            params=params or None,
            request_headers=request_headers,
        )
        return _items(out)

    async def class_detail(
        self,
        *,
        token: str,
        class_id: str,
        request_headers: Mapping[str, str] | None = None,
    ) -> dict[str, Any]:
        out = await self.client.get_json(
            "academic", f"/api/v1/classes/{class_id}", token=token,
            request_headers=request_headers,
        )
        return _envelope(out, "detail")

    async def create_class(
        self,
        *,
        token: str,
        school_id: str,
        name: str,
        academic_year_id: str,
        grade_level_id: str | None = None,
        homeroom_teacher_id: str | None = None,
        capacity: int = 32,
        request_headers: Mapping[str, str] | None = None,
    ) -> dict[str, Any]:
        body: dict[str, Any] = {
            "school_id": school_id,
            "name": name,
            "academic_year_id": academic_year_id,
            "capacity": capacity,
        }
        if grade_level_id:
            body["grade_level_id"] = grade_level_id
        if homeroom_teacher_id:
            body["homeroom_teacher_id"] = homeroom_teacher_id
        out = await self.client.post_json(
            "academic", "/api/v1/classes", token=token, json_body=body,
            request_headers=request_headers,
        )
        return _envelope(out, "item")

    async def update_class(
        self,
        *,
        token: str,
        class_id: str,
        name: str | None = None,
        capacity: int | None = None,
        homeroom_teacher_id: str | None = None,
        request_headers: Mapping[str, str] | None = None,
    ) -> bool:
        body: dict[str, Any] = {}
        if name is not None:
            body["name"] = name
        if capacity is not None:
            body["capacity"] = capacity
        if homeroom_teacher_id is not None:
            body["homeroom_teacher_id"] = homeroom_teacher_id
        out = await self.client.put_json(
            "academic", f"/api/v1/classes/{class_id}", token=token,
            json_body=body, request_headers=request_headers,
        )
        return bool((out or {}).get("ok", True)) if isinstance(out, dict) else True

    async def delete_class(
        self,
        *,
        token: str,
        class_id: str,
        request_headers: Mapping[str, str] | None = None,
    ) -> bool:
        out = await self.client.delete_json(
            "academic", f"/api/v1/classes/{class_id}", token=token,
            request_headers=request_headers,
        )
        return bool((out or {}).get("ok", True)) if isinstance(out, dict) else True

    async def copy_class_structure(
        self,
        *,
        token: str,
        school_id: str,
        from_academic_year_id: str,
        to_academic_year_id: str,
        request_headers: Mapping[str, str] | None = None,
    ) -> int:
        out = await self.client.post_json(
            "academic", "/api/v1/classes/copy", token=token,
            json_body={
                "school_id": school_id,
                "from_academic_year_id": from_academic_year_id,
                "to_academic_year_id": to_academic_year_id,
            },
            request_headers=request_headers,
        )
        return int((out or {}).get("copied", 0)) if isinstance(out, dict) else 0

    async def upsert_class_subject(
        self,
        *,
        token: str,
        class_id: str,
        subject_id: str,
        teacher_id: str | None = None,
        weekly_hours: int = 2,
        passing_grade: float | None = None,
        request_headers: Mapping[str, str] | None = None,
    ) -> dict[str, Any]:
        body: dict[str, Any] = {
            "subject_id": subject_id,
            "weekly_hours": weekly_hours,
        }
        if teacher_id:
            body["teacher_id"] = teacher_id
        if passing_grade is not None:
            body["passing_grade"] = passing_grade
        out = await self.client.post_json(
            "academic", f"/api/v1/classes/{class_id}/subjects", token=token,
            json_body=body, request_headers=request_headers,
        )
        return _envelope(out, "item")

    async def update_class_subject(
        self,
        *,
        token: str,
        class_id: str,
        subject_id: str,
        teacher_id: str | None = None,
        weekly_hours: int | None = None,
        passing_grade: float | None = None,
        request_headers: Mapping[str, str] | None = None,
    ) -> bool:
        body: dict[str, Any] = {}
        if teacher_id is not None:
            body["teacher_id"] = teacher_id
        if weekly_hours is not None:
            body["weekly_hours"] = weekly_hours
        if passing_grade is not None:
            body["passing_grade"] = passing_grade
        out = await self.client.put_json(
            "academic", f"/api/v1/classes/{class_id}/subjects/{subject_id}",
            token=token, json_body=body, request_headers=request_headers,
        )
        return bool((out or {}).get("ok", True)) if isinstance(out, dict) else True

    async def timetable_slots(
        self,
        *,
        token: str,
        class_id: str | None = None,
        school_id: str | None = None,
        academic_year_id: str | None = None,
        semester_id: str | None = None,
        teacher_id: str | None = None,
        request_headers: Mapping[str, str] | None = None,
    ) -> list[dict[str, Any]]:
        params: dict[str, str] = {}
        for key, value in (
            ("class_id", class_id),
            ("school_id", school_id),
            ("academic_year_id", academic_year_id),
            ("semester_id", semester_id),
            ("teacher_id", teacher_id),
        ):
            if value:
                params[key] = value
        out = await self.client.get_json(
            "academic", "/api/v1/timetable-slots", token=token,
            params=params or None, request_headers=request_headers,
        )
        return _items(out)

    async def create_timetable_slot(
        self,
        *,
        token: str,
        class_id: str,
        day_of_week: int,
        start_time: str,
        end_time: str,
        subject_id: str | None = None,
        teacher_id: str | None = None,
        room: str | None = None,
        semester_id: str | None = None,
        request_headers: Mapping[str, str] | None = None,
    ) -> dict[str, Any]:
        body: dict[str, Any] = {
            "class_id": class_id,
            "day_of_week": day_of_week,
            "start_time": start_time,
            "end_time": end_time,
        }
        if subject_id:
            body["subject_id"] = subject_id
        if teacher_id:
            body["teacher_id"] = teacher_id
        if room:
            body["room"] = room
        if semester_id:
            body["semester_id"] = semester_id
        out = await self.client.post_json(
            "academic", "/api/v1/timetable-slots", token=token,
            json_body=body, request_headers=request_headers,
        )
        return _envelope(out, "item")

    async def delete_timetable_slot(
        self,
        *,
        token: str,
        slot_id: str,
        request_headers: Mapping[str, str] | None = None,
    ) -> bool:
        out = await self.client.delete_json(
            "academic", f"/api/v1/timetable-slots/{slot_id}", token=token,
            request_headers=request_headers,
        )
        return bool((out or {}).get("ok", True)) if isinstance(out, dict) else True

    # ── Attendance ──────────────────────────────────────────────────────────
    async def attendance_sessions(
        self,
        *,
        token: str,
        class_id: str | None = None,
        request_headers: Mapping[str, str] | None = None,
    ) -> list[dict[str, Any]]:
        params = {"class_id": class_id} if class_id else None
        out = await self.client.get_json(
            "academic", "/api/v1/attendance/sessions", token=token,
            params=params, request_headers=request_headers,
        )
        return _items(out)

    async def attendance_session(
        self,
        *,
        token: str,
        session_id: str,
        request_headers: Mapping[str, str] | None = None,
    ) -> dict[str, Any]:
        out = await self.client.get_json(
            "academic", f"/api/v1/attendance/sessions/{session_id}", token=token,
            request_headers=request_headers,
        )
        return dict(out or {}) if isinstance(out, dict) else {}

    async def attendance_records(
        self,
        *,
        token: str,
        session_id: str,
        request_headers: Mapping[str, str] | None = None,
    ) -> list[dict[str, Any]]:
        out = await self.client.get_json(
            "academic", f"/api/v1/attendance/sessions/{session_id}/records",
            token=token, request_headers=request_headers,
        )
        return _items(out)

    async def attendance_record_history(
        self,
        *,
        token: str,
        record_id: str,
        request_headers: Mapping[str, str] | None = None,
    ) -> list[dict[str, Any]]:
        out = await self.client.get_json(
            "academic", f"/api/v1/attendance/records/{record_id}/history",
            token=token, request_headers=request_headers,
        )
        return _items(out)

    async def student_attendance(
        self,
        *,
        token: str,
        student_id: str | None = None,
        from_date: str | None = None,
        to_date: str | None = None,
        request_headers: Mapping[str, str] | None = None,
    ) -> list[dict[str, Any]]:
        params: dict[str, str] = {}
        if from_date:
            params["from_date"] = from_date
        if to_date:
            params["to_date"] = to_date
        out = await self.client.get_json(
            "academic", f"/api/v1/attendance/students/{student_id or 'me'}",
            token=token, params=params or None, request_headers=request_headers,
        )
        return _items(out)

    async def student_attendance_detail(
        self,
        *,
        token: str,
        session_id: str,
        student_id: str | None = None,
        request_headers: Mapping[str, str] | None = None,
    ) -> dict[str, Any]:
        out = await self.client.get_json(
            "academic",
            f"/api/v1/attendance/students/{student_id or 'me'}/sessions/{session_id}",
            token=token, request_headers=request_headers,
        )
        return dict(out or {}) if isinstance(out, dict) else {}

    async def attendance_checkin_info(
        self,
        *,
        token: str,
        session_id: str,
        request_headers: Mapping[str, str] | None = None,
    ) -> dict[str, Any]:
        out = await self.client.get_json(
            "academic", f"/api/v1/attendance/sessions/{session_id}/checkin-info",
            token=token, request_headers=request_headers,
        )
        return dict(out or {}) if isinstance(out, dict) else {}

    async def attendance_qr_token(
        self,
        *,
        token: str,
        session_id: str,
        request_headers: Mapping[str, str] | None = None,
    ) -> dict[str, Any]:
        out = await self.client.get_json(
            "academic", f"/api/v1/attendance/sessions/{session_id}/qr-token",
            token=token, request_headers=request_headers,
        )
        return dict(out or {}) if isinstance(out, dict) else {}

    async def attendance_live(
        self,
        *,
        token: str,
        session_id: str,
        request_headers: Mapping[str, str] | None = None,
    ) -> dict[str, Any]:
        out = await self.client.get_json(
            "academic", f"/api/v1/attendance/sessions/{session_id}/live",
            token=token, request_headers=request_headers,
        )
        return dict(out or {}) if isinstance(out, dict) else {}

    async def attendance_recap(
        self,
        *,
        token: str,
        year: int | None = None,
        month: int | None = None,
        class_id: str | None = None,
        request_headers: Mapping[str, str] | None = None,
    ) -> list[dict[str, Any]]:
        params: dict[str, Any] = {}
        if class_id:
            params["class_id"] = class_id
        if year:
            params["year"] = year
        if month:
            params["month"] = month
        out = await self.client.get_json(
            "academic", "/api/v1/attendance/recap", token=token,
            params=params or None, request_headers=request_headers,
        )
        return _items(out)

    async def sync_attendance(
        self,
        *,
        token: str,
        school_id: str,
        session_id: str,
        idempotency_key: str,
        items: list[dict[str, Any]],
        request_headers: Mapping[str, str] | None = None,
    ) -> dict[str, Any]:
        out = await self.client.post_json(
            "academic", "/api/v1/attendance/sync", token=token,
            json_body={
                "school_id": school_id,
                "session_id": session_id,
                "idempotency_key": idempotency_key,
                "items": items,
            },
            request_headers=request_headers,
        )
        return dict(out or {}) if isinstance(out, dict) else {}

    async def create_attendance_session(
        self,
        *,
        token: str,
        class_id: str,
        session_date: str,
        subject_id: str | None = None,
        checkin_enabled: bool = False,
        checkin_mode: str = "manual",
        timetable_slot_id: str | None = None,
        request_headers: Mapping[str, str] | None = None,
    ) -> dict[str, Any]:
        body: dict[str, Any] = {
            "class_id": class_id,
            "session_date": session_date,
            "checkin_enabled": checkin_enabled,
            "checkin_mode": checkin_mode,
        }
        if subject_id:
            body["subject_id"] = subject_id
        if timetable_slot_id:
            body["timetable_slot_id"] = timetable_slot_id
        out = await self.client.post_json(
            "academic", "/api/v1/attendance/sessions", token=token,
            json_body=body, request_headers=request_headers,
        )
        return dict(out or {}) if isinstance(out, dict) else {}

    async def submit_attendance(
        self,
        *,
        token: str,
        session_id: str,
        items: list[dict[str, Any]],
        source: str = "manual",
        reason: str | None = None,
        request_headers: Mapping[str, str] | None = None,
    ) -> bool:
        out = await self.client.post_json(
            "academic", f"/api/v1/attendance/sessions/{session_id}/submit",
            token=token,
            json_body={"items": items, "source": source, "reason": reason or ""},
            request_headers=request_headers,
        )
        return bool((out or {}).get("ok", True)) if isinstance(out, dict) else True

    async def record_attendance(
        self,
        *,
        token: str,
        session_id: str,
        student_id: str,
        status: str,
        note: str | None = None,
        arrived_at: str | None = None,
        reason: str | None = None,
        request_headers: Mapping[str, str] | None = None,
    ) -> bool:
        out = await self.client.post_json(
            "academic", f"/api/v1/attendance/sessions/{session_id}/records",
            token=token,
            json_body={
                "student_id": student_id,
                "status": status,
                "note": note or "",
                "arrived_at": arrived_at or "",
                "reason": reason or "",
            },
            request_headers=request_headers,
        )
        return bool((out or {}).get("ok", True)) if isinstance(out, dict) else True

    async def add_attendance_attachment(
        self,
        *,
        token: str,
        record_id: str,
        storage_key: str,
        file_name: str | None = None,
        mime_type: str | None = None,
        size_bytes: int | None = None,
        reason: str | None = None,
        request_headers: Mapping[str, str] | None = None,
    ) -> dict[str, Any]:
        out = await self.client.post_json(
            "academic", f"/api/v1/attendance/records/{record_id}/attachments",
            token=token,
            json_body={
                "storage_key": storage_key,
                "file_name": file_name or "",
                "mime_type": mime_type or "",
                "size_bytes": size_bytes,
                "reason": reason or "",
            },
            request_headers=request_headers,
        )
        return dict(out or {}) if isinstance(out, dict) else {}

    async def delete_attendance_attachment(
        self,
        *,
        token: str,
        attachment_id: str,
        reason: str | None = None,
        request_headers: Mapping[str, str] | None = None,
    ) -> bool:
        out = await self.client.delete_json(
            "academic", f"/api/v1/attendance/attachments/{attachment_id}",
            token=token, params={"reason": reason} if reason else None,
            request_headers=request_headers,
        )
        return bool((out or {}).get("ok", True)) if isinstance(out, dict) else True

    async def start_attendance_checkin(
        self,
        *,
        token: str,
        session_id: str,
        mode: str = "qr",
        request_headers: Mapping[str, str] | None = None,
    ) -> dict[str, Any]:
        out = await self.client.post_json(
            "academic", f"/api/v1/attendance/sessions/{session_id}/start-checkin",
            token=token, json_body={"mode": mode},
            request_headers=request_headers,
        )
        return dict(out or {}) if isinstance(out, dict) else {}

    async def check_in_attendance(
        self,
        *,
        token: str,
        session_id: str,
        method: str = "qr",
        token_value: str | None = None,
        latitude: float | None = None,
        longitude: float | None = None,
        accuracy_m: float | None = None,
        request_headers: Mapping[str, str] | None = None,
    ) -> dict[str, Any]:
        body: dict[str, Any] = {"method": method}
        if token_value:
            body["token"] = token_value
        if latitude is not None:
            body["latitude"] = latitude
        if longitude is not None:
            body["longitude"] = longitude
        if accuracy_m is not None:
            body["accuracy_m"] = accuracy_m
        out = await self.client.post_json(
            "academic", f"/api/v1/attendance/sessions/{session_id}/checkin",
            token=token, json_body=body, request_headers=request_headers,
        )
        return dict(out or {}) if isinstance(out, dict) else {}

    # ── Assessments ─────────────────────────────────────────────────────────
    async def assessments(
        self,
        *,
        token: str,
        class_id: str | None = None,
        academic_year_id: str | None = None,
        request_headers: Mapping[str, str] | None = None,
    ) -> list[dict[str, Any]]:
        params: dict[str, str] = {}
        if class_id:
            params["class_id"] = class_id
        if academic_year_id:
            params["academic_year_id"] = academic_year_id
        out = await self.client.get_json(
            "academic", "/api/v1/assessments", token=token,
            params=params or None, request_headers=request_headers,
        )
        return _items(out)

    async def grades(
        self,
        *,
        token: str,
        assessment_id: str,
        request_headers: Mapping[str, str] | None = None,
    ) -> list[dict[str, Any]]:
        out = await self.client.get_json(
            "academic", f"/api/v1/assessments/{assessment_id}/grades",
            token=token, request_headers=request_headers,
        )
        return _items(out)

    async def report_cards(
        self,
        *,
        token: str,
        student_id: str | None = None,
        academic_year_id: str | None = None,
        request_headers: Mapping[str, str] | None = None,
    ) -> list[dict[str, Any]]:
        params: dict[str, str] = {}
        if student_id:
            params["student_id"] = student_id
        if academic_year_id:
            params["academic_year_id"] = academic_year_id
        out = await self.client.get_json(
            "academic", "/api/v1/report-cards", token=token,
            params=params or None, request_headers=request_headers,
        )
        return _items(out)

    async def generate_report_card(
        self,
        *,
        token: str,
        school_id: str,
        student_id: str,
        academic_year_id: str,
        passing_grade: float | None = None,
        request_headers: Mapping[str, str] | None = None,
    ) -> dict[str, Any]:
        body: dict[str, Any] = {
            "school_id": school_id,
            "student_id": student_id,
            "academic_year_id": academic_year_id,
        }
        if passing_grade is not None:
            body["passing_grade"] = passing_grade
        out = await self.client.post_json(
            "academic", "/api/v1/report-cards/generate", token=token,
            json_body=body, request_headers=request_headers,
        )
        return _envelope(out, "item")

    async def publish_report_card(
        self,
        *,
        token: str,
        report_card_id: str,
        request_headers: Mapping[str, str] | None = None,
    ) -> dict[str, Any]:
        out = await self.client.post_json(
            "academic", f"/api/v1/report-cards/{report_card_id}/publish",
            token=token, json_body={}, request_headers=request_headers,
        )
        return _envelope(out, "item")

    async def generate_report_card_pdf(
        self,
        *,
        token: str,
        report_card_id: str,
        request_headers: Mapping[str, str] | None = None,
    ) -> str:
        out = await self.client.post_json(
            "academic", f"/api/v1/report-cards/{report_card_id}/pdf",
            token=token, json_body={}, request_headers=request_headers,
        )
        return str((out or {}).get("url") or "") if isinstance(out, dict) else ""

    async def student_analytics(
        self,
        *,
        token: str,
        student_id: str,
        request_headers: Mapping[str, str] | None = None,
    ) -> str:
        out = await self.client.get_json(
            "academic", f"/api/v1/students/{student_id}/analytics",
            token=token, request_headers=request_headers,
        )
        return str((out or {}).get("json") or "{}") if isinstance(out, dict) else "{}"

    async def export_school_data(
        self,
        *,
        token: str,
        school_id: str,
        request_headers: Mapping[str, str] | None = None,
    ) -> str:
        out = await self.client.get_json(
            "academic", f"/api/v1/schools/{school_id}/export",
            token=token, request_headers=request_headers,
        )
        return str((out or {}).get("json") or "{}") if isinstance(out, dict) else "{}"

    async def create_assessment(
        self,
        *,
        token: str,
        class_id: str,
        title: str,
        subject_id: str | None = None,
        assessment_type: str = "uh",
        assessment_date: str | None = None,
        category: str | None = None,
        max_score: float = 100.0,
        request_headers: Mapping[str, str] | None = None,
    ) -> dict[str, Any]:
        body: dict[str, Any] = {
            "class_id": class_id,
            "title": title,
            "assessment_type": assessment_type,
            "max_score": max_score,
        }
        if subject_id:
            body["subject_id"] = subject_id
        if assessment_date:
            body["assessment_date"] = assessment_date
        if category:
            body["category"] = category
        out = await self.client.post_json(
            "academic", "/api/v1/assessments", token=token,
            json_body=body, request_headers=request_headers,
        )
        return _envelope(out, "item")

    async def create_remedial(
        self,
        *,
        token: str,
        assessment_id: str,
        title: str | None = None,
        request_headers: Mapping[str, str] | None = None,
    ) -> dict[str, Any]:
        body: dict[str, Any] = {}
        if title is not None:
            body["title"] = title
        out = await self.client.post_json(
            "academic", f"/api/v1/assessments/{assessment_id}/remedial",
            token=token, json_body=body, request_headers=request_headers,
        )
        return _envelope(out, "item")

    async def record_grades(
        self,
        *,
        token: str,
        assessment_id: str,
        entries: list[dict[str, Any]],
        request_headers: Mapping[str, str] | None = None,
    ) -> int:
        out = await self.client.post_json(
            "academic", f"/api/v1/assessments/{assessment_id}/grades",
            token=token, json_body={"entries": entries},
            request_headers=request_headers,
        )
        return int((out or {}).get("saved", 0)) if isinstance(out, dict) else 0

    async def record_grade(
        self,
        *,
        token: str,
        assessment_id: str,
        student_id: str,
        score: float,
        comment: str | None = None,
        request_headers: Mapping[str, str] | None = None,
    ) -> bool:
        out = await self.client.put_json(
            "academic",
            f"/api/v1/assessments/{assessment_id}/grades/{student_id}",
            token=token,
            json_body={"score": score, "comment": comment or ""},
            request_headers=request_headers,
        )
        return bool((out or {}).get("ok", True)) if isinstance(out, dict) else True

    # ── Assignments / materials / videos ───────────────────────────────────
    async def assignments(
        self,
        *,
        token: str,
        class_id: str | None = None,
        limit: int = 100,
        offset: int = 0,
        request_headers: Mapping[str, str] | None = None,
    ) -> list[dict[str, Any]]:
        params: dict[str, Any] = {"limit": limit, "offset": offset}
        if class_id:
            params["class_id"] = class_id
        out = await self.client.get_json(
            "academic", "/api/v1/assignments", token=token,
            params=params, request_headers=request_headers,
        )
        return _items(out)

    async def create_assignment(
        self,
        *,
        token: str,
        class_id: str,
        title: str,
        school_id: str | None = None,
        description: str | None = None,
        subject_id: str | None = None,
        due_at: str | None = None,
        max_score: float = 100.0,
        attachment_url: str | None = None,
        request_headers: Mapping[str, str] | None = None,
    ) -> dict[str, Any]:
        body: dict[str, Any] = {
            "class_id": class_id,
            "title": title,
            "max_score": max_score,
        }
        if school_id:
            body["school_id"] = school_id
        if description:
            body["description"] = description
        if subject_id:
            body["subject_id"] = subject_id
        if due_at:
            body["due_at"] = due_at
        if attachment_url:
            body["attachment_url"] = attachment_url
        out = await self.client.post_json(
            "academic", "/api/v1/assignments", token=token,
            json_body=body, request_headers=request_headers,
        )
        return _envelope(out, "item")

    async def student_assignments(
        self,
        *,
        token: str,
        student_id: str,
        class_id: str | None = None,
        request_headers: Mapping[str, str] | None = None,
    ) -> list[dict[str, Any]]:
        params = {"class_id": class_id} if class_id else None
        out = await self.client.get_json(
            "academic", f"/api/v1/students/{student_id}/assignments",
            token=token, params=params, request_headers=request_headers,
        )
        return _items(out)

    async def assignment_submissions(
        self,
        *,
        token: str,
        assignment_id: str,
        request_headers: Mapping[str, str] | None = None,
    ) -> list[dict[str, Any]]:
        out = await self.client.get_json(
            "academic", f"/api/v1/assignments/{assignment_id}/submissions",
            token=token, request_headers=request_headers,
        )
        return _items(out)

    async def my_submissions(
        self,
        *,
        token: str,
        assignment_id: str | None = None,
        request_headers: Mapping[str, str] | None = None,
    ) -> list[dict[str, Any]]:
        params = {"assignment_id": assignment_id} if assignment_id else None
        out = await self.client.get_json(
            "academic", "/api/v1/my-submissions", token=token,
            params=params, request_headers=request_headers,
        )
        return _items(out)

    async def submit_assignment(
        self,
        *,
        token: str,
        assignment_id: str,
        content: str | None = None,
        attachment_url: str | None = None,
        request_headers: Mapping[str, str] | None = None,
    ) -> dict[str, Any]:
        out = await self.client.post_json(
            "academic", f"/api/v1/assignments/{assignment_id}/submit",
            token=token,
            json_body={
                "content": content or "",
                "attachment_url": attachment_url or "",
            },
            request_headers=request_headers,
        )
        return _envelope(out, "item")

    async def grade_submission(
        self,
        *,
        token: str,
        submission_id: str,
        score: float,
        feedback: str | None = None,
        request_headers: Mapping[str, str] | None = None,
    ) -> dict[str, Any]:
        out = await self.client.put_json(
            "academic", f"/api/v1/submissions/{submission_id}/grade",
            token=token,
            json_body={"score": score, "feedback": feedback or ""},
            request_headers=request_headers,
        )
        return _envelope(out, "item")

    async def materials(
        self,
        *,
        token: str,
        class_id: str | None = None,
        request_headers: Mapping[str, str] | None = None,
    ) -> list[dict[str, Any]]:
        params = {"class_id": class_id} if class_id else None
        out = await self.client.get_json(
            "academic", "/api/v1/materials", token=token,
            params=params, request_headers=request_headers,
        )
        return _items(out)

    async def create_material(
        self,
        *,
        token: str,
        class_id: str,
        title: str,
        description: str | None = None,
        url: str | None = None,
        subject_id: str | None = None,
        video_id: str | None = None,
        attachments: list[dict[str, Any]] | None = None,
        request_headers: Mapping[str, str] | None = None,
    ) -> dict[str, Any]:
        body: dict[str, Any] = {"class_id": class_id, "title": title}
        if description:
            body["description"] = description
        if url:
            body["url"] = url
        if subject_id:
            body["subject_id"] = subject_id
        if video_id:
            body["video_id"] = video_id
        if attachments:
            body["attachments"] = attachments
        out = await self.client.post_json(
            "academic", "/api/v1/materials", token=token,
            json_body=body, request_headers=request_headers,
        )
        return _envelope(out, "item")

    async def delete_material(
        self,
        *,
        token: str,
        material_id: str,
        request_headers: Mapping[str, str] | None = None,
    ) -> bool:
        out = await self.client.delete_json(
            "academic", f"/api/v1/materials/{material_id}", token=token,
            request_headers=request_headers,
        )
        return bool((out or {}).get("ok", True)) if isinstance(out, dict) else True

    async def learning_videos(
        self,
        *,
        token: str,
        class_id: str | None = None,
        status: str | None = None,
        request_headers: Mapping[str, str] | None = None,
    ) -> list[dict[str, Any]]:
        params: dict[str, str] = {}
        if class_id:
            params["class_id"] = class_id
        if status:
            params["status"] = status
        out = await self.client.get_json(
            "academic", "/api/v1/learning-videos", token=token,
            params=params or None, request_headers=request_headers,
        )
        return _items(out)

    async def learning_video(
        self,
        *,
        token: str,
        video_id: str,
        request_headers: Mapping[str, str] | None = None,
    ) -> dict[str, Any]:
        out = await self.client.get_json(
            "academic", f"/api/v1/learning-videos/{video_id}", token=token,
            request_headers=request_headers,
        )
        return _envelope(out, "video")

    async def update_learning_video(
        self,
        *,
        token: str,
        video_id: str,
        title: str | None = None,
        description: str | None = None,
        request_headers: Mapping[str, str] | None = None,
    ) -> dict[str, Any]:
        body: dict[str, Any] = {}
        if title is not None:
            body["title"] = title
        if description is not None:
            body["description"] = description
        out = await self.client.put_json(
            "academic", f"/api/v1/learning-videos/{video_id}", token=token,
            json_body=body, request_headers=request_headers,
        )
        return _envelope(out, "video")

    async def delete_learning_video(
        self,
        *,
        token: str,
        video_id: str,
        request_headers: Mapping[str, str] | None = None,
    ) -> bool:
        out = await self.client.delete_json(
            "academic", f"/api/v1/learning-videos/{video_id}", token=token,
            request_headers=request_headers,
        )
        return bool((out or {}).get("ok", True)) if isinstance(out, dict) else True


class CommunicationServiceGateway:
    """Internal REST adapter for apps/communication (chat rooms, messages, search)."""

    def __init__(self, client: GatewayClient | None = None) -> None:
        self.client = client or GatewayClient()

    async def rooms(
        self,
        *,
        token: str,
        limit: int | None = None,
        request_headers: Mapping[str, str] | None = None,
    ) -> list[dict[str, Any]]:
        params = {"limit": limit} if limit is not None else None
        out = await self.client.get_json(
            "communication", "/api/v1/rooms", token=token,
            params=params, request_headers=request_headers,
        )
        return _items(out)

    async def room(
        self,
        *,
        token: str,
        room_id: str,
        request_headers: Mapping[str, str] | None = None,
    ) -> dict[str, Any]:
        out = await self.client.get_json(
            "communication", f"/api/v1/rooms/{room_id}", token=token,
            request_headers=request_headers,
        )
        return dict(out or {}) if isinstance(out, dict) else {}

    async def create_direct_room(
        self,
        *,
        token: str,
        user_id: str,
        name: str | None = None,
        request_headers: Mapping[str, str] | None = None,
    ) -> dict[str, Any]:
        body: dict[str, Any] = {"user_id": user_id}
        if name:
            body["name"] = name
        out = await self.client.post_json(
            "communication", "/api/v1/rooms/direct", token=token,
            json_body=body, request_headers=request_headers,
        )
        return dict(out or {}) if isinstance(out, dict) else {}

    async def create_group_room(
        self,
        *,
        token: str,
        name: str,
        member_ids: list[str] | None = None,
        members: list[dict[str, Any]] | None = None,
        request_headers: Mapping[str, str] | None = None,
    ) -> dict[str, Any]:
        body: dict[str, Any] = {
            "name": name,
            "member_ids": list(member_ids or []),
            "members": list(members or []),
        }
        out = await self.client.post_json(
            "communication", "/api/v1/rooms", token=token,
            json_body=body, request_headers=request_headers,
        )
        return dict(out or {}) if isinstance(out, dict) else {}

    async def add_room_members(
        self,
        *,
        token: str,
        room_id: str,
        member_ids: list[str] | None = None,
        members: list[dict[str, Any]] | None = None,
        request_headers: Mapping[str, str] | None = None,
    ) -> dict[str, Any]:
        out = await self.client.post_json(
            "communication", f"/api/v1/rooms/{room_id}/members", token=token,
            json_body={
                "member_ids": list(member_ids or []),
                "members": list(members or []),
            },
            request_headers=request_headers,
        )
        return dict(out or {}) if isinstance(out, dict) else {}

    async def remove_room_member(
        self,
        *,
        token: str,
        room_id: str,
        user_id: str,
        request_headers: Mapping[str, str] | None = None,
    ) -> bool:
        out = await self.client.delete_json(
            "communication", f"/api/v1/rooms/{room_id}/members/{user_id}",
            token=token, request_headers=request_headers,
        )
        return bool((out or {}).get("ok", True)) if isinstance(out, dict) else True

    async def messages(
        self,
        *,
        token: str,
        room_id: str,
        before: str | None = None,
        limit: int | None = None,
        request_headers: Mapping[str, str] | None = None,
    ) -> list[dict[str, Any]]:
        params: dict[str, Any] = {}
        if before:
            params["before"] = before
        if limit is not None:
            params["limit"] = limit
        out = await self.client.get_json(
            "communication", f"/api/v1/rooms/{room_id}/messages", token=token,
            params=params or None, request_headers=request_headers,
        )
        return _items(out)

    async def send_message(
        self,
        *,
        token: str,
        room_id: str,
        text: str,
        attachments: list[dict[str, Any]] | None = None,
        request_headers: Mapping[str, str] | None = None,
    ) -> dict[str, Any]:
        out = await self.client.post_json(
            "communication", f"/api/v1/rooms/{room_id}/messages", token=token,
            json_body={"text": text, "attachments": list(attachments or [])},
            request_headers=request_headers,
        )
        return dict(out or {}) if isinstance(out, dict) else {}

    async def mark_room_read(
        self,
        *,
        token: str,
        room_id: str,
        request_headers: Mapping[str, str] | None = None,
    ) -> bool:
        out = await self.client.post_json(
            "communication", f"/api/v1/rooms/{room_id}/read", token=token,
            json_body={}, request_headers=request_headers,
        )
        return bool((out or {}).get("ok", True)) if isinstance(out, dict) else True

    async def delete_message(
        self,
        *,
        token: str,
        message_id: str,
        request_headers: Mapping[str, str] | None = None,
    ) -> bool:
        out = await self.client.delete_json(
            "communication", f"/api/v1/messages/{message_id}", token=token,
            request_headers=request_headers,
        )
        return bool((out or {}).get("ok", True)) if isinstance(out, dict) else True

    async def search(
        self,
        *,
        token: str,
        q: str,
        limit: int | None = None,
        request_headers: Mapping[str, str] | None = None,
    ) -> list[dict[str, Any]]:
        params: dict[str, Any] = {"q": q}
        if limit is not None:
            params["limit"] = limit
        out = await self.client.get_json(
            "communication", "/api/v1/search", token=token,
            params=params, request_headers=request_headers,
        )
        return _items(out)


class MessagingServiceGateway:
    """Internal REST adapter for apps/messaging (notifications, announcements)."""

    def __init__(self, client: GatewayClient | None = None) -> None:
        self.client = client or GatewayClient()

    async def notifications(
        self,
        *,
        token: str,
        unread_only: bool = False,
        request_headers: Mapping[str, str] | None = None,
    ) -> list[dict[str, Any]]:
        out = await self.client.get_json(
            "messaging", "/api/v1/notifications", token=token,
            params={"unread_only": "true" if unread_only else "false"},
            request_headers=request_headers,
        )
        return _items(out)

    async def unread_count(
        self,
        *,
        token: str,
        request_headers: Mapping[str, str] | None = None,
    ) -> int:
        out = await self.client.get_json(
            "messaging", "/api/v1/notifications/unread-count", token=token,
            request_headers=request_headers,
        )
        return int((out or {}).get("unread_count", 0)) if isinstance(out, dict) else 0

    async def mark_notification_read(
        self,
        *,
        token: str,
        notification_id: str,
        request_headers: Mapping[str, str] | None = None,
    ) -> bool:
        out = await self.client.post_json(
            "messaging", f"/api/v1/notifications/{notification_id}/read",
            token=token, json_body={}, request_headers=request_headers,
        )
        return bool((out or {}).get("ok", True)) if isinstance(out, dict) else True

    async def mark_all_notifications_read(
        self,
        *,
        token: str,
        request_headers: Mapping[str, str] | None = None,
    ) -> bool:
        out = await self.client.post_json(
            "messaging", "/api/v1/notifications/read-all", token=token,
            json_body={}, request_headers=request_headers,
        )
        return bool((out or {}).get("ok", True)) if isinstance(out, dict) else True

    async def create_notification(
        self,
        *,
        token: str,
        user_id: str,
        title: str,
        body: str,
        category: str = "general",
        link: str | None = None,
        school_id: str | None = None,
        request_headers: Mapping[str, str] | None = None,
    ) -> dict[str, Any]:
        payload: dict[str, Any] = {
            "user_id": user_id,
            "title": title,
            "body": body,
            "category": category,
        }
        if link:
            payload["link"] = link
        if school_id:
            payload["school_id"] = school_id
        out = await self.client.post_json(
            "messaging", "/api/v1/notifications", token=token,
            json_body=payload, request_headers=request_headers,
        )
        return dict(out or {}) if isinstance(out, dict) else {}

    async def announcements(
        self,
        *,
        token: str,
        request_headers: Mapping[str, str] | None = None,
    ) -> list[dict[str, Any]]:
        out = await self.client.get_json(
            "messaging", "/api/v1/announcements", token=token,
            request_headers=request_headers,
        )
        return _items(out)

    async def create_announcement(
        self,
        *,
        token: str,
        title: str,
        body: str,
        audience: str = "all",
        school_id: str | None = None,
        class_id: str | None = None,
        is_pinned: bool = False,
        recipient_ids: list[str] | None = None,
        request_headers: Mapping[str, str] | None = None,
    ) -> dict[str, Any]:
        payload: dict[str, Any] = {
            "title": title,
            "body": body,
            "audience": audience,
            "is_pinned": is_pinned,
            "recipient_ids": list(recipient_ids or []),
        }
        if school_id:
            payload["school_id"] = school_id
        if class_id:
            payload["class_id"] = class_id
        out = await self.client.post_json(
            "messaging", "/api/v1/announcements", token=token,
            json_body=payload, request_headers=request_headers,
        )
        return dict(out or {}) if isinstance(out, dict) else {}


class FinanceServiceGateway:
    """Internal REST adapter for apps/finance (billing, payments, gateway)."""

    def __init__(self, client: GatewayClient | None = None) -> None:
        self.client = client or GatewayClient()

    async def bill_types(
        self, *, token: str, request_headers: Mapping[str, str] | None = None,
    ) -> list[dict[str, Any]]:
        out = await self.client.get_json(
            "finance", "/api/v1/finance/bill-types", token=token,
            request_headers=request_headers,
        )
        return _items(out)

    async def create_bill_type(
        self,
        *,
        token: str,
        school_id: str,
        code: str,
        name: str,
        default_amount: int,
        frequency: str = "monthly",
        request_headers: Mapping[str, str] | None = None,
    ) -> dict[str, Any]:
        out = await self.client.post_json(
            "finance", "/api/v1/finance/bill-types", token=token,
            json_body={
                "school_id": school_id,
                "code": code,
                "name": name,
                "default_amount": default_amount,
                "frequency": frequency,
            },
            request_headers=request_headers,
        )
        return dict(out or {}) if isinstance(out, dict) else {}

    async def bills(
        self,
        *,
        token: str,
        status: str | None = None,
        request_headers: Mapping[str, str] | None = None,
    ) -> list[dict[str, Any]]:
        params = {"status": status} if status else None
        out = await self.client.get_json(
            "finance", "/api/v1/finance/bills", token=token,
            params=params, request_headers=request_headers,
        )
        return _items(out)

    async def payments(
        self,
        *,
        token: str,
        student_bill_id: str | None = None,
        status: str | None = None,
        payment_id: str | None = None,
        request_headers: Mapping[str, str] | None = None,
    ) -> list[dict[str, Any]]:
        params: dict[str, str] = {}
        if student_bill_id:
            params["student_bill_id"] = student_bill_id
        if status:
            params["status"] = status
        if payment_id:
            params["payment_id"] = payment_id
        out = await self.client.get_json(
            "finance", "/api/v1/finance/payments", token=token,
            params=params or None, request_headers=request_headers,
        )
        return _items(out)

    async def summary(
        self, *, token: str, request_headers: Mapping[str, str] | None = None,
    ) -> dict[str, Any]:
        out = await self.client.get_json(
            "finance", "/api/v1/finance/summary", token=token,
            request_headers=request_headers,
        )
        return dict(out or {}) if isinstance(out, dict) else {}

    async def my_bills(
        self,
        *,
        token: str,
        student_id: str | None = None,
        request_headers: Mapping[str, str] | None = None,
    ) -> list[dict[str, Any]]:
        params = {"student_id": student_id} if student_id else None
        out = await self.client.get_json(
            "finance", "/api/v1/finance/my-bills", token=token,
            params=params, request_headers=request_headers,
        )
        return _items(out)

    async def preview_bulk_bills(
        self,
        *,
        token: str,
        school_id: str,
        bill_type_id: str,
        title: str,
        due_date: str,
        period_month: str | None = None,
        request_headers: Mapping[str, str] | None = None,
    ) -> dict[str, Any]:
        body: dict[str, Any] = {
            "school_id": school_id,
            "bill_type_id": bill_type_id,
            "title": title,
            "due_date": due_date,
        }
        if period_month:
            body["period_month"] = period_month
        out = await self.client.post_json(
            "finance", "/api/v1/finance/bills/bulk/preview", token=token,
            json_body=body, request_headers=request_headers,
        )
        return dict(out or {}) if isinstance(out, dict) else {}

    async def generate_bulk_bills(
        self,
        *,
        token: str,
        school_id: str,
        bill_type_id: str,
        title: str,
        due_date: str,
        period_month: str | None = None,
        idempotency_key: str | None = None,
        request_headers: Mapping[str, str] | None = None,
    ) -> dict[str, Any]:
        body: dict[str, Any] = {
            "school_id": school_id,
            "bill_type_id": bill_type_id,
            "title": title,
            "due_date": due_date,
        }
        if period_month:
            body["period_month"] = period_month
        if idempotency_key:
            body["idempotency_key"] = idempotency_key
        out = await self.client.post_json(
            "finance", "/api/v1/finance/bills/bulk/generate", token=token,
            json_body=body, request_headers=request_headers,
        )
        return dict(out or {}) if isinstance(out, dict) else {}

    async def record_payment(
        self,
        *,
        token: str,
        student_bill_id: str,
        amount: int,
        method: str = "transfer",
        reference_no: str | None = None,
        notes: str | None = None,
        request_headers: Mapping[str, str] | None = None,
    ) -> dict[str, Any]:
        body: dict[str, Any] = {"amount": amount, "method": method}
        if reference_no is not None:
            body["reference_no"] = reference_no
        if notes is not None:
            body["notes"] = notes
        out = await self.client.post_json(
            "finance", f"/api/v1/finance/bills/{student_bill_id}/payments",
            token=token, json_body=body, request_headers=request_headers,
        )
        return dict(out or {}) if isinstance(out, dict) else {}

    async def verify_payment(
        self,
        *,
        token: str,
        payment_id: str,
        approve: bool,
        reason: str | None = None,
        request_headers: Mapping[str, str] | None = None,
    ) -> dict[str, Any]:
        out = await self.client.post_json(
            "finance", f"/api/v1/finance/payments/{payment_id}/verify",
            token=token,
            json_body={"approve": approve, "reason": reason or ""},
            request_headers=request_headers,
        )
        return dict(out or {}) if isinstance(out, dict) else {}

    async def void_bill(
        self,
        *,
        token: str,
        student_bill_id: str,
        reason: str,
        request_headers: Mapping[str, str] | None = None,
    ) -> bool:
        out = await self.client.post_json(
            "finance", f"/api/v1/finance/bills/{student_bill_id}/void",
            token=token, json_body={"reason": reason},
            request_headers=request_headers,
        )
        return bool((out or {}).get("ok", True)) if isinstance(out, dict) else True

    async def gateway_settings(
        self, *, token: str, request_headers: Mapping[str, str] | None = None,
    ) -> dict[str, Any]:
        out = await self.client.get_json(
            "finance", "/api/v1/finance/gateway/settings", token=token,
            request_headers=request_headers,
        )
        return dict(out or {}) if isinstance(out, dict) else {}

    async def save_gateway_settings(
        self,
        *,
        token: str,
        environment: str,
        client_key: str,
        server_key: str | None = None,
        merchant_id: str | None = None,
        is_active: bool = True,
        request_headers: Mapping[str, str] | None = None,
    ) -> dict[str, Any]:
        body: dict[str, Any] = {
            "environment": environment,
            "client_key": client_key,
            "is_active": is_active,
        }
        if server_key is not None:
            body["server_key"] = server_key
        if merchant_id is not None:
            body["merchant_id"] = merchant_id
        out = await self.client.put_json(
            "finance", "/api/v1/finance/gateway/settings", token=token,
            json_body=body, request_headers=request_headers,
        )
        return dict(out or {}) if isinstance(out, dict) else {}

    async def test_gateway_connection(
        self, *, token: str, request_headers: Mapping[str, str] | None = None,
    ) -> dict[str, Any]:
        out = await self.client.post_json(
            "finance", "/api/v1/finance/gateway/test", token=token,
            json_body={}, request_headers=request_headers,
        )
        return dict(out or {}) if isinstance(out, dict) else {}

    async def create_payment_link(
        self,
        *,
        token: str,
        student_bill_id: str,
        request_headers: Mapping[str, str] | None = None,
    ) -> dict[str, Any]:
        out = await self.client.post_json(
            "finance", f"/api/v1/finance/bills/{student_bill_id}/payment-link",
            token=token, json_body={}, request_headers=request_headers,
        )
        return dict(out or {}) if isinstance(out, dict) else {}


class CbtServiceGateway:
    """Internal REST adapter for apps/cbt (exams, attempts, proctoring)."""

    def __init__(self, client: GatewayClient | None = None) -> None:
        self.client = client or GatewayClient()

    async def exam_config_defaults(
        self,
        *,
        token: str,
        school_id: str | None = None,
        request_headers: Mapping[str, str] | None = None,
    ) -> dict[str, Any]:
        params = {"school_id": school_id} if school_id else None
        out = await self.client.get_json(
            "cbt", "/api/v1/cbt/config/defaults", token=token,
            params=params, request_headers=request_headers,
        )
        return dict(out or {}) if isinstance(out, dict) else {}

    async def exams(
        self,
        *,
        token: str,
        class_id: str | None = None,
        request_headers: Mapping[str, str] | None = None,
    ) -> list[dict[str, Any]]:
        params = {"class_id": class_id} if class_id else None
        out = await self.client.get_json(
            "cbt", "/api/v1/cbt/exams", token=token,
            params=params, request_headers=request_headers,
        )
        return _items(out)

    async def create_exam(
        self,
        *,
        token: str,
        body: dict[str, Any],
        request_headers: Mapping[str, str] | None = None,
    ) -> dict[str, Any]:
        out = await self.client.post_json(
            "cbt", "/api/v1/cbt/exams", token=token,
            json_body=body, request_headers=request_headers,
        )
        return dict(out or {}) if isinstance(out, dict) else {}

    async def exam_detail(
        self,
        *,
        token: str,
        exam_id: str,
        request_headers: Mapping[str, str] | None = None,
    ) -> dict[str, Any]:
        out = await self.client.get_json(
            "cbt", f"/api/v1/cbt/exams/{exam_id}", token=token,
            request_headers=request_headers,
        )
        return dict(out or {}) if isinstance(out, dict) else {}

    async def delete_exam(
        self,
        *,
        token: str,
        exam_id: str,
        request_headers: Mapping[str, str] | None = None,
    ) -> bool:
        out = await self.client.delete_json(
            "cbt", f"/api/v1/cbt/exams/{exam_id}", token=token,
            request_headers=request_headers,
        )
        return bool((out or {}).get("ok", True)) if isinstance(out, dict) else True

    async def add_exam_question(
        self,
        *,
        token: str,
        exam_id: str,
        prompt: str,
        points: float,
        options: list[dict[str, Any]],
        request_headers: Mapping[str, str] | None = None,
    ) -> dict[str, Any]:
        out = await self.client.post_json(
            "cbt", f"/api/v1/cbt/exams/{exam_id}/questions", token=token,
            json_body={"prompt": prompt, "points": points, "options": options},
            request_headers=request_headers,
        )
        return dict(out or {}) if isinstance(out, dict) else {}

    async def delete_exam_question(
        self,
        *,
        token: str,
        question_id: str,
        request_headers: Mapping[str, str] | None = None,
    ) -> bool:
        out = await self.client.delete_json(
            "cbt", f"/api/v1/cbt/questions/{question_id}", token=token,
            request_headers=request_headers,
        )
        return bool((out or {}).get("ok", True)) if isinstance(out, dict) else True

    async def publish_exam(
        self,
        *,
        token: str,
        exam_id: str,
        request_headers: Mapping[str, str] | None = None,
    ) -> dict[str, Any]:
        out = await self.client.post_json(
            "cbt", f"/api/v1/cbt/exams/{exam_id}/publish", token=token,
            json_body={}, request_headers=request_headers,
        )
        return dict(out or {}) if isinstance(out, dict) else {}

    async def close_exam(
        self,
        *,
        token: str,
        exam_id: str,
        request_headers: Mapping[str, str] | None = None,
    ) -> dict[str, Any]:
        out = await self.client.post_json(
            "cbt", f"/api/v1/cbt/exams/{exam_id}/close", token=token,
            json_body={}, request_headers=request_headers,
        )
        return dict(out or {}) if isinstance(out, dict) else {}

    async def exam_attempts(
        self,
        *,
        token: str,
        exam_id: str,
        request_headers: Mapping[str, str] | None = None,
    ) -> list[dict[str, Any]]:
        out = await self.client.get_json(
            "cbt", f"/api/v1/cbt/exams/{exam_id}/attempts", token=token,
            request_headers=request_headers,
        )
        return _items(out)

    async def exam_attempt_events(
        self,
        *,
        token: str,
        attempt_id: str,
        request_headers: Mapping[str, str] | None = None,
    ) -> list[dict[str, Any]]:
        out = await self.client.get_json(
            "cbt", f"/api/v1/cbt/attempts/{attempt_id}/events", token=token,
            request_headers=request_headers,
        )
        return _items(out)

    async def my_exams(
        self,
        *,
        token: str,
        student_id: str | None = None,
        request_headers: Mapping[str, str] | None = None,
    ) -> list[dict[str, Any]]:
        params = {"student_id": student_id} if student_id else None
        out = await self.client.get_json(
            "cbt", "/api/v1/cbt/my-exams", token=token,
            params=params, request_headers=request_headers,
        )
        return _items(out)

    async def my_exam(
        self,
        *,
        token: str,
        exam_id: str,
        student_id: str | None = None,
        request_headers: Mapping[str, str] | None = None,
    ) -> dict[str, Any]:
        params = {"student_id": student_id} if student_id else None
        out = await self.client.get_json(
            "cbt", f"/api/v1/cbt/my-exams/{exam_id}", token=token,
            params=params, request_headers=request_headers,
        )
        return dict(out or {}) if isinstance(out, dict) else {}

    async def start_exam_attempt(
        self,
        *,
        token: str,
        exam_id: str,
        request_headers: Mapping[str, str] | None = None,
    ) -> dict[str, Any]:
        out = await self.client.post_json(
            "cbt", f"/api/v1/cbt/exams/{exam_id}/attempts", token=token,
            json_body={}, request_headers=request_headers,
        )
        return dict(out or {}) if isinstance(out, dict) else {}

    async def exam_attempt(
        self,
        *,
        token: str,
        attempt_id: str,
        request_headers: Mapping[str, str] | None = None,
    ) -> dict[str, Any]:
        out = await self.client.get_json(
            "cbt", f"/api/v1/cbt/attempts/{attempt_id}", token=token,
            request_headers=request_headers,
        )
        return dict(out or {}) if isinstance(out, dict) else {}

    async def exam_attempt_status(
        self,
        *,
        token: str,
        attempt_id: str,
        request_headers: Mapping[str, str] | None = None,
    ) -> dict[str, Any]:
        out = await self.client.get_json(
            "cbt", f"/api/v1/cbt/attempts/{attempt_id}/status", token=token,
            request_headers=request_headers,
        )
        return dict(out or {}) if isinstance(out, dict) else {}

    async def save_exam_answer(
        self,
        *,
        token: str,
        attempt_id: str,
        question_id: str,
        option_id: str | None = None,
        request_headers: Mapping[str, str] | None = None,
    ) -> dict[str, Any]:
        out = await self.client.post_json(
            "cbt", f"/api/v1/cbt/attempts/{attempt_id}/answers", token=token,
            json_body={"question_id": question_id, "option_id": option_id},
            request_headers=request_headers,
        )
        return dict(out or {}) if isinstance(out, dict) else {}

    async def submit_exam_attempt(
        self,
        *,
        token: str,
        attempt_id: str,
        request_headers: Mapping[str, str] | None = None,
    ) -> dict[str, Any]:
        out = await self.client.post_json(
            "cbt", f"/api/v1/cbt/attempts/{attempt_id}/submit", token=token,
            json_body={}, request_headers=request_headers,
        )
        return dict(out or {}) if isinstance(out, dict) else {}

    async def record_exam_proctor_event(
        self,
        *,
        token: str,
        attempt_id: str,
        event_type: str,
        question_id: str | None = None,
        client_ts: str | None = None,
        detail: str | None = None,
        request_headers: Mapping[str, str] | None = None,
    ) -> dict[str, Any]:
        body: dict[str, Any] = {"event_type": event_type}
        if question_id:
            body["question_id"] = question_id
        if client_ts:
            body["client_ts"] = client_ts
        if detail:
            body["detail"] = detail
        out = await self.client.post_json(
            "cbt", f"/api/v1/cbt/attempts/{attempt_id}/events", token=token,
            json_body=body, request_headers=request_headers,
        )
        return dict(out or {}) if isinstance(out, dict) else {}


class MediaServiceGateway:
    """Internal REST adapter for apps/media (uploads metadata, videos, speech)."""

    def __init__(self, client: GatewayClient | None = None) -> None:
        self.client = client or GatewayClient()

    async def upload_image(
        self,
        *,
        token: str,
        kind: str,
        data_url: str,
        name: str | None = None,
        request_headers: Mapping[str, str] | None = None,
    ) -> dict[str, Any]:
        path = {
            "avatar": "/uploads/avatar",
            "logo": "/uploads/logo",
            "chat": "/uploads/chat",
            "attendance": "/uploads/attendance",
        }.get(kind)
        if path is None:
            raise ValueError(f"upload kind tidak dikenal: {kind}")
        body: dict[str, Any] = {"dataUrl": data_url}
        if name:
            body["name"] = name
        out = await self.client.post_json(
            "media", path, token=token, json_body=body,
            request_headers=request_headers,
        )
        return dict(out or {}) if isinstance(out, dict) else {}

    async def videos(
        self,
        *,
        token: str,
        class_id: str | None = None,
        request_headers: Mapping[str, str] | None = None,
    ) -> list[dict[str, Any]]:
        params = {"class_id": class_id} if class_id else None
        out = await self.client.get_json(
            "media", "/api/v1/media/videos", token=token,
            params=params, request_headers=request_headers,
        )
        return _items(out)

    async def video(
        self,
        *,
        token: str,
        video_id: str,
        request_headers: Mapping[str, str] | None = None,
    ) -> dict[str, Any]:
        out = await self.client.get_json(
            "media", f"/api/v1/media/videos/{video_id}", token=token,
            request_headers=request_headers,
        )
        return dict(out or {}) if isinstance(out, dict) else {}

    async def update_video(
        self,
        *,
        token: str,
        video_id: str,
        title: str | None = None,
        description: str | None = None,
        request_headers: Mapping[str, str] | None = None,
    ) -> dict[str, Any]:
        body: dict[str, Any] = {}
        if title is not None:
            body["title"] = title
        if description is not None:
            body["description"] = description
        out = await self.client.put_json(
            "media", f"/api/v1/media/videos/{video_id}", token=token,
            json_body=body, request_headers=request_headers,
        )
        return dict(out or {}) if isinstance(out, dict) else {}

    async def delete_video(
        self,
        *,
        token: str,
        video_id: str,
        request_headers: Mapping[str, str] | None = None,
    ) -> bool:
        out = await self.client.delete_json(
            "media", f"/api/v1/media/videos/{video_id}", token=token,
            request_headers=request_headers,
        )
        return bool((out or {}).get("ok", True)) if isinstance(out, dict) else True

    async def retry_video(
        self,
        *,
        token: str,
        video_id: str,
        request_headers: Mapping[str, str] | None = None,
    ) -> dict[str, Any]:
        out = await self.client.post_json(
            "media", f"/videos/{video_id}/retry", token=token,
            json_body={}, request_headers=request_headers,
        )
        return dict(out or {}) if isinstance(out, dict) else {}


class AssetServiceGateway:
    """Internal REST adapter for apps/asset (asset metadata + compression)."""

    def __init__(self, client: GatewayClient | None = None) -> None:
        self.client = client or GatewayClient()

    async def asset(
        self,
        *,
        token: str,
        code: str,
        request_headers: Mapping[str, str] | None = None,
    ) -> dict[str, Any]:
        out = await self.client.get_json(
            "asset", f"/api/v1/assets/{code}", token=token,
            request_headers=request_headers,
        )
        return dict(out or {}) if isinstance(out, dict) else {}

    async def compress_asset(
        self,
        *,
        token: str,
        code: str,
        request_headers: Mapping[str, str] | None = None,
    ) -> dict[str, Any]:
        out = await self.client.post_json(
            "asset", f"/api/v1/assets/{code}/compress", token=token,
            json_body={}, request_headers=request_headers,
        )
        return dict(out or {}) if isinstance(out, dict) else {}
