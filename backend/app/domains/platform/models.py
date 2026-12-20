"""Models database `edulink_platform` — data internal tim (plans/03 §3.3.1).

Portal (superadmin/support) tidak punya row di `user_roles` tenant.
Namespace permission `platform.*` (plans/08 §8.6).
"""
from __future__ import annotations

from typing import Any

import uuid
from datetime import datetime

from sqlalchemy import BigInteger, Boolean, DateTime, Integer, String, Text, Uuid, func
from sqlalchemy.dialects.postgresql import JSONB
from sqlalchemy.orm import Mapped, mapped_column

from app.db.base import Base, TimestampMixin, UuidPk, gen_uuid

__all__ = [
    "PlatformUser",
    "PlatformAuditLog",
    "Plan",
    "Subscription",
    "ProductEvent",
]


class PlatformUser(Base, UuidPk, TimestampMixin):
    __tablename__ = "platform_users"

    email: Mapped[str] = mapped_column(String(255), unique=True, nullable=False)
    password_hash: Mapped[str] = mapped_column(String(255), nullable=False)  # argon2id
    full_name: Mapped[str] = mapped_column(String(255), nullable=False)
    role: Mapped[str] = mapped_column(String(30), nullable=False)  # superadmin | support
    is_active: Mapped[bool] = mapped_column(Boolean, default=True, nullable=False)
    last_login_at: Mapped[datetime | None] = mapped_column(DateTime(timezone=True))


class PlatformAuditLog(Base):
    """Semua action platform staff wajib tercatat di sini (`10` §10.5, plans/19)."""

    __tablename__ = "platform_audit_logs"

    id: Mapped[uuid.UUID] = mapped_column(Uuid, primary_key=True, default=gen_uuid)
    actor_platform_user_id: Mapped[uuid.UUID | None] = mapped_column(Uuid, index=True)
    action: Mapped[str] = mapped_column(String(100), nullable=False, index=True)
    target_type: Mapped[str | None] = mapped_column(String(60))  # organization|school|user|...
    target_id: Mapped[uuid.UUID | None] = mapped_column(Uuid)
    reason: Mapped[str | None] = mapped_column(Text)             # wajib utk suspend/danger ops
    payload: Mapped[dict[str, Any]] = mapped_column(JSONB, default=dict, server_default="{}")
    created_at: Mapped[datetime] = mapped_column(
        DateTime(timezone=True), server_default=func.now(), nullable=False, index=True
    )


class ProductEvent(Base):
    """Analytics tenant (`15` §15.5) — platform-level, TANPA RLS tenant."""

    __tablename__ = "product_events"

    id: Mapped[int] = mapped_column(BigInteger, primary_key=True, autoincrement=True)
    event: Mapped[str] = mapped_column(String(100), nullable=False)
    organization_id: Mapped[uuid.UUID | None] = mapped_column(Uuid, index=True)
    user_id: Mapped[uuid.UUID | None] = mapped_column(Uuid, index=True)
    actor_role: Mapped[str | None] = mapped_column(String(30))
    properties: Mapped[dict[str, Any]] = mapped_column(JSONB, default=dict, server_default="{}")
    occurred_at: Mapped[datetime] = mapped_column(
        DateTime(timezone=True), server_default=func.now(), nullable=False
    )


class Plan(Base, TimestampMixin):
    """Paket langganan — baris database, bukan harga hardcode (plans/17 §17.4)."""

    __tablename__ = "plans"

    id: Mapped[uuid.UUID] = mapped_column(Uuid, primary_key=True, default=gen_uuid)
    code: Mapped[str] = mapped_column(String(30), unique=True, nullable=False)
    name: Mapped[str] = mapped_column(String(120), nullable=False)
    description: Mapped[str | None] = mapped_column(Text)
    price_monthly: Mapped[int | None] = mapped_column(Integer)  # null = custom (enterprise)
    price_yearly: Mapped[int | None] = mapped_column(Integer)
    trial_days: Mapped[int] = mapped_column(Integer, default=14, nullable=False)
    trial_max_students: Mapped[int] = mapped_column(Integer, default=100, nullable=False)
    max_schools: Mapped[int | None] = mapped_column(Integer)  # null = unlimited (enterprise)
    max_students: Mapped[int | None] = mapped_column(Integer)  # null = unlimited (pooled)
    max_storage_gb: Mapped[int | None] = mapped_column(Integer)
    max_admin_users: Mapped[int | None] = mapped_column(Integer)
    max_teacher_users: Mapped[int | None] = mapped_column(Integer)
    retention_days_after_terminate: Mapped[int] = mapped_column(Integer, default=90, nullable=False)
    features: Mapped[dict[str, Any]] = mapped_column(JSONB, default=dict, server_default="{}")
    settings: Mapped[dict[str, Any]] = mapped_column(JSONB, default=dict, server_default="{}")
    sort_order: Mapped[int] = mapped_column(Integer, default=0, nullable=False)
    is_public: Mapped[bool] = mapped_column(Boolean, default=True, nullable=False)
    is_active: Mapped[bool] = mapped_column(Boolean, default=True, nullable=False)


class Subscription(Base, TimestampMixin):
    """Langganan tenant — plans/10 §10.5, gates di plans/22 §22.3."""

    __tablename__ = "subscriptions"

    id: Mapped[uuid.UUID] = mapped_column(Uuid, primary_key=True, default=gen_uuid)
    tenant_id: Mapped[uuid.UUID] = mapped_column(Uuid, index=True, nullable=False)
    plan_code: Mapped[str] = mapped_column(String(30), nullable=False)
    status: Mapped[str] = mapped_column(String(20), server_default="trial", nullable=False)
    billing_cycle: Mapped[str] = mapped_column(String(10), server_default="monthly", nullable=False)
    trial_ends_at: Mapped[datetime | None] = mapped_column(DateTime(timezone=True))
    current_period_start: Mapped[datetime] = mapped_column(DateTime(timezone=True), server_default=func.now(), nullable=False)
    current_period_end: Mapped[datetime] = mapped_column(DateTime(timezone=True), nullable=False)
    canceled_at: Mapped[datetime | None] = mapped_column(DateTime(timezone=True))
