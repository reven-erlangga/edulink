"""Fase 2 data master models (tenant) — plans/04 §4.4/§4.12.

Cakup: grade_levels, curricula, majors, academic_years, semesters, classes,
subjects, class_subjects, enrollments, students, guardians, student_guardians,
teachers, activation_codes. Semua di `edulink_tenant` (RLS aktif).
"""
from __future__ import annotations

from typing import Any

import uuid
from datetime import date, datetime
from decimal import Decimal

from sqlalchemy import (
    Boolean, CheckConstraint, Date, DateTime, Index,
    Integer, Numeric, String, Text, Uuid, text,
)
from sqlalchemy.dialects.postgresql import ARRAY, JSONB
from sqlalchemy.orm import Mapped, mapped_column

from app.db.base import Base, TimestampMixin, gen_uuid

__all__ = [
    "Curriculum", "GradeLevel", "Major", "AcademicYear", "Semester",
    "Class", "Subject", "ClassSubject", "Enrollment",
    "Student", "Guardian", "StudentGuardian", "Teacher", "ActivationCode",
]


class Curriculum(Base):
    __tablename__ = "curricula"

    code: Mapped[str] = mapped_column(String(30), primary_key=True)
    name: Mapped[str] = mapped_column(String(120), nullable=False)
    description: Mapped[str | None] = mapped_column(Text)
    structure: Mapped[dict[str, Any]] = mapped_column(JSONB, server_default="{}")
    grading_scale: Mapped[dict[str, Any]] = mapped_column(JSONB, server_default="{}")
    default_weights: Mapped[dict[str, Any]] = mapped_column(JSONB, server_default="{}")
    report_components: Mapped[dict[str, Any]] = mapped_column(JSONB, server_default="[]")
    is_active: Mapped[bool] = mapped_column(Boolean, server_default="true")


class GradeLevel(Base, TimestampMixin):
    __tablename__ = "grade_levels"

    id: Mapped[uuid.UUID] = mapped_column(Uuid, primary_key=True, default=gen_uuid)
    organization_id: Mapped[uuid.UUID] = mapped_column(Uuid, index=True, nullable=False)
    code: Mapped[str] = mapped_column(String(10), nullable=False)
    name: Mapped[str] = mapped_column(String(120), nullable=False)
    sort_order: Mapped[int] = mapped_column(Integer, server_default="0", nullable=False)
    is_graduating: Mapped[bool] = mapped_column(Boolean, server_default="false", nullable=False)
    education_level_id: Mapped[uuid.UUID | None] = mapped_column(Uuid)

    __table_args__ = (
        Index("uq_grade_level_code", "organization_id", "code", unique=True),
    )


class Major(Base, TimestampMixin):
    __tablename__ = "majors"

    id: Mapped[uuid.UUID] = mapped_column(Uuid, primary_key=True, default=gen_uuid)
    organization_id: Mapped[uuid.UUID] = mapped_column(Uuid, index=True, nullable=False)
    code: Mapped[str] = mapped_column(String(20), nullable=False)
    name: Mapped[str] = mapped_column(String(120), nullable=False)
    is_active: Mapped[bool] = mapped_column(Boolean, server_default="true", nullable=False)
    sort_order: Mapped[int] = mapped_column(Integer, server_default="0", nullable=False)

    __table_args__ = (
        Index("uq_major_code", "organization_id", "code", unique=True),
    )


class AcademicYear(Base, TimestampMixin):
    __tablename__ = "academic_years"

    id: Mapped[uuid.UUID] = mapped_column(Uuid, primary_key=True, default=gen_uuid)
    school_id: Mapped[uuid.UUID] = mapped_column(Uuid, nullable=False, index=True)
    name: Mapped[str] = mapped_column(String(20), nullable=False)
    start_date: Mapped[date | None] = mapped_column(Date)
    end_date: Mapped[date | None] = mapped_column(Date)
    is_active: Mapped[bool] = mapped_column(Boolean, server_default="false", nullable=False)
    curriculum_code: Mapped[str | None] = mapped_column(String(30), index=True)

    __table_args__ = (
        Index("uq_ay_name", "school_id", "name", unique=True),
    )


class Semester(Base, TimestampMixin):
    __tablename__ = "semesters"

    id: Mapped[uuid.UUID] = mapped_column(Uuid, primary_key=True, default=gen_uuid)
    academic_year_id: Mapped[uuid.UUID] = mapped_column(Uuid, index=True, nullable=False)
    name: Mapped[str] = mapped_column(String(20), nullable=False)
    start_date: Mapped[date | None] = mapped_column(Date)
    end_date: Mapped[date | None] = mapped_column(Date)
    is_active: Mapped[bool] = mapped_column(Boolean, server_default="false", nullable=False)

    __table_args__ = (
        Index("uq_semester_ay_name", "academic_year_id", "name", unique=True),
    )


class Class(Base, TimestampMixin):
    __tablename__ = "classes"

    id: Mapped[uuid.UUID] = mapped_column(Uuid, primary_key=True, default=gen_uuid)
    school_id: Mapped[uuid.UUID] = mapped_column(Uuid, nullable=False, index=True)
    academic_year_id: Mapped[uuid.UUID] = mapped_column(Uuid, nullable=False, index=True)
    name: Mapped[str] = mapped_column(String(120), nullable=False)
    grade_level_id: Mapped[uuid.UUID | None] = mapped_column(Uuid)
    major_id: Mapped[uuid.UUID | None] = mapped_column(Uuid)
    homeroom_teacher_id: Mapped[uuid.UUID | None] = mapped_column(Uuid)
    capacity: Mapped[int] = mapped_column(Integer, server_default="32")
    room_name: Mapped[str | None] = mapped_column(String(120), nullable=True)
    latitude: Mapped[float | None] = mapped_column(Numeric(9, 6), nullable=True)
    longitude: Mapped[float | None] = mapped_column(Numeric(9, 6), nullable=True)
    geofence_radius_m: Mapped[int | None] = mapped_column(Integer, nullable=True)

    __table_args__ = (
        Index("uq_class_in_ay", "school_id", "academic_year_id", "name", unique=True),
    )


class Subject(Base, TimestampMixin):
    __tablename__ = "subjects"

    id: Mapped[uuid.UUID] = mapped_column(Uuid, primary_key=True, default=gen_uuid)
    organization_id: Mapped[uuid.UUID] = mapped_column(Uuid, index=True, nullable=False)
    code: Mapped[str] = mapped_column(String(30), nullable=False)
    name: Mapped[str] = mapped_column(String(120), nullable=False)
    grade_level_ids: Mapped[list[Any]] = mapped_column(ARRAY(Uuid), server_default="{}")
    is_active: Mapped[bool] = mapped_column(Boolean, server_default="true", nullable=False)

    __table_args__ = (
        Index("uq_subject_code", "organization_id", "code", unique=True),
    )


class ClassSubject(Base, TimestampMixin):
    __tablename__ = "class_subjects"

    id: Mapped[uuid.UUID] = mapped_column(Uuid, primary_key=True, default=gen_uuid)
    school_id: Mapped[uuid.UUID] = mapped_column(Uuid, nullable=False, index=True)
    class_id: Mapped[uuid.UUID] = mapped_column(Uuid, nullable=False, index=True)
    subject_id: Mapped[uuid.UUID] = mapped_column(Uuid, nullable=False)
    teacher_id: Mapped[uuid.UUID | None] = mapped_column(Uuid)
    weekly_hours: Mapped[int] = mapped_column(Integer, server_default="2", nullable=False)
    passing_grade: Mapped[Decimal | None] = mapped_column(Numeric(5, 2), server_default="70.00")

    __table_args__ = (
        Index("uq_class_subject", "class_id", "subject_id", unique=True),
    )


class Enrollment(Base):
    __tablename__ = "enrollments"

    id: Mapped[uuid.UUID] = mapped_column(Uuid, primary_key=True, default=gen_uuid)
    school_id: Mapped[uuid.UUID] = mapped_column(Uuid, nullable=False, index=True)
    student_id: Mapped[uuid.UUID] = mapped_column(Uuid, index=True, nullable=False)
    class_id: Mapped[uuid.UUID] = mapped_column(Uuid, index=True, nullable=False)
    academic_year_id: Mapped[uuid.UUID] = mapped_column(Uuid, nullable=False)
    status: Mapped[str] = mapped_column(String(20), server_default="active", nullable=False)
    enrolled_at: Mapped[datetime] = mapped_column(DateTime(timezone=True), server_default="now()")

    __table_args__ = (
        Index("uq_enrollment", "student_id", "academic_year_id", "school_id", unique=True),
        CheckConstraint("status IN ('active','transferred','graduated','dropped')", name="ck_enrollment_status"),
    )


class Student(Base, TimestampMixin):
    __tablename__ = "students"

    id: Mapped[uuid.UUID] = mapped_column(Uuid, primary_key=True, default=gen_uuid)
    organization_id: Mapped[uuid.UUID] = mapped_column(Uuid, index=True, nullable=False)
    current_school_id: Mapped[uuid.UUID | None] = mapped_column(Uuid)
    nis: Mapped[str] = mapped_column(String(30), nullable=False)
    nisn: Mapped[str | None] = mapped_column(String(30))
    full_name: Mapped[str] = mapped_column(String(255), nullable=False)
    gender: Mapped[str | None] = mapped_column(String(1))
    birth_date: Mapped[date | None] = mapped_column(Date)
    birth_place: Mapped[str | None] = mapped_column(String(120))
    address: Mapped[str | None] = mapped_column(Text)
    photo_url: Mapped[str | None] = mapped_column(String(500))
    religion: Mapped[str | None] = mapped_column(String(30))
    entry_year: Mapped[str | None] = mapped_column(String(6))
    preferred_name: Mapped[str | None] = mapped_column(String(100), nullable=True)
    user_id: Mapped[uuid.UUID | None] = mapped_column(Uuid)
    extra_data: Mapped[dict[str, Any]] = mapped_column("extra_data", JSONB, server_default="{}")
    deleted_at: Mapped[datetime | None] = mapped_column(DateTime(timezone=True))

    __table_args__ = (
        Index("uq_org_nis", "organization_id", "nis", unique=True),
        CheckConstraint("gender IS NULL OR gender IN ('L','P')", name="ck_gender"),
    )


class Guardian(Base, TimestampMixin):
    __tablename__ = "guardians"

    id: Mapped[uuid.UUID] = mapped_column(Uuid, primary_key=True, default=gen_uuid)
    organization_id: Mapped[uuid.UUID] = mapped_column(Uuid, index=True, nullable=False)
    full_name: Mapped[str] = mapped_column(String(255), nullable=False)
    user_id: Mapped[uuid.UUID | None] = mapped_column(Uuid)
    phone: Mapped[str | None] = mapped_column(String(30))
    relationship: Mapped[str | None] = mapped_column(String(30))
    occupation: Mapped[str | None] = mapped_column(String(120))
    deleted_at: Mapped[datetime | None] = mapped_column(DateTime(timezone=True))


class StudentGuardian(Base):
    __tablename__ = "student_guardians"

    id: Mapped[uuid.UUID] = mapped_column(Uuid, primary_key=True, default=gen_uuid)
    organization_id: Mapped[uuid.UUID] = mapped_column(Uuid, index=True, nullable=False)
    student_id: Mapped[uuid.UUID] = mapped_column(Uuid, nullable=False, index=True)
    guardian_id: Mapped[uuid.UUID] = mapped_column(Uuid, nullable=False)
    is_primary: Mapped[bool] = mapped_column(Boolean, server_default="false", nullable=False)

    __table_args__ = (
        Index("uq_student_guardian", "student_id", "guardian_id", unique=True),
    )


class Teacher(Base, TimestampMixin):
    __tablename__ = "teachers"

    id: Mapped[uuid.UUID] = mapped_column(Uuid, primary_key=True, default=gen_uuid)
    organization_id: Mapped[uuid.UUID] = mapped_column(Uuid, index=True, nullable=False)
    user_id: Mapped[uuid.UUID] = mapped_column(Uuid, nullable=False)
    nip: Mapped[str | None] = mapped_column(String(30))
    is_active: Mapped[bool] = mapped_column(Boolean, server_default="true", nullable=False)

    __table_args__ = (
        Index("uq_teacher_user", "organization_id", "user_id", unique=True),
    )


class ActivationCode(Base):
    __tablename__ = "activation_codes"

    id: Mapped[uuid.UUID] = mapped_column(Uuid, primary_key=True, default=gen_uuid)
    organization_id: Mapped[uuid.UUID] = mapped_column(Uuid, index=True, nullable=False)
    school_id: Mapped[uuid.UUID | None] = mapped_column(Uuid)
    code: Mapped[str] = mapped_column(String(12), unique=True, nullable=False)
    role: Mapped[str] = mapped_column(String(10), nullable=False)   # student | parent
    user_id: Mapped[uuid.UUID | None] = mapped_column(Uuid)
    target_id: Mapped[uuid.UUID | None] = mapped_column(Uuid)
    status: Mapped[str] = mapped_column(String(10), server_default="unused", nullable=False)
    issued_by: Mapped[uuid.UUID | None] = mapped_column(Uuid)
    used_at: Mapped[datetime | None] = mapped_column(DateTime(timezone=True))
    created_at: Mapped[datetime] = mapped_column(DateTime(timezone=True), server_default="now()")
