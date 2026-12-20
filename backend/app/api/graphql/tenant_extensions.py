"""Extended Tenant GraphQL — composition shim (plans/33).

Implementasi per-fitur kini tinggal di `backend/app/features/*/api/resolvers.py`.
File ini hanya mempertahankan nama lama `ExtendedTenantQuery/Mutation` untuk
composition di `tenant.py`.
"""
from __future__ import annotations

from strawberry.tools import merge_types

from app.features.assessments.api.resolvers import AssessmentsMutation, AssessmentsQuery
from app.features.assignments.api.resolvers import AssignmentsMutation, AssignmentsQuery
from app.features.attendance.api.resolvers import AttendanceMutation, AttendanceQuery

# Compatibility re-exports for existing imports/tests.
from app.features.communications.api.helpers import _validate_chat_attachment  # noqa: F401
from app.features.communications.api.resolvers import CommunicationsMutation, CommunicationsQuery
from app.features.communications.api.types import ChatAttachmentInput  # noqa: F401
from app.features.finance.api.resolvers import FinanceMutation, FinanceQuery
from app.features.operations.api.resolvers import OperationsMutation, OperationsQuery
from app.features.school_settings.api.resolvers import SchoolSettingsMutation, SchoolSettingsQuery

ExtendedTenantQuery = merge_types(
    "ExtendedTenantQuery",
    (
        SchoolSettingsQuery,
        AssessmentsQuery,
        CommunicationsQuery,
        FinanceQuery,
        AssignmentsQuery,
        OperationsQuery,
        AttendanceQuery,
    ),
)
ExtendedTenantMutation = merge_types(
    "ExtendedTenantMutation",
    (
        SchoolSettingsMutation,
        AssessmentsMutation,
        CommunicationsMutation,
        FinanceMutation,
        AssignmentsMutation,
        OperationsMutation,
        AttendanceMutation,
    ),
)

__all__ = ["ExtendedTenantMutation", "ExtendedTenantQuery"]
