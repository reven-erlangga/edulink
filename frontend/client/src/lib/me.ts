/**
 * Server-only helper profil pengguna login — dipakai halaman settings agar
 * shell (nav per peran + kartu user) selalu dari data asli, bukan mock.
 * Jangan import dari komponen Svelte client.
 */
import { gql } from './gql/server';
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

const ME_Q = `
  query MeLite {
    me {
      userId fullName email phone photoUrl roles { role schoolId } permissions
    }
  }
`;

export async function fetchMe(accessToken?: string | undefined): Promise<MeInfo | null> {
  if (!accessToken) return null;
  const res = await gql<{ me: MeInfo | null }>(ME_Q, undefined, accessToken);
  return res.data?.me ?? null;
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
