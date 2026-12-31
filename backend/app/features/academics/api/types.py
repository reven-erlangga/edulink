"""Tipe GraphQL feature academics (plans/33) — dipindah verbatim dari `app.api.graphql.tenant`; nama field/tipe GraphQL tidak berubah."""
from __future__ import annotations

import strawberry


@strawberry.type
class SemesterType:
    id: strawberry.ID
    academic_year_id: strawberry.ID
    name: str
    is_active: bool
    start_date: str | None = None
    end_date: str | None = None


@strawberry.type
class CurriculumType:
    code: str
    name: str
    description: str | None
    is_active: bool


@strawberry.type
class EnrollmentType:
    id: strawberry.ID
    student_id: strawberry.ID
    student_nis: str
    student_name: str
    class_id: strawberry.ID
    class_name: str
    academic_year_id: strawberry.ID
    status: str


@strawberry.type
class ClassDetailType:
    id: strawberry.ID
    name: str
    school_id: strawberry.ID
    academic_year_id: strawberry.ID
    capacity: int
    student_count: int
    homeroom_teacher_name: str | None


@strawberry.type
class ClassType:
    id: strawberry.ID
    name: str
    school_id: strawberry.ID
    academic_year_id: strawberry.ID
    capacity: int


@strawberry.type
class SubjectType:
    id: strawberry.ID
    code: str
    name: str
    is_active: bool


@strawberry.type
class AcademicYearType:
    id: strawberry.ID
    name: str
    is_active: bool
    start_date: str | None = None
    end_date: str | None = None
    curriculum_code: str | None = None


@strawberry.type
class TimetableSlotType:
    id: strawberry.ID
    class_id: strawberry.ID
    subject_id: strawberry.ID | None
    teacher_id: strawberry.ID | None
    day_of_week: int
    start_time: str
    end_time: str
    room: str | None
    semester_id: strawberry.ID | None = None


@strawberry.type
class AcademicContextType:
    """Konteks akademik efektif (sekolah/tahun/semester) + waktu lokal sekolah."""

    school_id: strawberry.ID
    school_name: str
    timezone: str
    academic_year_id: strawberry.ID | None = None
    academic_year_name: str | None = None
    academic_year_start: str | None = None
    academic_year_end: str | None = None
    academic_year_is_active: bool = False
    semester_id: strawberry.ID | None = None
    semester_name: str | None = None
    semester_start: str | None = None
    semester_end: str | None = None
    semester_is_active: bool = False
    today: str
    local_time: str
    now_minutes: int
    weekday: int
