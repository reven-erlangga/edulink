import type { APIRoute } from 'astro';
import { gql, AT_COOKIE } from '@/lib/gql/server';

export const POST: APIRoute = async ({ request, cookies, redirect }) => {
  const form = await request.formData();
  const oldPassword = String(form.get('oldPassword') || '');
  const newPassword = String(form.get('newPassword') || '');
  const accessToken = cookies.get(AT_COOKIE)?.value;
  if (!accessToken) return redirect('/auth/login', 303);
  const res = await gql(
    `mutation($o:String!,$n:String!) { changePassword(oldPassword:$o, newPassword:$n) }`,
    { o: oldPassword, n: newPassword },
    accessToken,
  );
  if (res.errors?.length) {
    const c = res.errors[0]?.extensions?.code ?? 'FAILED';
    return redirect(`/settings/profile/change-password?error=${encodeURIComponent(c)}`, 303);
  }
  return redirect('/settings/profile/change-password?ok=1', 303);
};
