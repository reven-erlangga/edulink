from __future__ import annotations

import strawberry


@strawberry.type
class SyncAttendanceResultType:
    idempotency_key: str
    status: str
    synced_count: int
    conflict_count: int
    conflicts_json: str


@strawberry.input
class OfflineAttendanceItemInput:
    student_id: strawberry.ID
    status: str
    recorded_at: str
    notes: str | None = None


@strawberry.input
class AttendanceItemInput:
    student_id: strawberry.ID
    status: str
    note: str | None = None
    source: str | None = None


@strawberry.type
class AttendanceSessionType:
    id: strawberry.ID
    class_id: strawberry.ID
    subject_id: strawberry.ID | None
    session_date: str
    status: str = "draft"
    checkin_enabled: bool = False
    checkin_mode: str = "manual"
    checkin_deadline: str | None = None
    opened_at: str | None = None
    closed_at: str | None = None
    checkin_count: int = 0
    geo_lat: float | None = None
    geo_lng: float | None = None
    geo_radius_m: int | None = None


@strawberry.type
class AttendanceRecordType:
    id: strawberry.ID
    session_id: strawberry.ID
    student_id: strawberry.ID
    status: str
    note: str | None
    source: str = "manual"


@strawberry.type
class AttendanceQrTokenGql:
    token: str
    expires_at: str
    rotation_seconds: int
    checkin_deadline: str


@strawberry.type
class AttendanceCheckinResultGql:
    status: str
    message: str
    student_id: strawberry.ID
    student_name: str
    checked_in_at: str
    distance_m: int | None = None
    already_checked_in: bool = False


@strawberry.type
class AttendanceLiveStudentGql:
    student_id: strawberry.ID
    student_name: str
    nis: str
    status: str | None = None
    note: str | None = None
    source: str | None = None
    checked_in_at: str | None = None
    checkin_method: str | None = None


@strawberry.type
class AttendanceLiveGql:
    session: AttendanceSessionType
    students: list[AttendanceLiveStudentGql]
    checkin_count: int


@strawberry.type
class AttendanceCheckinInfoGql:
    session_id: strawberry.ID
    class_name: str
    student_name: str
    session_date: str
    checkin_mode: str
    checkin_active: bool
    checkin_deadline: str | None
    already_checked_in: bool
    my_status: str | None
    my_checked_in_at: str | None
