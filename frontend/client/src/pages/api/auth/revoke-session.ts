import type { APIRoute } from 'astro';
import { gql, AT_COOKIE } from '@/lib/gql/server';

export const POST: APIRoute = async ({ request, cookies, redirect }) => {
  const form = await request.formData();
  const sessionId = String(form.get('sessionId') || '');
  const accessToken = cookies.get(AT_COOKIE)?.value;
  if (!accessToken) return redirect('/auth/login', 303);
  const res = await gql(`mutation($id:ID!) { revokeSession(sessionId:$id) }`, { id: sessionId }, accessToken);
  if (res.errors?.length) {
    return redirect(`/settings/profile/devices?error=${encodeURIComponent(res.errors[0]?.extensions?.code ?? 'FAILED')}`, 303);
  }
  return redirect('/settings/profile/devices?ok=1', 303);
};
