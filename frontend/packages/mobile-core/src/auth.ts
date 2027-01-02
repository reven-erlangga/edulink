/**
 * Auth OIDC public client (Authorization Code + PKCE) untuk PWA teacher/education.
 * Token disimpan di localStorage (public client SPA); refresh rotation oleh Hydra.
 */

export interface HydraConfig {
  issuer: string; // mis. http://localhost:4444 (tanpa trailing slash)
  clientId: string;
  tenant: string;
  redirectUri: string;
  /**
   * Tujuan akhir logout (post_logout_redirect_uri). Default `/logged-out`
   * di origin app; app mengisi URL login tenant-nya agar logout berakhir
   * langsung di halaman login tenant tanpa layar perantara di dalam app.
   */
  logoutRedirectUri?: string;
}

export interface TokenSet {
  accessToken: string;
  refreshToken: string;
  idToken?: string;
  expiresAt: number; // epoch detik
  tenant: string;
}

const TOKEN_KEY = 'edulink_tokens';
const PKCE_KEY = 'edulink_pkce_verifier';
const STATE_KEY = 'edulink_oauth_state';

function b64url(bytes: Uint8Array): string {
  let s = '';
  for (const b of bytes) s += String.fromCharCode(b);
  return btoa(s).replace(/\+/g, '-').replace(/\//g, '_').replace(/=+$/, '');
}

/** Mulai login: simpan verifier/state lalu redirect ke Hydra authorize. */
export function startLogin(config: HydraConfig): void {
  const verifier = b64url(crypto.getRandomValues(new Uint8Array(32)));
  const state = b64url(crypto.getRandomValues(new Uint8Array(16)));
  sessionStorage.setItem(PKCE_KEY, verifier);
  sessionStorage.setItem(STATE_KEY, state);
  const challengePromise = crypto.subtle.digest('SHA-256', new TextEncoder().encode(verifier));
  void challengePromise.then((digest) => {
    const params = new URLSearchParams({
      client_id: config.clientId,
      redirect_uri: config.redirectUri,
      response_type: 'code',
      scope: 'openid offline_access',
      state,
      code_challenge: b64url(new Uint8Array(digest)),
      code_challenge_method: 'S256',
      audience: 'https://api.edulink.id',
      tenant: config.tenant,
    });
    window.location.href = `${config.issuer.replace(/\/$/, '')}/oauth2/auth?${params.toString()}`;
  });
}

export function getTokens(): TokenSet | null {
  try {
    const raw = localStorage.getItem(TOKEN_KEY);
    return raw ? (JSON.parse(raw) as TokenSet) : null;
  } catch {
    return null;
  }
}

function storeTokens(tokens: TokenSet): void {
  localStorage.setItem(TOKEN_KEY, JSON.stringify(tokens));
}

export function clearTokens(): void {
  localStorage.removeItem(TOKEN_KEY);
  sessionStorage.removeItem(PKCE_KEY);
  sessionStorage.removeItem(STATE_KEY);
}

/**
 * Logout lengkap: cabut refresh token di Hydra, bersihkan penyimpanan lokal,
 * lalu RP-initiated logout agar sesi SSO ikut berakhir (post_logout_redirect_uri
 * harus terdaftar di client Hydra). Browser mendarat di config.logoutRedirectUri
 * (halaman login tenant), tanpa layar perantara di dalam app.
 */
export async function logout(config: HydraConfig): Promise<void> {
  const tokens = getTokens();
  const issuer = config.issuer.replace(/\/$/, '');
  if (tokens?.refreshToken) {
    try {
      await fetch(`${issuer}/oauth2/revoke`, {
        method: 'POST',
        headers: { 'content-type': 'application/x-www-form-urlencoded' },
        body: new URLSearchParams({ token: tokens.refreshToken, client_id: config.clientId }),
      });
    } catch {
      /* cabut bersifat best-effort; sesi lokal tetap dibersihkan */
    }
  }
  const idToken = tokens?.idToken;
  clearTokens();
  // Hydra mewajibkan id_token_hint bila post_logout_redirect_uri dikirim;
  // tanpa id_token (sesi lama sebelum penyimpanan id_token ada) biarkan
  // Hydra menampilkan halaman konfirmasi logout bawaannya.
  // Tujuan akhir logout: langsung halaman login tenant (bukan layar
  // perantara di dalam app, bukan root app yang guard-nya melempar ulang).
  const postLogoutUri = config.logoutRedirectUri ?? `${window.location.origin}/`;
  const logoutUrl = `${issuer}/oauth2/sessions/logout`;
  if (!idToken) {
    window.location.href = logoutUrl;
    return;
  }
  const params = new URLSearchParams({
    id_token_hint: idToken,
    post_logout_redirect_uri: postLogoutUri,
  });

  // Logout senyap: endpoint logout Hydra dijalankan di iframe tersembunyi
  // sehingga top-level browser tidak pernah meninggalkan URL tenant
  // (rantai redirect Hydra → halaman logout sentral → /logged-out hanya
  // terjadi di dalam iframe). Sesi SSO tetap berakhir sungguhan —
  // authorize berikutnya akan menampilkan form login lagi. Bila iframe
  // macet, fallback ke redirect top-level biasa.
  const silentUrl = `${logoutUrl}?${params.toString()}`;
  const iframe = document.createElement('iframe');
  iframe.style.display = 'none';
  iframe.title = 'Logout sesi';
  document.body.appendChild(iframe);

  let settled = false;
  let grace: ReturnType<typeof setTimeout> | null = null;
  const finish = (url: string) => {
    if (settled) return;
    settled = true;
    if (grace) clearTimeout(grace);
    iframe.remove();
    window.location.href = url;
  };
  iframe.addEventListener('load', () => {
    // Ketidakpastian `load` pada dokumen awal/terblokir frame diatasi dengan
    // jeda singkat: rantai redirect iframe yang masih berjalan akan memicu
    // load lagi dan me-reset jeda ini.
    if (grace) clearTimeout(grace);
    grace = setTimeout(() => finish(postLogoutUri), 1200);
  });
  window.setTimeout(() => finish(silentUrl), 6000);
  iframe.src = silentUrl;
}

async function tokenRequest(config: HydraConfig, form: URLSearchParams): Promise<TokenSet> {
  const res = await fetch(`${config.issuer.replace(/\/$/, '')}/oauth2/token`, {
    method: 'POST',
    headers: { 'content-type': 'application/x-www-form-urlencoded' },
    body: form,
  });
  if (!res.ok) throw new Error(`token endpoint ${res.status}`);
  const data = (await res.json()) as {
    access_token: string;
    refresh_token?: string;
    id_token?: string;
    expires_in?: number;
  };
  const tokens: TokenSet = {
    accessToken: data.access_token,
    refreshToken: data.refresh_token ?? getTokens()?.refreshToken ?? '',
    idToken: data.id_token ?? getTokens()?.idToken,
    expiresAt: Math.floor(Date.now() / 1000) + (data.expires_in ?? 900),
    tenant: config.tenant,
  };
  storeTokens(tokens);
  return tokens;
}

let callbackInFlight: { key: string; promise: Promise<TokenSet> } | null = null;

/**
 * Tukar code dari callback (setelah redirect Hydra) — dipanggil halaman callback.
 * Single-flight per (code+state): code OAuth sekali pakai, jadi panggilan
 * ganda dari remount halaman Framework7 (onMount kedua saat transisi View)
 * TIDAK boleh menukar code yang sama dua kali — penukaran kedua selalu gagal
 * di Hydra dan membuat login pertama tampak "me-refresh" lalu gagal,
 * login kedua baru berhasil. Panggilan konkuren berbagi promise yang sama.
 */
export async function handleCallback(config: HydraConfig): Promise<TokenSet> {
  const params = new URLSearchParams(window.location.search);
  const code = params.get('code');
  const state = params.get('state');
  const verifier = sessionStorage.getItem(PKCE_KEY);
  const expectedState = sessionStorage.getItem(STATE_KEY);
  if (!code || !verifier || !state || state !== expectedState) {
    throw new Error('callback tidak valid');
  }
  const key = `${code}.${state}`;
  if (callbackInFlight?.key === key) return callbackInFlight.promise;
  const promise = (async () => {
    const form = new URLSearchParams({
      grant_type: 'authorization_code',
      code,
      redirect_uri: config.redirectUri,
      code_verifier: verifier,
      client_id: config.clientId,
    });
    const tokens = await tokenRequest(config, form);
    sessionStorage.removeItem(PKCE_KEY);
    sessionStorage.removeItem(STATE_KEY);
    return tokens;
  })().finally(() => {
    if (callbackInFlight?.key === key) callbackInFlight = null;
  });
  callbackInFlight = { key, promise };
  return promise;
}

let refreshInFlight: { key: string; promise: Promise<TokenSet> } | null = null;

/** Jendela grace pasca-rotasi — cerminan BFF/auth service (REFRESH_GRACE_MS). */
const REFRESH_GRACE_MS = 10_000;
let lastRotation: { oldRefreshToken: string; tokens: TokenSet; at: number } | null = null;

/**
 * Refresh token (single-flight per refresh token + grace window).
 *
 * Kunci flight adalah nilai refresh token saat panggilan dibuat: panggilan
 * konkuren dengan token yang sama berbagi satu rotasi di Hydra, sedangkan
 * panggilan yang tiba setelah rotasi dengan token lama yang sama (di dalam
 * jendela grace) menerima pasangan baru dari cache lokal — bukan menukar
 * token lama lagi dan memicu deteksi reuse Hydra yang mencabut keluarga
 * token. Setelah grace lewat, token lama benar-benar dipresentasikan lagi
 * sehingga reuse asli tetap terdeteksi di Hydra.
 */
export function refreshTokens(config: HydraConfig): Promise<TokenSet> {
  const currentRefreshToken = getTokens()?.refreshToken ?? '';
  if (
    lastRotation &&
    currentRefreshToken === lastRotation.oldRefreshToken &&
    Date.now() - lastRotation.at < REFRESH_GRACE_MS
  ) {
    return Promise.resolve(lastRotation.tokens);
  }
  if (refreshInFlight?.key === currentRefreshToken) return refreshInFlight.promise;
  const promise = tokenRequest(
    config,
    new URLSearchParams({
      grant_type: 'refresh_token',
      refresh_token: currentRefreshToken,
      client_id: config.clientId,
    }),
  )
    .then((tokens) => {
      if (tokens.refreshToken && tokens.refreshToken !== currentRefreshToken) {
        lastRotation = { oldRefreshToken: currentRefreshToken, tokens, at: Date.now() };
      }
      return tokens;
    })
    .finally(() => {
      if (refreshInFlight?.key === currentRefreshToken) refreshInFlight = null;
    });
  refreshInFlight = { key: currentRefreshToken, promise };
  return promise;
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
 * - Token masih valid → true.
 * - Token kedaluwarsa → coba refresh sekali; berhasil → true.
 * - Refresh gagal (dicabut/logout dari surface lain) → token dibersihkan,
 *   false — pemanggil langsung memulai login baru.
 *
 * Tanpa ini, guard lama (`getTokens() !== null`) me-mount app dengan token
 * mati: halaman tampil gagal-muat lalu pengguna harus login/refresh manual —
 * persis gejala "login pertama me-refresh, login kedua baru bisa".
 */
export async function ensureSession(config: HydraConfig): Promise<boolean> {
  const tokens = getTokens();
  if (!tokens) return false;
  if (tokens.expiresAt * 1000 > Date.now() + 30000) return true;
  try {
    await refreshTokens(config);
    return true;
  } catch {
    clearTokens();
    return false;
  }
}

/** Access token valid (refresh bila kedaluwarsa dalam 30 detik). */
export async function getAccessToken(config: HydraConfig): Promise<string | null> {
  const tokens = getTokens();
  if (!tokens) return null;
  if (tokens.expiresAt * 1000 > Date.now() + 30000) return tokens.accessToken;
  try {
    return (await refreshTokens(config)).accessToken;
  } catch {
    clearTokens();
    return null;
  }
}
