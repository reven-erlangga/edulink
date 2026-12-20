import type { APIRoute } from 'astro';
import { gql, AT_COOKIE } from '@/lib/gql/server';

export const POST: APIRoute = async ({ cookies, redirect }) => {
  const accessToken = cookies.get(AT_COOKIE)?.value;
  if (!accessToken) return redirect('/auth/login', 303);
  await gql(`mutation { revokeAllSessions }`, undefined, accessToken);
  return redirect('/settings/profile/devices?ok=1', 303);
};
