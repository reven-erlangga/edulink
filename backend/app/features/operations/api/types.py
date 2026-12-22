from __future__ import annotations

import strawberry


@strawberry.type
class PpdbApplicationGql:
    id: strawberry.ID
    converted_student_id: strawberry.ID | None = None
    registration_no: str
    full_name: str
    nisn: str | None
    parent_name: str
    parent_phone: str
    previous_school: str | None
    target_grade: str | None
    status: str
    created_at: str


@strawberry.type
class StaffAttendanceGql:
    id: strawberry.ID
    user_id: strawberry.ID
    attendance_date: str
    check_in_at: str | None
    check_out_at: str | None
    status: str
    notes: str | None


@strawberry.type
class TeacherDirectoryGql:
    id: strawberry.ID
    user_id: strawberry.ID
    full_name: str


@strawberry.type
class TeacherLeaveGql:
    id: strawberry.ID
    user_id: strawberry.ID
    teacher_name: str | None
    start_date: str
    end_date: str
    leave_type: str
    reason: str | None
    substitute_teacher_id: strawberry.ID | None
    substitute_name: str | None
    status: str
    created_at: str


@strawberry.type
class ExtracurricularGql:
    id: strawberry.ID
    school_id: strawberry.ID | None
    name: str
    coach_user_id: strawberry.ID | None
    schedule: str | None
    description: str | None
    created_at: str


@strawberry.type
class StaffTaskGql:
    id: strawberry.ID
    title: str
    description: str | None
    task_type: str
    assignee_user_id: strawberry.ID
    assignee_name: str | None
    assigned_by: strawberry.ID | None
    assigned_by_name: str | None
    school_id: strawberry.ID | None
    due_date: str | None
    status: str
    created_at: str
    completed_at: str | None
