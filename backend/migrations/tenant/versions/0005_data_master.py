"""Fase 2 data master — grade_levels, majors, curricula, academic_years, semesters,
classes, subjects, class_subjects, enrollments, students, guardians,
student_guardians, teachers, activation_codes (+ RLS policies per boundary).

Revision ID: 0005_data_master
Revises: 0004_rls_missing_ctx
Create Date: 2026-11-02
"""
from __future__ import annotations

import sqlalchemy as sa
from alembic import op
from sqlalchemy.dialects.postgresql import ARRAY, JSONB

revision = "0005_data_master"
down_revision = "0004_rls_missing_ctx"
branch_labels = None
depends_on = None


def upgrade() -> None:
    # ---------------------------------------------------------------- curricula
    op.create_table(
        "curricula",
        sa.Column("code", sa.String(30), primary_key=True),
        sa.Column("name", sa.String(120), nullable=False),
        sa.Column("description", sa.Text),
        sa.Column("structure", JSONB, server_default="{}"),
        sa.Column("grading_scale", JSONB, server_default="{}"),
        sa.Column("default_weights", JSONB, server_default="{}"),
        sa.Column("report_components", JSONB, server_default="[]"),
        sa.Column("is_active", sa.Boolean, nullable=False, server_default="true"),
    )

    # ----------------------------------------------------------- grade_levels
    op.create_table(
        "grade_levels",
        sa.Column("id", sa.Uuid(), primary_key=True),
        sa.Column("organization_id", sa.Uuid(), sa.ForeignKey("organizations.id"), nullable=False),
        sa.Column("code", sa.String(10), nullable=False),         # VII
        sa.Column("name", sa.String(120), nullable=False),
        sa.Column("sort_order", sa.Integer, server_default="0", nullable=False),
        sa.Column("is_graduating", sa.Boolean, server_default="false", nullable=False),
        sa.Column("education_level_id", sa.Uuid, sa.ForeignKey("education_levels.id")),
        sa.Column("created_at", sa.DateTime(timezone=True), server_default=sa.func.now(), nullable=False),
        sa.Column("updated_at", sa.DateTime(timezone=True)),
        sa.UniqueConstraint("organization_id", "code", name="uq_grade_level_code"),
    )

    # ---------------------------------------------------------------- majors
    op.create_table(
        "majors",
        sa.Column("id", sa.Uuid(), primary_key=True),
        sa.Column("organization_id", sa.Uuid(), sa.ForeignKey("organizations.id"), nullable=False),
        sa.Column("code", sa.String(20), nullable=False),          # RPL / IPA
        sa.Column("name", sa.String(120), nullable=False),
        sa.Column("is_active", sa.Boolean, server_default="true", nullable=False),
        sa.Column("sort_order", sa.Integer, server_default="0", nullable=False),
        sa.Column("created_at", sa.DateTime(timezone=True), server_default=sa.func.now(), nullable=False),
        sa.Column("updated_at", sa.DateTime(timezone=True)),
        sa.UniqueConstraint("organization_id", "code", name="uq_major_code"),
    )

    # --------------------------------------------------------- academic_years
    op.create_table(
        "academic_years",
        sa.Column("id", sa.Uuid(), primary_key=True),
        sa.Column("school_id", sa.Uuid(), sa.ForeignKey("schools.id"), nullable=False),
        sa.Column("name", sa.String(20), nullable=False),          # 2026/2027
        sa.Column("start_date", sa.Date, nullable=True),
        sa.Column("end_date", sa.Date, nullable=True),
        sa.Column("is_active", sa.Boolean, server_default="false", nullable=False),
        sa.Column("created_at", sa.DateTime(timezone=True), server_default=sa.func.now(), nullable=False),
        sa.Column("updated_at", sa.DateTime(timezone=True)),
        sa.UniqueConstraint("school_id", "name", name="uq_ay_name"),
    )

    # -------------------------------------------------------------- semesters
    op.create_table(
        "semesters",
        sa.Column("id", sa.Uuid(), primary_key=True),
        sa.Column("academic_year_id", sa.Uuid, sa.ForeignKey("academic_years.id"), nullable=False),
        sa.Column("name", sa.String(20), nullable=False),          # Ganjil / Genap
        sa.Column("start_date", sa.Date, nullable=True),
        sa.Column("end_date", sa.Date, nullable=True),
        sa.Column("is_active", sa.Boolean, server_default="false", nullable=False),
        sa.Column("created_at", sa.DateTime(timezone=True), server_default=sa.func.now(), nullable=False),
        sa.Column("updated_at", sa.DateTime(timezone=True)),
        sa.UniqueConstraint("academic_year_id", "name", name="uq_semester_ay_name"),
    )

    # ---------------------------------------------------------------- classes
    op.create_table(
        "classes",
        sa.Column("id", sa.Uuid(), primary_key=True),
        sa.Column("school_id", sa.Uuid(), sa.ForeignKey("schools.id"), nullable=False),
        sa.Column("academic_year_id", sa.Uuid, sa.ForeignKey("academic_years.id"), nullable=False),
        sa.Column("name", sa.String(120), nullable=False),         # XII RPL 1
        sa.Column("grade_level_id", sa.Uuid, sa.ForeignKey("grade_levels.id"), nullable=True),
        sa.Column("major_id", sa.Uuid, sa.ForeignKey("majors.id"), nullable=True),
        sa.Column("homeroom_teacher_id", sa.Uuid, sa.ForeignKey("users.id"), nullable=True),
        sa.Column("capacity", sa.Integer, server_default="32"),
        sa.Column("created_at", sa.DateTime(timezone=True), server_default=sa.func.now(), nullable=False),
        sa.Column("updated_at", sa.DateTime(timezone=True)),
        sa.UniqueConstraint("school_id", "academic_year_id", "name", name="uq_class_in_ay"),
    )

    # --------------------------------------------------------------- subjects
    op.create_table(
        "subjects",
        sa.Column("id", sa.Uuid(), primary_key=True),
        sa.Column("organization_id", sa.Uuid(), sa.ForeignKey("organizations.id"), nullable=False),
        sa.Column("code", sa.String(30), nullable=False),
        sa.Column("name", sa.String(120), nullable=False),
        sa.Column("grade_level_ids", ARRAY(sa.Uuid), server_default="{}"),
        sa.Column("is_active", sa.Boolean, server_default="true", nullable=False),
        sa.Column("created_at", sa.DateTime(timezone=True), server_default=sa.func.now(), nullable=False),
        sa.Column("updated_at", sa.DateTime(timezone=True)),
        sa.UniqueConstraint("organization_id", "code", name="uq_subject_code"),
    )

    # ----------------------------------------------------------- class_subjects
    op.create_table(
        "class_subjects",
        sa.Column("id", sa.Uuid(), primary_key=True),
        sa.Column("school_id", sa.Uuid(), sa.ForeignKey("schools.id"), nullable=False),
        sa.Column("class_id", sa.Uuid, sa.ForeignKey("classes.id"), nullable=False),
        sa.Column("subject_id", sa.Uuid, sa.ForeignKey("subjects.id"), nullable=False),
        sa.Column("teacher_id", sa.Uuid, sa.ForeignKey("users.id"), nullable=True),
        sa.Column("weekly_hours", sa.Integer, server_default="2", nullable=False),
        sa.Column("passing_grade", sa.Numeric(5, 2), server_default="70.00"),
        sa.Column("created_at", sa.DateTime(timezone=True), server_default=sa.func.now(), nullable=False),
        sa.Column("updated_at", sa.DateTime(timezone=True)),
        sa.UniqueConstraint("class_id", "subject_id", name="uq_class_subject"),
    )

    # ------------------------------------------------------------- enrollments
    op.create_table(
        "enrollments",
        sa.Column("id", sa.Uuid(), primary_key=True),
        sa.Column("school_id", sa.Uuid(), sa.ForeignKey("schools.id"), nullable=False),
        sa.Column("student_id", sa.Uuid, sa.ForeignKey("students.id", use_alter=True), nullable=False),
        sa.Column("class_id", sa.Uuid, sa.ForeignKey("classes.id"), nullable=False),
        sa.Column("academic_year_id", sa.Uuid, sa.ForeignKey("academic_years.id"), nullable=False),
        sa.Column("status", sa.String(20), server_default="active", nullable=False),
        sa.Column("enrolled_at", sa.DateTime(timezone=True), server_default=sa.func.now(), nullable=False),
        sa.Column("created_at", sa.DateTime(timezone=True), server_default=sa.func.now(), nullable=False),
        sa.UniqueConstraint("student_id", "academic_year_id", "school_id", name="uq_enrollment"),
        sa.CheckConstraint("status IN ('active','transferred','graduated','dropped')", name="ck_enrollment_status"),
    )

    # ---------------------------------------------------------------- students
    op.create_table(
        "students",
        sa.Column("id", sa.Uuid(), primary_key=True),
        sa.Column("organization_id", sa.Uuid(), sa.ForeignKey("organizations.id"), nullable=False),
        sa.Column(
            "current_school_id", sa.Uuid, sa.ForeignKey("schools.id", use_alter=True),
            nullable=True,  # NULL sebelum enrollment pertama
        ),
        sa.Column("nis", sa.String(30), nullable=False),
        sa.Column("nisn", sa.String(30), nullable=True),
        sa.Column("full_name", sa.String(255), nullable=False),
        sa.Column("gender", sa.String(1), nullable=True),          # L|P
        sa.Column("birth_date", sa.Date, nullable=True),
        sa.Column("birth_place", sa.String(120), nullable=True),
        sa.Column("address", sa.Text),
        sa.Column("photo_url", sa.String(500), nullable=True),
        sa.Column("religion", sa.String(30), nullable=True),
        sa.Column("entry_year", sa.String(6), nullable=True),
        sa.Column("user_id", sa.Uuid, sa.ForeignKey("users.id", use_alter=True), nullable=True),
        sa.Column("extra", JSONB, server_default="{}"),
        sa.Column("deleted_at", sa.DateTime(timezone=True)),
        sa.Column("created_at", sa.DateTime(timezone=True), server_default=sa.func.now(), nullable=False),
        sa.Column("updated_at", sa.DateTime(timezone=True)),
        sa.UniqueConstraint("organization_id", "nis", name="uq_org_nis"),
        sa.CheckConstraint("gender IS NULL OR gender IN ('L','P')", name="ck_gender"),
    )
    op.create_index("ix_students_current_school", "students", ["current_school_id"])

    # --------------------------------------------------------------- guardians
    op.create_table(
        "guardians",
        sa.Column("id", sa.Uuid(), primary_key=True),
        sa.Column("organization_id", sa.Uuid, sa.ForeignKey("organizations.id"), nullable=False),
        sa.Column("full_name", sa.String(255), nullable=False),
        sa.Column("user_id", sa.Uuid, sa.ForeignKey("users.id"), nullable=True),
        sa.Column("phone", sa.String(30)),
        sa.Column("relationship", sa.String(30)),                  # ayah|ibu|wali
        sa.Column("occupation", sa.String(120)),
        sa.Column("deleted_at", sa.DateTime(timezone=True)),
        sa.Column("created_at", sa.DateTime(timezone=True), server_default=sa.func.now(), nullable=False),
        sa.Column("updated_at", sa.DateTime(timezone=True)),
    )

    # -------------------------------------------------------- student_guardians
    op.create_table(
        "student_guardians",
        sa.Column("id", sa.Uuid(), primary_key=True),
        sa.Column("organization_id", sa.Uuid, sa.ForeignKey("organizations.id"), nullable=False),
        sa.Column("student_id", sa.Uuid, sa.ForeignKey("students.id"), nullable=False),
        sa.Column("guardian_id", sa.Uuid, sa.ForeignKey("guardians.id"), nullable=False),
        sa.Column("is_primary", sa.Boolean, server_default="false", nullable=False),
        sa.Column("created_at", sa.DateTime(timezone=True), server_default=sa.func.now(), nullable=False),
        sa.UniqueConstraint("student_id", "guardian_id", name="uq_student_guardian"),
    )

    # ---------------------------------------------------------------- teachers
    op.create_table(
        "teachers",
        sa.Column("id", sa.Uuid(), primary_key=True),
        sa.Column("organization_id", sa.Uuid, sa.ForeignKey("organizations.id"), nullable=False),
        sa.Column("user_id", sa.Uuid, sa.ForeignKey("users.id"), nullable=False),
        sa.Column("nip", sa.String(30), nullable=True),
        sa.Column("is_active", sa.Boolean, server_default="true", nullable=False),
        sa.Column("created_at", sa.DateTime(timezone=True), server_default=sa.func.now(), nullable=False),
        sa.Column("updated_at", sa.DateTime(timezone=True)),
        sa.UniqueConstraint("organization_id", "user_id", name="uq_teacher_user"),
    )

    # -------------------------------------------------------- activation_codes
    op.create_table(
        "activation_codes",
        sa.Column("id", sa.Uuid(), primary_key=True),
        sa.Column("organization_id", sa.Uuid, sa.ForeignKey("organizations.id"), nullable=False),
        sa.Column("school_id", sa.Uuid, sa.ForeignKey("schools.id")),
        sa.Column("code", sa.String(12), nullable=False, unique=True),
        sa.Column("role", sa.String(10), nullable=False),          # student|parent
        sa.Column("user_id", sa.Uuid, sa.ForeignKey("users.id"), nullable=True),        # setelah aktivasi
        sa.Column("target_id", sa.Uuid, nullable=True),            # students.id / guardians.id
        sa.Column("status", sa.String(10), server_default="unused", nullable=False),  # unused|used
        sa.Column("issued_by", sa.Uuid, sa.ForeignKey("users.id")),
        sa.Column("used_at", sa.DateTime(timezone=True), nullable=True),
        sa.Column("created_at", sa.DateTime(timezone=True), server_default=sa.func.now(), nullable=False),
    )

    # indexer
    op.create_index("ix_classes_school", "classes", ["school_id"])
    op.create_index("ix_enrollments_class", "enrollments", ["class_id"])
    op.create_index("ix_class_subjects_class", "class_subjects", ["class_id"])

    # ================================================================= RLS:
    # org-scoped tables follow organizations; school-scoped tables
    # organization_id + current_school_id / school_id, based on the snapshot.
    POLICIES = [
        ("grade_levels", "grade_levels_org_isolation",
         "organization_id = app_setting_uuid('app.current_organization')"),
        ("majors", "majors_org_isolation",
         "organization_id = app_setting_uuid('app.current_organization')"),
        ("subjects", "subjects_org_isolation",
         "organization_id = app_setting_uuid('app.current_organization')"),
        ("students", "students_org_isolation",
         "organization_id = app_setting_uuid('app.current_organization')"),
        ("guardians", "guardians_org_isolation",
         "organization_id = app_setting_uuid('app.current_organization')"),
        ("student_guardians", "student_guardians_org_isolation",
         "organization_id = app_setting_uuid('app.current_organization')"),
        ("teachers", "teachers_org_isolation",
         "organization_id = app_setting_uuid('app.current_organization')"),
        ("academic_years", "ay_school_isolation",
         "school_id = ANY (app_accessible_schools())"),
        ("semesters", "semesters_ay_isolation",
         "academic_year_id IN (SELECT id FROM academic_years WHERE school_id = ANY (app_accessible_schools()))"),
        ("classes", "classes_school_isolation",
         "school_id = ANY (app_accessible_schools())"),
        ("class_subjects", "cs_school_isolation",
         "school_id = ANY (app_accessible_schools())"),
        ("enrollments", "enrollments_school_isolation",
         "school_id = ANY (app_accessible_schools())"),
        ("activation_codes", "activation_codes_school_isolation",
         "school_id IS NULL OR school_id = ANY (app_accessible_schools())"),
    ]
    for table, policy, using in POLICIES:
        op.execute(f"ALTER TABLE {table} ENABLE ROW LEVEL SECURITY")
        op.execute(f"ALTER TABLE {table} FORCE ROW LEVEL SECURITY")
        op.execute(f"DROP POLICY IF EXISTS {policy} ON {table}")
        op.execute(f"CREATE POLICY {policy} ON {table} FOR ALL TO edulink_api USING ({using})")


def downgrade() -> None:
    for table in ("activation_codes", "teachers", "student_guardians", "guardians",
                  "enrollments", "class_subjects", "subjects", "classes",
                  "semesters", "academic_years", "majors", "grade_levels", "curricula"):
        op.execute(f"DROP TABLE IF EXISTS {table} CASCADE")
