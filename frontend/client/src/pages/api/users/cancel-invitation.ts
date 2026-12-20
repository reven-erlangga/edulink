import type { APIRoute } from 'astro';
import { gql, AT_COOKIE } from '@/lib/gql/server';

export const POST: APIRoute = async ({ request, cookies, redirect }) => {
  const form = await request.formData();
  const invitationId = String(form.get('invitationId') || '');
  const accessToken = cookies.get(AT_COOKIE)?.value;
  if (!accessToken || !invitationId) return redirect('/users/invitations?error=Invalid', 303);
  const res = await gql(`mutation($id:ID!) { cancelInvitation(invitationId:$id) }`, { id: invitationId }, accessToken);
  if (res.errors?.length) return redirect(`/users/invitations?error=${encodeURIComponent(res.errors[0]?.extensions?.code ?? 'FAILED')}`, 303);
  return redirect('/users/invitations?ok=1', 303);
};
