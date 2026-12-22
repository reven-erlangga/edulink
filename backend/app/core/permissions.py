"""RBAC matrix engine — single source of runtime truth.

Dokumen sumber: plans/08-rbac-matrix.md §8.5 (+ plans/21 §21.3 untuk role `it`).
Semua role = 1 kata Inggris; level ditentukan oleh user_roles.school_id
(NULL = org-level, NOT NULL = school-level).

Permission format: {resource}.{action}[.{qualifier}]

Catatan: config keys `school.it_assignable_roles`, `school.it_can_manage_admins`
default di sini HANYA sementara — Fase 0 seed config_registry (plans/17 §17.3)
lalu engine membaca dari resolusi config, bukan dari file ini (WAJIB dipindah).
"""
from __future__ import annotations

from enum import StrEnum
from typing import Final


class Role(StrEnum):
    # Org-level: school_id NULL
    OWNER = "owner"
    ADMIN = "admin"
    TREASURER = "treasurer"
    # School-level: school_id NOT NULL
    PRINCIPAL = "principal"
    IT = "it"
    TEACHER = "teacher"
    STUDENT = "student"
    PARENT = "parent"
    FINANCE = "finance"
    LIBRARIAN = "librarian"
    STAFF = "staff"


ORG_LEVEL_ROLES: Final[frozenset[str]] = frozenset({Role.OWNER, Role.ADMIN, Role.TREASURER})
SCHOOL_LEVEL_ROLES: Final[frozenset[str]] = frozenset(Role) - ORG_LEVEL_ROLES
# Role yang hanya legal pada level org — tidak boleh menempel ke sekolah
ORG_EXCLUSIVE_ROLES: Final[frozenset[str]] = frozenset({Role.OWNER, Role.TREASURER})


class Permission(StrEnum):
    # org / yayasan
    ORG_READ = "org.read"
    ORG_UPDATE = "org.update"
    ORG_BRANDING_UPDATE = "org.branding.update"
    ORG_CONFIG_UPDATE = "org.config.update"
    ORG_BILLING_READ = "org.billing.read"
    ORG_BILLING_UPDATE = "org.billing.update"
    ORG_SCHOOL_CREATE = "org.school.create"
    ORG_SCHOOL_UPDATE = "org.school.update"
    ORG_SCHOOL_DELETE = "org.school.delete"
    ORG_QUOTA_SET = "org.quota.set"
    ORG_ROLE_ASSIGN = "org.role.assign"
    ORG_TRANSFER_APPROVE = "org.transfer.approve"
    ORG_EXPORT_ALL_SCHOOLS = "org.export.all_schools"
    # school
    SCHOOL_READ = "school.read"
    SCHOOL_CONFIG_UPDATE = "school.config.update"
    SETTING_READ = "setting.read"
    SETTING_UPDATE = "setting.update"
    # users & roles
    USER_READ = "user.read"
    USER_CREATE = "user.create"
    USER_UPDATE = "user.update"
    USER_DELETE = "user.delete"
    USER_RESET_PASSWORD = "user.reset_password"
    ROLE_READ = "role.read"
    ROLE_ASSIGN = "role.assign"
    ROLE_UNASSIGN = "role.unassign"
    # data master
    STUDENT_READ = "student.read"
    STUDENT_CREATE = "student.create"
    STUDENT_UPDATE = "student.update"
    STUDENT_DELETE = "student.delete"
    TEACHER_READ = "teacher.read"
    TEACHER_MANAGE = "teacher.manage"
    CLASS_READ = "class.read"
    CLASS_MANAGE = "class.manage"
    SUBJECT_READ = "subject.read"
    SUBJECT_MANAGE = "subject.manage"
    ENROLLMENT_MANAGE = "enrollment.manage"
    PROMOTION_RUN = "promotion.run"
    TRANSFER_REQUEST = "transfer.request"
    # akademik
    ATTENDANCE_READ = "attendance.read"
    ATTENDANCE_WRITE = "attendance.write"
    ATTENDANCE_OVERRIDE = "attendance.override"
    ASSESSMENT_READ = "assessment.read"
    ASSESSMENT_WRITE = "assessment.write"
    GRADE_READ = "grade.read"
    GRADE_WRITE = "grade.write"
    REPORT_CARD_READ = "report_card.read"
    REPORT_CARD_PUBLISH = "report_card.publish"
    REPORT_CONSOLIDATED = "report.consolidated"
    # keuangan
    BILL_READ = "bill.read"
    BILL_WRITE = "bill.write"
    BILL_VOID = "bill.void"
    PAYMENT_READ = "payment.read"
    PAYMENT_REFUND = "payment.refund"
    # umum
    EXPORT_THIS_SCHOOL = "export.this_school"
    EXPORT_ALL_SCHOOLS = "export.all_schools"
    AUDIT_READ = "audit.read"


ACADEMIC_READ_ONLY: Final[frozenset[str]] = frozenset({
    Permission.STUDENT_READ, Permission.CLASS_READ, Permission.SUBJECT_READ,
    Permission.TEACHER_READ, Permission.GRADE_READ, Permission.ATTENDANCE_READ,
})

# --- Delegasi `it` (plans/21 §21.3) ----------------------------------------
# SEMENTARA konstanta; Fase 0 wajib seed ke config_registry (plans/17 §17.3)
# lalu guard membaca dari resolusi config — pindahkan, jangan biarkan di sini.
IT_ASSIGNABLE_ROLES_DEFAULT: Final[tuple[str, ...]] = ("teacher", "staff", "librarian", "finance")
IT_CAN_MANAGE_ADMINS_DEFAULT: Final[bool] = False

# Permission yang tidak bisa dioverride org (plans/08 §8.7)
LOCKED_PERMISSIONS: Final[frozenset[str]] = frozenset({
    Permission.STUDENT_DELETE,        # hanya owner
    Permission.PAYMENT_REFUND,        # hanya owner
    Permission.ORG_SCHOOL_DELETE,     # hanya owner
})


DEFAULT_ROLE_PERMISSIONS: Final[dict[str, frozenset[str]]] = {
    Role.OWNER: frozenset({
        Permission.ORG_READ, Permission.ORG_UPDATE, Permission.ORG_BRANDING_UPDATE,
        Permission.ORG_CONFIG_UPDATE, Permission.ORG_BILLING_READ, Permission.ORG_BILLING_UPDATE,
        Permission.ORG_SCHOOL_CREATE, Permission.ORG_SCHOOL_UPDATE, Permission.ORG_SCHOOL_DELETE,
        Permission.ORG_QUOTA_SET, Permission.ORG_ROLE_ASSIGN, Permission.ORG_TRANSFER_APPROVE,
        Permission.ORG_EXPORT_ALL_SCHOOLS, Permission.SCHOOL_READ, Permission.SCHOOL_CONFIG_UPDATE,
        Permission.STUDENT_READ, Permission.STUDENT_CREATE, Permission.STUDENT_UPDATE,
        Permission.STUDENT_DELETE, Permission.USER_READ, Permission.USER_CREATE,
        Permission.USER_UPDATE, Permission.USER_DELETE, Permission.USER_RESET_PASSWORD,
        Permission.AUDIT_READ, Permission.ATTENDANCE_WRITE, Permission.ATTENDANCE_OVERRIDE,
        Permission.ASSESSMENT_WRITE, Permission.GRADE_WRITE, Permission.ASSESSMENT_READ,
        Permission.GRADE_READ, Permission.ATTENDANCE_READ,
        Permission.REPORT_CONSOLIDATED, Permission.EXPORT_ALL_SCHOOLS, Permission.EXPORT_THIS_SCHOOL,
        Permission.PAYMENT_REFUND, Permission.BILL_VOID, Permission.BILL_READ, Permission.BILL_WRITE,
        Permission.PAYMENT_READ, Permission.REPORT_CARD_PUBLISH,
        Permission.PROMOTION_RUN, Permission.SETTING_READ, Permission.SETTING_UPDATE,
        Permission.ENROLLMENT_MANAGE, Permission.TEACHER_MANAGE, Permission.SUBJECT_MANAGE,
        Permission.CLASS_MANAGE,
    }) | ACADEMIC_READ_ONLY,
    Role.ADMIN: frozenset({
        Permission.ORG_READ, Permission.ORG_BRANDING_UPDATE, Permission.ORG_CONFIG_UPDATE,
        Permission.ORG_BILLING_READ, Permission.ORG_SCHOOL_CREATE, Permission.ORG_SCHOOL_UPDATE,
        Permission.ORG_QUOTA_SET, Permission.ORG_ROLE_ASSIGN, Permission.ORG_TRANSFER_APPROVE,
        Permission.ORG_EXPORT_ALL_SCHOOLS, Permission.SCHOOL_READ, Permission.SCHOOL_CONFIG_UPDATE,
        Permission.STUDENT_READ, Permission.STUDENT_CREATE, Permission.STUDENT_UPDATE,
        Permission.USER_READ, Permission.USER_CREATE, Permission.USER_UPDATE,
        Permission.USER_DELETE, Permission.USER_RESET_PASSWORD, Permission.AUDIT_READ,
        Permission.REPORT_CONSOLIDATED, Permission.ATTENDANCE_WRITE,
        Permission.ASSESSMENT_WRITE, Permission.GRADE_WRITE,
        Permission.EXPORT_ALL_SCHOOLS, Permission.EXPORT_THIS_SCHOOL, Permission.BILL_VOID,
        Permission.BILL_READ, Permission.BILL_WRITE, Permission.PAYMENT_READ,
        Permission.REPORT_CARD_PUBLISH, Permission.PROMOTION_RUN,
        Permission.SETTING_READ, Permission.SETTING_UPDATE,
        Permission.ENROLLMENT_MANAGE, Permission.TEACHER_MANAGE, Permission.SUBJECT_MANAGE,
        Permission.CLASS_MANAGE,
    }) | ACADEMIC_READ_ONLY,
    Role.TREASURER: frozenset({
        Permission.ORG_BILLING_READ, Permission.REPORT_CONSOLIDATED, Permission.AUDIT_READ,
        Permission.USER_READ, Permission.SCHOOL_READ, Permission.EXPORT_ALL_SCHOOLS,
        Permission.EXPORT_THIS_SCHOOL, Permission.BILL_READ, Permission.PAYMENT_READ,
    }) | ACADEMIC_READ_ONLY,
    Role.PRINCIPAL: frozenset({
        Permission.SCHOOL_READ, Permission.SCHOOL_CONFIG_UPDATE, Permission.SETTING_READ,
        Permission.SETTING_UPDATE, Permission.USER_READ, Permission.USER_CREATE, Permission.USER_UPDATE,
        Permission.STUDENT_READ, Permission.STUDENT_CREATE, Permission.STUDENT_UPDATE,
        Permission.TEACHER_READ, Permission.TEACHER_MANAGE, Permission.CLASS_READ, Permission.CLASS_MANAGE,
        Permission.SUBJECT_READ, Permission.SUBJECT_MANAGE, Permission.ENROLLMENT_MANAGE,
        Permission.PROMOTION_RUN, Permission.TRANSFER_REQUEST, Permission.ATTENDANCE_READ,
        Permission.ATTENDANCE_OVERRIDE, Permission.ASSESSMENT_READ, Permission.GRADE_READ,
        Permission.REPORT_CARD_READ, Permission.REPORT_CARD_PUBLISH, Permission.BILL_READ,
        Permission.AUDIT_READ, Permission.EXPORT_THIS_SCHOOL,
    }),
    Role.IT: frozenset({
        Permission.USER_READ, Permission.USER_CREATE, Permission.USER_UPDATE,
        Permission.USER_RESET_PASSWORD, Permission.ROLE_READ, Permission.ROLE_ASSIGN,
        Permission.ROLE_UNASSIGN, Permission.STUDENT_READ, Permission.SETTING_READ,
    }),
    Role.TEACHER: frozenset({
        Permission.USER_READ, Permission.STUDENT_READ, Permission.TEACHER_READ,
        Permission.CLASS_READ, Permission.CLASS_MANAGE, Permission.SUBJECT_MANAGE,
        Permission.STUDENT_CREATE, Permission.ENROLLMENT_MANAGE,
        Permission.SUBJECT_READ, Permission.ATTENDANCE_READ,
        Permission.ATTENDANCE_WRITE, Permission.ASSESSMENT_READ, Permission.ASSESSMENT_WRITE,
        Permission.GRADE_READ, Permission.GRADE_WRITE, Permission.REPORT_CARD_READ,
        Permission.SCHOOL_READ, Permission.TEACHER_MANAGE, Permission.SETTING_READ,
        Permission.EXPORT_THIS_SCHOOL,
    }),
    Role.STUDENT: frozenset({
        Permission.STUDENT_READ, Permission.CLASS_READ, Permission.SUBJECT_READ,
        Permission.ATTENDANCE_READ, Permission.ASSESSMENT_READ, Permission.GRADE_READ,
        Permission.REPORT_CARD_READ, Permission.BILL_READ, Permission.EXPORT_THIS_SCHOOL,
    }),
    Role.PARENT: frozenset({
        Permission.STUDENT_READ, Permission.USER_READ, Permission.CLASS_READ,
        Permission.ATTENDANCE_READ, Permission.GRADE_READ, Permission.REPORT_CARD_READ,
        Permission.BILL_READ, Permission.PAYMENT_READ, Permission.EXPORT_THIS_SCHOOL,
    }),
    Role.FINANCE: frozenset({
        Permission.USER_READ, Permission.BILL_READ,
        Permission.BILL_WRITE, Permission.PAYMENT_READ, Permission.EXPORT_THIS_SCHOOL,
        Permission.AUDIT_READ, Permission.SETTING_READ,
    }) | ACADEMIC_READ_ONLY,
    Role.LIBRARIAN: frozenset({
        Permission.STUDENT_READ, Permission.CLASS_READ, Permission.SUBJECT_READ,
        Permission.TEACHER_READ, Permission.ATTENDANCE_READ, Permission.GRADE_READ,
        Permission.USER_READ, Permission.BILL_READ, Permission.SETTING_READ,
    }),
    Role.STAFF: frozenset({
        Permission.STUDENT_READ, Permission.CLASS_READ, Permission.SUBJECT_READ,
        Permission.TEACHER_READ, Permission.ATTENDANCE_READ, Permission.GRADE_READ,
        Permission.USER_READ, Permission.BILL_READ, Permission.SETTING_READ,
    }),
}

