import type { APIRoute } from 'astro';
import { gql, AT_COOKIE } from '@/lib/gql/server';

export const POST: APIRoute = async ({ request, cookies, redirect }) => {
  const form = await request.formData();
  const userId = String(form.get('userId') || '').trim();
  const fullName = String(form.get('fullName') || '').trim();
  const email = String(form.get('email') || '').trim().toLowerCase();
  const phone = String(form.get('phone') || '').trim();
  const accessToken = cookies.get(AT_COOKIE)?.value;

  if (!userId) return redirect('/users?error=MissingId', 303);

  const res = await gql(
    'mutation($u: ID!, $fn: String, $em: String, $ph: String) { updateUser(userId: $u, fullName: $fn, email: $em, phone: $ph) }',
    { u: userId, fn: fullName || null, em: email || null, ph: phone || null },
    accessToken ?? undefined,
  );

  if (res.errors?.length) {
    const code = res.errors[0]?.extensions?.code ?? 'UPDATE_FAILED';
    return redirect(`/users/${userId}?error=${encodeURIComponent(code)}`, 303);
  }
  return redirect(`/users/${userId}?updated=1`, 303);
};
