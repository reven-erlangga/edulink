/**
 * Server-only helper profil pengguna login — dipakai halaman settings agar
 * shell (nav per peran + kartu user) selalu dari data asli, bukan mock.
 * Mengambil `/api/v1/auth/me` dari apps/auth (bukan GraphQL monolith).
 */
import { fetchMeFromAuth } from './auth-service';
import { navForRole } from './nav';

export interface MeInfo {
  userId: string;
  fullName: string;
  email: string;
  phone: string | null;
  photoUrl: string | null;
  roles: Array<{ role: string; schoolId: string | null }>;
  permissions: string[];
}

export async function fetchMe(accessToken?: string | undefined): Promise<MeInfo | null> {
  if (!accessToken) return null;
  const res = await fetchMeFromAuth(accessToken);
  const me = res.data;
  if (!res.ok || !me) return null;
  const roles = (me.roles ?? []).map((r) =>
    typeof r === 'string'
      ? { role: r, schoolId: null }
      : { role: r.role, schoolId: r.schoolId ?? null },
  );
  return {
    userId: me.user_id ?? me.id ?? '',
    fullName: me.full_name ?? me.name ?? '',
    email: me.email ?? '',
    phone: me.phone ?? null,
    photoUrl: me.photo_url ?? null,
    roles,
    permissions: me.permissions ?? [],
  };
}

/** Kunci nav dari daftar peran — sama dengan dashboard/profil. */
export function navKeyForRoles(roles: string[]): string {
  if (roles.some((r) => ['owner', 'admin', 'principal', 'it'].includes(r))) return 'school_admin';
  if (roles.includes('teacher')) return 'teacher';
  if (roles.includes('parent')) return 'parent';
  if (roles.includes('student')) return 'student';
  return 'school_admin';
}

export interface ShellUser {
  name: string;
  role: string;
  avatarUrl?: string | undefined;
}

/** Nav + user untuk DashboardShell dari `me` (fallback aman saat belum login). */
export function shellDataFor(me: MeInfo | null) {
  const roleKeys = me?.roles.map((r) => r.role) ?? [];
  const displayRole = roleKeys.join(', ') || 'Pengguna';
  return {
    nav: navForRole(navKeyForRoles(roleKeys)),
    user: {
      name: me?.fullName?.trim() || displayRole,
      role: displayRole,
      avatarUrl: me?.photoUrl ?? undefined,
    } satisfies ShellUser,
  };
}
