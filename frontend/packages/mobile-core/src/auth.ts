/**
 * Auth SPA terpusat di BFF client (lihat docs/auth-bff-spa-unification.md).
 *
 * Tidak ada token yang disimpan di localStorage/sessionStorage: refresh dan
 * ID token hanya ada di cookie httpOnly milik BFF. SPA menerima access
 * token berumur pendek lewat code handoff sekali pakai (fragment URL) dan
 * menyimpannya hanya di memori; reload memulihkan sesi lewat
 * POST /api/auth/refresh di BFF. Refresh dan logout selalu lewat BFF yang
 * sama untuk semua surface (teacher/education).
 */

export interface HydraConfig {
  /**
   * Origin BFF client (mis. http://localhost:4321). Login, handoff,
   * refresh, dan logout semuanya diarahkan ke sini.
   */
  bffUrl?: string;
  /** Surface untuk alur BFF: 'teacher' | 'education' (default dari clientId). */
  surface?: string;
  tenant: string;
  /** @deprecated Tidak lagi dipakai: authorize Hydra dijalankan BFF. */
  issuer?: string;
  /** @deprecated Tidak lagi dipakai: token exchange dijalankan BFF. */
  clientId?: string;
  /** @deprecated Tidak lagi dipakai: callback kini di origin BFF per surface. */
  redirectUri?: string;
  /**
   * Tujuan akhir logout bila BFF tidak terjangkau. Default halaman login
   * tenant di origin BFF.
   */
  logoutRedirectUri?: string;
}

export interface TokenSet {
  accessToken: string;
  /** Selalu kosong: refresh token tidak pernah sampai ke JavaScript SPA. */
  refreshToken: string;
  idToken?: string;
  expiresAt: number; // epoch detik
  tenant: string;
  /** Tujuan internal setelah login (dari fragment handoff), bila ada. */
  next?: string;
}

interface MemoryTokens {
  accessToken: string;
  expiresAt: number;
  tenant: string;
}

const LEGACY_TOKEN_KEY = 'edulink_tokens';
const LEGACY_PKCE_KEY = 'edulink_pkce_verifier';
const LEGACY_STATE_KEY = 'edulink_oauth_state';

let memory: MemoryTokens | null = null;
let csrfTokenCache: string | null = null;

function bffBase(config: HydraConfig): string {
  const configured = config.bffUrl?.trim();
  if (configured) return configured.replace(/\/$/, '');
  return typeof window !== 'undefined' ? window.location.origin : '';
}

function surfaceOf(config: HydraConfig): string {
  if (config.surface === 'teacher' || config.surface === 'education' || config.surface === 'client') {
    return config.surface;
  }
  if (config.clientId?.endsWith('teacher')) return 'teacher';
  if (config.clientId?.endsWith('education')) return 'education';
  return 'client';
}

function clearLegacyStorage(): void {
  try {
    localStorage.removeItem(LEGACY_TOKEN_KEY);
  } catch {
    /* storage bisa diblokir */
  }
  try {
    sessionStorage.removeItem(LEGACY_PKCE_KEY);
    sessionStorage.removeItem(LEGACY_STATE_KEY);
  } catch {
    /* abaikan */
  }
}

function toTokenSet(record: MemoryTokens, next?: string): TokenSet {
  return {
    accessToken: record.accessToken,
    refreshToken: '',
    expiresAt: record.expiresAt,
    tenant: record.tenant,
    next,
  };
}

/** Mulai login terpusat: browser diarahkan ke BFF (satu pintu semua surface). */
export function startLogin(config: HydraConfig, returnTo?: string): void {
  const url = new URL('/api/auth/hydra/start', bffBase(config) || window.location.origin);
  url.searchParams.set('surface', surfaceOf(config));
  if (returnTo && returnTo.startsWith('/') && !returnTo.startsWith('//') && !returnTo.startsWith('/auth/')) {
    url.searchParams.set('returnTo', returnTo);
  }
  window.location.href = url.toString();
}

/** Token akses di memori (null setelah reload sampai refresh BFF berhasil). */
export function getTokens(): TokenSet | null {
  return memory ? toTokenSet(memory) : null;
}

export function clearTokens(): void {
  memory = null;
  csrfTokenCache = null;
  clearLegacyStorage();
}

async function bffFetch(config: HydraConfig, path: string, init?: RequestInit): Promise<Response> {
  return fetch(`${bffBase(config)}${path}`, { ...init, credentials: 'include' });
}

/** Token CSRF double-submit dari BFF (cookie httpOnly + nilai untuk header). */
export async function getCsrfToken(config: HydraConfig): Promise<string> {
  if (csrfTokenCache) return csrfTokenCache;
  const res = await bffFetch(config, '/api/auth/csrf');
  if (!res.ok) throw new Error(`csrf endpoint ${res.status}`);
  const data = (await res.json()) as { csrfToken?: string };
  if (!data.csrfToken) throw new Error('csrf token kosong');
  csrfTokenCache = data.csrfToken;
  return csrfTokenCache;
}

async function bffPostJson(
  config: HydraConfig,
  path: string,
  body: Record<string, unknown>,
  withCsrf = true,
): Promise<Response> {
  const headers: Record<string, string> = { 'content-type': 'application/json' };
  if (withCsrf) {
    try {
      headers['x-csrf-token'] = await getCsrfToken(config);
    } catch {
      /* endpoint akan menolak tanpa CSRF; teruskan agar errornya otoritatif */
    }
  }
  return bffFetch(config, path, {
    method: 'POST',
    headers,
    body: JSON.stringify(body),
  });
}

interface BffTokenResponse {
  access_token: string;
  expires_in?: number;
}

function acceptTokenResponse(config: HydraConfig, data: BffTokenResponse): TokenSet {
  const record: MemoryTokens = {
    accessToken: data.access_token,
    expiresAt: Math.floor(Date.now() / 1000) + (data.expires_in ?? 900),
    tenant: config.tenant,
  };
  if (!record.accessToken) throw new Error('token endpoint tanpa access_token');
  memory = record;
  clearLegacyStorage();
  return toTokenSet(record);
}

let callbackInFlight: { key: string; promise: Promise<TokenSet> } | null = null;

/**
 * Tukar code handoff dari fragment URL callback — dipanggil halaman callback.
 * Single-flight per code: code sekali pakai, panggilan ganda dari remount
 * halaman Framework7 berbagi promise yang sama dan tidak menukar dua kali.
 */
export async function handleCallback(config: HydraConfig): Promise<TokenSet> {
  const hash = new URLSearchParams(window.location.hash.replace(/^#/, ''));
  const code = hash.get('handoff')?.trim() ?? '';
  const rawNext = hash.get('next') ?? '';
  const next =
    rawNext.startsWith('/') && !rawNext.startsWith('//') && !rawNext.startsWith('/auth/')
      ? rawNext
      : undefined;
  if (!code) {
    throw new Error('callback tidak valid');
  }
  // Fragment (code) dibuang dari URL secepat mungkin agar tidak tertinggal
  // di history/riwayat yang bisa dibagikan.
  try {
    window.history.replaceState(null, '', `${window.location.pathname}${next ? `?next=${encodeURIComponent(next)}` : ''}`);
  } catch {
    /* abaikan */
  }
  const key = code;
  if (callbackInFlight?.key === key) return callbackInFlight.promise;
  const promise = (async () => {
    const res = await bffPostJson(
      config,
      '/api/auth/handoff',
      { code, surface: surfaceOf(config) },
      false,
    );
    if (!res.ok) throw new Error(`handoff endpoint ${res.status}`);
    const tokens = acceptTokenResponse(config, (await res.json()) as BffTokenResponse);
    return { ...tokens, next };
  })().finally(() => {
    if (callbackInFlight?.key === key) callbackInFlight = null;
  });
  callbackInFlight = { key, promise };
  return promise;
}

let refreshInFlight: Promise<TokenSet> | null = null;

/**
 * Refresh access token lewat BFF (single-flight, cookie httpOnly).
 *
 * SPA tidak memegang refresh token, jadi grace window client-side berbasis
 * nilai refresh token (PR race-safety) tidak berlaku di sini: rotasi dan
 * grace window ditangani server-side oleh sharedRefreshFlight di BFF dan
 * auth service, dan panggilan konkuren dalam halaman ini berbagi satu
 * POST /api/auth/refresh.
 */
export function refreshTokens(config: HydraConfig): Promise<TokenSet> {
  refreshInFlight ??= (async () => {
    const res = await bffPostJson(config, '/api/auth/refresh', {});
    if (!res.ok) {
      memory = null;
      throw new Error(`refresh endpoint ${res.status}`);
    }
    return acceptTokenResponse(config, (await res.json()) as BffTokenResponse);
  })().finally(() => {
    refreshInFlight = null;
  });
  return refreshInFlight;
}

/**
 * Logout lengkap lewat BFF: sesi dicabut server-side, semua cookie sesi
 * dibersihkan BFF, lalu browser diarahkan ke URL RP-logout Hydra yang
 * dikembalikan BFF (berakhir di halaman login tenant). Fallback ke
 * config.logoutRedirectUri bila BFF tidak terjangkau.
 */
export async function logout(config: HydraConfig): Promise<void> {
  let target: string | null = null;
  try {
    const res = await bffPostJson(config, '/api/auth/logout', { surface: surfaceOf(config) });
    if (res.ok) {
      const data = (await res.json()) as { logout_url?: string };
      if (data.logout_url) target = data.logout_url;
    }
  } catch {
    /* BFF tak terjangkau: lanjutkan ke tujuan fallback di bawah */
  }
  clearTokens();
  const fallback = config.logoutRedirectUri ?? `${bffBase(config) || window.location.origin}/auth/login`;
  window.location.href = target ?? fallback;
}

function f7StateUrl(state: unknown): string | null {
  if (!state || typeof state !== 'object') return null;
  for (const v of Object.values(state as Record<string, unknown>)) {
    if (!!v && typeof v === 'object' && 'url' in (v as Record<string, unknown>)) {
      const url = (v as Record<string, unknown>).url;
      return typeof url === 'string' ? url : null;
    }
  }
  return null;
}

/**
 * Jebakan tombol Back di root app.
 *
 * Rantai redirect SSO (authorize → login → consent → callback) meninggalkan
 * entri history dengan URL challenge sekali pakai di bawah root. Back dari
 * halaman utama tidak boleh mendarat di URL login_challenge yang sudah mati.
 *
 * Polanya: dorong salinan state entri root saat ini sebagai "guard" di atas
 * root. Back pertama dari root tiba di entri root (F7: no-op, halaman sama),
 * lalu guard dipasang ulang — Back dari root terserap tanpa batas dan entri
 * SSO tidak pernah tercapai. `history.forward()` saja tidak cukup: traversal
 * lintas-origin di Chromium tetap commit ke dokumen tujuan.
 *
 * Back antarhalaman dalam app (state F7 berisi url lain) dibiarkan — router
 * Framework7 yang menangani. Deep-link non-root tidak dipasang ulang: guard
 * hanya menyerap satu Back, berikutnya keluar ke situs sebelumnya.
 */
export function installRootBackTrap(): void {
  const arm = (attempt = 0): void => {
    const state = window.history.state as Record<string, unknown> | null;
    if (!f7StateUrl(state) && attempt < 20) {
      // State F7 (initViewState) belum tertulis — tunggu sebentar.
      window.setTimeout(() => arm(attempt + 1), 50);
      return;
    }
    window.history.pushState(state ?? { __edulinkGuard: true }, '', window.location.href);
  };
  arm();

  window.addEventListener('popstate', (e) => {
    const url = f7StateUrl(e.state);
    if (url === '/') {
      // Tiba di root (atau guard salinannya): pasang guard baru di atasnya.
      window.history.pushState(e.state, '', window.location.href);
      return;
    }
    if (url) return; // navigasi dalam app — router F7 yang menangani
    if (e.state && typeof e.state === 'object' && '__edulinkGuard' in (e.state as Record<string, unknown>)) {
      if (window.location.pathname === '/') {
        window.history.pushState(e.state, '', window.location.href);
      }
      return;
    }
    // Entri asing (rantai SSO): upaya terakhir menahan di app.
    window.history.forward();
  });
}

/**
 * Pastikan ada sesi yang bisa dipakai sebelum app di-mount.
 * - Access token memori masih valid → true.
 * - Belum ada / kedaluwarsa → coba refresh sekali lewat BFF (cookie
 *   httpOnly); berhasil → true.
 * - Refresh gagal (dicabut/logout dari surface lain) → false — pemanggil
 *   langsung memulai login baru di BFF.
 */
export async function ensureSession(config: HydraConfig): Promise<boolean> {
  clearLegacyStorage();
  if (memory && memory.expiresAt * 1000 > Date.now() + 30000) return true;
  try {
    await refreshTokens(config);
    return true;
  } catch {
    memory = null;
    return false;
  }
}

/** Access token valid (refresh BFF bila kedaluwarsa dalam 30 detik). */
export async function getAccessToken(config: HydraConfig): Promise<string | null> {
  if (memory && memory.expiresAt * 1000 > Date.now() + 30000) return memory.accessToken;
  try {
    return (await refreshTokens(config)).accessToken;
  } catch {
    memory = null;
    return null;
  }
}
