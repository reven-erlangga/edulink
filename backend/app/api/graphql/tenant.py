"""GraphQL tenant schema — composition root (plans/33).

Implementasi resolver per-fitur tinggal di `backend/app/features/*/api/resolvers.py`.
File ini hanya merakit schema tenant dan me-re-export nama lama
(`TenantContext`, helper attendance, dan tipe) agar import existing tidak pecah.
"""
from __future__ import annotations

from typing import Any

import strawberry
from strawberry.extensions import DisableIntrospection, MaxAliasesLimiter, MaxTokensLimiter, QueryDepthLimiter
from strawberry.fastapi import GraphQLRouter
from strawberry.tools import merge_types

from app.api.graphql.tenant_extensions import ExtendedTenantMutation, ExtendedTenantQuery
from app.features.academics.api.resolvers import AcademicsMutation, AcademicsQuery

# Re-export tipe lama.
from app.features.academics.api.types import (  # noqa: F401
    AcademicYearType,
    ClassDetailType,
    ClassType,
    EnrollmentType,
    SemesterType,
    SubjectType,
    TimetableSlotType,
)
from app.features.assessments.api.types import AssessmentType, GradeEntryInput, GradeType  # noqa: F401
from app.features.attendance.api.types import (  # noqa: F401
    AttendanceCheckinInfoGql,
    AttendanceCheckinResultGql,
    AttendanceItemInput,
    AttendanceLiveGql,
    AttendanceLiveStudentGql,
    AttendanceQrTokenGql,
    AttendanceRecordType,
    AttendanceSessionType,
)

# Re-export helper attendance untuk kompatibilitas (main.py/media.py).
from app.features.attendance.infrastructure.helpers import (  # noqa: F401
    _att_activate_checkin,
    _att_cfg,
    _att_class_access,
    _att_fetch_raw,
    _att_fetch_session,
    _att_session_obj,
    _iso,
    _notify_attendance_push,
)
from app.features.cbt.api.resolvers import CbtMutation, CbtQuery
from app.features.identity_access.api.resolvers import IdentityMutation, IdentityQuery
from app.features.identity_access.api.types import (  # noqa: F401
    AuthPayload,
    ImportErrorType,
    ImportResultType,
    ImportUserInput,
    InvitationType,
    LoginArgs,
    MeType,
    RoleMatrixType,
    RoleType,
    SessionType,
    StudentActivationOK,
    UserType,
)
from app.features.media_assets.api.resolvers import MediaAssetsMutation, MediaAssetsQuery
from app.features.organizations.api.resolvers import OrganizationsMutation, OrganizationsQuery
from app.features.organizations.api.types import PlanInfoType, SchoolType, TenantSummaryType  # noqa: F401
from app.features.people.api.resolvers import PeopleMutation, PeopleQuery
from app.features.people.api.types import (  # noqa: F401
    ActivationCodeOut,
    ActivationIssued,
    CreateGuardianArgs,
    CreateStudentArgs,
    GuardianOut,
    ImportConfirmResult,
    ImportJobType,
    ImportPreviewResult,
    ImportPreviewRowType,
    StudentDetailType,
    StudentImportRowInput,
    StudentType,
    TeacherOut,
)
from app.shared.context import TenantContext, tenant_context_getter  # noqa: F401

_MergedTenantQuery = merge_types(
    "TenantQuery",
    (IdentityQuery, OrganizationsQuery, PeopleQuery, AcademicsQuery, ExtendedTenantQuery, CbtQuery, MediaAssetsQuery),
)
_MergedTenantMutation = merge_types(
    "TenantMutation",
    (
        IdentityMutation,
        OrganizationsMutation,
        PeopleMutation,
        AcademicsMutation,
        ExtendedTenantMutation,
        CbtMutation,
        MediaAssetsMutation,
    ),
)
_extensions: list[Any] = [
    lambda: QueryDepthLimiter(max_depth=12),
    lambda: MaxAliasesLimiter(max_alias_count=20),
    lambda: MaxTokensLimiter(max_token_count=5000),
]
try:
    from app.core.config import settings as _app_settings

    if _app_settings().env.strip().lower() in {"prod", "production", "staging"}:
        _extensions.append(DisableIntrospection)
except Exception:
    pass

_schema = strawberry.Schema(
    query=_MergedTenantQuery,
    mutation=_MergedTenantMutation,
    extensions=_extensions,
)


graphql_tenant_router: GraphQLRouter = GraphQLRouter(
    _schema,
    path="/graphql",
    context_getter=tenant_context_getter,
    graphql_ide="in-playground",  # type: ignore[arg-type]
)
