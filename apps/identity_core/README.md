# S1 · Identity & Core

## Purpose

Own authentication, authorization, tenant core entities, configuration, and audit.

## Boundaries

**In scope**

- Login, refresh, logout, password reset, activation
- Sessions and tokens
- Users, invitations, roles, RBAC matrix
- Organizations, schools, school settings
- Config engine and overrides
- Audit log writer and reader
- DPA and consent records owned by the organization

**Out of scope**

- Student, guardian, teacher master data
- Academic records and grades
- Attendance and CBT
- Finance and billing
- Chat, notifications, media processing
- Platform admin database tables

## Owned Data

`organizations`, `schools`, `users`, `user_roles`, `user_invitations`,
`user_sessions`, `password_resets`, `roles`, `permissions`, `audit_logs`,
`config_registry`, `config_overrides`, `organization_settings`,
`consent_records`, `dpa_acceptances`, `dpa_versions`.

## Current Source Modules

- `backend/app/features/identity_access`
- `backend/app/features/organizations`
- `backend/app/features/school_settings`
- `backend/app/domains/tenant/services/{auth,roles,scope,onboarding,audit}.py`
- `backend/app/services/config.py`, `backend/app/services/config_repo.py`

## Cross-Service Contracts

- Exposes auth verification, permission checks, user/school lookup, config lookup, audit ingestion.
- Consumes tenant resolution metadata from S6.
- Sends notification commands to S5 when auth events need notification.

## Extraction Order

First domain service. Required by every other service and the gateway.
