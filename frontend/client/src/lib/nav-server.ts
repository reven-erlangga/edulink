/**
 * Server-side nav resolver — modul sidebar mengikuti RBAC user yang login.
 *
 * Dipakai frontmatter halaman `.astro` (server-only): ambil `me { roles,
 * permissions }` dari backend dengan access token cookie, lalu pilih +
 * saring nav lewat `navForUser`. Gagal fetch → fallback nav student
 * (perilaku lama `navForRole` tanpa role) agar halaman tidak pernah rusak
 * hanya karena resolusi menu.
 */
import { gql } from '@/lib/gql/server';
import type { AdminLocale } from '@/lib/i18n';
import { navForRole, navForUser } from '@/lib/nav';

interface MeResult {
  me: {
    roles: Array<{ role: string }>;
    permissions: string[];
  } | null;
}

export async function resolveNavForRequest(
  accessToken?: string | null,
  locale: AdminLocale = 'id',
) {
  if (!accessToken) return navForRole('student', locale);
  try {
    const res = await gql<MeResult>(
      'query { me { roles { role } permissions } }',
      undefined,
      accessToken,
    );
    const me = res.data?.me;
    if (!me) return navForRole('student', locale);
    return navForUser(
      {
        roles: (me.roles ?? []).map((r) => r.role),
        permissions: me.permissions ?? [],
      },
      locale,
    );
  } catch {
    return navForRole('student', locale);
  }
}
