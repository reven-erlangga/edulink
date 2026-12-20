"""DB cleanup tahap 1 — naming constraint/index + hapus index redundan (plans/33 §8.6).

Perubahan aman (metadata index/constraint, tanpa rename kolom):
- drop index non-unik yang sudah tercakup unique index pada kolom yang sama;
- drop index prefix yang redundan terhadap unique composite;
- rename constraint/index historis ke pola standar `uq_<table>_<columns>`;
- tambah index hot-path: students.user_id aktif, enrollments student/class+status,
  notifications user/read+created_at.

Semua index baru dibuat/dihapus CONCURRENTLY agar tidak mengunci tabel besar.
Downgrade membalik rename dan membuat kembali index redundan lama.
"""
from __future__ import annotations

from alembic import op

revision = "0027_db_index_cleanup"
down_revision = "0026_learning_videos"
branch_labels = None
depends_on = None


# (old constraint, new constraint)
_CONSTRAINT_RENAMES = [
    ("uq_org_nis", "students", "uq_students_organization_id_nis"),
    ("uq_org_user_email", "users", "uq_users_organization_id_email"),
    ("uq_attendance_record", "attendance_records", "uq_attendance_records_session_id_student_id"),
]

# (old index, new index) — unique index yang dibuat via op.create_index
_INDEX_RENAMES = [
    ("ix_submissions_assignment_student", "uq_assignment_submissions_assignment_id_student_id"),
]

# index yang di-drop karena redundan terhadap unique index lain:
# (index name, table, columns)
_REDUNDANT_INDEXES = [
    ("ix_activation_codes_code", "activation_codes", ["code"]),
    ("ix_students_org_nis", "students", ["organization_id", "nis"]),
    ("ix_user_invitations_token", "user_invitations", ["token"]),
    ("ix_attendance_checkins_session", "attendance_checkins", ["session_id"]),
    ("ix_att_record_session", "attendance_records", ["session_id"]),
    ("ix_enrollments_class", "enrollments", ["class_id"]),
    ("ix_notifications_user_read", "notifications", ["user_id", "is_read"]),
]

_NEW_INDEXES = [
    ("ix_students_user_id_active", "students", ["user_id"]),
    ("ix_enrollments_student_status_class", "enrollments", ["student_id", "status", "class_id"]),
    ("ix_enrollments_class_status", "enrollments", ["class_id", "status"]),
    ("ix_notifications_user_read_created", "notifications", ["user_id", "is_read", "created_at"]),
]


def upgrade() -> None:
    for old, table, new in _CONSTRAINT_RENAMES:
        op.execute(f"ALTER TABLE {table} RENAME CONSTRAINT {old} TO {new}")
    for old, new in _INDEX_RENAMES:
        op.execute(f"ALTER INDEX {old} RENAME TO {new}")

    for name, table, cols in _NEW_INDEXES:
        kwargs = {}
        if name == "ix_students_user_id_active":
            kwargs["postgresql_where"] = "deleted_at IS NULL"
        if name == "ix_notifications_user_read_created":
            kwargs["postgresql_ops"] = {"created_at": "DESC"}
        with op.get_context().autocommit_block():
            op.create_index(name, table, cols, unique=False, postgresql_concurrently=True, **kwargs)

    for name, _table, _cols in _REDUNDANT_INDEXES:
        with op.get_context().autocommit_block():
            op.drop_index(name, postgresql_concurrently=True)


def downgrade() -> None:
    for name, table, cols in reversed(_REDUNDANT_INDEXES):
        with op.get_context().autocommit_block():
            op.create_index(name, table, cols, unique=False, postgresql_concurrently=True)

    for name, table, _cols in reversed(_NEW_INDEXES):
        with op.get_context().autocommit_block():
            op.drop_index(name, postgresql_concurrently=True)

    for old, new in reversed(_INDEX_RENAMES):
        op.execute(f"ALTER INDEX {new} RENAME TO {old}")
    for old, table, new in reversed(_CONSTRAINT_RENAMES):
        op.execute(f"ALTER TABLE {table} RENAME CONSTRAINT {new} TO {old}")
