"""Scheduled retention & purge job (plans/11-privacy-compliance.md & 14 §14.4)."""
from __future__ import annotations

from dataclasses import dataclass
from datetime import datetime, timedelta, timezone
from sqlalchemy import text
from sqlalchemy.ext.asyncio import AsyncSession


@dataclass(frozen=True)
class RetentionResult:
    sessions_purged: int
    notifications_purged: int


async def run_retention_purge(
    session: AsyncSession,
    *,
    session_retention_days: int = 30,
    notification_retention_days: int = 90,
) -> RetentionResult:
    """Purge expired/revoked sessions and old read notifications."""
    now = datetime.now(timezone.utc)
    sess_cutoff = now - timedelta(days=session_retention_days)
    notif_cutoff = now - timedelta(days=notification_retention_days)

    res_sess = await session.execute(
        text(
            "DELETE FROM user_sessions "
            "WHERE (revoked_at IS NOT NULL AND revoked_at < :cutoff) "
            "   OR (expires_at < :cutoff)"
        ),
        {"cutoff": sess_cutoff},
    )
    res_notif = await session.execute(
        text(
            "DELETE FROM notifications "
            "WHERE is_read = true AND read_at IS NOT NULL AND read_at < :cutoff"
        ),
        {"cutoff": notif_cutoff},
    )
    await session.commit()
    return RetentionResult(
        sessions_purged=res_sess.rowcount or 0,
        notifications_purged=res_notif.rowcount or 0,
    )
