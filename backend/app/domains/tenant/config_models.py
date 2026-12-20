"""Config engine models — `edulink_tenant` (plans/04 §4.2, plans/17 §17.2–§17.3).

- config_registry  : global, read-only dari sisi tenant (default + metadata UI)
- config_overrides : semua override (plan/org/school/class/subject/user) satu tabel
- organization_settings : pengaturan non-engine per org (timezone/locale/currency)
"""
from __future__ import annotations

from typing import Any

import uuid
from datetime import datetime

from sqlalchemy import (
    BigInteger,
    Boolean,
    DateTime,
    ForeignKey,
    Index,
    Integer,
    String,
    Text,
    UniqueConstraint,
    func,
    text,
)
from sqlalchemy import Uuid
from sqlalchemy.dialects.postgresql import ARRAY, JSONB
from sqlalchemy.orm import Mapped, mapped_column

from app.db.base import Base, TimestampMixin, UuidPk, gen_uuid

__all__ = [
    "ConfigRegistry",
    "ConfigOverride",
    "OrganizationSetting",
    "ProductEvent",
    "CONFIG_SCOPES",
]

CONFIG_SCOPES = ("platform", "plan", "organization", "school", "class", "subject", "user")


class ConfigRegistry(Base):
    """~90 key yang di-seed & taambah saat fitur baru (plans/17 §17.12)."""

    __tablename__ = "config_registry"

    key: Mapped[str] = mapped_column("config_key", String(120), primary_key=True)
    value_type: Mapped[str] = mapped_column(String(10), nullable=False)  # int|bool|string|jsonb|enum|time
    default_value: Mapped[dict[str, Any]] = mapped_column(JSONB, nullable=False)  # {"v": <default>} penampung
    label: Mapped[str] = mapped_column(String(255), nullable=False)
    description: Mapped[str | None] = mapped_column(Text)
    scope: Mapped[list[Any]] = mapped_column(ARRAY(String), default=lambda: ["organization"])
    overridable_by_plan: Mapped[bool] = mapped_column(Boolean, default=True, nullable=False)
    min_value: Mapped[int | None] = mapped_column(Integer)
    max_value: Mapped[int | None] = mapped_column(Integer)
    allowed_values: Mapped[list[str] | None] = mapped_column(ARRAY(String))
    options: Mapped[dict[str, Any] | None] = mapped_column(JSONB)  # [{value,label}]
    group: Mapped[str] = mapped_column("config_group", String(60), nullable=False)  # 'Akademik','Keuangan',...
    sort_order: Mapped[int] = mapped_column(Integer, default=0)
    depends_on: Mapped[dict[str, Any] | None] = mapped_column(JSONB)
    is_sensitive: Mapped[bool] = mapped_column(Boolean, default=False, nullable=False)
    updated_at: Mapped[datetime] = mapped_column(
        DateTime(timezone=True), server_default=func.now(), onupdate=func.now(), nullable=False
    )


class ConfigOverride(Base):
    """Semua override; jaluramic UNIQUE (key + scope-id) sesuai plans/04 §4.2."""

    __tablename__ = "config_overrides"

    id: Mapped[int] = mapped_column(BigInteger().with_variant(Integer, "postgresql"), primary_key=True, autoincrement=True)
    key: Mapped[str] = mapped_column("config_key", String(120), ForeignKey("config_registry.config_key"), nullable=False, index=True)
    scope: Mapped[str] = mapped_column(String(20), nullable=False)
    plan_id: Mapped[uuid.UUID | None] = mapped_column(Uuid)
    organization_id: Mapped[uuid.UUID | None] = mapped_column(Uuid, index=True)
    school_id: Mapped[uuid.UUID | None] = mapped_column(Uuid, index=True)
    class_id: Mapped[uuid.UUID | None] = mapped_column(Uuid)
    subject_id: Mapped[uuid.UUID | None] = mapped_column(Uuid)
    class_subject_id: Mapped[uuid.UUID | None] = mapped_column(Uuid, index=True)
    user_id: Mapped[uuid.UUID | None] = mapped_column(Uuid)
    value: Mapped[dict[str, Any]] = mapped_column("config_value", JSONB, nullable=False)  # {"v": ...}
    effective_from: Mapped[datetime | None] = mapped_column(DateTime(timezone=True))
    set_by: Mapped[uuid.UUID | None] = mapped_column(Uuid)
    set_at: Mapped[datetime] = mapped_column(DateTime(timezone=True), server_default=func.now())

    __table_args__ = (
        # plans/04 §4.2 — jalur resolution cepat (partially-captured by common scopes)
        Index("ix_cfg_ov_org_key", "organization_id", "config_key", postgresql_where=text("scope = 'organization'")),
        Index("ix_cfg_ov_school_key", "school_id", "config_key", postgresql_where=text("scope = 'school'")),
        Index("ix_cfg_ov_cs_key", "class_subject_id", "config_key", postgresql_where=text("scope = 'subject'")),
        # 1 override per (key, semua kolom scope)
        UniqueConstraint(
            "config_key", "plan_id", "organization_id", "school_id",
            "class_id", "subject_id", "class_subject_id", "user_id",
            name="uq_config_overrides_scope",
        ),
    )


class OrganizationSetting(Base, UuidPk, TimestampMixin):
    """Pengaturan env lokal per organization (`07` §7.10, `04` §4.14.3)."""

    __tablename__ = "organization_settings"

    organization_id: Mapped[uuid.UUID] = mapped_column(
        Uuid, ForeignKey("organizations.id"), unique=True, nullable=False
    )
    timezone: Mapped[str] = mapped_column(String(64), default="Asia/Jakarta", nullable=False)
    locale: Mapped[str] = mapped_column(String(10), default="id-ID", nullable=False)
    currency: Mapped[str] = mapped_column(String(10), default="IDR", nullable=False)
    settings: Mapped[dict[str, Any]] = mapped_column("settings_value", JSONB, default=dict, server_default="{}")
    integrations: Mapped[dict[str, Any]] = mapped_column(JSONB, default=dict, server_default="{}")
    schedule_settings: Mapped[dict[str, Any]] = mapped_column(JSONB, default=dict, server_default="{}")
    billing_settings: Mapped[dict[str, Any]] = mapped_column(JSONB, default=dict, server_default="{}")
    updated_by: Mapped[uuid.UUID | None] = mapped_column(Uuid)


# product_events tinggal di `edulink_platform` (lihat domains/platform/models.py)
