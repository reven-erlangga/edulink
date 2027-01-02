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

async function authFetch<T>(
  path: string,
  init?: RequestInit,
): Promise<{ ok: boolean; status: number; data?: T; error?: AuthServiceError }> {
  try {
    const res = await fetch(`${AUTH_SERVICE_URL}${path}`, {
      ...init,
      headers: {
        'content-type': 'application/json',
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

export async function requestPasswordReset(input: {
  tenant: string;
  identifier: string;
}): Promise<{ ok: boolean; status: number; error?: AuthServiceError }> {
  return authFetch('/api/v1/auth/forgot-password', {
    method: 'POST',
    body: JSON.stringify({ tenant: input.tenant, identifier: input.identifier }),
  });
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
