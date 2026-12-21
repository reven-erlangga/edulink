from __future__ import annotations

import re
import uuid
from pathlib import Path
from typing import Any

from graphql import GraphQLError
from sqlalchemy.ext.asyncio import AsyncConnection

from app.domains.tenant.services.scope import Access
from app.features.communications.api.types import ChatAttachmentInput  # noqa: F401
from app.features.communications.infrastructure import repository
from app.services.storage import get_storage

_CHAT_UPLOAD_RE = re.compile(r"^https?://[^/\s]+/uploads/chat/([a-f0-9]{32}\.[a-z0-9]{1,8})$")
_CHAT_OBJECT_RE = re.compile(r"^https?://[^/\s]+/media/object/chat/([a-f0-9]{32}\.[a-z0-9]{1,8})$")




def _validate_chat_attachment(att: ChatAttachmentInput | None) -> dict[str, Any] | None:
    """Lampiran chat wajib menunjuk file yang benar-benar diunggah (MinIO / legacy lokal)."""
    if att is None:
        return None
    url = (att.url or "").strip()
    name = (att.name or "lampiran").strip()[:180] or "lampiran"
    mime = (att.mime or "application/octet-stream").strip().lower()[:120] or "application/octet-stream"
    size = max(0, min(int(att.size or 0), 5 * 1024 * 1024))
    m_obj = _CHAT_OBJECT_RE.match(url)
    if m_obj:
        try:
            exists = get_storage().exists(f"chat/{m_obj.group(1)}")
        except Exception:  # noqa: BLE001
            exists = False
        if not exists:
            raise GraphQLError("File lampiran tidak ditemukan", extensions={"code": "BAD_REQUEST"})
        return {"url": url, "name": name, "mime": mime, "size": size}
    m = _CHAT_UPLOAD_RE.match(url)
    if not m:
        raise GraphQLError("Lampiran tidak valid", extensions={"code": "BAD_REQUEST"})
    chat_dir = Path(__file__).resolve().parents[4] / "uploads" / "chat"
    if not (chat_dir / m.group(1)).is_file():
        raise GraphQLError("File lampiran tidak ditemukan", extensions={"code": "BAD_REQUEST"})
    return {"url": url, "name": name, "mime": mime, "size": size}


def _is_org_admin(access: Access) -> bool:
    return bool(set(access.roles) & {"owner", "admin"})


async def _ensure_room_access(conn: AsyncConnection, access: Access, room_id: str) -> dict[str, Any]:
    row = await repository.fetch_chat_room(conn, room_id)
    if row is None:
        raise GraphQLError("grup tidak ditemukan", extensions={"code": "NOT_FOUND"})
    if uuid.UUID(str(row["school_id"])) not in access.accessible_schools:
        raise GraphQLError("grup di luar scope", extensions={"code": "PERMISSION_DENIED"})
    me = str(access.user_id)
    cid = str(row["class_id"])
    aud = row["audience"]
    roles = set(access.roles)
    ok = False
    if access.has_org_role or "principal" in roles:
        # Monitoring baca-saja kepala sekolah/admin atas grup kelas di sekolahnya.
        ok = True
    if not ok and aud == "parent" and "parent" in roles:
        ok = await repository.exists_parent_guardian_for_class(conn, me, cid)
    if not ok and aud == "student" and "student" in roles:
        ok = await repository.exists_student_for_class(conn, me, cid)
    if not ok and "teacher" in roles:
        ok = await repository.exists_teacher_for_class(conn, me, cid)
    if not ok:
        raise GraphQLError("tidak boleh mengakses grup ini", extensions={"code": "PERMISSION_DENIED"})
    return dict(row)


async def _room_member_ids(conn: AsyncConnection, room: dict[str, Any]) -> list[str]:
    return await repository.fetch_room_member_ids(conn, str(room["class_id"]), room["audience"])


async def _room_title(conn: AsyncConnection, room: dict[str, Any]) -> str:
    name = await repository.fetch_class_name(conn, str(room["class_id"])) or "Kelas"
    return f"{name} · {'Orang Tua' if room['audience'] == 'parent' else 'Siswa'}"
