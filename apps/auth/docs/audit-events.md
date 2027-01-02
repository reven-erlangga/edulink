# Auth audit event catalog

Authoritative Go definition:
`apps/auth/internal/feature/auth/biz/audit_catalog.go`.
Actions are stable identifiers consumed by Fluent Bit, OpenObserve
(`auth_audit`), and dashboards. New events must be added to both the catalog
and this document.

## Payload rules

Every event is written to `auth_audit_logs` and, when configured, the JSONL
audit sink. Before persistence:

- **Redacted to `[redacted]`:** passwords, password hashes, reset/access/
  refresh/ID tokens, activation codes, authorization headers, cookies, OTPs,
  API keys, credentials, secrets.
- **Partially masked:** `email` (`a***@***.id`), `phone` (`+***7890`),
  `full_name`/`name` (`A***`), `nik`/`nisn`/`nis`, address, birth date/place,
  and identifier values.
- **Never written:** submitted credentials, raw reset/activation codes, bearer
  tokens, or full request bodies.
- Top-level `ip`, `user_agent`, `actor_user_id`, `target_user_id`, and
  `organization_id` remain for security correlation; they are not part of the
  free-form payload masking.

## Events

| Action | Category | Severity | Emitted when |
|---|---|---|---|
| `login.success` | authentication | info | Credentials accepted, session established. |
| `login.failed` | authentication | warning | Reason in `meta.reason`: `bad_credentials`, `account_disabled`, `account_locked`, `role_not_allowed`, `rate_limited`, `hydra_unavailable`. |
| `account.lockout` | authentication | critical | Failed-attempt threshold reached; includes `failed_attempts` and `locked_until`. |
| `logout` | authentication | info | Tokens/sessions revoked. |
| `password.reset.requested` | password | notice | Reset link issued. |
| `password.reset.completed` | password | notice | Reset token consumed. |
| `password.reset.rate_limited` | password | warning | `meta.scope` = `ip` or `account`. |
| `password.change` | password | notice | Authenticated password change. |
| `password.change.failed` | password | warning | Current password mismatch. |
| `activation.issue` | activation | notice | Student/guardian activation code issued. |
| `activation.accept` | activation | notice | Activation code consumed. |
| `invitation.create` | invitation | notice | Invitation created. |
| `invitation.resend` | invitation | notice | Invitation resent. |
| `invitation.cancel` | invitation | notice | Invitation cancelled. |
| `invitation.accept` | invitation | notice | Invitation accepted. |
| `session.revoke` | session | notice | One session revoked. |
| `session.revoke_all` | session | notice | All sessions revoked. |
| `user.update` | user_admin | notice | Admin identity/scope update. |
| `user.deactivate` | user_admin | notice | User deactivated + sessions revoked. |
| `user.reactivate` | user_admin | notice | User reactivated + lockout cleared. |
| `user.import` | user_admin | notice | Bulk import. |
| `role.sync` | user_admin | notice | Internal role/scope sync. |

## Platform (portal) events

The Laravel/Filament portal writes `platform_audit_logs` through
`App\Support\Audit\AuthAuditLogger`:

| Action | Emitted when |
|---|---|
| `platform.auth.login.success` | Filament/Google login succeeds. |
| `platform.auth.login.failed` | Credentials or panel access rejected. |
| `platform.auth.login.rate_limited` | Filament login throttle rejects the attempt. |
| `platform.auth.lockout` | Laravel `Lockout` event. |
| `platform.auth.logout` | Admin logout. |
| `platform.auth.password.reset` | Password reset completed. |

Portal payloads use the same masking rules via `App\Support\Audit\PiiMasker`;
`HasLog` model lifecycle audit also masks before writing.

## Metrics

`GET /metrics` on the auth service (internal scrape only):

| Metric | Labels | Meaning |
|---|---|---|
| `edulink_auth_login_failed_total` | `reason` | Rejected login attempts. |
| `edulink_auth_account_lockout_total` | none | New lockouts. |
| `edulink_auth_rate_limited_total` | `scope` (`login`, `password_reset_ip`, `password_reset_account`) | Rate-limit rejections. |

Labels must never include emails, identifiers, IPs, tokens, or free-form
values.
