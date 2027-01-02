/**
 * Astro middleware · tenancy resolution + silent session refresh (plans/03 §3.6, US-02).
 *
 * SECURITY RULES:
 * - `tenant_id` ALWAYS comes from the server-validated subdomain.
 * - NEVER trust browser headers (X-Tenant) for authorization.
 * - This context is for rendering only; enforcement stays in the API (RLS + permission).
 * - Silent refresh: when the short-lived access cookie is expired but a refresh
 *   cookie exists, rotate once via the backend and retry — users are not kicked
 *   out every ~14 minutes. Skipped for /auth* and /api/auth* (login/logout flows).
 */
import type { MiddlewareHandler } from 'astro';
import { metrics } from '@opentelemetry/api';
import { resolveTenantFromHost, tenantSlugForHost } from '@/lib/tenant';
import {
  AUTH_SRC_COOKIE,
  AUTH_SURFACE_COOKIE,
  HYDRA_EXP_COOKIE,
  hydraEnabled,
  refreshHydraSession,
  surfaceFromPath,
  type Surface,
} from '@/lib/hydra';
import {
  ACCESS_MAX_AGE,
  REFRESH_MAX_AGE,
  authApiGuard,
  clearSessionCookies,
  applyNoStore,
  sessionCookieOptions,
} from '@/lib/session-cookies';
import { sharedRefreshFlight } from '@/lib/refresh-flight';

const otelMeter = metrics.getMeter('edulink-client');
const httpRequests = otelMeter.createCounter('http.server.requests', {
  description: 'Total HTTP requests',
  unit: '1',
});
const httpDuration = otelMeter.createHistogram('http.server.duration', {
  description: 'HTTP request duration',
  unit: 'ms',
});

// Astro dev hanya mengisi import.meta.env dari .env (process.env kosong untuk var .env)
const BACKEND_URL =
  process.env.EDULINK_BACKEND_URL ??
  (import.meta.env as Record<string, string | undefined>).EDULINK_BACKEND_URL ??
  'http://localhost:3002/graphql';
const AT_COOKIE = 'edulink_at';
const RT_COOKIE = 'edulink_rt';
const SD_COOKIE = 'edulink_sd';

function accessExpired(at: string | undefined): boolean {
  if (!at) return true;
  try {
    const payload = JSON.parse(
      Buffer.from(at.split('.')[1] ?? '', 'base64url').toString('utf8'),
    ) as { exp?: number };
    if (typeof payload.exp !== 'number') return true;
    // 30s clock skew margin
    return payload.exp * 1000 < Date.now() + 30_000;
  } catch {
    return true;
  }
}

async function tryRefresh(
  rt: string,
  subdomain: string | undefined,
): Promise<{ at: string; rt: string; expiresIn?: number } | null> {
  try {
    const res = await fetch(BACKEND_URL, {
      method: 'POST',
      headers: { 'content-type': 'application/json' },
      body: JSON.stringify({
        query: `mutation($t: String!, $sd: String) { authRefresh(refreshToken: $t, subdomain: $sd) { accessToken refreshToken } }`,
        variables: { t: rt, sd: subdomain ?? null },
      }),
    });
    if (!res.ok) return null;
    const data = (await res.json()) as {
      data?: { authRefresh?: { accessToken: string; refreshToken: string } };
    };
    const p = data.data?.authRefresh;
    return p ? { at: p.accessToken, rt: p.refreshToken } : null;
  } catch {
    return null;
  }
}

const SKIP_REFRESH_PREFIXES = ['/auth', '/api/auth', '/api/hydra', '/teacher/api/auth', '/education/api/auth'];

/**
 * Gerbang surface admin (RBAC): panel admin (client) hanya untuk role
 * pengelola. Teacher/student/parent adalah pengguna app mobile — mereka
 * diarahkan ke app-nya masing-masing, bukan boleh membuka halaman admin.
 * Teacher mempertahankan path /videos (halaman video ada di kedua surface).
 * Hanya navigasi dokumen (Accept: text/html) yang digerbang; panggilan API
 * tetap ditegakkan permission-nya di backend GraphQL.
 */
const ADMIN_ROLES = new Set(['owner', 'admin', 'principal', 'treasurer', 'finance', 'librarian', 'staff', 'it']);
const TEACHER_APP_URL =
  (import.meta.env.PUBLIC_TEACHER_APP_URL as string | undefined) ?? 'http://localhost:4323';
const EDUCATION_APP_URL =
  (import.meta.env.PUBLIC_EDUCATION_APP_URL as string | undefined) ?? 'http://localhost:4324';

async function fetchMyRoles(accessToken: string): Promise<string[]> {
  try {
    const res = await fetch(BACKEND_URL, {
      method: 'POST',
      headers: { 'content-type': 'application/json', authorization: `Bearer ${accessToken}` },
      body: JSON.stringify({ query: 'query { me { roles { role } } }' }),
    });
    if (!res.ok) return [];
    const data = (await res.json()) as {
      data?: { me?: { roles?: Array<{ role: string }> } | null };
    };
    return (data.data?.me?.roles ?? []).map((r) => r.role);
  } catch {
    return [];
  }
}

/**
 * Nama semester dari DB berbahasa Indonesia ("Semester Ganjil/Genap") —
 * petakan ke Inggris mengikuti toggle locale; nama lain dibiarkan apa adanya.
 */
function localizeSemesterName(name: string, locale: 'id' | 'en'): string {
  if (locale !== 'en') return name;
  if (/\bganjil\b/i.test(name)) return 'Odd Semester';
  if (/\bgenap\b/i.test(name)) return 'Even Semester';
  return name;
}

async function fetchActivePeriodLabel(accessToken: string, locale: 'id' | 'en'): Promise<string | null> {
  try {
    const res = await fetch(BACKEND_URL, {
      method: 'POST',
      headers: { 'content-type': 'application/json', authorization: `Bearer ${accessToken}` },
      body: JSON.stringify({ query: 'query { academicYears { id name isActive } }' }),
    });
    if (!res.ok) return null;
    const data = (await res.json()) as {
      data?: { academicYears?: Array<{ id: string; name: string; isActive: boolean }> };
    };
    const activeYears = (data.data?.academicYears ?? []).filter((y) => y.isActive);
    if (activeYears.length === 0) return null;
    // Cari semester aktif di tahun ajaran aktif mana pun (data demo: banyak AY aktif per sekolah).
    for (const ay of activeYears.slice(0, 10)) {
      const semRes = await fetch(BACKEND_URL, {
        method: 'POST',
        headers: { 'content-type': 'application/json', authorization: `Bearer ${accessToken}` },
        body: JSON.stringify({
          query: 'query($id: ID!) { semesters(academicYearId: $id) { name isActive } }',
          variables: { id: ay.id },
        }),
      });
      if (!semRes.ok) continue;
      const semData = (await semRes.json()) as {
        data?: { semesters?: Array<{ name: string; isActive: boolean }> };
      };
      const sem = (semData.data?.semesters ?? []).find((s) => s.isActive);
      if (sem) return `${localizeSemesterName(sem.name, locale)} · ${ay.name}`;
    }
    return activeYears[0]!.name;
  } catch {
    return null;
  }
}

const handle: MiddlewareHandler = async (context, next) => {
  const { pathname } = context.url;

  // Browser hardening: Origin/Referer + CSRF + method enforcement for all
  // auth API endpoints. Guard errors are no-store via authGuardJson.
  const guarded = await authApiGuard({
    request: context.request,
    pathname,
    cookies: context.cookies,
  });
  if (guarded) return guarded;

  // Equivalent of Astro's built-in security.checkOrigin for non-auth routes:
  // reject cross-origin form submissions while auth routes use the stricter
  // route-aware guard above.
  const requestMethod = context.request.method.toUpperCase();
  if (requestMethod !== 'GET' && requestMethod !== 'HEAD' && requestMethod !== 'OPTIONS') {
    const contentType = (context.request.headers.get('content-type') ?? '').toLowerCase();
    const formLike =
      contentType.includes('application/x-www-form-urlencoded') ||
      contentType.includes('multipart/form-data') ||
      contentType.includes('text/plain');
    const origin = context.request.headers.get('origin');
    if (formLike && origin !== context.url.origin) {
      return new Response(`Cross-site ${requestMethod} form submissions are forbidden`, {
        status: 403,
      });
    }
  }

  // Public routes (login, activation, health) don't need tenant context
  const isPublicRoute =
    pathname.startsWith('/auth') ||
    pathname.startsWith('/api/auth') ||
    pathname.startsWith('/api/hydra') ||
    pathname.startsWith('/aktivasi') ||
    pathname.startsWith('/admissions') ||
    pathname === '/healthz';

  let currentAt = context.cookies.get(AT_COOKIE)?.value;

  // Silent refresh for app + API routes (not the auth flows themselves)
  if (!SKIP_REFRESH_PREFIXES.some((p) => pathname.startsWith(p))) {
    const at = context.cookies.get(AT_COOKIE)?.value;
    const rt = context.cookies.get(RT_COOKIE)?.value;
    const authSrc = context.cookies.get(AUTH_SRC_COOKIE)?.value;
    const hydraExp = context.cookies.get(HYDRA_EXP_COOKIE)?.value;
    // Token Hydra opaque tidak bisa diparse lokal — memakai cookie masa berlaku.
    const expired =
      authSrc === 'hydra'
        ? !hydraExp || Number(hydraExp) * 1000 < Date.now() + 30000
        : accessExpired(at);
    if (rt && expired) {
      // Tenant untuk refresh selalu dari Host server, bukan cookie/body.
      const sd = tenantSlugForHost(context.url.hostname) ?? undefined;
      // Refresh token Hydra terikat client penerbitnya — pakai surface dari
      // cookie penerbit, bukan dari path saat ini (lintas surface tetap satu SSN).
      const issuedSurface = context.cookies.get(AUTH_SURFACE_COOKIE)?.value as Surface | undefined;
      const refreshSurface =
        issuedSurface === 'teacher' || issuedSurface === 'education' || issuedSurface === 'client'
          ? issuedSurface
          : surfaceFromPath(pathname, context.url.hostname);
      // Single-flight + grace per session (refresh-flight.ts): parallel
      // requests carrying this cookie share one rotation, and a request
      // still holding the pre-rotation token inside the grace window gets
      // the new pair instead of tripping upstream reuse detection.
      const pair =
        authSrc === 'hydra' && hydraEnabled
          ? await sharedRefreshFlight.run('hydra', rt, () => refreshHydraSession(rt, refreshSurface))
          : await sharedRefreshFlight.run('legacy', rt, () => tryRefresh(rt, sd));
      if (pair) {
        currentAt = pair.at;
        context.cookies.set(AT_COOKIE, pair.at, sessionCookieOptions(ACCESS_MAX_AGE));
        context.cookies.set(RT_COOKIE, pair.rt, sessionCookieOptions(REFRESH_MAX_AGE));
        if (authSrc === 'hydra' && pair.expiresIn) {
          context.cookies.set(
            HYDRA_EXP_COOKIE,
            String(Math.floor(Date.now() / 1000) + pair.expiresIn),
            sessionCookieOptions(REFRESH_MAX_AGE),
          );
        }
      } else {
        // Refresh token dead (reuse/expiry) — drop session so pages redirect to login.
        // Semua cookie sesi dibersihkan (termasuk Hydra/PKCE) agar tidak ada
        // cookie basi yang menimpa sesi login berikutnya.
        clearSessionCookies(context.cookies);
        currentAt = undefined;
      }
    }
  }

  // Locale juga untuk route publik (login/aktivasi) agar toggle bahasa bekerja di sana.
  context.locals.locale =
    context.cookies.get('edulink-locale')?.value === 'en' ? 'en' : 'id';

  if (isPublicRoute) {
    return next();
  }

  // Tenant slug dari hostname (server-validated). Bare localhost memakai
  // dev bypass double-guard; <slug>.localhost didukung untuk dev multi-tenant.
  const slug = tenantSlugForHost(context.url.hostname);

  if (!slug) {
    return new Response('Tenant not found', { status: 404 });
  }

  // TODO(Fase 1): resolve to DB + validate tenant status (active/suspended)
  const tenant = await resolveTenantFromHost(slug);

  if (!tenant) {
    return new Response('Tenant not found or inactive', { status: 404 });
  }

  // Put in locals, never in the client: tokens must not reach the browser
  context.locals.tenant = tenant;

  // Gerbang surface admin berbasis RBAC (lihat ADMIN_ROLES di atas). Hanya
  // navigasi dokumen; API tetap ditegakkan permission-nya di backend.
  const accept = context.request.headers.get('accept') ?? '';
  if (
    currentAt &&
    !pathname.startsWith('/api/') &&
    !pathname.startsWith('/embed/') &&
    accept.includes('text/html')
  ) {
    context.locals.activePeriodLabel = await fetchActivePeriodLabel(
      currentAt,
      context.locals.locale ?? 'id',
    );
    const roles = await fetchMyRoles(currentAt);
    if (roles.length > 0 && !roles.some((r) => ADMIN_ROLES.has(r))) {
      if (roles.includes('teacher')) {
        return context.redirect(`${TEACHER_APP_URL}${pathname === '/videos' ? '/videos' : '/'}`);
      }
      return context.redirect(`${EDUCATION_APP_URL}/`);
    }
  }

  const response = await next();
  if (pathname.startsWith('/embed/')) {
    // Halaman embed memang dirancang untuk dimuat dalam iframe (seperti YouTube embed).
    response.headers.delete('X-Frame-Options');
    response.headers.set('Content-Security-Policy', 'frame-ancestors *');
  } else {
    response.headers.set('X-Frame-Options', 'DENY');
  }
  response.headers.set('Referrer-Policy', 'strict-origin-when-cross-origin');
  return response;
};

export const onRequest: MiddlewareHandler = async (context, next) => {
  const startedAt = performance.now();
  let status = 500;
  try {
    const response = (await handle(context, next)) as Response;
    status = response.status;
    // Semua respons auth API + HTML terautentikasi/halaman auth wajib
    // no-store: cache basi membuat login pertama setelah logout terpental
    // ke halaman lama (tampak seperti halaman me-refresh, login kedua baru
    // berhasil).
    const responsePath = context.url.pathname;
    const isAuthApi =
      responsePath === '/api/auth' ||
      responsePath.startsWith('/api/auth/') ||
      responsePath === '/api/hydra' ||
      responsePath.startsWith('/api/hydra/') ||
      responsePath === '/api/users/activate';
    if (isAuthApi || response.headers.get('content-type')?.includes('text/html')) {
      applyNoStore(response);
    }
    return response;
  } finally {
    const attrs = {
      'http.request.method': context.request.method,
      'http.route': context.url.pathname,
      'http.response.status_code': status,
    };
    httpRequests.add(1, attrs);
    httpDuration.record(performance.now() - startedAt, attrs);
  }
};


