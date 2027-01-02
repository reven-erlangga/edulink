/** Shared API client for auth service REST sessions + legacy GraphQL helpers. */
import { DEMO_PASSWORD, DEMO_SUBDOMAIN, URLS } from './env';

export interface GraphQLError {
  message: string;
  extensions?: { code?: string; [key: string]: unknown };
}

export interface GraphQLResponse<T = Record<string, any>> {
  data?: T;
  errors?: GraphQLError[];
}

export interface AuthErrorBody {
  reason?: string;
  message?: string;
}

export interface LoginPayload {
  access_token: string;
  refresh_token: string;
  id_token?: string;
  expires_in?: number;
  session_id?: string;
  subject?: string;
  tenant?: string;
  role?: string;
  roles?: string[];
}

export interface SessionRow {
  id: string;
  device?: string | null;
  ip?: string | null;
  user_agent?: string | null;
  source?: 'legacy' | 'hydra' | string;
  hydra_session_id?: string | null;
  created_at: string;
  expires_at: string;
  revoked_at?: string | null;
  current?: boolean;
}

export class EdulinkApi {
  constructor(
    readonly endpoint: string = URLS.api,
    readonly authEndpoint: string = URLS.auth,
  ) {}

  async request<T = Record<string, any>>(
    query: string,
    variables?: Record<string, unknown>,
    token?: string,
  ): Promise<GraphQLResponse<T>> {
    const res = await fetch(this.endpoint, {
      method: 'POST',
      headers: {
        'content-type': 'application/json',
        ...(token ? { authorization: `Bearer ${token}` } : {}),
      },
      body: JSON.stringify({ query, variables }),
    });
    return (await res.json()) as GraphQLResponse<T>;
  }

  async gql<T = Record<string, any>>(
    query: string,
    variables?: Record<string, unknown>,
    token?: string,
  ): Promise<T> {
    const res = await this.request<T>(query, variables, token);
    if (res.errors?.length) {
      throw new Error(`GraphQL error [${res.errors[0]?.extensions?.code ?? 'ERROR'}]: ${res.errors[0]?.message}`);
    }
    return (res.data ?? {}) as T;
  }

  async authRequest<T = Record<string, any>>(
    path: string,
    init: {
      method?: string;
      token?: string;
      body?: Record<string, unknown>;
      headers?: Record<string, string>;
    } = {},
  ): Promise<{ status: number; data: T; error?: AuthErrorBody }> {
    const res = await fetch(`${this.authEndpoint.replace(/\/$/, '')}${path}`, {
      method: init.method ?? 'GET',
      headers: {
        ...(init.body ? { 'content-type': 'application/json' } : {}),
        ...(init.token ? { authorization: `Bearer ${init.token}` } : {}),
        ...(init.headers ?? {}),
      },
      ...(init.body ? { body: JSON.stringify(init.body) } : {}),
    });
    const raw = (await res.json().catch(() => ({}))) as T & AuthErrorBody;
    return { status: res.status, data: raw, error: res.ok ? undefined : raw };
  }

  async loginFull(
    email: string,
    password: string = DEMO_PASSWORD,
    subdomain: string = DEMO_SUBDOMAIN,
  ): Promise<LoginPayload> {
    const res = await this.authRequest<LoginPayload>('/api/v1/auth/login', {
      method: 'POST',
      // Tenant authority is the forwarded server host; body tenant is only a cross-check.
      headers: { 'x-forwarded-host': `${subdomain}.localhost` },
      body: { tenant: subdomain, identifier: email, password, device: 'e2e-client' },
    });
    if (res.status !== 200 || !res.data.access_token) {
      throw new Error(`Login failed for ${email}: ${JSON.stringify(res.error ?? res.data)}`);
    }
    return res.data;
  }

  async login(
    email: string,
    password: string = DEMO_PASSWORD,
    subdomain: string = DEMO_SUBDOMAIN,
  ): Promise<string> {
    return (await this.loginFull(email, password, subdomain)).access_token;
  }

  async introspect(token: string): Promise<{ active?: boolean; [key: string]: any }> {
    const res = await this.authRequest('/api/v1/auth/introspect', { method: 'POST', body: { token } });
    return res.data;
  }

  async listSessions(token: string): Promise<SessionRow[]> {
    const res = await this.authRequest<{ sessions?: SessionRow[] }>('/api/v1/auth/sessions', {
      token,
    });
    if (res.status !== 200) throw new Error(`listSessions failed: ${res.status} ${JSON.stringify(res.error)}`);
    return res.data.sessions ?? [];
  }

  async revokeSession(token: string, sessionId: string): Promise<void> {
    const res = await this.authRequest(`/api/v1/auth/sessions/${encodeURIComponent(sessionId)}/revoke`, {
      method: 'POST',
      token,
      body: {},
    });
    if (res.status !== 200) throw new Error(`revokeSession failed: ${res.status} ${JSON.stringify(res.error)}`);
  }

  async revokeAllSessions(token: string, keepCurrent = false): Promise<number> {
    const res = await this.authRequest<{ revoked?: number }>('/api/v1/auth/sessions/revoke-all', {
      method: 'POST',
      token,
      body: { keep_current: keepCurrent },
    });
    if (res.status !== 200) throw new Error(`revokeAllSessions failed: ${res.status} ${JSON.stringify(res.error)}`);
    return res.data.revoked ?? 0;
  }

  async logout(payload: {
    accessToken?: string;
    refreshToken?: string;
    idTokenHint?: string;
    postLogoutRedirectUri?: string;
  }): Promise<{ status: string; logout_url?: string; subject?: string }> {
    const res = await this.authRequest('/api/v1/auth/logout', {
      method: 'POST',
      body: {
        access_token: payload.accessToken ?? '',
        refresh_token: payload.refreshToken ?? '',
        id_token_hint: payload.idTokenHint ?? '',
        post_logout_redirect_uri: payload.postLogoutRedirectUri ?? '',
      },
    });
    if (res.status !== 200) throw new Error(`logout failed: ${res.status} ${JSON.stringify(res.error)}`);
    return res.data;
  }
}

export const api = new EdulinkApi();

/** Browser localStorage token payload expected by teacher/education apps. */
export function appSessionToken(accessToken: string, idToken = ''): string {
  return JSON.stringify({
    accessToken,
    refreshToken: '',
    idToken,
    expiresAt: Math.floor(Date.now() / 1000) + 840,
    tenant: DEMO_SUBDOMAIN,
  });
}

export function uniqueMark(prefix = 'E2E'): string {
  return `${prefix}-${Date.now()}`;
}
