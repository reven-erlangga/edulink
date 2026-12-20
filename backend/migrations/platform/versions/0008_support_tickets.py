"""Support tickets — plans/26 (grouping model portal).

Revision ID: 0008_support_tickets
Revises: 0007_plans_features
Create Date: 2026-12-18

Tabel tiket bantuan tenant/yayasan. Nama tabel mengikuti model grouped
App\\Models\\Support\\Ticket\\Ticket (tickets / ticket_messages /
ticket_attachments). ticket_messages dan ticket_attachments append-only:
hanya created_at (server_default), tanpa updated_at.
"""
from __future__ import annotations

import sqlalchemy as sa
from alembic import op

revision = "0008_support_tickets"
down_revision = "0007_plans_features"
branch_labels = None
depends_on = None


def upgrade() -> None:
    op.create_table(
        "tickets",
        sa.Column("id", sa.Uuid, primary_key=True),
        sa.Column("ticket_number", sa.String(30), nullable=False, unique=True),
        sa.Column("tenant_id", sa.Uuid, sa.ForeignKey("tenants.id")),
        sa.Column("assigned_to", sa.Uuid, sa.ForeignKey("platform_users.id")),
        sa.Column("subject", sa.String(255), nullable=False),
        sa.Column("description", sa.Text, nullable=False),
        sa.Column(
            "category", sa.String(30), nullable=False, server_default="technical",
            comment="technical|billing|feature_request|account",
        ),
        sa.Column(
            "priority", sa.String(20), nullable=False, server_default="normal",
            comment="low|normal|high|urgent",
        ),
        sa.Column(
            "status", sa.String(20), nullable=False, server_default="open",
            comment="open|in_progress|resolved|closed",
        ),
        sa.Column("resolved_at", sa.DateTime(timezone=True)),
        sa.Column("closed_at", sa.DateTime(timezone=True)),
        sa.Column("last_message_at", sa.DateTime(timezone=True)),
        sa.Column("created_at", sa.DateTime(timezone=True), server_default=sa.func.now(), nullable=False),
        sa.Column("updated_at", sa.DateTime(timezone=True)),
        sa.CheckConstraint(
            "category IN ('technical','billing','feature_request','account')",
            name="ck_tickets_category_valid",
        ),
        sa.CheckConstraint(
            "priority IN ('low','normal','high','urgent')",
            name="ck_tickets_priority_valid",
        ),
        sa.CheckConstraint(
            "status IN ('open','in_progress','resolved','closed')",
            name="ck_tickets_status_valid",
        ),
    )
    op.create_index("ix_tickets_status", "tickets", ["status"])
    op.create_index("ix_tickets_tenant_id", "tickets", ["tenant_id"])
    op.create_index("ix_tickets_assigned_to", "tickets", ["assigned_to"])
    op.create_index("ix_tickets_status_last_message", "tickets", ["status", "last_message_at"])
    op.create_index("ix_tickets_priority_status", "tickets", ["priority", "status"])

    op.create_table(
        "ticket_messages",
        sa.Column("id", sa.Uuid, primary_key=True),
        sa.Column("ticket_id", sa.Uuid, sa.ForeignKey("tickets.id", ondelete="CASCADE"), nullable=False),
        sa.Column("sender_type", sa.String(255), nullable=False),
        sa.Column("sender_id", sa.Uuid, nullable=False),
        sa.Column("sender_name", sa.String(255), nullable=False),
        sa.Column("body", sa.Text, nullable=False),
        sa.Column("created_at", sa.DateTime(timezone=True), server_default=sa.func.now(), nullable=False),
    )
    op.create_index("ix_ticket_messages_ticket_id", "ticket_messages", ["ticket_id"])
    op.create_index("ix_ticket_messages_sender", "ticket_messages", ["sender_type", "sender_id"])

    op.create_table(
        "ticket_attachments",
        sa.Column("id", sa.Uuid, primary_key=True),
        sa.Column("message_id", sa.Uuid, sa.ForeignKey("ticket_messages.id", ondelete="CASCADE"), nullable=False),
        sa.Column("file_path", sa.String(255), nullable=False),
        sa.Column("file_name", sa.String(255), nullable=False),
        sa.Column("mime_type", sa.String(100), nullable=False),
        sa.Column("file_size", sa.BigInteger, nullable=False),
        sa.Column("created_at", sa.DateTime(timezone=True), server_default=sa.func.now(), nullable=False),
    )
    op.create_index("ix_ticket_attachments_message_id", "ticket_attachments", ["message_id"])


def downgrade() -> None:
    op.drop_table("ticket_attachments")
    op.drop_table("ticket_messages")
    op.drop_table("tickets")
