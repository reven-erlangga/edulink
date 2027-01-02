/**
 * Klien sesi/auth REST untuk PWA guru & education — lewat BFF client
 * (`/api/auth/*`) yang meneruskan ke apps/auth dengan Bearer token Hydra.
 */
import { getAccessToken, type HydraConfig } from './auth';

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

export class AuthApiError extends Error {
  code: string;
  constructor(message: string, code = 'FAILED') {
    super(message);
    this.code = code;
  }
}

async function authRequest<T>(
  config: HydraConfig,
  baseUrl: string,
  path: string,
  method: 'GET' | 'POST',
  body?: Record<string, unknown>,
): Promise<T> {
  const token = await getAccessToken(config);
  if (!token) throw new AuthApiError('Sesi berakhir', 'UNAUTHORIZED');
  const res = await fetch(`${baseUrl.replace(/\/$/, '')}/api/auth${path}`, {
    method,
    headers: {
      ...(body ? { 'content-type': 'application/json' } : {}),
      authorization: `Bearer ${token}`,
    },
    ...(body ? { body: JSON.stringify(body) } : {}),
  });
  const data = (await res.json().catch(() => ({}))) as Record<string, unknown>;
  if (!res.ok) {
    const code = typeof data.reason === 'string' ? data.reason : `HTTP_${res.status}`;
    const message = typeof data.message === 'string' ? data.message : `HTTP ${res.status}`;
    throw new AuthApiError(message, code);
  }
  return data as T;
}

export async function listAuthSessions(config: HydraConfig, baseUrl: string): Promise<AuthSession[]> {
  const data = await authRequest<{ sessions?: AuthSession[] }>(config, baseUrl, '/sessions', 'GET');
  return data.sessions ?? [];
}

export async function revokeAuthSession(
  config: HydraConfig,
  baseUrl: string,
  sessionId: string,
): Promise<void> {
  await authRequest(config, baseUrl, '/revoke-session', 'POST', { sessionId });
}

export async function revokeAllAuthSessions(
  config: HydraConfig,
  baseUrl: string,
  keepCurrent = false,
): Promise<number> {
  const data = await authRequest<{ revoked?: number }>(config, baseUrl, '/revoke-all', 'POST', {
    keepCurrent,
  });
  return data.revoked ?? 0;
}

export async function changeAuthPassword(
  config: HydraConfig,
  baseUrl: string,
  oldPassword: string,
  newPassword: string,
): Promise<void> {
  await authRequest(config, baseUrl, '/change-password', 'POST', { oldPassword, newPassword });
}
