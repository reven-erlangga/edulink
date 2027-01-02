/**
 * Server-only client untuk apps/auth REST (forgot/reset password).
 * Jangan di-import dari komponen Svelte yang hydrate ke browser.
 */
const env = (name: string): string | undefined =>
  process.env[name] ?? (import.meta.env as Record<string, string | undefined>)[name];

export const AUTH_SERVICE_URL = (env('AUTH_SERVICE_URL') ?? 'http://localhost:8102').replace(/\/$/, '');

export interface AuthServiceError {
  reason?: string;
  message?: string;
  status: number;
}

export interface PasswordPolicy {
  min_length: number;
  max_length: number;
  require_uppercase: boolean;
  require_lowercase: boolean;
  require_digit: boolean;
  require_symbol: boolean;
}

export interface AuthSession {
  id: string;
  user_id?: string;
  organization_id?: string;
  tenant?: string;
  device?: string | null;
  ip?: string | null;
  user_agent?: string | null;
  source?: 'legacy' | 'hydra' | string;
  hydra_session_id?: string | null;
  created_at: string;
  last_seen_at?: string;
  expires_at: string;
  revoked_at?: string | null;
  current?: boolean;
}

export interface AuthMe {
  user_id?: string;
  id?: string;
  full_name?: string;
  name?: string;
  email?: string;
  phone?: string | null;
  photo_url?: string | null;
  email_verified_at?: string | null;
  roles?: Array<string | { role: string; schoolId?: string | null }>;
  permissions?: string[];
}

export interface LoginResult {
  access_token: string;
  refresh_token: string;
  id_token?: string;
  token_type?: string;
  expires_in?: number;
  subject?: string;
  session_id?: string;
  tenant?: string;
  organization_id?: string;
  role?: string;
  roles?: string[];
  /** MFA second step pending: no session exists yet; complete with mfa_token. */
  mfa_required?: boolean;
  mfa_token?: string;
  enrollment_required?: boolean;
  mfa_expires_in?: number;
}

export interface MfaEnrollStartResult {
  secret: string;
  otpauth_uri: string;
  account_name: string;
}

export interface MfaStatusResult {
  enabled: boolean;
  enrolled_at?: string;
}

export interface LogoutResult {
  status: string;
  subject?: string;
  logout_url?: string;
}

async function authFetch<T>(
  path: string,
  init?: RequestInit,
  token?: string | null,
  forwardedHost?: string,
): Promise<{ ok: boolean; status: number; data?: T; error?: AuthServiceError }> {
  try {
    const res = await fetch(`${AUTH_SERVICE_URL}${path}`, {
      ...init,
      headers: {
        'content-type': 'application/json',
        ...(token ? { authorization: `Bearer ${token}` } : {}),
        // Teruskan host tenant yang sudah divalidasi server BFF ini agar auth
        // service menurunkan tenant dari host, bukan dari body.
        ...(forwardedHost ? { 'x-forwarded-host': forwardedHost } : {}),
        ...(init?.headers ?? {}),
      },
    });
    const raw = await res.json().catch(() => ({} as Record<string, unknown>));
    if (!res.ok) {
      return {
        ok: false,
        status: res.status,
        error: {
          status: res.status,
          reason: typeof raw.reason === 'string' ? raw.reason : undefined,
          message: typeof raw.message === 'string' ? raw.message : undefined,
        },
      };
    }
    return { ok: true, status: res.status, data: raw as T };
  } catch {
    return { ok: false, status: 503, error: { status: 503, reason: 'AUTH_UNAVAILABLE' } };
  }
}

export async function loginCredentials(input: {
  tenant: string;
  identifier: string;
  password: string;
  role?: string;
  device?: string;
  /** Host tenant dari request browser (server-validated) untuk diteruskan ke auth service. */
  host?: string;
}): Promise<{ ok: boolean; status: number; data?: LoginResult; error?: AuthServiceError }> {
  return authFetch<LoginResult>('/api/v1/auth/login', {
    method: 'POST',
    body: JSON.stringify({
      tenant: input.tenant,
      identifier: input.identifier,
      password: input.password,
      role: input.role,
      device: input.device,
    }),
  }, undefined, input.host);
}

export async function fetchMeFromAuth(
  token: string,
): Promise<{ ok: boolean; status: number; data?: AuthMe; error?: AuthServiceError }> {
  return authFetch<AuthMe>('/api/v1/auth/me', { method: 'GET' }, token);
}

export async function listSessions(
  token: string,
): Promise<{ ok: boolean; status: number; data?: AuthSession[]; error?: AuthServiceError }> {
  const res = await authFetch<{ sessions?: AuthSession[]; items?: AuthSession[] }>(
    '/api/v1/auth/sessions',
    { method: 'GET' },
    token,
  );
  if (!res.ok) return { ok: false, status: res.status, error: res.error };
  return {
    ok: true,
    status: res.status,
    data: res.data?.sessions ?? res.data?.items ?? [],
  };
}

export async function revokeSession(
  token: string,
  sessionId: string,
): Promise<{ ok: boolean; status: number; data?: { status: string; revoked: boolean }; error?: AuthServiceError }> {
  return authFetch(
    `/api/v1/auth/sessions/${encodeURIComponent(sessionId)}/revoke`,
    { method: 'POST', body: '{}' },
    token,
  );
}

export async function revokeAllSessions(
  token: string,
  keepCurrent = false,
): Promise<{ ok: boolean; status: number; data?: { status: string; revoked: number }; error?: AuthServiceError }> {
  return authFetch(
    '/api/v1/auth/sessions/revoke-all',
    { method: 'POST', body: JSON.stringify({ keep_current: keepCurrent }) },
    token,
  );
}

export async function changePassword(
  token: string,
  oldPassword: string,
  newPassword: string,
): Promise<{ ok: boolean; status: number; data?: { status: string }; error?: AuthServiceError }> {
  return authFetch(
    '/api/v1/auth/change-password',
    {
      method: 'POST',
      body: JSON.stringify({ old_password: oldPassword, new_password: newPassword }),
    },
    token,
  );
}

export async function verifyMfaLogin(
  mfaToken: string,
  code: string,
): Promise<{ ok: boolean; status: number; data?: LoginResult; error?: AuthServiceError }> {
  return authFetch<LoginResult>('/api/v1/auth/mfa/verify', {
    method: 'POST',
    body: JSON.stringify({ mfa_token: mfaToken, code }),
  });
}

export async function startMfaEnrollment(
  token: string,
  pendingToken?: string,
): Promise<{ ok: boolean; status: number; data?: MfaEnrollStartResult; error?: AuthServiceError }> {
  return authFetch<MfaEnrollStartResult>(
    '/api/v1/auth/mfa/enroll/start',
    { method: 'POST', body: JSON.stringify(pendingToken ? { mfa_token: pendingToken } : {}) },
    token || undefined,
  );
}

export async function confirmMfaEnrollment(input: {
  token?: string;
  pendingToken?: string;
  code: string;
}): Promise<{ ok: boolean; status: number; data?: LoginResult & { status?: string }; error?: AuthServiceError }> {
  return authFetch<LoginResult & { status?: string }>(
    '/api/v1/auth/mfa/enroll/confirm',
    {
      method: 'POST',
      body: JSON.stringify({
        code: input.code,
        ...(input.pendingToken ? { mfa_token: input.pendingToken } : {}),
      }),
    },
    input.token || undefined,
  );
}

export async function disableMfa(
  token: string,
  password: string,
): Promise<{ ok: boolean; status: number; data?: { status: string }; error?: AuthServiceError }> {
  return authFetch('/api/v1/auth/mfa/disable', {
    method: 'POST',
    body: JSON.stringify({ password }),
  }, token);
}

export async function fetchMfaStatus(
  token: string,
): Promise<{ ok: boolean; status: number; data?: MfaStatusResult; error?: AuthServiceError }> {
  return authFetch<MfaStatusResult>('/api/v1/auth/mfa/status', { method: 'GET' }, token);
}

export async function requestEmailVerification(
  token: string,
): Promise<{ ok: boolean; status: number; data?: { status: string }; error?: AuthServiceError }> {
  return authFetch('/api/v1/auth/email/request-verification', { method: 'POST', body: '{}' }, token);
}

export async function verifyEmailCode(
  token: string,
  code: string,
): Promise<{ ok: boolean; status: number; data?: { status: string }; error?: AuthServiceError }> {
  return authFetch('/api/v1/auth/email/verify', {
    method: 'POST',
    body: JSON.stringify({ code }),
  }, token);
}

export async function logoutTokens(input: {
  accessToken?: string;
  refreshToken?: string;
  idTokenHint?: string;
  postLogoutRedirectUri?: string;
}): Promise<{ ok: boolean; status: number; data?: LogoutResult; error?: AuthServiceError }> {
  return authFetch<LogoutResult>('/api/v1/auth/logout', {
    method: 'POST',
    body: JSON.stringify({
      access_token: input.accessToken ?? '',
      refresh_token: input.refreshToken ?? '',
      id_token_hint: input.idTokenHint ?? '',
      post_logout_redirect_uri: input.postLogoutRedirectUri ?? '',
    }),
  });
}

export async function requestPasswordReset(input: {
  tenant: string;
  identifier: string;
  /** Host tenant dari request browser (server-validated) untuk diteruskan ke auth service. */
  host?: string;
}): Promise<{ ok: boolean; status: number; error?: AuthServiceError }> {
  return authFetch('/api/v1/auth/forgot-password', {
    method: 'POST',
    body: JSON.stringify({ tenant: input.tenant, identifier: input.identifier }),
  }, undefined, input.host);
}

export async function resetPassword(
  token: string,
  password: string,
): Promise<{ ok: boolean; status: number; error?: AuthServiceError }> {
  return authFetch('/api/v1/auth/reset-password', {
    method: 'POST',
    body: JSON.stringify({ token, password }),
  });
}

export async function fetchPasswordPolicy(): Promise<PasswordPolicy | null> {
  const res = await authFetch<PasswordPolicy>('/api/v1/auth/password-policy', { method: 'GET' });
  return res.ok && res.data ? res.data : null;
}
