"""Fondasi presensi otomatis (plans/31 Fase 0): geofence, check-in, source, preferred_name.

Revision ID: 0024_attendance_automation
Revises: 0023_chat_attachments
Create Date: 2026-12-20
"""
from __future__ import annotations

import sqlalchemy as sa
from alembic import op

revision = "0024_attendance_automation"
down_revision = "0023_chat_attachments"
branch_labels = None
depends_on = None


def _enable_school_rls(table: str) -> None:
    op.execute(f"ALTER TABLE {table} ENABLE ROW LEVEL SECURITY")
    op.execute(f"ALTER TABLE {table} FORCE ROW LEVEL SECURITY")
    op.execute(f"""
CREATE POLICY {table}_org_isolation ON {table}
  FOR ALL TO edulink_api
  USING (school_id IN (SELECT id FROM schools WHERE organization_id = app_setting_uuid('app.current_organization')))
""")


def upgrade() -> None:
    # ── Titik geofence default sekolah + override opsional per kelas/ruang ──
    op.add_column("schools", sa.Column("latitude", sa.Numeric(9, 6), nullable=True))
    op.add_column("schools", sa.Column("longitude", sa.Numeric(9, 6), nullable=True))
    op.add_column("schools", sa.Column("geofence_radius_m", sa.Integer(), nullable=True))

    op.add_column("classes", sa.Column("room_name", sa.String(120), nullable=True))
    op.add_column("classes", sa.Column("latitude", sa.Numeric(9, 6), nullable=True))
    op.add_column("classes", sa.Column("longitude", sa.Numeric(9, 6), nullable=True))
    op.add_column("classes", sa.Column("geofence_radius_m", sa.Integer(), nullable=True))

    # ── Nama panggilan siswa untuk pencocokan voice (fase berikutnya) ──
    op.add_column("students", sa.Column("preferred_name", sa.String(100), nullable=True))

    # ── Sesi presensi: jendela check-in QR/push + snapshot geofence ──
    op.add_column("attendance_sessions", sa.Column("opened_at", sa.DateTime(timezone=True), nullable=True))
    op.add_column("attendance_sessions", sa.Column("opened_by", sa.Uuid(), nullable=True))
    op.create_foreign_key(
        "fk_attendance_sessions_opened_by_users", "attendance_sessions", "users", ["opened_by"], ["id"]
    )
    op.add_column("attendance_sessions", sa.Column("closed_at", sa.DateTime(timezone=True), nullable=True))
    op.add_column(
        "attendance_sessions",
        sa.Column("checkin_enabled", sa.Boolean(), nullable=False, server_default=sa.text("false")),
    )
    op.add_column("attendance_sessions", sa.Column("checkin_deadline", sa.DateTime(timezone=True), nullable=True))
    op.add_column("attendance_sessions", sa.Column("qr_secret", sa.String(128), nullable=True))
    op.add_column("attendance_sessions", sa.Column("qr_rotation_seconds", sa.Integer(), nullable=True))
    op.add_column("attendance_sessions", sa.Column("geo_lat", sa.Numeric(9, 6), nullable=True))
    op.add_column("attendance_sessions", sa.Column("geo_lng", sa.Numeric(9, 6), nullable=True))
    op.add_column("attendance_sessions", sa.Column("geo_radius_m", sa.Integer(), nullable=True))
    op.add_column(
        "attendance_sessions",
        sa.Column("checkin_mode", sa.String(20), nullable=False, server_default="manual"),
    )
    op.create_check_constraint(
        "ck_attendance_sessions_checkin_mode",
        "attendance_sessions",
        "checkin_mode IN ('manual','qr','push','both')",
    )

    # ── Record presensi: sumber perubahan + updated_at ──
    op.add_column(
        "attendance_records",
        sa.Column("source", sa.String(20), nullable=False, server_default="manual"),
    )
    op.add_column(
        "attendance_records",
        sa.Column("updated_at", sa.DateTime(timezone=True), nullable=False, server_default=sa.func.now()),
    )
    op.create_check_constraint(
        "ck_attendance_records_source",
        "attendance_records",
        "source IN ('manual','qr','push','voice','system')",
    )

    # ── Check-in siswa (QR / push) — tanpa koordinat mentah ──
    op.create_table(
        "attendance_checkins",
        sa.Column("id", sa.Uuid(), primary_key=True),
        sa.Column("organization_id", sa.Uuid(), sa.ForeignKey("organizations.id"), nullable=False),
        sa.Column("school_id", sa.Uuid(), sa.ForeignKey("schools.id"), nullable=False),
        sa.Column(
            "session_id",
            sa.Uuid(),
            sa.ForeignKey("attendance_sessions.id", ondelete="CASCADE"),
            nullable=False,
        ),
        sa.Column("student_id", sa.Uuid(), sa.ForeignKey("students.id"), nullable=False),
        sa.Column("method", sa.String(10), nullable=False),
        sa.Column("status", sa.String(10), nullable=False),
        sa.Column("geo_ok", sa.Boolean(), nullable=False, server_default=sa.text("true")),
        sa.Column("distance_m", sa.Integer(), nullable=True),
        sa.Column("accuracy_m", sa.Integer(), nullable=True),
        sa.Column("checked_in_at", sa.DateTime(timezone=True), nullable=False, server_default=sa.func.now()),
        sa.CheckConstraint("method IN ('qr','push')", name="ck_attendance_checkins_method"),
        sa.CheckConstraint("status IN ('hadir','terlambat')", name="ck_attendance_checkins_status"),
        sa.UniqueConstraint("session_id", "student_id", name="uq_attendance_checkin_session_student"),
    )
    op.create_index("ix_attendance_checkins_session", "attendance_checkins", ["session_id"])
    op.create_index("ix_attendance_checkins_student", "attendance_checkins", ["student_id"])
    _enable_school_rls("attendance_checkins")


def downgrade() -> None:
    op.drop_table("attendance_checkins")
    op.drop_constraint("ck_attendance_records_source", "attendance_records", type_="check")
    op.drop_column("attendance_records", "updated_at")
    op.drop_column("attendance_records", "source")
    op.drop_constraint("ck_attendance_sessions_checkin_mode", "attendance_sessions", type_="check")
    op.drop_column("attendance_sessions", "checkin_mode")
    op.drop_column("attendance_sessions", "geo_radius_m")
    op.drop_column("attendance_sessions", "geo_lng")
    op.drop_column("attendance_sessions", "geo_lat")
    op.drop_column("attendance_sessions", "qr_rotation_seconds")
    op.drop_column("attendance_sessions", "qr_secret")
    op.drop_column("attendance_sessions", "checkin_deadline")
    op.drop_column("attendance_sessions", "checkin_enabled")
    op.drop_column("attendance_sessions", "closed_at")
    op.drop_constraint("fk_attendance_sessions_opened_by_users", "attendance_sessions", type_="foreignkey")
    op.drop_column("attendance_sessions", "opened_by")
    op.drop_column("attendance_sessions", "opened_at")
    op.drop_column("students", "preferred_name")
    op.drop_column("classes", "geofence_radius_m")
    op.drop_column("classes", "longitude")
    op.drop_column("classes", "latitude")
    op.drop_column("classes", "room_name")
    op.drop_column("schools", "geofence_radius_m")
    op.drop_column("schools", "longitude")
    op.drop_column("schools", "latitude")
