# S6 · Platform

## Purpose

Own the superadmin platform control plane, provisioning, and billing gates.

## Boundaries

**In scope**

- Platform admin authentication and permissions
- `/admin/graphql`
- Tenant catalog and resolution metadata
- Tenant provisioning and activation
- Platform billing gates, subscriptions, invoices
- Platform audit, support tickets, portal settings

**Out of scope**

- Tenant business tables and tenant-domain business logic
- Tenant user sessions
- Tenant billing or student payments
- Direct writes to tenant databases outside service contracts

## Owned Data

Entire `edulink_platform` database, including `platform_users`, `tenants`,
`tenant_provisioning_jobs`, `subscriptions`, `invoices`, `plans`,
`platform_audit_logs`, `product_events`, `school_invitations`, support ticket
tables, and `portal_settings`.

## Current Source Modules

- `backend/app/api/graphql/platform.py`
- `backend/app/domains/platform`
- `migrations/platform`

## Cross-Service Contracts

- Owns tenant catalog and exposes tenant resolution metadata to gateway/S1-S5.
- Calls S1 onboarding to create organization and owner records.
- Calls S1 to invalidate cache/session state on suspension.
- Never queries tenant business tables directly.

## Extraction Order

Last domain service. The platform control plane can remain routed through the
monolith longest because it is isolated from tenant request paths.
