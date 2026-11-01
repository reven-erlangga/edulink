import type { APIRoute } from 'astro';
import { gql, AT_COOKIE, RT_COOKIE, SD_COOKIE } from '@/lib/gql/server';

export const POST: APIRoute = async ({ cookies, redirect }) => {
  const rt = cookies.get(RT_COOKIE)?.value;
  const sd = cookies.get(SD_COOKIE)?.value;
  if (rt) {
    // best-effort revoke; gagal abaikan (cookies tetap dibuang)
    try {
      await gql(
        'mutation($t: String!, $s: String) { authLogout(refreshToken: $t, subdomain: $s) }',
        { t: rt, s: sd },
      );
    } catch {
      /* abaikan */
    }
  }
  cookies.delete(AT_COOKIE, { path: '/' });
  cookies.delete(RT_COOKIE, { path: '/' });
  cookies.delete(SD_COOKIE, { path: '/' });
  return redirect('/auth/masuk', 303);
};
