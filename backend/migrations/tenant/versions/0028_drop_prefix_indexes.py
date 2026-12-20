"""DB cleanup tahap 2 — drop index prefix yang redundan (plans/33 §8.6).

Index berikut adalah prefix kiri persis dari unique composite yang sudah ada,
sehingga tidak memberi manfaat akses tambahan yang terbukti:
- class_subjects(class_id) ⊂ uq_class_subject(class_id, subject_id)
- classes(school_id) ⊂ uq_class_in_ay(school_id, academic_year_id, name)
- exam_answers(attempt_id) ⊂ uq_exam_answers_attempt_question(attempt_id, question_id)
- schools(organization_id) ⊂ uq_org_school_code(organization_id, code)
- users(organization_id) ⊂ uq_users_organization_id_email(organization_id, email)

`user_roles(user_id)` SENGAJA dipertahankan: unique yang ada bersifat parsial
(school_id IS NULL / IS NOT NULL) sehingga tidak selalu dapat melayani query
berdasarkan user saja.
"""
from __future__ import annotations

from alembic import op

revision = "0028_drop_prefix_indexes"
down_revision = "0027_db_index_cleanup"
branch_labels = None
depends_on = None

_DROPS = [
    ("ix_class_subjects_class", "class_subjects", ["class_id"]),
    ("ix_classes_school", "classes", ["school_id"]),
    ("ix_exam_answers_attempt", "exam_answers", ["attempt_id"]),
    ("ix_schools_organization_id", "schools", ["organization_id"]),
    ("ix_users_organization_id", "users", ["organization_id"]),
]


def upgrade() -> None:
    for name, _table, _cols in _DROPS:
        with op.get_context().autocommit_block():
            op.drop_index(name, postgresql_concurrently=True)


def downgrade() -> None:
    for name, table, cols in reversed(_DROPS):
        with op.get_context().autocommit_block():
            op.create_index(name, table, cols, unique=False, postgresql_concurrently=True)
