import type { APIRoute } from 'astro';
import { gql } from '@/lib/gql/server';
import {
  RT_COOKIE,
  SD_COOKIE,
  clearSessionCookies,
  applyNoStore,
} from '@/lib/session-cookies';

export const POST: APIRoute = async ({ cookies, redirect }) => {
  const rt = cookies.get(RT_COOKIE)?.value;
  const sd = cookies.get(SD_COOKIE)?.value;
  if (rt) {
    // best-effort revoke; ignore failures (cookies are cleared anyway)
    try {
      await gql(
        'mutation($t: String!, $s: String) { authLogout(refreshToken: $t, subdomain: $s) }',
        { t: rt, s: sd },
      );
    } catch {
      /* abaikan */
    }
  }
  // Hapus SEMUA cookie sesi (legacy + Hydra + PKCE per surface) — menyisakan
  // cookie Hydra lama membuat login berikutnya terpental (lihat session-cookies.ts).
  clearSessionCookies(cookies);
  return applyNoStore(redirect('/auth/login', 303));
};
