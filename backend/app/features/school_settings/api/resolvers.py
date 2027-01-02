from __future__ import annotations

import json
import uuid
from datetime import datetime, timezone
from typing import Any

import strawberry
from graphql import GraphQLError
from sqlalchemy.ext.asyncio import AsyncConnection

from app.api.graphql.guards import require_permission
from app.core.permissions import Permission
from app.domains.tenant.services.scope import pinned_session
from app.features.school_settings.api.types import (  # noqa: F401
    AttendanceGeofenceGql,
    AttendanceVoiceConsentGql,
    ConfigSettingType,
    ConsentActivePolicyGql,
    ConsentOverviewGql,
    ConsentRecordGql,
    ConsentSchoolStatusGql,
    GeofenceClassGql,
)
from app.features.school_settings.infrastructure import repository as repo
from app.gateway.adapters import PlatformServiceGateway
from app.gateway.config import domain_enabled
from app.shared.errors import AppError
from app.shared.graphql_ids import gid


def _gw_headers(info: "strawberry.Info") -> dict[str, str]:
    return dict(info.context.request.headers)


def _gw_error(exc: AppError) -> GraphQLError:
    return GraphQLError(exc.message, extensions=exc.to_graphql_extensions())


def _config_from_gw(r: dict[str, Any]) -> ConfigSettingType:
    val = r.get("value")
    default = r.get("default_value")
    desc = r.get("description")
    return ConfigSettingType(
        key=str(r.get("key") or ""),
        value_json=json.dumps(val, ensure_ascii=False),
        scope=str(r.get("scope") or "default"),
        description=str(desc) if desc is not None else None,
        label=str(r.get("label") or r.get("key") or ""),
        group=str(r.get("group") or "Umum"),
        value_type=str(r.get("value_type") or "string"),
        default_value_json=json.dumps(default, ensure_ascii=False),
        allowed_values=list(r["allowed_values"]) if r.get("allowed_values") is not None else None,
        min_value=r.get("min_value"),
        max_value=r.get("max_value"),
        scopes=list(r["scopes"]) if r.get("scopes") is not None else None,
    )


def _geofence_from_gw(r: dict[str, Any]) -> AttendanceGeofenceGql:
    return AttendanceGeofenceGql(
        school_id=gid(r.get("school_id")),
        school_name=str(r.get("school_name") or ""),
        latitude=float(r["latitude"]) if r.get("latitude") is not None else None,
        longitude=float(r["longitude"]) if r.get("longitude") is not None else None,
        radius_m=int(r["radius_m"]) if r.get("radius_m") is not None else None,
        classes=[
            GeofenceClassGql(
                class_id=gid(c.get("class_id")),
                class_name=str(c.get("class_name") or ""),
                room_name=c.get("room_name"),
                latitude=float(c["latitude"]) if c.get("latitude") is not None else None,
                longitude=float(c["longitude"]) if c.get("longitude") is not None else None,
                radius_m=int(c["radius_m"]) if c.get("radius_m") is not None else None,
            )
            for c in (r.get("classes") or [])
        ],
    )


async def _fetch_geofence_payload(conn: AsyncConnection, school_id: str) -> AttendanceGeofenceGql:
    sch = await repo.fetch_school_geofence(conn, school_id)
    if sch is None:
        raise GraphQLError("sekolah tidak ditemukan", extensions={"code": "NOT_FOUND"})
    rows = await repo.fetch_school_classes(conn, school_id)
    return AttendanceGeofenceGql(
        school_id=gid(sch["id"]), school_name=sch["name"],
        latitude=float(sch["latitude"]) if sch["latitude"] is not None else None,
        longitude=float(sch["longitude"]) if sch["longitude"] is not None else None,
        radius_m=int(sch["geofence_radius_m"]) if sch["geofence_radius_m"] is not None else None,
        classes=[GeofenceClassGql(
            class_id=gid(r["id"]), class_name=r["name"], room_name=r["room_name"],
            latitude=float(r["latitude"]) if r["latitude"] is not None else None,
            longitude=float(r["longitude"]) if r["longitude"] is not None else None,
            radius_m=int(r["geofence_radius_m"]) if r["geofence_radius_m"] is not None else None,
        ) for r in rows],
    )


@strawberry.type
class SchoolSettingsQuery:
    @strawberry.field
    async def config_settings(
        self, info: strawberry.Info, school_id: strawberry.ID | None = None
    ) -> list[ConfigSettingType]:
        """Registry + nilai effective sesuai konteks (opsional per sekolah)."""
        ctx = info.context
        access = await ctx.authenticate()
        school: str | None = None
        if school_id is not None:
            try:
                sid = uuid.UUID(str(school_id))
            except ValueError as exc:
                raise GraphQLError(
                    "school_id tidak valid", extensions={"code": "BAD_REQUEST"}
                ) from exc
            if sid not in access.accessible_schools:
                raise GraphQLError(
                    "sekolah di luar scope", extensions={"code": "PERMISSION_DENIED"}
                )
            school = str(sid)
        if domain_enabled("platform") and ctx._token():
            try:
                rows_gw = await PlatformServiceGateway().config_settings(
                    token=ctx._token() or "", school_id=school,
                    request_headers=_gw_headers(info),
                )
            except AppError as exc:
                raise _gw_error(exc) from exc
            return [_config_from_gw(r) for r in rows_gw]
        from app.services.config_repo import SqlConfigRepo

        rows = await SqlConfigRepo(ctx.db).all_effective({
            "organization_id": str(access.organization_id),
            "school_id": school,
        })
        return [
            ConfigSettingType(
                key=r["key"],
                value_json=json.dumps(r["effective_value"], ensure_ascii=False),
                scope=r.get("effective_scope") or "default",
                description=r.get("description"),
                label=r.get("label") or r["key"],
                group=r.get("group") or "Umum",
                value_type=r.get("value_type") or "string",
                default_value_json=json.dumps(r.get("default_value"), ensure_ascii=False),
                allowed_values=list(r["allowed_values"]) if r.get("allowed_values") is not None else None,
                min_value=r.get("min_value"),
                max_value=r.get("max_value"),
                scopes=list(r["scope"]) if r.get("scope") is not None else None,
            )
            for r in rows
        ]
    @strawberry.field
    async def attendance_geofence_settings(
        self, info: strawberry.Info, school_id: strawberry.ID
    ) -> AttendanceGeofenceGql:
        """Titik geofence sekolah + override kelas untuk panel admin (plans/31 §11.4)."""
        ctx = info.context
        access = await ctx.authenticate()
        try:
            sid = uuid.UUID(str(school_id))
        except ValueError as exc:
            raise GraphQLError("school_id tidak valid", extensions={"code": "BAD_REQUEST"}) from exc
        if sid not in access.accessible_schools:
            raise GraphQLError("sekolah di luar scope", extensions={"code": "PERMISSION_DENIED"})
        if domain_enabled("platform") and ctx._token():
            try:
                row_gw = await PlatformServiceGateway().geofence(
                    token=ctx._token() or "", school_id=str(sid),
                    request_headers=_gw_headers(info),
                )
            except AppError as exc:
                raise _gw_error(exc) from exc
            return _geofence_from_gw(row_gw)
        async with pinned_session(ctx.db, access.organization_id, access.accessible_schools) as conn:
            # Admin boleh semua; guru hanya bila mengampu kelas di sekolah ini.
            if Permission.SCHOOL_CONFIG_UPDATE not in access.permissions:
                assigned = await repo.fetch_teacher_school_assignment(conn, str(sid), str(access.user_id))
                if assigned is None:
                    raise GraphQLError("Hanya admin atau guru sekolah ini yang dapat melihat geofence", extensions={"code": "PERMISSION_DENIED"})
            return await _fetch_geofence_payload(conn, str(sid))
    @strawberry.field
    async def attendance_voice_consent(
        self, info: strawberry.Info, school_id: strawberry.ID
    ) -> AttendanceVoiceConsentGql:
        """Status persetujuan kebijakan suara sekolah (plans/31 Fase 4). Baca: admin atau guru sekolah ini."""
        ctx = info.context
        access = await ctx.authenticate()
        try:
            sid = uuid.UUID(str(school_id))
        except ValueError as exc:
            raise GraphQLError("school_id tidak valid", extensions={"code": "BAD_REQUEST"}) from exc
        if sid not in access.accessible_schools:
            raise GraphQLError("sekolah di luar scope", extensions={"code": "PERMISSION_DENIED"})
        if domain_enabled("platform") and ctx._token():
            try:
                row_gw = await PlatformServiceGateway().voice_consent(
                    token=ctx._token() or "", school_id=str(sid),
                    request_headers=_gw_headers(info),
                )
            except AppError as exc:
                raise _gw_error(exc) from exc
            return AttendanceVoiceConsentGql(
                school_id=gid(row_gw.get("school_id") or sid),
                consented=bool(row_gw.get("consented")),
                policy_version=row_gw.get("policy_version"),
                accepted_at=row_gw.get("accepted_at"),
            )
        async with pinned_session(ctx.db, access.organization_id, access.accessible_schools) as conn:
            if Permission.SCHOOL_CONFIG_UPDATE not in access.permissions:
                assigned = await repo.fetch_teacher_school_assignment(conn, str(sid), str(access.user_id))
                if assigned is None:
                    raise GraphQLError("Hanya admin atau guru sekolah ini yang dapat melihat status consent", extensions={"code": "PERMISSION_DENIED"})
            row = await repo.fetch_latest_voice_consent(conn, access.organization_id, sid)
        return AttendanceVoiceConsentGql(
            school_id=gid(sid), consented=row is not None,
            policy_version=row["policy_version"] if row else None,
            accepted_at=row["accepted_at"].isoformat() if row and row["accepted_at"] else None,
        )
    @strawberry.field
    async def consent_overview(
        self, info: strawberry.Info, school_id: strawberry.ID | None = None
    ) -> ConsentOverviewGql:
        """Versi kebijakan aktif + status per sekolah + riwayat consent (Fase E / 1A §11)."""
        ctx = info.context
        access = await ctx.authenticate()
        require_permission(access, Permission.SCHOOL_CONFIG_UPDATE)
        sid: uuid.UUID | None = None
        if school_id is not None:
            try:
                sid = uuid.UUID(str(school_id))
            except ValueError as exc:
                raise GraphQLError("school_id tidak valid", extensions={"code": "BAD_REQUEST"}) from exc
            if sid not in access.accessible_schools:
                raise GraphQLError("sekolah di luar scope", extensions={"code": "PERMISSION_DENIED"})
        if domain_enabled("platform") and ctx._token():
            try:
                out_gw = await PlatformServiceGateway().consent_overview(
                    token=ctx._token() or "", school_id=str(sid) if sid else None,
                    request_headers=_gw_headers(info),
                )
            except AppError as exc:
                raise _gw_error(exc) from exc
            return ConsentOverviewGql(
                records=[
                    ConsentRecordGql(
                        id=gid(r.get("id")),
                        school_id=gid(r.get("school_id")) if r.get("school_id") else None,
                        school_name=r.get("school_name"),
                        user_id=gid(r.get("user_id")),
                        user_name=r.get("user_name"),
                        student_id=gid(r.get("student_id")) if r.get("student_id") else None,
                        student_name=r.get("student_name"),
                        consent_type=str(r.get("consent_type") or ""),
                        policy_version=str(r.get("policy_version") or ""),
                        accepted_at=str(r.get("accepted_at") or ""),
                    )
                    for r in (out_gw.get("records") or [])
                ],
                active_policies=[
                    ConsentActivePolicyGql(
                        consent_type=str(p.get("consent_type") or ""),
                        policy_version=str(p.get("policy_version") or ""),
                        record_count=int(p.get("record_count") or 0),
                        latest_accepted_at=p.get("latest_accepted_at"),
                    )
                    for p in (out_gw.get("active_policies") or [])
                ],
                schools=[
                    ConsentSchoolStatusGql(
                        school_id=gid(s.get("school_id")),
                        school_name=str(s.get("school_name") or ""),
                        consented=bool(s.get("consented")),
                        policy_version=s.get("policy_version"),
                        accepted_at=s.get("accepted_at"),
                        record_count=int(s.get("record_count") or 0),
                    )
                    for s in (out_gw.get("schools") or [])
                ],
                total_records=int(out_gw.get("total_records") or 0),
            )
        async with pinned_session(ctx.db, access.organization_id, access.accessible_schools) as conn:
            schools = await repo.fetch_accessible_schools(
                conn, access.organization_id, [sid] if sid else list(access.accessible_schools)
            )
            rows = await repo.fetch_consent_records(
                conn, access.organization_id, sid, list(access.accessible_schools)
            )
        records = [
            ConsentRecordGql(
                id=gid(r["id"]),
                school_id=gid(r["resolved_school_id"]) if r["resolved_school_id"] else None,
                school_name=r["school_name"],
                user_id=gid(r["user_id"]), user_name=r["user_name"],
                student_id=gid(r["student_id"]) if r["student_id"] else None,
                student_name=r["student_name"],
                consent_type=r["consent_type"], policy_version=r["policy_version"],
                accepted_at=r["accepted_at"].isoformat() if r["accepted_at"] else "",
            )
            for r in rows
        ]
        by_type: dict[str, dict[str, Any]] = {}
        for r in rows:  # rows sudah DESC per accepted_at
            entry = by_type.setdefault(r["consent_type"], {
                "policy_version": r["policy_version"], "count": 0,
                "latest": r["accepted_at"].isoformat() if r["accepted_at"] else None,
            })
            entry["count"] += 1
        active = [
            ConsentActivePolicyGql(
                consent_type=t, policy_version=e["policy_version"],
                record_count=e["count"], latest_accepted_at=e["latest"],
            )
            for t, e in sorted(by_type.items())
        ]
        statuses: list[ConsentSchoolStatusGql] = []
        for sch in schools:
            mine = [r for r in rows if str(r["resolved_school_id"]) == str(sch["id"])]
            voice = next((r for r in mine if r["consent_type"] == "attendance_voice_policy"), None)
            statuses.append(ConsentSchoolStatusGql(
                school_id=gid(sch["id"]), school_name=sch["name"],
                consented=voice is not None,
                policy_version=voice["policy_version"] if voice else None,
                accepted_at=voice["accepted_at"].isoformat() if voice and voice["accepted_at"] else None,
                record_count=len(mine),
            ))
        return ConsentOverviewGql(records=records, active_policies=active, schools=statuses, total_records=len(rows))


@strawberry.type
class SchoolSettingsMutation:
    @strawberry.mutation
    async def set_config_setting(
        self,
        info: strawberry.Info,
        key: str,
        value_json: str,
        scope_type: str = "organization",
        school_id: strawberry.ID | None = None,
    ) -> ConfigSettingType:
        """Simpan override config level organisasi atau sekolah (plans/17)."""
        from app.services.config import ConfigError, _coerce

        ctx = info.context
        access = await ctx.authenticate()
        scope = (scope_type or "organization").strip()
        if scope not in ("organization", "school"):
            raise GraphQLError(
                "scope harus organization atau school", extensions={"code": "BAD_REQUEST"}
            )
        require_permission(
            access,
            Permission.ORG_CONFIG_UPDATE if scope == "organization" else Permission.SCHOOL_CONFIG_UPDATE,
        )
        sid: uuid.UUID | None = None
        if scope == "school":
            if school_id is None:
                raise GraphQLError(
                    "school_id wajib untuk scope school", extensions={"code": "BAD_REQUEST"}
                )
            try:
                sid = uuid.UUID(str(school_id))
            except ValueError as exc:
                raise GraphQLError(
                    "school_id tidak valid", extensions={"code": "BAD_REQUEST"}
                ) from exc
            if sid not in access.accessible_schools:
                raise GraphQLError(
                    "sekolah di luar scope", extensions={"code": "PERMISSION_DENIED"}
                )
        try:
            raw_value = json.loads(value_json)
        except (TypeError, ValueError) as exc:
            raise GraphQLError(
                "value_json harus JSON yang valid", extensions={"code": "BAD_REQUEST"}
            ) from exc
        if domain_enabled("platform") and ctx._token():
            try:
                row_gw = await PlatformServiceGateway().set_config_setting(
                    token=ctx._token() or "", key=key, value=raw_value,
                    scope=scope, school_id=str(sid) if sid else None,
                    request_headers=_gw_headers(info),
                )
            except AppError as exc:
                raise _gw_error(exc) from exc
            if not row_gw.get("key"):
                row_gw = {"key": key, "value": raw_value, "scope": scope, **row_gw}
            return _config_from_gw(row_gw)
        engine = ctx.db
        async with pinned_session(engine, access.organization_id, access.accessible_schools) as conn:
            reg = await repo.fetch_config_registry(conn, key)
            if reg is None:
                raise GraphQLError(
                    f"key `{key}` tidak terdaftar", extensions={"code": "NOT_FOUND"}
                )
            allowed_scopes = list(reg["scope"] or [])
            if scope not in allowed_scopes:
                raise GraphQLError(
                    f"scope `{scope}` tidak mengizinkan key ini (scope: {allowed_scopes})",
                    extensions={"code": "BAD_REQUEST"},
                )
            try:
                parsed = _coerce(
                    reg["value_type"],
                    raw_value,
                    list(reg["allowed_values"]) if reg["allowed_values"] is not None else None,
                    reg["min_value"],
                    reg["max_value"],
                )
            except ConfigError as exc:
                raise GraphQLError(
                    str(exc), extensions={"code": "BAD_REQUEST"}
                ) from exc
            value_text = json.dumps(parsed, ensure_ascii=False)
            params = {
                "k": key, "st": scope, "org": str(access.organization_id),
                "sid": str(sid) if sid else None, "v": value_text, "u": str(access.user_id),
            }
            updated = await repo.update_config_override(conn, params)
            if updated is None:
                await repo.insert_config_override(conn, params)
            await conn.commit()
        from app.domains.tenant.services import audit as _audit

        audit_after: dict[str, Any] = {"key": key, "scope": scope}
        if not reg["is_sensitive"]:
            audit_after["value"] = parsed
        _audit.audit(
            action="config.update",
            actor_user_id=access.user_id,
            organization_id=access.organization_id,
            school_id=sid,
            entity_type="config_overrides",
            after=audit_after,
        )
        return ConfigSettingType(
            key=key,
            value_json=json.dumps(parsed, ensure_ascii=False),
            scope=scope,
            description=reg["description"],
            label=reg["label"] or key,
            group=reg["group"] or "Umum",
            value_type=reg["value_type"],
            default_value_json=json.dumps(reg["default_value"], ensure_ascii=False),
            allowed_values=list(reg["allowed_values"]) if reg["allowed_values"] is not None else None,
            min_value=reg["min_value"],
            max_value=reg["max_value"],
            scopes=allowed_scopes,
        )
    @strawberry.mutation
    async def set_school_geofence(
        self, info: strawberry.Info, school_id: strawberry.ID,
        latitude: float | None = None, longitude: float | None = None,
        radius_m: int | None = None,
    ) -> AttendanceGeofenceGql:
        ctx = info.context
        access = await ctx.authenticate()
        require_permission(access, Permission.SCHOOL_CONFIG_UPDATE)
        from app.domains.tenant.services.geo import valid_coordinates

        try:
            sid = uuid.UUID(str(school_id))
        except ValueError as exc:
            raise GraphQLError("school_id tidak valid", extensions={"code": "BAD_REQUEST"}) from exc
        if sid not in access.accessible_schools:
            raise GraphQLError("sekolah di luar scope", extensions={"code": "PERMISSION_DENIED"})
        if (latitude is None) != (longitude is None):
            raise GraphQLError(
                "latitude dan longitude harus diisi bersamaan atau dikosongkan", extensions={"code": "BAD_REQUEST"})
        if latitude is not None and not valid_coordinates(latitude, longitude):
            raise GraphQLError("Koordinat tidak valid", extensions={"code": "BAD_REQUEST"})
        if radius_m is not None and not (10 <= int(radius_m) <= 5000):
            raise GraphQLError("radius_m harus 10–5000", extensions={"code": "BAD_REQUEST"})
        if domain_enabled("platform") and ctx._token():
            try:
                row_gw = await PlatformServiceGateway().set_school_geofence(
                    token=ctx._token() or "", school_id=str(sid),
                    latitude=latitude, longitude=longitude, radius_m=radius_m,
                    request_headers=_gw_headers(info),
                )
            except AppError as exc:
                raise _gw_error(exc) from exc
            return _geofence_from_gw(row_gw)
        async with pinned_session(ctx.db, access.organization_id, access.accessible_schools) as conn:
            exists = await repo.school_exists(conn, str(sid))
            if exists is None:
                raise GraphQLError("sekolah tidak ditemukan", extensions={"code": "NOT_FOUND"})
            await repo.update_school_geofence(
                conn, latitude=latitude, longitude=longitude,
                radius_m=int(radius_m) if radius_m is not None else None, school_id=str(sid),
            )
            await conn.commit()
        from app.domains.tenant.services import audit as _audit
        _audit.audit(
            action="attendance.geofence.update", actor_user_id=access.user_id,
            organization_id=access.organization_id, school_id=sid,
            entity_type="schools", entity_id=sid,
            after={"scope": "school", "has_point": latitude is not None, "radius_m": radius_m},
        )
        async with pinned_session(ctx.db, access.organization_id, access.accessible_schools) as conn:
            return await _fetch_geofence_payload(conn, str(sid))
    @strawberry.mutation
    async def set_class_geofence(
        self, info: strawberry.Info, class_id: strawberry.ID,
        room_name: str | None = None,
        latitude: float | None = None, longitude: float | None = None,
        radius_m: int | None = None,
    ) -> GeofenceClassGql:
        ctx = info.context
        access = await ctx.authenticate()
        # Admin sekolah boleh semua kelas; guru hanya kelas yang diampu/di-wali.
        if Permission.SCHOOL_CONFIG_UPDATE not in access.permissions:
            async with pinned_session(ctx.db, access.organization_id, access.accessible_schools) as _conn:
                assigned = await repo.fetch_teacher_class_assignment(_conn, str(class_id), str(access.user_id))
            if assigned is None:
                raise GraphQLError("Hanya admin atau guru kelas ini yang dapat mengatur geofence", extensions={"code": "PERMISSION_DENIED"})
        from app.domains.tenant.services.geo import valid_coordinates

        try:
            cid = uuid.UUID(str(class_id))
        except ValueError as exc:
            raise GraphQLError("class_id tidak valid", extensions={"code": "BAD_REQUEST"}) from exc
        if (latitude is None) != (longitude is None):
            raise GraphQLError(
                "latitude dan longitude harus diisi bersamaan atau dikosongkan", extensions={"code": "BAD_REQUEST"})
        if latitude is not None and not valid_coordinates(latitude, longitude):
            raise GraphQLError("Koordinat tidak valid", extensions={"code": "BAD_REQUEST"})
        if radius_m is not None and not (10 <= int(radius_m) <= 5000):
            raise GraphQLError("radius_m harus 10–5000", extensions={"code": "BAD_REQUEST"})
        room = (room_name or "").strip()[:120] or None
        if domain_enabled("platform") and ctx._token():
            try:
                row_gw = await PlatformServiceGateway().set_class_geofence(
                    token=ctx._token() or "", class_id=str(cid), room_name=room,
                    latitude=latitude, longitude=longitude, radius_m=radius_m,
                    request_headers=_gw_headers(info),
                )
            except AppError as exc:
                raise _gw_error(exc) from exc
            return GeofenceClassGql(
                class_id=gid(row_gw.get("class_id") or cid),
                class_name=str(row_gw.get("class_name") or ""),
                room_name=row_gw.get("room_name") or room,
                latitude=float(row_gw["latitude"]) if row_gw.get("latitude") is not None else latitude,
                longitude=float(row_gw["longitude"]) if row_gw.get("longitude") is not None else longitude,
                radius_m=int(row_gw["radius_m"]) if row_gw.get("radius_m") is not None else radius_m,
            )
        async with pinned_session(ctx.db, access.organization_id, access.accessible_schools) as conn:
            cls = await repo.fetch_class_for_geofence(conn, str(cid))
            if cls is None or uuid.UUID(str(cls["school_id"])) not in access.accessible_schools:
                raise GraphQLError("kelas tidak ditemukan", extensions={"code": "NOT_FOUND"})
            await repo.update_class_geofence(
                conn, room=room, latitude=latitude, longitude=longitude,
                radius_m=int(radius_m) if radius_m is not None else None, class_id=str(cid),
            )
            await conn.commit()
        from app.domains.tenant.services import audit as _audit
        _audit.audit(
            action="attendance.geofence.update", actor_user_id=access.user_id,
            organization_id=access.organization_id, school_id=uuid.UUID(str(cls["school_id"])),
            entity_type="classes", entity_id=cid,
            after={"scope": "class", "has_point": latitude is not None, "radius_m": radius_m},
        )
        return GeofenceClassGql(
            class_id=gid(cid), class_name=cls["name"], room_name=room,
            latitude=latitude, longitude=longitude, radius_m=int(radius_m) if radius_m is not None else None,
        )
    @strawberry.mutation
    async def record_school_consent(
        self, info: strawberry.Info, school_id: strawberry.ID, policy_version: str = "v1"
    ) -> AttendanceVoiceConsentGql:
        """Catat persetujuan kebijakan privasi suara tingkat sekolah (admin sekolah)."""
        ctx = info.context
        access = await ctx.authenticate()
        try:
            sid = uuid.UUID(str(school_id))
        except ValueError as exc:
            raise GraphQLError("school_id tidak valid", extensions={"code": "BAD_REQUEST"}) from exc
        if sid not in access.accessible_schools:
            raise GraphQLError("sekolah di luar scope", extensions={"code": "PERMISSION_DENIED"})
        # Admin sekolah, atau guru yang mengampu kelas di sekolah ini (dari teacher app).
        if Permission.SCHOOL_CONFIG_UPDATE not in access.permissions:
            async with pinned_session(ctx.db, access.organization_id, access.accessible_schools) as _conn:
                assigned = await repo.fetch_teacher_school_assignment(_conn, str(sid), str(access.user_id))
            if assigned is None:
                raise GraphQLError("Hanya admin atau guru sekolah ini yang dapat mencatat consent", extensions={"code": "PERMISSION_DENIED"})
        pv = (policy_version or "").strip()[:30]
        if not pv:
            raise GraphQLError("policy_version wajib diisi", extensions={"code": "BAD_REQUEST"})
        if domain_enabled("platform") and ctx._token():
            try:
                row_gw = await PlatformServiceGateway().record_school_consent(
                    token=ctx._token() or "", school_id=str(sid), policy_version=pv,
                    request_headers=_gw_headers(info),
                )
            except AppError as exc:
                raise _gw_error(exc) from exc
            return AttendanceVoiceConsentGql(
                school_id=gid(row_gw.get("school_id") or sid),
                consented=bool(row_gw.get("consented", True)),
                policy_version=str(row_gw.get("policy_version") or pv),
                accepted_at=row_gw.get("accepted_at") or datetime.now(timezone.utc).isoformat(),
            )
        async with pinned_session(ctx.db, access.organization_id, access.accessible_schools) as conn:
            await repo.insert_school_consent(
                conn, consent_id=str(uuid.uuid4()), organization_id=access.organization_id,
                school_id=sid, user_id=access.user_id, policy_version=pv,
            )
            await conn.commit()
        from app.domains.tenant.services import audit as _audit
        _audit.audit(
            action="attendance.voice.consent", actor_user_id=access.user_id,
            organization_id=access.organization_id, school_id=sid,
            entity_type="schools", entity_id=sid, after={"policy_version": pv},
        )
        return AttendanceVoiceConsentGql(
            school_id=gid(sid), consented=True, policy_version=pv,
            accepted_at=datetime.now(timezone.utc).isoformat(),
        )
    @strawberry.mutation
    async def record_consent(
        self,
        info: strawberry.Info,
        consent_type: str,
        policy_version: str,
        student_id: strawberry.ID | None = None,
    ) -> bool:
        ctx = info.context
        access = await ctx.authenticate()
        if domain_enabled("platform") and ctx._token():
            try:
                return await PlatformServiceGateway().record_consent(
                    token=ctx._token() or "", consent_type=consent_type,
                    policy_version=policy_version,
                    student_id=str(student_id) if student_id else None,
                    request_headers=_gw_headers(info),
                )
            except AppError as exc:
                raise _gw_error(exc) from exc
        async with pinned_session(ctx.db, access.organization_id, access.accessible_schools) as conn:
            await repo.insert_consent(
                conn, consent_id=str(uuid.uuid4()), organization_id=access.organization_id,
                user_id=access.user_id, student_id=student_id,
                consent_type=consent_type, policy_version=policy_version,
            )
            await conn.commit()
        return True
