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
 */

export const AT_COOKIE = 'edulink_at';
export const RT_COOKIE = 'edulink_rt';
export const SD_COOKIE = 'edulink_sd';
export const AUTH_SRC_COOKIE = 'edulink_auth_src';
export const AUTH_SURFACE_COOKIE = 'edulink_auth_surface';
export const HYDRA_EXP_COOKIE = 'edulink_hydra_exp';
/** ID token Hydra (id_token_hint) untuk RP-initiated logout. */
export const IDT_COOKIE = 'edulink_idt';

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
  ...SURFACES.flatMap((s) => pkceCookieNames(s)),
];

/** Opsi yang dipakai konsisten saat set DAN delete (path adalah identitas cookie). */
export const SESSION_COOKIE_OPTIONS = {
  httpOnly: true,
  sameSite: 'lax' as const,
  path: '/',
};

export const ACCESS_MAX_AGE = 60 * 14; // 14 menit, sama dengan umur JWT akses
export const REFRESH_MAX_AGE = 60 * 60 * 24 * 28; // 28 hari

/** Header anti-cache: respons auth/sesi tidak boleh disimpan SW/browser. */
export const NO_STORE_HEADERS: Record<string, string> = {
  'cache-control': 'private, no-store, max-age=0',
  vary: 'Cookie',
};

/** Interface struktural minimal — kompatibel dengan AstroCookies. */
export interface CookieJar {
  delete(name: string, opts: { path: string }): void;
}

/** Hapus seluruh cookie sesi pada jar (logout, refresh mati, ganti mode auth). */
export function clearSessionCookies(jar: CookieJar): void {
  for (const name of ALL_SESSION_COOKIES) {
    jar.delete(name, { path: '/' });
  }
}

/** Terapkan header no-store pada respons (redirect login/logout, halaman SSR). */
export function applyNoStore(response: Response): Response {
  for (const [k, v] of Object.entries(NO_STORE_HEADERS)) response.headers.set(k, v);
  return response;
}
