"""Helper attendance — murni/orchestration; semua SQL tinggal di repository.py."""
from __future__ import annotations

import uuid
from collections.abc import Mapping
from datetime import datetime, timedelta, timezone
from typing import Any
from uuid import UUID

from graphql import GraphQLError
from sqlalchemy.ext.asyncio import AsyncConnection

from app.domains.tenant.services.scope import Access, pinned_session
from app.features.attendance.api.types import (
    AttendanceAttachmentType,
    AttendanceHistoryType,
    AttendanceSessionType,
)
from app.features.attendance.infrastructure import repository as _repo
from app.features.attendance.services.rules import edit_requires_reason, session_phase
from app.shared.context import TenantContext
from app.shared.graphql_ids import gid, gid_opt


def _iso(v: Any) -> str | None:
    return v.isoformat() if v is not None else None


def _att_session_obj(r: Mapping[str, Any], *, now: datetime | None = None) -> AttendanceSessionType:
    period_start = r.get("period_start_at")
    period_end = r.get("period_end_at")
    if period_start is not None and period_start.tzinfo is None:
        period_start = period_start.replace(tzinfo=timezone.utc)
    if period_end is not None and period_end.tzinfo is None:
        period_end = period_end.replace(tzinfo=timezone.utc)
    submitted = r.get("submitted_at")
    if submitted is not None and submitted.tzinfo is None:
        submitted = submitted.replace(tzinfo=timezone.utc)
    now_dt = now or datetime.now(timezone.utc)
    return AttendanceSessionType(
        id=gid(r["id"]), class_id=gid(r["class_id"]),
        subject_id=gid_opt(r["subject_id"]) if r["subject_id"] else None,
        session_date=str(r["session_date"]), status=str(r["status"] or "draft"),
        checkin_enabled=bool(r["checkin_enabled"]),
        checkin_mode=str(r["checkin_mode"] or "manual"),
        checkin_deadline=_iso(r["checkin_deadline"]),
        opened_at=_iso(r["opened_at"]),
        closed_at=_iso(r["closed_at"]),
        checkin_count=int(r["checkin_count"] or 0),
        geo_lat=float(r["geo_lat"]) if r["geo_lat"] is not None else None,
        geo_lng=float(r["geo_lng"]) if r["geo_lng"] is not None else None,
        geo_radius_m=int(r["geo_radius_m"]) if r["geo_radius_m"] is not None else None,
        timetable_slot_id=gid_opt(r.get("timetable_slot_id")),
        period_start_at=_iso(period_start),
        period_end_at=_iso(period_end),
        submitted_at=_iso(submitted),
        class_name=r.get("class_name"),
        subject_name=r.get("subject_name"),
        phase=session_phase(now_dt, period_start, period_end),
        edit_requires_reason=edit_requires_reason(now_dt, period_end, submitted),
    )


def _att_attachment_obj(r: Mapping[str, Any]) -> AttendanceAttachmentType:
    from app.core.config import settings

    base = (settings().public_base_url or "").rstrip("/")
    # URL stabil untuk objek media; fallback path relatif dapat diawali client.
    key = str(r.get("storage_key") or "")
    return AttendanceAttachmentType(
        id=gid(r["id"]),
        record_id=gid(r["record_id"]),
        storage_key=key,
        url=f"{base}/media/object/{key}" if base and key else f"/media/object/{key}",
        file_name=r.get("file_name"),
        mime_type=r.get("mime_type"),
        size_bytes=int(r["size_bytes"]) if r.get("size_bytes") is not None else None,
        created_at=_iso(r.get("created_at")),
    )


def _att_history_obj(r: Mapping[str, Any]) -> AttendanceHistoryType:
    meta = r.get("meta")
    if isinstance(meta, str):
        try:
            import json as _json

            meta = _json.loads(meta)
        except ValueError:
            meta = {}
    meta_map = meta if isinstance(meta, dict) else {}
    changes = r.get("changes")
    if not isinstance(changes, str):
        import json as _json2

        changes = _json2.dumps(changes or {}, ensure_ascii=False, default=str)
    meta_json = meta if isinstance(meta, str) else None
    if meta_json is None:
        import json as _json3

        meta_json = _json3.dumps(meta_map, ensure_ascii=False, default=str)
    reason = meta_map.get("reason")
    return AttendanceHistoryType(
        id=gid(r["id"]),
        model_type=str(r["model_type"]),
        model_id=gid(r["model_id"]),
        action=str(r["action"]),
        changes_json=changes,
        meta_json=meta_json,
        reason=str(reason) if reason else None,
        actor_user_id=gid_opt(r.get("actor_user_id")),
        created_at=_iso(r.get("created_at")),
    )


async def _att_fetch_session(conn: AsyncConnection, session_id: str | UUID) -> AttendanceSessionType | None:
    row = await _repo.fetch_session_row(conn, session_id)
    return _att_session_obj(row) if row else None


async def _att_fetch_raw(conn: AsyncConnection, session_id: str | UUID) -> dict[str, Any] | None:
    return await _repo.fetch_session_raw(conn, session_id)


async def _att_class_access(conn: AsyncConnection, access: Access, class_id: str | UUID) -> dict[str, Any]:
    """Kelas dalam scope sekolah & guru berhak (pengampu/wali/admin sekolah)."""
    cls = await _repo.fetch_class_row(conn, class_id)
    if cls is None or uuid.UUID(str(cls["school_id"])) not in access.accessible_schools:
        raise GraphQLError(
            "Kelas tidak ditemukan / di luar scope", extensions={"code": "NOT_FOUND"}
        )
    roles = set(access.roles)
    if not (access.has_org_role or "principal" in roles):
        assigned = await _repo.fetch_class_assignment(conn, class_id, access.user_id)
        if assigned is None:
            raise GraphQLError(
                "Bukan guru kelas ini", extensions={"code": "PERMISSION_DENIED"}
            )
    return dict(cls)


async def _att_cfg(ctx: TenantContext, access: Access, school_id: str | UUID | None, keys: list[str]) -> dict[str, Any]:
    from app.services.config import ConfigContext, ConfigError, make_service
    from app.services.config_repo import SqlConfigRepo

    svc = make_service(SqlConfigRepo(ctx.db))
    c = ConfigContext(
        organization_id=str(access.organization_id),
        school_id=str(school_id) if school_id else None,
    )
    out: dict[str, Any] = {}
    for key in keys:
        try:
            out[key] = await svc.resolve(c, key)
        except ConfigError as exc:
            raise GraphQLError(
                f"Konfigurasi presensi belum lengkap: {exc}", extensions={"code": "PRECONDITION_FAILED"}
            ) from exc
    return out


async def _att_activate_checkin(conn: AsyncConnection, ctx: TenantContext, access: Access, session: dict[str, Any] | None, mode: str, now: datetime) -> dict[str, Any]:
    """Aktifkan/perpanjang jendela check-in (QR / Push / keduanya) pada sesi draft."""
    if session is None:
        raise GraphQLError("sesi tidak ditemukan", extensions={"code": "NOT_FOUND"})
    if str(session.get("status") or "draft") != "draft":
        raise GraphQLError(
            "Sesi presensi sudah dikunci", extensions={"code": "PRECONDITION_FAILED"}
        )
    mode_n = (mode or "qr").strip().lower()
    if mode_n not in ("qr", "push", "both"):
        raise GraphQLError(
            "mode check-in harus qr, push, atau both", extensions={"code": "BAD_REQUEST"}
        )
    cls = await _att_class_access(conn, access, session["class_id"])
    school_id = str(session["school_id"])
    cfg = await _att_cfg(ctx, access, school_id, [
        "attendance.checkin_enabled",
        "attendance.qr_rotation_seconds",
        "attendance.checkin_window_minutes",
        "attendance.geofence_enabled",
        "attendance.geofence_radius_m",
        "attendance.geofence_required_for_checkin",
        "attendance.push_checkin_enabled",
    ])
    if not bool(cfg["attendance.checkin_enabled"]):
        raise GraphQLError(
            "Check-in siswa belum diaktifkan untuk sekolah ini",
            extensions={"code": "PRECONDITION_FAILED"},
        )
    if mode_n in ("push", "both") and not bool(cfg["attendance.push_checkin_enabled"]):
        raise GraphQLError(
            "Check-in push belum diaktifkan untuk sekolah ini",
            extensions={"code": "PRECONDITION_FAILED"},
        )
    prev_deadline = session.get("checkin_deadline")
    if prev_deadline is not None and prev_deadline.tzinfo is None:
        prev_deadline = prev_deadline.replace(tzinfo=timezone.utc)
    was_push_active = (
        bool(session.get("checkin_enabled"))
        and str(session.get("checkin_mode") or "manual") in ("push", "both")
        and prev_deadline is not None
        and prev_deadline > now
    )
    notify_students = mode_n in ("push", "both") and not was_push_active
    sch = await _repo.fetch_school_geo(conn, school_id)
    geo_enabled = bool(cfg["attendance.geofence_enabled"])
    geo_required = geo_enabled and bool(cfg["attendance.geofence_required_for_checkin"])
    c_lat, c_lng = cls.get("latitude"), cls.get("longitude")
    s_lat, s_lng = sch.get("latitude"), sch.get("longitude")
    geo_lat: float | None
    geo_lng: float | None
    if c_lat is not None and c_lng is not None:
        geo_lat, geo_lng = float(c_lat), float(c_lng)
    elif s_lat is not None and s_lng is not None:
        geo_lat, geo_lng = float(s_lat), float(s_lng)
    else:
        geo_lat = geo_lng = None
    radius = cls.get("geofence_radius_m") or sch.get("geofence_radius_m") or int(cfg["attendance.geofence_radius_m"])
    if geo_enabled and geo_required and (geo_lat is None or geo_lng is None):
        raise GraphQLError(
            "Titik lokasi sekolah/kelas belum diatur untuk geofence",
            extensions={"code": "PRECONDITION_FAILED"},
        )
    rotation = int(cfg["attendance.qr_rotation_seconds"])
    if rotation <= 0:
        rotation = 20
    window_min = max(1, int(cfg["attendance.checkin_window_minutes"]))
    deadline = now + timedelta(minutes=window_min)
    from app.domains.tenant.services.attendance_qr import new_qr_secret

    secret = new_qr_secret()
    await _repo.update_session_checkin(
        conn,
        now=now, user_id=str(access.user_id), deadline=deadline, secret=secret,
        rotation=rotation,
        geo_lat=geo_lat if geo_enabled else None,
        geo_lng=geo_lng if geo_enabled else None,
        geo_radius_m=int(radius) if geo_enabled and geo_lat is not None else None,
        mode=mode_n, session_id=str(session["id"]),
    )
    return {
        "deadline": deadline, "rotation_seconds": rotation, "mode": mode_n,
        "class_id": str(session["class_id"]), "class_name": str(cls["name"]),
        "notify_students": notify_students,
    }


async def _notify_attendance_push(
    ctx: TenantContext, access: Access, session_id: str | UUID, class_id: str, class_name: str, deadline: datetime
) -> int:
    """Kirim Web Push check-in ke siswa kelas yang punya subscription (best-effort)."""
    from zoneinfo import ZoneInfo

    from app.services.push import schedule_push

    async with pinned_session(ctx.db, access.organization_id, access.accessible_schools) as conn:
        subs = await _repo.fetch_push_subscriptions(conn, class_id)
        tz_name = await _repo.fetch_school_timezone_for_session(conn, session_id)
    if not subs:
        return 0
    try:
        local = deadline.astimezone(ZoneInfo(str(tz_name)))
    except Exception:  # noqa: BLE001
        local = deadline
    title = f"Presensi dibuka · {class_name}"
    body = f"Tap untuk check-in kehadiran (berlaku s.d. {local.strftime('%H:%M')})."
    schedule_push(subs, title, body, f"/attendance/checkin/{session_id}")
    return len(subs)
