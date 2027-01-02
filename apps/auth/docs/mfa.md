# MFA, email verification, and security notifications

## Product decisions (v1)

- **Method**: TOTP authenticator codes (RFC 6238, HMAC-SHA1). Period and
  digit count are policy-driven (platform keys `auth.mfa_totp_*`), never
  hard-coded in flows.
- **Enrollment is opt-in per user** by default. Organizations may require
  MFA for specific roles via `auth.mfa_required_roles` (comma-separated).
  Required-role users who have not enrolled get a pending login that can
  only enroll (and thereby completes login); no session exists before that.
- **Login step-up**: after a correct password, users with active MFA get
  no tokens. Instead the service issues a short-lived pending challenge
  (`auth.mfa_pending_ttl_minutes`, `auth.mfa_max_attempts`); a correct TOTP
  code completes the normal Hydra login. Wrong codes consume attempts;
  exhausted challenges are invalidated and the user must log in again.
- **Disable** requires password re-authentication (possession of the
  session alone is not enough). Recovery codes / authenticator loss are a
  follow-up; admins can still reset access through existing user-admin flows.
- **Kill switch**: `auth.mfa_enabled` (platform) / `AUTH_MFA_ENABLED`
  (local fallback). When off, no challenges are issued and enrollment is
  rejected; existing enrollments are ignored at login.
- **Email verification**: authenticated users can request a 6-digit OTP
  (`auth.email_verification_ttl_minutes`) sent to the account email;
  consuming it sets `users.email_verified_at`. OTPs are stored hashed,
  single-use, and attempt-limited.
- **Security notifications** (best-effort email via Plunk, audited; failures
  never fail the triggering event): new login from an unseen device/IP,
  password changed (change or reset), email verified, MFA enabled,
  MFA disabled, plus the verification OTP itself.

## Configuration

Platform config engine keys (organization scope, `Keamanan` group):
`auth.mfa_enabled`, `auth.mfa_required_roles`,
`auth.mfa_pending_ttl_minutes`, `auth.mfa_totp_period_seconds`,
`auth.mfa_totp_digits`, `auth.mfa_max_attempts`,
`auth.email_verification_ttl_minutes`. Local fallbacks live in
`security:` of `configs/config.yaml` / `AUTH_MFA_*` env vars. The platform
policy resolver overrides local values per organization when wired;
out-of-range or missing platform MFA fields keep local values.

## Storage

Migration `0006_mfa_email_verification.sql`: `auth_user_mfa` (base32 TOTP
secret at rest — protect the auth DB like credential material),
`auth_mfa_login_challenges` (hashed pending tokens only),
`auth_email_verification_tokens` (hashed OTPs), and
`auth_users.email_verified_at`.
