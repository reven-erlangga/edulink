import { randomBytes, timingSafeEqual } from 'node:crypto';

/**
 * Session cookies — satu sumber kebenaran untuk nama cookie, opsi, dan
 * pembersihan sesi (client BFF).
 *
 * Bug yang diperbaiki (login → logout → login harus sekali jalan):
 * logout lama hanya menghapus edulink_at/rt/sd dan menyisakan cookie
 * Hydra (auth_src/auth_surface/hydra_exp) + cookie PKCE. Cookie sisa itu
 * membuat middleware pada request berikutnya mengira sesi masih Hydra
 * lama (kadaluwarsa), menghapus/menimpa cookie sesi baru, dan pengguna
 * terpental ke halaman login — login kedua baru berhasil.
 *
 * Logout wajib menghapus SEMUA cookie sesi dengan atribut yang sama
 * dengan saat cookie di-set (path=/), dan respons auth wajib no-store.
 * Semua cookie auth memakai satu helper opsi terpusat yang mengaktifkan
 * `secure` di production (HTTPS).
 */

export const AT_COOKIE = 'edulink_at';
export const RT_COOKIE = 'edulink_rt';
export const SD_COOKIE = 'edulink_sd';
export const AUTH_SRC_COOKIE = 'edulink_auth_src';
export const AUTH_SURFACE_COOKIE = 'edulink_auth_surface';
export const HYDRA_EXP_COOKIE = 'edulink_hydra_exp';
/** ID token Hydra (id_token_hint) untuk RP-initiated logout. */
export const IDT_COOKIE = 'edulink_idt';
/** Pending second-step MFA token (between password and TOTP verification). */
export const MFA_PENDING_COOKIE = 'edulink_mfa_pending';
/** Just-issued TOTP enrollment secret stash (shown once on the security page). */
export const MFA_SECRET_COOKIE = 'edulink_mfa_secret';

export const SURFACES = ['client', 'teacher', 'education'] as const;
export type SurfaceName = (typeof SURFACES)[number];

/** Cookie PKCE/state/returnTo per surface (ditetapkan startHydraLogin). */
export function pkceCookieNames(surface: SurfaceName): string[] {
  return [
    `edulink_pkce_${surface}`,
    `edulink_oauth_state_${surface}`,
    `edulink_return_to_${surface}`,
  ];
}

/** Semua nama cookie yang harus musnah saat logout / sesi dinyatakan mati. */
export const ALL_SESSION_COOKIES: readonly string[] = [
  AT_COOKIE,
  RT_COOKIE,
  SD_COOKIE,
  AUTH_SRC_COOKIE,
  AUTH_SURFACE_COOKIE,
  HYDRA_EXP_COOKIE,
  IDT_COOKIE,
  MFA_PENDING_COOKIE,
  MFA_SECRET_COOKIE,
  ...SURFACES.flatMap((s) => pkceCookieNames(s)),
];

/**
 * Production detection shared by cookie helpers. Accepts an explicit env
 * snapshot for tests; otherwise reads Vite's `import.meta.env` in Astro and
 * falls back to `NODE_ENV` in plain Node (tests / built server).
 */
export function isProductionRuntime(env?: { PROD?: boolean; DEV?: boolean; NODE_ENV?: string }): boolean {
  if (env) return env.PROD === true || String(env.NODE_ENV ?? '').toLowerCase() === 'production';
  const viteEnv = (import.meta as unknown as { env?: { PROD?: boolean; DEV?: boolean } }).env;
  if (viteEnv?.PROD === true) return true;
  if (viteEnv?.DEV === true) return false;
  const nodeEnv = typeof process !== 'undefined' ? process.env?.NODE_ENV : undefined;
  return String(nodeEnv ?? '').toLowerCase() === 'production';
}

export interface SessionCookieOptions {
  httpOnly: boolean;
  sameSite: 'lax' | 'strict';
  path: string;
  secure: boolean;
  maxAge?: number;
  domain?: string;
}

/**
 * Domain cookie bersama lintas-subdomain (produksi: mis. `.edulink.id` agar
 * cookie refresh BFF ikut terkirim ke origin SPA guru/belajar). Tanpa env
 * ini cookie bersifat host-only — benar untuk dev (semua app di
 * `localhost`, beda port tetap berbagi cookie).
 */
export function sessionCookieDomain(): string | undefined {
  const raw = (readEnv('AUTH_COOKIE_DOMAIN') ?? readEnv('PUBLIC_COOKIE_DOMAIN') ?? '').trim();
  return raw || undefined;
}

/**
 * Pusat opsi cookie auth. `secure` otomatis true di production sehingga
 * cookie sesi/CSRF/PKCE tidak pernah dikirim lewat HTTP biasa.
 */
export function sessionCookieOptions(
  maxAge?: number,
  overrides: { secure?: boolean; httpOnly?: boolean; sameSite?: 'lax' | 'strict' } = {},
): SessionCookieOptions {
  const options: SessionCookieOptions = {
    httpOnly: overrides.httpOnly ?? true,
    sameSite: overrides.sameSite ?? 'lax',
    path: '/',
    secure: overrides.secure ?? isProductionRuntime(),
  };
  const domain = sessionCookieDomain();
  if (domain) options.domain = domain;
  if (maxAge !== undefined) options.maxAge = maxAge;
  return options;
}

/** Opsi yang dipakai konsisten saat set DAN delete (path adalah identitas cookie). */
export const SESSION_COOKIE_OPTIONS = {
  httpOnly: true,
  sameSite: 'lax' as const,
  path: '/',
  get secure(): boolean {
    return isProductionRuntime();
  },
};

export const ACCESS_MAX_AGE = 60 * 14; // 14 menit, sama dengan umur JWT akses
export const REFRESH_MAX_AGE = 60 * 60 * 24 * 28; // 28 hari
export const PKCE_MAX_AGE = 600; // 10 menit untuk state/PKCE OAuth

/** Header anti-cache: respons auth/sesi tidak boleh disimpan SW/browser. */
export const NO_STORE_HEADERS: Record<string, string> = {
  'cache-control': 'private, no-store, max-age=0',
  pragma: 'no-cache',
  expires: '0',
  vary: 'Cookie',
};

/** Interface struktural minimal — kompatibel dengan AstroCookies. */
export interface CookieJar {
  delete(name: string, opts: { path: string; domain?: string }): void;
}

/** Hapus seluruh cookie sesi pada jar (logout, refresh mati, ganti mode auth). */
export function clearSessionCookies(jar: CookieJar): void {
  const domain = sessionCookieDomain();
  for (const name of ALL_SESSION_COOKIES) {
    jar.delete(name, domain ? { path: '/', domain } : { path: '/' });
  }
}

export interface LoginCookieJar {
  set(name: string, value: string, opts: SessionCookieOptions): void;
}

export interface LoginCookiePayload {
  access_token: string;
  refresh_token: string;
  id_token?: string;
  expires_in?: number;
}

/**
 * Set the full post-login session cookie set (shared by password login and
 * MFA verification completion so both paths issue identical cookies).
 */
export function applyLoginCookies(
  jar: LoginCookieJar,
  payload: LoginCookiePayload,
  subdomain: string,
  surface: string = 'client',
): void {
  jar.set(AT_COOKIE, payload.access_token, sessionCookieOptions(ACCESS_MAX_AGE));
  jar.set(RT_COOKIE, payload.refresh_token, sessionCookieOptions(REFRESH_MAX_AGE));
  jar.set(SD_COOKIE, subdomain, sessionCookieOptions(REFRESH_MAX_AGE));
  if (payload.id_token) {
    jar.set(IDT_COOKIE, payload.id_token, sessionCookieOptions(REFRESH_MAX_AGE));
  }
  jar.set(AUTH_SRC_COOKIE, 'hydra', sessionCookieOptions(REFRESH_MAX_AGE));
  // Surface cookie must name the Hydra client that issued the token —
  // BFF refresh presents it to the same client (tokens are client-bound).
  jar.set(AUTH_SURFACE_COOKIE, surface, sessionCookieOptions(REFRESH_MAX_AGE));
  jar.set(
    HYDRA_EXP_COOKIE,
    String(Math.floor(Date.now() / 1000) + (payload.expires_in ?? 900)),
    sessionCookieOptions(REFRESH_MAX_AGE),
  );
}

/** Terapkan header no-store pada respons (redirect login/logout, halaman SSR). */
export function applyNoStore(response: Response): Response {
  for (const [k, v] of Object.entries(NO_STORE_HEADERS)) response.headers.set(k, v);
  return response;
}

export const CSRF_COOKIE = 'edulink_csrf';
export const CSRF_FIELD = '_csrf';
export const CSRF_HEADER = 'x-csrf-token';
export const CSRF_COOKIE_MAX_AGE = 60 * 60 * 8; // 8 jam

export function csrfCookieOptions(overrides?: { secure?: boolean }): SessionCookieOptions {
  return sessionCookieOptions(CSRF_COOKIE_MAX_AGE, { httpOnly: true, sameSite: 'lax', ...overrides });
}

export function createCsrfToken(): string {
  return randomBytes(32).toString('base64url');
}

export interface CsrfCookieJar {
  get(name: string): { value?: string } | undefined;
  set(name: string, value: string, opts: SessionCookieOptions): void;
}

/** Existing CSRF token from the jar, or mint + store a new one. */
export function ensureCsrfToken(jar: CsrfCookieJar): string {
  const existing = jar.get(CSRF_COOKIE)?.value;
  if (existing && existing.length >= 32) return existing;
  const token = createCsrfToken();
  jar.set(CSRF_COOKIE, token, csrfCookieOptions());
  return token;
}

/** Constant-time comparison of the cookie token and the submitted token. */
export function validateCsrfPair(cookieToken: string | undefined | null, submittedToken: string | undefined | null): boolean {
  const a = String(cookieToken ?? '');
  const b = String(submittedToken ?? '');
  if (a.length < 32 || b.length < 32 || a.length !== b.length) return false;
  return timingSafeEqual(Buffer.from(a, 'utf8'), Buffer.from(b, 'utf8'));
}

/**
 * Read the CSRF token from the `x-csrf-token` header or a JSON/form body.
 * Uses a cloned request; the original body remains available for the route.
 */
export async function readSubmittedCsrfToken(request: Request): Promise<string> {
  const header = request.headers.get(CSRF_HEADER)?.trim();
  if (header) return header;
  const contentType = (request.headers.get('content-type') ?? '').toLowerCase();
  try {
    const clone = request.clone();
    if (contentType.includes('application/json')) {
      const body = (await clone.json()) as Record<string, unknown> | null;
      return String(body?.[CSRF_FIELD] ?? body?.csrfToken ?? '').trim();
    }
    if (contentType.includes('form')) {
      const form = await clone.formData();
      return String(form.get(CSRF_FIELD) ?? '').trim();
    }
  } catch {
    return '';
  }
  return '';
}

const AUTH_ROUTE_METHODS: Record<string, readonly string[]> = {
  '/api/auth/login': ['POST'],
  '/api/auth/logout': ['POST'],
  '/api/auth/handoff': ['POST'],
  '/api/auth/refresh': ['POST'],
  '/api/auth/csrf': ['GET'],
  '/api/auth/change-password': ['POST'],
  '/api/auth/forgot-password': ['POST'],
  '/api/auth/reset-password': ['POST'],
  '/api/auth/reset': ['POST'],
  '/api/auth/activate-code': ['POST'],
  '/api/auth/activate-school': ['POST'],
  '/api/auth/activate-student': ['POST'],
  '/api/auth/revoke-session': ['POST'],
  '/api/auth/revoke-all': ['POST'],
  '/api/auth/sessions': ['GET'],
  '/api/auth/password-policy': ['GET'],
  '/api/auth/callback': ['GET'],
  '/api/auth/hydra/start': ['GET'],
  '/api/hydra/login': ['POST'],
  '/api/users/activate': ['POST'],
};

const PUBLIC_JSON_RESET_PATHS = new Set([
  '/api/auth/forgot-password',
  '/api/auth/reset-password',
  '/api/auth/reset',
  // Code handoff itu sendiri adalah kredensial sekali pakai (seperti token
  // reset): penukaran tidak memerlukan pasangan CSRF, Origin tetap dicek.
  '/api/auth/handoff',
]);

const UNSAFE_METHODS = new Set(['POST', 'PUT', 'PATCH', 'DELETE']);
const BEARER_RE = /^Bearer\s+\S+/i;
const DOMAIN_SUFFIXES = ['edulink.id', 'edulink.com'];

function readEnv(name: string): string | undefined {
  return (
    process.env[name] ??
    (import.meta as unknown as { env?: Record<string, string | undefined> }).env?.[name]
  );
}

function configuredAllowedOrigins(): string[] {
  const out: string[] = [];
  for (const name of ['PUBLIC_TEACHER_APP_URL', 'PUBLIC_EDUCATION_APP_URL']) {
    const raw = readEnv(name);
    if (raw) {
      const origin = parseOrigin(raw);
      if (origin) out.push(origin.origin);
    }
  }
  for (const name of ['PUBLIC_AUTH_ALLOWED_ORIGINS', 'AUTH_ALLOWED_ORIGINS']) {
    const raw = readEnv(name);
    if (!raw) continue;
    for (const part of raw.split(',')) {
      const trimmed = part.trim();
      if (trimmed) out.push(trimmed);
    }
  }
  return out;
}

interface ParsedOrigin {
  origin: string;
  scheme: string;
  host: string;
  hostname: string;
  port: string;
}

function parseOrigin(raw: string): ParsedOrigin | null {
  try {
    const u = new URL(raw);
    if (u.protocol !== 'http:' && u.protocol !== 'https:') return null;
    if (u.username || u.password) return null;
    return {
      origin: u.origin,
      scheme: u.protocol.slice(0, -1).toLowerCase(),
      host: u.host.toLowerCase(),
      hostname: u.hostname.toLowerCase(),
      port: u.port,
    };
  } catch {
    return null;
  }
}

function parseOriginPattern(raw: string): { scheme: string; hostname: string; port: string } | null {
  const trimmed = raw.trim();
  const idx = trimmed.indexOf('://');
  if (idx <= 0) return null;
  const scheme = trimmed.slice(0, idx).toLowerCase();
  if (scheme !== 'http' && scheme !== 'https') return null;
  let rest = trimmed.slice(idx + 3);
  const slash = rest.indexOf('/');
  if (slash >= 0) rest = rest.slice(0, slash);
  rest = rest.toLowerCase();
  if (!rest) return null;
  let hostname = rest;
  let port = '';
  const colon = rest.lastIndexOf(':');
  if (colon > 0 && rest.indexOf(':') === colon) {
    hostname = rest.slice(0, colon);
    port = rest.slice(colon + 1);
  }
  return { scheme, hostname, port };
}

function matchesPattern(candidate: ParsedOrigin, pattern: string): boolean {
  const p = parseOriginPattern(pattern);
  if (!p) return false;
  if (p.scheme !== candidate.scheme || p.port !== candidate.port) return false;
  if (p.hostname.startsWith('*.')) {
    const suffix = p.hostname.slice(1); // ".edulink.com"
    return candidate.hostname.endsWith(suffix) && candidate.hostname.length > suffix.length;
  }
  return p.hostname === candidate.hostname;
}

function isDevHostname(hostname: string): boolean {
  return (
    hostname === 'localhost' ||
    hostname === '127.0.0.1' ||
    hostname === '[::1]' ||
    hostname === '::1' ||
    hostname.endsWith('.localhost')
  );
}

function isEduLinkDomain(hostname: string): boolean {
  return DOMAIN_SUFFIXES.some((d) => hostname === d || hostname.endsWith(`.${d}`));
}

export interface OriginGuardOptions {
  production?: boolean;
  allowedOrigins?: string[];
  requestOrigin?: string;
}

/** Check one origin (from Origin header or parsed from Referer). */
export function isAllowedAuthOrigin(
  candidateRaw: string,
  request: Request,
  opts: OriginGuardOptions = {},
): boolean {
  const candidate = parseOrigin(candidateRaw);
  if (!candidate) return false;
  const production = opts.production ?? isProductionRuntime();
  const requestUrl = parseOrigin(opts.requestOrigin ?? request.url);
  const requestOrigin = requestUrl?.origin;
  const requestHost = requestUrl?.host;
  const hostHeader = (request.headers.get('host') ?? '').toLowerCase();
  if (requestOrigin && candidate.origin === requestOrigin) return true;
  if (candidate.host && (candidate.host === requestHost || candidate.host === hostHeader)) return true;

  const allowed = opts.allowedOrigins ?? configuredAllowedOrigins();
  if (allowed.some((pattern) => matchesPattern(candidate, pattern))) return true;

  if (isEduLinkDomain(candidate.hostname)) {
    return production ? candidate.scheme === 'https' : true;
  }
  if (!production && isDevHostname(candidate.hostname)) return true;
  return false;
}

export interface OriginCheckResult {
  ok: boolean;
  reason?: 'ORIGIN_INVALID' | 'ORIGIN_MISSING';
}

/** Validate Origin and Referer on an unsafe auth request. */
export function validateAuthOrigin(request: Request, opts: OriginGuardOptions = {}): OriginCheckResult {
  const origin = request.headers.get('origin');
  const referer = request.headers.get('referer');
  if (origin !== null && origin.trim() !== '') {
    if (!isAllowedAuthOrigin(origin, request, opts)) return { ok: false, reason: 'ORIGIN_INVALID' };
  } else if (origin !== null && origin.trim() === '') {
    return { ok: false, reason: 'ORIGIN_INVALID' };
  }
  if (referer !== null && referer.trim() !== '') {
    if (!isAllowedAuthOrigin(referer, request, opts)) return { ok: false, reason: 'ORIGIN_INVALID' };
  } else if (referer !== null && referer.trim() === '') {
    return { ok: false, reason: 'ORIGIN_INVALID' };
  }
  const hasBearer = BEARER_RE.test(request.headers.get('authorization') ?? '');
  if (!origin && !referer && !hasBearer) {
    return { ok: false, reason: 'ORIGIN_MISSING' };
  }
  return { ok: true };
}

export function authGuardJson(status: number, reason: string): Response {
  const res = new Response(JSON.stringify({ reason }), {
    status,
    headers: { 'content-type': 'application/json' },
  });
  return applyNoStore(res);
}

export interface AuthGuardContext {
  request: Request;
  pathname: string;
  cookies: { get(name: string): { value?: string } | undefined };
}

function isAuthPath(pathname: string): boolean {
  return (
    pathname === '/api/auth' ||
    pathname.startsWith('/api/auth/') ||
    pathname === '/api/hydra' ||
    pathname.startsWith('/api/hydra/') ||
    pathname === '/api/users/activate'
  );
}

/** Returns a 4xx Response when the auth API request must be rejected, else null. */
export async function authApiGuard(ctx: AuthGuardContext): Promise<Response | null> {
  const pathname = ctx.pathname.length > 1 ? ctx.pathname.replace(/\/+$/, '') : ctx.pathname;
  if (!isAuthPath(pathname)) return null;
  const method = ctx.request.method.toUpperCase();

  const allowedMethods = AUTH_ROUTE_METHODS[pathname];
  if (allowedMethods && method !== 'OPTIONS' && !allowedMethods.includes(method)) {
    return authGuardJson(405, 'METHOD_NOT_ALLOWED');
  }

  if (!UNSAFE_METHODS.has(method)) return null;

  const originCheck = validateAuthOrigin(ctx.request);
  if (!originCheck.ok) {
    return authGuardJson(403, originCheck.reason ?? 'ORIGIN_INVALID');
  }

  const hasBearer = BEARER_RE.test(ctx.request.headers.get('authorization') ?? '');
  const contentType = (ctx.request.headers.get('content-type') ?? '').toLowerCase();
  const publicJsonReset = PUBLIC_JSON_RESET_PATHS.has(pathname) && contentType.includes('application/json');
  if (!hasBearer && !publicJsonReset) {
    const cookieToken = ctx.cookies.get(CSRF_COOKIE)?.value;
    const submitted = await readSubmittedCsrfToken(ctx.request);
    if (!validateCsrfPair(cookieToken, submitted)) {
      return authGuardJson(403, 'CSRF_INVALID');
    }
  }
  return null;
}
