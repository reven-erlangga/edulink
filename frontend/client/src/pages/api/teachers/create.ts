import type { APIRoute } from 'astro';
import { gql, AT_COOKIE } from '@/lib/gql/server';

export const POST: APIRoute = async ({ request, cookies, redirect }) => {
  const form = await request.formData();
  const accessToken = cookies.get(AT_COOKIE)?.value;
  if (!accessToken) return redirect('/auth/login', 303);
  const userId = String(form.get('userId') || '');
  const nip = String(form.get('nip') || '').trim() || null;
  if (!userId) return redirect('/teachers/new?error=User+required', 303);
  const res = await gql(`mutation($u: ID!, $n: String) { createTeacher(userId: $u, nip: $n) }`,
    { u: userId, n: nip }, accessToken);
  if (res.errors?.length) {
    return redirect(`/teachers/new?error=${encodeURIComponent(res.errors[0]?.extensions?.code ?? 'FAILED')}`, 303);
  }
  return redirect('/teachers', 303);
};
