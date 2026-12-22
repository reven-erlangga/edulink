from __future__ import annotations

import strawberry


@strawberry.type
class ConfigSettingType:
    key: str
    value_json: str
    scope: str
    description: str | None
    label: str = ""
    group: str = "Umum"
    value_type: str = "string"
    default_value_json: str = ""
    allowed_values: list[str] | None = None
    min_value: int | None = None
    max_value: int | None = None
    scopes: list[str] | None = None


@strawberry.type
class GeofenceClassGql:
    class_id: strawberry.ID
    class_name: str
    room_name: str | None
    latitude: float | None
    longitude: float | None
    radius_m: int | None


@strawberry.type
class AttendanceGeofenceGql:
    school_id: strawberry.ID
    school_name: str
    latitude: float | None
    longitude: float | None
    radius_m: int | None
    classes: list[GeofenceClassGql]


@strawberry.type
class AttendanceVoiceConsentGql:
    school_id: strawberry.ID
    consented: bool
    policy_version: str | None
    accepted_at: str | None


@strawberry.type
class ConsentRecordGql:
    id: strawberry.ID
    school_id: strawberry.ID | None
    school_name: str | None
    user_id: strawberry.ID
    user_name: str | None
    student_id: strawberry.ID | None
    student_name: str | None
    consent_type: str
    policy_version: str
    accepted_at: str


@strawberry.type
class ConsentActivePolicyGql:
    consent_type: str
    policy_version: str
    record_count: int
    latest_accepted_at: str | None


@strawberry.type
class ConsentSchoolStatusGql:
    school_id: strawberry.ID
    school_name: str
    consented: bool
    policy_version: str | None
    accepted_at: str | None
    record_count: int


@strawberry.type
class ConsentOverviewGql:
    records: list[ConsentRecordGql]
    active_policies: list[ConsentActivePolicyGql]
    schools: list[ConsentSchoolStatusGql]
    total_records: int
