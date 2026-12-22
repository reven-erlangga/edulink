"""Shield RBAC (spatie/permission) + undangan sekolah + portal_settings + reset token.

Revision ID: 0009_shield_rbac_invitations
Revises: 0008_support_tickets

Tabel permission mengikuti skema spatie/laravel-permission (guard web,
tanpa teams); pivot model memakai UUID karena platform_users.id UUID.
`portal_settings` menampung konfigurasi portal yang dapat diubah dari UI
(masa berlaku undangan — default 1 hari dari seeder migrasi ini — dan
batas jumlah operator).
"""
from __future__ import annotations

from collections.abc import Sequence

import sqlalchemy as sa
from alembic import op

revision: str = "0009_shield_rbac_invitations"
down_revision: str | None = "0008_support_tickets"
branch_labels: str | Sequence[str] | None = None
depends_on: str | Sequence[str] | None = None


def upgrade() -> None:
    op.create_table(
        "permissions",
        sa.Column("id", sa.BigInteger(), primary_key=True, autoincrement=True),
        sa.Column("name", sa.String(255), nullable=False),
        sa.Column("guard_name", sa.String(255), nullable=False),
        sa.Column("created_at", sa.DateTime(timezone=True), server_default=sa.func.now()),
        sa.Column("updated_at", sa.DateTime(timezone=True), server_default=sa.func.now()),
        sa.UniqueConstraint("name", "guard_name", name="permissions_name_guard_unique"),
    )
    op.create_table(
        "roles",
        sa.Column("id", sa.BigInteger(), primary_key=True, autoincrement=True),
        sa.Column("name", sa.String(255), nullable=False),
        sa.Column("guard_name", sa.String(255), nullable=False),
        sa.Column("created_at", sa.DateTime(timezone=True), server_default=sa.func.now()),
        sa.Column("updated_at", sa.DateTime(timezone=True), server_default=sa.func.now()),
        sa.UniqueConstraint("name", "guard_name", name="roles_name_guard_unique"),
    )
    op.create_table(
        "model_has_permissions",
        sa.Column("permission_id", sa.BigInteger(), sa.ForeignKey("permissions.id", ondelete="CASCADE"), nullable=False),
        sa.Column("model_type", sa.String(255), nullable=False),
        sa.Column("model_id", sa.Uuid(), nullable=False),
        sa.PrimaryKeyConstraint("permission_id", "model_id", "model_type"),
    )
    op.create_index("model_has_permissions_model_id_model_type_index", "model_has_permissions", ["model_id", "model_type"])
    op.create_table(
        "model_has_roles",
        sa.Column("role_id", sa.BigInteger(), sa.ForeignKey("roles.id", ondelete="CASCADE"), nullable=False),
        sa.Column("model_type", sa.String(255), nullable=False),
        sa.Column("model_id", sa.Uuid(), nullable=False),
        sa.PrimaryKeyConstraint("role_id", "model_id", "model_type"),
    )
    op.create_index("model_has_roles_model_id_model_type_index", "model_has_roles", ["model_id", "model_type"])
    op.create_table(
        "role_has_permissions",
        sa.Column("permission_id", sa.BigInteger(), sa.ForeignKey("permissions.id", ondelete="CASCADE"), nullable=False),
        sa.Column("role_id", sa.BigInteger(), sa.ForeignKey("roles.id", ondelete="CASCADE"), nullable=False),
        sa.PrimaryKeyConstraint("permission_id", "role_id"),
    )

    op.create_table(
        "school_invitations",
        sa.Column("id", sa.Uuid(), primary_key=True),
        sa.Column("tenant_id", sa.Uuid(), sa.ForeignKey("tenants.id", ondelete="CASCADE"), nullable=False),
        sa.Column("email", sa.String(320), nullable=False),
        sa.Column("phone", sa.String(30), nullable=True),
        sa.Column("token_hash", sa.String(64), nullable=False),
        sa.Column("expires_at", sa.DateTime(timezone=True), nullable=False),
        sa.Column("accepted_at", sa.DateTime(timezone=True), nullable=True),
        sa.Column("revoked_at", sa.DateTime(timezone=True), nullable=True),
        sa.Column("created_by", sa.Uuid(), sa.ForeignKey("platform_users.id"), nullable=True),
        sa.Column("created_at", sa.DateTime(timezone=True), server_default=sa.func.now(), nullable=False),
    )
    op.create_index("ix_school_invitations_tenant", "school_invitations", ["tenant_id"])

    op.create_table(
        "portal_settings",
        sa.Column("key", sa.String(100), primary_key=True),
        sa.Column("value", sa.String(255), nullable=False),
        sa.Column("updated_at", sa.DateTime(timezone=True), server_default=sa.func.now(), nullable=False),
    )
    op.execute(
        "INSERT INTO portal_settings (key, value) VALUES "
        "('invitation_expiry_days', '1'), ('max_operators', '25') "
        "ON CONFLICT (key) DO NOTHING"
    )

    op.create_table(
        "password_reset_tokens",
        sa.Column("email", sa.String(320), primary_key=True),
        sa.Column("token", sa.String(255), nullable=False),
        sa.Column("created_at", sa.DateTime(timezone=True), nullable=True),
    )


def downgrade() -> None:
    op.drop_table("password_reset_tokens")
    op.drop_table("portal_settings")
    op.drop_table("school_invitations")
    op.drop_table("role_has_permissions")
    op.drop_table("model_has_roles")
    op.drop_table("model_has_permissions")
    op.drop_table("roles")
    op.drop_table("permissions")
