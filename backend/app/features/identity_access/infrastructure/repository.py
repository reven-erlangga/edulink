"""Repository feature identity_access — semua SQL feature ini tinggal di sini (plans/33 §4)."""
from __future__ import annotations

import uuid
from collections.abc import Sequence
from typing import Any

from sqlalchemy import text as sa_text
from sqlalchemy.ext.asyncio import AsyncConnection

# --- async (pinned_session / owner async engine) ---


async def fetch_me_profile(conn: AsyncConnection, user_id: Any) -> dict[str, Any] | None:
    row = (await conn.execute(
        sa_text("SELECT full_name, email, phone, photo_url FROM users WHERE id = :u"),
        {"u": str(user_id)},
    )).mappings().first()
    return dict(row) if row is not None else None


async def fetch_users(
    conn: AsyncConnection,
    organization_id: Any,
    search: str | None = None,
    status: str | None = None,
    limit: int = 50,
    offset: int = 0,
) -> Sequence[Any]:
    params: dict[str, Any] = {"o": str(organization_id), "lim": limit, "off": offset}
    where = ["u.organization_id = :o"]
    if search:
        where.append("(u.full_name ILIKE :pat OR u.email ILIKE :pat)")
        params["pat"] = f"%{search}%"
    if status == "active":
        where.append("u.is_active IS TRUE")
    elif status == "inactive":
        where.append("u.is_active IS FALSE")
    sql = (
        "SELECT u.id, u.full_name, u.email, u.phone, u.is_active, "
        "COALESCE(string_agg(ur.role || ':' || COALESCE(ur.school_id::text,''), ','), '') AS roles "
        "FROM users u LEFT JOIN user_roles ur ON ur.user_id = u.id AND ur.is_active "
        "WHERE " + " AND ".join(where) + " "
        "GROUP BY u.id ORDER BY u.full_name LIMIT :lim OFFSET :off"
    )
    return (await conn.execute(sa_text(sql), params)).all()


async def fetch_invitations(
    conn: AsyncConnection,
    organization_id: Any,
    status: str | None = None,
) -> Sequence[Any]:
    params: dict[str, Any] = {"o": str(organization_id)}
    where = ["organization_id = :o"]
    if status:
        where.append("status = :st")
        params["st"] = status
    sql = (
        "SELECT id, full_name, email, phone, role, school_id, status, expires_at, created_at "
        "FROM user_invitations WHERE " + " AND ".join(where) + " ORDER BY created_at DESC LIMIT 200"
    )
    return (await conn.execute(sa_text(sql), params)).all()


async def fetch_audit_logs(
    conn: AsyncConnection,
    user_id: Any = None,
    limit: int = 50,
) -> Sequence[Any]:
    params: dict[str, Any] = {"lim": min(limit, 200)}
    where = "TRUE"
    if user_id:
        where = "(actor_user_id = :u OR entity_id = :u)"
        params["u"] = str(user_id)
    rows = (await conn.execute(
        sa_text(
            f"SELECT action, actor_user_id, entity_type, created_at FROM audit_logs "
            f"WHERE {where} ORDER BY created_at DESC LIMIT :lim"
        ),
        params,
    )).all()
    return rows


async def update_my_profile_fields(
    conn: AsyncConnection,
    user_id: Any,
    updates: dict[str, str | None],
) -> None:
    sets = ", ".join(f"{col} = :{col}" for col in updates)
    await conn.execute(
        sa_text(f"UPDATE users SET {sets} WHERE id = :u"),
        {**updates, "u": str(user_id)},
    )


async def fetch_user_email_name(conn: AsyncConnection, user_id: Any) -> dict[str, Any] | None:
    row = (await conn.execute(
        sa_text("SELECT email, full_name FROM users WHERE id = :u"),
        {"u": str(user_id)},
    )).mappings().first()
    return dict(row) if row is not None else None


async def fetch_organization_name(conn: AsyncConnection, organization_id: Any) -> Any:
    return (await conn.execute(
        sa_text("SELECT name FROM organizations WHERE id = :o"),
        {"o": str(organization_id)},
    )).scalar()


async def exists_user_by_email(conn: AsyncConnection, organization_id: Any, email: str) -> Any:
    return (await conn.execute(
        sa_text("SELECT 1 FROM users WHERE organization_id = :o AND lower(email) = :e"),
        {"o": str(organization_id), "e": email},
    )).scalar()


async def exists_user_by_phone(conn: AsyncConnection, organization_id: Any, phone: str) -> Any:
    return (await conn.execute(
        sa_text("SELECT 1 FROM users WHERE organization_id = :o AND phone = :p"),
        {"o": str(organization_id), "p": phone},
    )).scalar()


async def exists_pending_invitation_by_email(
    conn: AsyncConnection, organization_id: Any, email: str
) -> Any:
    return (await conn.execute(
        sa_text("SELECT 1 FROM user_invitations WHERE organization_id = :o AND lower(email) = :e AND status = 'pending'"),
        {"o": str(organization_id), "e": email},
    )).scalar()


async def insert_invitation(
    conn: AsyncConnection,
    *,
    inv_id: uuid.UUID,
    organization_id: Any,
    school_id: Any,
    full_name: str,
    email: str,
    phone: str | None,
    role: str,
    token: str,
    expires: Any,
    invited_by: Any,
) -> None:
    await conn.execute(
        sa_text(
            "INSERT INTO user_invitations "
            "(id, organization_id, school_id, full_name, email, phone, role, token, expires_at, invited_by) "
            "VALUES (:id, :o, :s, :n, :e, :p, :r, :t, :exp, :by)"
        ),
        {"id": inv_id, "o": str(organization_id), "s": str(school_id) if school_id else None,
         "n": full_name, "e": email, "p": phone,
         "r": role, "t": token, "exp": expires, "by": str(invited_by)},
    )


async def fetch_invitation_by_id(
    conn: AsyncConnection, invitation_id: Any
) -> dict[str, Any] | None:
    row = (await conn.execute(
        sa_text("SELECT id, full_name, email, role, status FROM user_invitations WHERE id = :i"),
        {"i": str(invitation_id)},
    )).mappings().first()
    return dict(row) if row is not None else None


async def resend_invitation_token(
    conn: AsyncConnection, invitation_id: Any, token: str, expires: Any
) -> None:
    await conn.execute(
        sa_text("UPDATE user_invitations SET token = :t, expires_at = :e, status = 'pending', used_at = NULL WHERE id = :i"),
        {"t": token, "e": expires, "i": str(invitation_id)},
    )


async def cancel_invitation_row(conn: AsyncConnection, invitation_id: Any) -> None:
    await conn.execute(
        sa_text("UPDATE user_invitations SET status = 'cancelled' WHERE id = :i"),
        {"i": str(invitation_id)},
    )


async def update_user_row(
    conn: AsyncConnection,
    user_id: Any,
    organization_id: Any,
    full_name: str | None = None,
    phone: str | None = None,
    email: str | None = None,
) -> None:
    sets = []
    params: dict[str, Any] = {"u": str(user_id), "o": str(organization_id)}
    if full_name is not None:
        sets.append("full_name = :fn")
        params["fn"] = full_name
    if phone is not None:
        sets.append("phone = :ph")
        params["ph"] = phone
    if email is not None:
        sets.append("email = :em")
        params["em"] = email.strip().lower()
    await conn.execute(
        sa_text(f"UPDATE users SET {', '.join(sets)} WHERE id = :u AND organization_id = :o"),
        params,
    )


async def deactivate_user_row(
    conn: AsyncConnection, user_id: Any, organization_id: Any
) -> int:
    res = await conn.execute(
        sa_text("UPDATE users SET is_active = false WHERE id = :u AND organization_id = :o"),
        {"u": str(user_id), "o": str(organization_id)},
    )
    return res.rowcount or 0


async def reactivate_user_row(
    conn: AsyncConnection, user_id: Any, organization_id: Any
) -> None:
    await conn.execute(
        sa_text("UPDATE users SET is_active = true WHERE id = :u AND organization_id = :o"),
        {"u": str(user_id), "o": str(organization_id)},
    )


async def update_profile_row(
    conn: AsyncConnection,
    user_id: Any,
    organization_id: Any,
    full_name: str | None = None,
    phone: str | None = None,
    photo_url: str | None = None,
) -> None:
    sets = []
    params: dict[str, Any] = {"u": str(user_id), "o": str(organization_id)}
    if full_name is not None:
        sets.append("full_name = :fn")
        params["fn"] = full_name
    if phone is not None:
        sets.append("phone = :ph")
        params["ph"] = phone
    if photo_url is not None:
        sets.append("photo_url = :pu")
        params["pu"] = photo_url
    await conn.execute(
        sa_text(f"UPDATE users SET {', '.join(sets)} WHERE id = :u AND organization_id = :o"),
        params,
    )


# --- sync (owner engine, `with engine.begin() as conn`) ---


def fetch_invitation_by_token_sync(conn: Any, token: str) -> dict[str, Any] | None:
    row = conn.execute(
        sa_text(
            "SELECT id, organization_id, school_id, full_name, email, phone, role, status, expires_at "
            "FROM user_invitations WHERE token = :t"
        ),
        {"t": token},
    ).mappings().first()
    return dict(row) if row is not None else None


def exists_user_by_email_sync(conn: Any, organization_id: Any, email: str) -> Any:
    return conn.execute(
        sa_text("SELECT 1 FROM users WHERE organization_id = :o AND lower(email) = :e"),
        {"o": str(organization_id), "e": email},
    ).scalar()


def insert_user_sync(
    conn: Any,
    *,
    user_id: uuid.UUID,
    organization_id: Any,
    email: str,
    password_hash: str,
    full_name: str,
    phone: str | None,
) -> None:
    conn.execute(
        sa_text(
            "INSERT INTO users (id, organization_id, email, password_hash, full_name, phone) "
            "VALUES (:id, :o, :e, :h, :n, :p)"
        ),
        {"id": user_id, "o": str(organization_id), "e": email,
         "h": password_hash, "n": full_name, "p": phone},
    )


def insert_user_role_org_sync(
    conn: Any,
    *,
    role_id: uuid.UUID,
    organization_id: Any,
    user_id: Any,
    role: str,
) -> None:
    conn.execute(
        sa_text(
            "INSERT INTO user_roles (id, organization_id, user_id, school_id, role, granted_by) "
            "VALUES (:id, :o, :u, NULL, :r, :u)"
        ),
        {"id": role_id, "o": str(organization_id), "u": str(user_id), "r": role},
    )


def insert_user_role_school_sync(
    conn: Any,
    *,
    role_id: uuid.UUID,
    organization_id: Any,
    user_id: Any,
    school_id: Any,
    role: str,
) -> None:
    conn.execute(
        sa_text(
            "INSERT INTO user_roles (id, organization_id, user_id, school_id, role, granted_by) "
            "VALUES (:id, :o, :u, :s, :r, :u)"
        ),
        {"id": role_id, "o": str(organization_id), "u": str(user_id), "s": school_id, "r": role},
    )


def mark_invitation_used_sync(conn: Any, *, user_id: Any, invitation_id: Any) -> None:
    conn.execute(
        sa_text(
            "UPDATE user_invitations SET status = 'used', used_at = now(), created_user_id = :u WHERE id = :i"
        ),
        {"u": str(user_id), "i": str(invitation_id)},
    )
