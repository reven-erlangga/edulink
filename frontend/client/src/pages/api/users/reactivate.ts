import type { APIRoute } from 'astro';
import { gql, AT_COOKIE } from '@/lib/gql/server';

export const POST: APIRoute = async ({ request, cookies, redirect }) => {
  const form = await request.formData();
  const userId = String(form.get('userId') || '').trim();
  const accessToken = cookies.get(AT_COOKIE)?.value;

  if (!userId) return redirect('/users?error=MissingId', 303);

  const res = await gql(
    'mutation($u: ID!) { reactivateUser(userId: $u) }',
    { u: userId },
    accessToken ?? undefined,
  );

  if (res.errors?.length) {
    const code = res.errors[0]?.extensions?.code ?? 'REACTIVATE_FAILED';
    return redirect(`/users/${userId}?error=${encodeURIComponent(code)}`, 303);
  }
  return redirect(`/users/${userId}?reactivated=1`, 303);
};
