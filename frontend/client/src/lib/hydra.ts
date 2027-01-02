/**
 * Server-only helper Ory Hydra (plans/30 §5) — BFF untuk ketiga surface:
 * authorize redirect (+PKCE), callback token exchange, refresh, Admin API.
 * Secret hanya dibaca di server; tidak ada yang boleh diimpor komponen klien.
 */
import type { APIContext } from 'astro';
import { createHash, randomBytes } from 'node:crypto';
import { AT_COOKIE, RT_COOKIE, SD_COOKIE, gql } from './gql/server';
import { AUTH_SERVICE_URL } from './auth-service';
import { surfaceFromHost, tenantSlugForHost } from './tenant';

const env = (name: string) =>
  process.env[name] ?? (import.meta.env as Record<string, string | undefined>)[name];

export const HYDRA_PUBLIC_URL = (env('HYDRA_PUBLIC_URL') ?? 'http://localhost:4444').replace(/\/$/, '');
const HYDRA_ADMIN_URL = (env('HYDRA_ADMIN_URL') ?? 'http://127.0.0.1:4445').replace(/\/$/, '');
export const hydraEnabled = env('HYDRA_ENABLED') === 'true';
const AUDIENCE = 'https://api.edulink.id';

import {
  AUTH_SRC_COOKIE,
  AUTH_SURFACE_COOKIE,
  HYDRA_EXP_COOKIE,
  IDT_COOKIE,
  PKCE_MAX_AGE,
  REFRESH_MAX_AGE,
  sessionCookieOptions,
} from './session-cookies';
import { issueHandoff } from './handoff';
export { AUTH_SRC_COOKIE, AUTH_SURFACE_COOKIE, HYDRA_EXP_COOKIE };

export type Surface = 'client' | 'teacher' | 'education';

interface SurfaceCfg {
  clientId: string;
  secret: string | undefined;
  callbackPath: string;
  home: string;
}

const SURFACES: Record<Surface, SurfaceCfg> = {
  client: {
    clientId: 'edulink-client',
    secret: env('HYDRA_CLIENT_EDULINK_CLIENT_SECRET') ?? env('HYDRA_CLIENT_SECRET'),
    callbackPath: '/api/auth/callback',
    home: '/settings/profile',
  },
  // Redirect URI terdaftar di Hydra untuk semua surface adalah callback
  // bersama di origin BFF (`/api/auth/callback`); surface dideteksi dari
  // cookie state per-surface di handler callback.
  teacher: {
    clientId: 'edulink-teacher',
    secret: env('HYDRA_CLIENT_EDULINK_TEACHER_SECRET') ?? env('HYDRA_TEACHER_CLIENT_SECRET'),
    callbackPath: '/api/auth/callback',
    home: '/teacher',
  },
  education: {
    clientId: 'edulink-education',
    secret: env('HYDRA_CLIENT_EDULINK_EDUCATION_SECRET') ?? env('HYDRA_EDUCATION_CLIENT_SECRET'),
    callbackPath: '/api/auth/callback',
    home: '/education',
  },
};

export function surfaceFromPath(pathname: string, hostname?: string): Surface {
  if (hostname) {
    const hostSurface = surfaceFromHost(hostname);
    if (hostSurface) return hostSurface;
  }
  if (pathname.startsWith('/teacher')) return 'teacher';
  if (pathname.startsWith('/education')) return 'education';
  return 'client';
}

function b64url(buf: Buffer): string {
  return buf.toString('base64url');
}

/**
 * Origin app surface: env PUBLIC_TEACHER_APP_URL / PUBLIC_EDUCATION_APP_URL
 * apa adanya; tanpa env, turunkan dari hostname request dengan port dev
 * (4323 guru, 4324 belajar). Surface client selalu origin BFF sendiri.
 */
export function surfaceAppUrl(surface: Surface, url?: URL): string {
  if (surface === 'client') return url?.origin ?? '';
  const configured = env(surface === 'teacher' ? 'PUBLIC_TEACHER_APP_URL' : 'PUBLIC_EDUCATION_APP_URL');
  if (configured) return configured.replace(/\/$/, '');
  if (!url) return '';
  const port = surface === 'teacher' ? '4323' : '4324';
  return `${url.protocol}//${url.hostname}:${port}`;
}

/**
 * Tenant slug dari Host server (server-validated). Tidak ada fallback:
 * host tanpa tenant (root domain, login.*, bare localhost tanpa dev
 * bypass) mengembalikan null dan pemanggil wajib menolak alur.
 */
function tenantOf(ctx: APIContext): string | null {
  return tenantSlugForHost(ctx.url.hostname);
}

/** Mulai alur: simpan verifier+state di cookie httpOnly, redirect ke Hydra authorize. */
export function startHydraLogin(ctx: APIContext, surface: Surface): Response {
  const tenant = tenantOf(ctx);
  if (!tenant) {
    // Host tak dikenal/tanpa tenant: tolak, jangan pernah karang tenant demo.
    return ctx.redirect('/auth/login?error=TENANT_NOT_FOUND', 302);
  }
  const cfg = SURFACES[surface];
  const verifier = b64url(randomBytes(32));
  const challenge = b64url(createHash('sha256').update(verifier).digest());
  const state = b64url(randomBytes(16));
  const cookieOpts = sessionCookieOptions(PKCE_MAX_AGE);
  ctx.cookies.set(`edulink_pkce_${surface}`, verifier, cookieOpts);
  ctx.cookies.set(`edulink_oauth_state_${surface}`, state, cookieOpts);

  const returnTo = ctx.url.searchParams.get('returnTo') ?? '';
  if (returnTo.startsWith('/') && !returnTo.startsWith('//')) {
    ctx.cookies.set(`edulink_return_to_${surface}`, returnTo, cookieOpts);
  }

  const authorize = new URL(`${HYDRA_PUBLIC_URL}/oauth2/auth`);
  authorize.searchParams.set('client_id', cfg.clientId);
  authorize.searchParams.set('redirect_uri', `${ctx.url.origin}${cfg.callbackPath}`);
  authorize.searchParams.set('response_type', 'code');
  authorize.searchParams.set('scope', 'openid offline_access');
  authorize.searchParams.set('state', state);
  authorize.searchParams.set('code_challenge', challenge);
  authorize.searchParams.set('code_challenge_method', 'S256');
  authorize.searchParams.set('audience', AUDIENCE);
  authorize.searchParams.set('tenant', tenant);
  return ctx.redirect(authorize.toString(), 302);
}

interface TokenResponse {
  access_token: string;
  refresh_token?: string;
  id_token?: string;
  expires_in?: number;
}

export interface AuthSession {
  id: string;
  user_id?: string;
  organization_id?: string;
  tenant?: string;
  device?: string | null;
  ip?: string | null;
  user_agent?: string | null;
  source?: string;
  hydra_session_id?: string | null;
  created_at: string;
  last_seen_at?: string;
  expires_at: string;
  revoked_at?: string | null;
  current?: boolean;
}

async function tokenRequest(surface: Surface, form: URLSearchParams): Promise<TokenResponse | null> {
  const cfg = SURFACES[surface];
  const headers: Record<string, string> = { 'content-type': 'application/x-www-form-urlencoded' };
  if (cfg.secret) {
    headers.authorization = `Basic ${Buffer.from(`${cfg.clientId}:${cfg.secret}`).toString('base64')}`;
  }
  try {
    const res = await fetch(`${HYDRA_PUBLIC_URL}/oauth2/token`, { method: 'POST', headers, body: form });
    if (!res.ok) return null;
    return (await res.json()) as TokenResponse;
  } catch {
    return null;
  }
}

/** Refresh access token via Hydra (dipakai middleware untuk sesi hydra). */
export async function refreshViaHydra(
  refreshToken: string,
  surface: Surface,
): Promise<{ at: string; rt: string; expiresIn: number; idToken?: string } | null> {
  const form = new URLSearchParams({
    grant_type: 'refresh_token',
    refresh_token: refreshToken,
    client_id: SURFACES[surface].clientId,
  });
  const tokens = await tokenRequest(surface, form);
  if (!tokens?.access_token) return null;
  return {
    at: tokens.access_token,
    rt: tokens.refresh_token ?? refreshToken,
    expiresIn: tokens.expires_in ?? 900,
    idToken: tokens.id_token,
  };
}

/**
 * Refresh via auth service (pemilik client Hydra penerbit token login form).
 * Token dari login form (/auth/login) diterbitkan Hydra untuk client auth
 * service, BUKAN surface client — refresh langsung sebagai surface client
 * ditolak Hydra ("issued to another client") dan percobaan itu tidak
 * mengonsumsi token, jadi fallback ini aman dicoba setelahnya.
 */
export async function refreshViaAuthService(
  refreshToken: string,
): Promise<{ at: string; rt: string; expiresIn: number } | null> {
  try {
    const res = await fetch(`${AUTH_SERVICE_URL}/api/v1/auth/refresh`, {
      method: 'POST',
      headers: { 'content-type': 'application/json' },
      body: JSON.stringify({ refresh_token: refreshToken }),
    });
    if (!res.ok) return null;
    const data = (await res.json()) as TokenResponse;
    if (!data.access_token) return null;
    return {
      at: data.access_token,
      rt: data.refresh_token ?? refreshToken,
      expiresIn: data.expires_in ?? 900,
    };
  } catch {
    return null;
  }
}

/**
 * Refresh sesi Hydra untuk middleware: coba client surface dulu (token dari
 * alur OAuth callback), lalu auth service (token dari login form). Keduanya
 * gagal → null (reuse terdeteksi di kedua jalur, sesi dibersihkan pemanggil).
 */
export async function refreshHydraSession(
  refreshToken: string,
  surface: Surface,
): Promise<{ at: string; rt: string; expiresIn: number } | null> {
  return (
    (await refreshViaHydra(refreshToken, surface)) ??
    (await refreshViaAuthService(refreshToken))
  );
}

/** Callback OAuth per surface: tukar code (PKCE) → set cookie sesi → redirect home surface. */
export async function handleHydraCallback(ctx: APIContext, surface: Surface): Promise<Response> {
  const cfg = SURFACES[surface];
  const fail = () => ctx.redirect(`${cfg.home}?error=SSO_GAGAL`, 303);
  const tenant = tenantOf(ctx);
  if (!tenant) return fail();
  const code = ctx.url.searchParams.get('code');
  const state = ctx.url.searchParams.get('state');
  const verifier = ctx.cookies.get(`edulink_pkce_${surface}`)?.value;
  const expectedState = ctx.cookies.get(`edulink_oauth_state_${surface}`)?.value;
  if (!code || !state || !verifier || state !== expectedState) return fail();

  const form = new URLSearchParams({
    grant_type: 'authorization_code',
    code,
    redirect_uri: `${ctx.url.origin}${cfg.callbackPath}`,
    code_verifier: verifier,
    client_id: cfg.clientId,
  });
  const tokens = await tokenRequest(surface, form);
  if (!tokens?.access_token) return fail();

  const maxAge = Math.max(60, (tokens.expires_in ?? 900) - 30);
  ctx.cookies.set(AT_COOKIE, tokens.access_token, sessionCookieOptions(maxAge));
  if (tokens.refresh_token) {
    ctx.cookies.set(RT_COOKIE, tokens.refresh_token, sessionCookieOptions(REFRESH_MAX_AGE));
  }
  if (tokens.id_token) {
    ctx.cookies.set(IDT_COOKIE, tokens.id_token, sessionCookieOptions(REFRESH_MAX_AGE));
  }
  ctx.cookies.set(SD_COOKIE, tenant, sessionCookieOptions(REFRESH_MAX_AGE));
  ctx.cookies.set(AUTH_SRC_COOKIE, 'hydra', sessionCookieOptions(REFRESH_MAX_AGE));
  ctx.cookies.set(AUTH_SURFACE_COOKIE, surface, sessionCookieOptions(REFRESH_MAX_AGE));
  ctx.cookies.set(
    HYDRA_EXP_COOKIE,
    String(Math.floor(Date.now() / 1000) + (tokens.expires_in ?? 900)),
    sessionCookieOptions(REFRESH_MAX_AGE),
  );
  ctx.cookies.delete(`edulink_pkce_${surface}`, { path: '/' });
  ctx.cookies.delete(`edulink_oauth_state_${surface}`, { path: '/' });

  const returnTo = ctx.cookies.get(`edulink_return_to_${surface}`)?.value ?? '';
  ctx.cookies.delete(`edulink_return_to_${surface}`, { path: '/' });
  const safeReturn = returnTo.startsWith('/') && !returnTo.startsWith('//') ? returnTo : cfg.home;
  if (surface !== 'client') {
    // SPA surface: refresh/ID token tetap di cookie httpOnly BFF; browser
    // diarahkan ke callback SPA membawa code handoff sekali pakai di
    // fragment (tidak dikirim ke server/log). SPA menukarnya menjadi
    // access token memori — lihat docs/auth-bff-spa-unification.md.
    const handoffCode = issueHandoff(surface, tokens.access_token, tokens.expires_in ?? 900);
    const fragment = new URLSearchParams({ handoff: handoffCode });
    if (returnTo.startsWith('/') && !returnTo.startsWith('//') && !returnTo.startsWith('/auth/')) {
      fragment.set('next', returnTo);
    }
    return ctx.redirect(`${surfaceAppUrl(surface, ctx.url)}/auth/callback#${fragment.toString()}`, 303);
  }
  return ctx.redirect(safeReturn, 303);
}

export interface LoginClaims {
  tenant: string;
  orgId: string;
  email?: string | undefined;
}

function sessionClaims(claims: LoginClaims) {
  const flat: Record<string, string> = { tenant: claims.tenant, org_id: claims.orgId };
  if (claims.email) flat.email = claims.email;
  return { access_token: flat, id_token: flat };
}

/**
 * Terima login challenge lalu consent challenge berurutan (server-side),
 * kembalikan URL redirect final dari Hydra (callback app + code).
 */
export async function acceptLoginFlow(
  loginChallenge: string,
  subject: string,
  claims: LoginClaims,
): Promise<string> {
  const accepted = await hydraAdmin(
    `/admin/oauth2/auth/requests/login/accept?login_challenge=${encodeURIComponent(loginChallenge)}`,
    { method: 'PUT', body: { subject, session: sessionClaims(claims), remember: true, remember_for: 3600 } },
  );
  const redirectTo = accepted.redirect_to as string;
  const consentChallenge = new URL(redirectTo).searchParams.get('consent_challenge');
  if (!consentChallenge) return redirectTo;
  return acceptConsentFlow(consentChallenge, claims);
}

/** Terima consent challenge (first-party: grant semua scope yang diminta). */
export async function acceptConsentFlow(consentChallenge: string, claims: LoginClaims): Promise<string> {
  const consentReq = await hydraAdmin(
    `/admin/oauth2/auth/requests/consent?consent_challenge=${encodeURIComponent(consentChallenge)}`,
  );
  const accepted = await hydraAdmin(
    `/admin/oauth2/auth/requests/consent/accept?consent_challenge=${encodeURIComponent(consentChallenge)}`,
    {
      method: 'PUT',
      body: {
        grant_scope: consentReq.requested_scope ?? [],
        grant_access_token_audience: consentReq.requested_access_token_audience ?? [],
        session: sessionClaims(claims),
        remember: true,
        remember_for: 3600,
      },
    },
  );
  return accepted.redirect_to as string;
}

/**
 * Slug tenant dari login request Hydra — satu-satunya sumber otoritatif.
 *
 * Host login (`login.localhost`) tidak membawa tenant apa pun; tenant datang
 * dari parameter `tenant` pada authorize URL yang disimpan Hydra di balik
 * login_challenge (`request_url`). Aplikasi yang memulai alur (SPA teacher/
 * education dari host tenant, BFF admin dari host tenant) wajib menyertakan
 * parameter ini. Mengarang tenant dari form/parameter bebas tidak dipercaya.
 */
export async function tenantSlugFromLoginChallenge(challenge: string): Promise<string | null> {
  try {
    const req = await hydraAdmin(
      `/admin/oauth2/auth/requests/login?login_challenge=${encodeURIComponent(challenge)}`,
    );
    const tenant = new URL(req.request_url as string).searchParams.get('tenant');
    return tenant && /^[a-z0-9-]+$/.test(tenant) ? tenant : null;
  } catch {
    return null;
  }
}

export interface TenantSummary {
  id: string;
  slug: string;
  name: string;
  status: string;
}

/**
 * Ringkasan tenant dari katalog platform (publik, plans/22): nama yayasan +
 * status + org id. Dipakai halaman login untuk menampilkan “masuk ke yayasan
 * mana” dan memvalidasi bahwa org hasil authLogin cocok dengan baris katalog.
 */
export async function fetchTenantSummary(slug: string): Promise<TenantSummary | null> {
  try {
    const res = await gql<{ tenantBySubdomain: TenantSummary | null }>(
      `query($s: String!) { tenantBySubdomain(subdomain: $s) { id slug name status } }`,
      { s: slug },
    );
    return res.data?.tenantBySubdomain ?? null;
  } catch {
    return null;
  }
}

/** Panggilan Admin API Hydra (jaringan internal saja — jangan diekspos ke browser). */
export async function hydraAdmin(path: string, init?: { method?: string; body?: unknown }): Promise<any> {
  const res = await fetch(`${HYDRA_ADMIN_URL}${path}`, {
    method: init?.method ?? 'GET',
    headers: init?.body ? { 'content-type': 'application/json' } : undefined,
    body: init?.body ? JSON.stringify(init.body) : undefined,
  });
  if (!res.ok) {
    throw new Error(`hydra admin ${init?.method ?? 'GET'} ${path} -> ${res.status}`);
  }
  return res.json();
}
