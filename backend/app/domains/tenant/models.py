"""Tenant domain models — Fase 0 core (plans/04 §4.2–§4.3).

Semua di database `edulink_tenant`. Scope: organization (akun) & school (boundary).
Role enum single-word; level ditentukan school_id NULL/NOT NULL (plans/08 §8.3).
"""
from __future__ import annotations

from typing import Any

import uuid
from datetime import datetime

from sqlalchemy import (
    Boolean,
    CheckConstraint,
    DateTime,
    ForeignKey,
    Index,
    Integer,
    Numeric,
    String,
    Text,
    Uuid,
    text,
)
from sqlalchemy.dialects.postgresql import JSONB
from sqlalchemy.orm import Mapped, mapped_column

from app.core.permissions import ORG_LEVEL_ROLES, SCHOOL_LEVEL_ROLES
from app.db.base import Base, TimestampMixin, UuidPk

__all__ = ["Organization", "School", "EducationLevel", "User", "UserRole"]


class Organization(Base, UuidPk, TimestampMixin):
    __tablename__ = "organizations"

    name: Mapped[str] = mapped_column(String(255), nullable=False)
    slug: Mapped[str] = mapped_column(String(120), unique=True, nullable=False)
    branding: Mapped[dict[str, Any]] = mapped_column(JSONB, default=dict, server_default="{}")
    is_active: Mapped[bool] = mapped_column(Boolean, default=True, nullable=False)
    subdomain: Mapped[str | None] = mapped_column(String(120), unique=True)
    custom_domain: Mapped[str | None] = mapped_column(String(255))  # P2


class EducationLevel(Base, UuidPk, TimestampMixin):
    """Jenjang milik organization (SD/SMP/SMA/SMK) — plans/17 §17.6."""

    __tablename__ = "education_levels"

    organization_id: Mapped[uuid.UUID] = mapped_column(
        Uuid, ForeignKey("organizations.id"), nullable=False, index=True
    )
    code: Mapped[str] = mapped_column(String(10), nullable=False)  # SD|SMP|SMA|SMK|...
    name: Mapped[str] = mapped_column(String(120), nullable=False)
    sort_order: Mapped[int] = mapped_column(default=0)

    __table_args__ = (
        Index("uq_org_edu_level_code", "organization_id", "code", unique=True),
    )


class School(Base, UuidPk, TimestampMixin):
    __tablename__ = "schools"

    organization_id: Mapped[uuid.UUID] = mapped_column(
        Uuid, ForeignKey("organizations.id"), nullable=False, index=True
    )
    name: Mapped[str] = mapped_column(String(255), nullable=False)
    code: Mapped[str] = mapped_column(String(20), nullable=False)
    timezone: Mapped[str] = mapped_column(String(64), default="Asia/Jakarta")
    address: Mapped[str | None] = mapped_column(Text)
    latitude: Mapped[float | None] = mapped_column(Numeric(9, 6), nullable=True)
    longitude: Mapped[float | None] = mapped_column(Numeric(9, 6), nullable=True)
    geofence_radius_m: Mapped[int | None] = mapped_column(Integer, nullable=True)
    onboarding_state: Mapped[str] = mapped_column(String(30), default="new")
    is_active: Mapped[bool] = mapped_column(Boolean, default=True, nullable=False)
    education_level_ids: Mapped[list[Any]] = mapped_column(JSONB, default=list, server_default="[]")

    __table_args__ = (
        Index("uq_org_school_code", "organization_id", "code", unique=True),
    )


class User(Base, UuidPk, TimestampMixin):
    """Akun hidup di organization (bukan school) — plans/04 §4.3."""

    __tablename__ = "users"

    organization_id: Mapped[uuid.UUID] = mapped_column(
        Uuid, ForeignKey("organizations.id"), nullable=False, index=True
    )
    email: Mapped[str] = mapped_column(String(255), nullable=False)
    password_hash: Mapped[str | None] = mapped_column(String(255))  # argon2id
    full_name: Mapped[str] = mapped_column(String(255), nullable=False)
    phone: Mapped[str | None] = mapped_column(String(30))
    photo_url: Mapped[str | None] = mapped_column(String(500))
    is_active: Mapped[bool] = mapped_column(Boolean, default=True, nullable=False)
    last_login_at: Mapped[datetime | None] = mapped_column(DateTime(timezone=True))
    extra_data: Mapped[dict[str, Any]] = mapped_column("extra_data", JSONB, default=dict, server_default="{}")

    __table_args__ = (
        Index("uq_org_user_email", "organization_id", "email", unique=True),
    )


_ORG_ROLES_SQL = ", ".join(f"'{r}'" for r in sorted(ORG_LEVEL_ROLES))
_SCHOOL_ROLES_SQL = ", ".join(f"'{r}'" for r in sorted(SCHOOL_LEVEL_ROLES))


class UserRole(Base, UuidPk):
    """user_roles 2-dimensi (plans/04 §4.3) + audit delegasi (plans/21 §21.4)."""

    __tablename__ = "user_roles"

    organization_id: Mapped[uuid.UUID] = mapped_column(
        Uuid, ForeignKey("organizations.id"), nullable=False, index=True
    )
    user_id: Mapped[uuid.UUID] = mapped_column(Uuid, ForeignKey("users.id"), nullable=False, index=True)
    # NULL = otoritas lintas sekolah (org-level); NOT NULL = hanya sekolah itu
    school_id: Mapped[uuid.UUID | None] = mapped_column(Uuid, ForeignKey("schools.id"), index=True)
    role: Mapped[str] = mapped_column(String(30), nullable=False)
    is_primary: Mapped[bool] = mapped_column(Boolean, default=False)
    is_active: Mapped[bool] = mapped_column(Boolean, default=True)  # false = dilepas, riwayat tetap
    granted_by: Mapped[uuid.UUID | None] = mapped_column(Uuid, ForeignKey("users.id"))
    granted_at: Mapped[datetime | None] = mapped_column(DateTime(timezone=True), server_default="now()")
    revoked_by: Mapped[uuid.UUID | None] = mapped_column(Uuid, ForeignKey("users.id"))
    revoked_at: Mapped[datetime | None] = mapped_column(DateTime(timezone=True))

    __table_args__ = (
        # role org-level WAJIB school_id NULL; school-level WAJIB NOT NULL (plans/08 §8.3)
        CheckConstraint(
            f"(school_id IS NULL AND role IN ({_ORG_ROLES_SQL})) OR "
            f"(school_id IS NOT NULL AND role IN ({_SCHOOL_ROLES_SQL}))",
            name="role_level_school_id",
        ),
        # org-level: 1 user max 1 role-org yang sama (owner tepat 1 dijamin service layer)
        Index(
            "uq_user_roles_org_unique",
            "user_id",
            "organization_id",
            "role",
            unique=True,
            postgresql_where=text("school_id IS NULL"),
        ),
        # 1 user hanya 1 role per sekolah (plans/04 §4.3)
        Index(
            "uq_user_roles_school_unique",
            "user_id",
            "school_id",
            unique=True,
            postgresql_where=text("school_id IS NOT NULL"),
        ),
    )
