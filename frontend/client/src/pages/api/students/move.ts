import type { APIRoute } from 'astro';
import { gql, AT_COOKIE } from '@/lib/gql/server';

export const POST: APIRoute = async ({ request, cookies, redirect }) => {
  const form = await request.formData();
  const accessToken = cookies.get(AT_COOKIE)?.value;
  if (!accessToken) return redirect('/auth/login', 303);
  const studentId = String(form.get('studentId') || '');
  const toClassId = String(form.get('toClassId') || '');
  const res = await gql(`mutation($s: ID!, $c: ID!) { moveEnrollment(studentId: $s, toClassId: $c) }`,
    { s: studentId, c: toClassId }, accessToken);
  if (res.errors?.length) {
    return redirect(`/students/${studentId}?error=${encodeURIComponent(res.errors[0]?.extensions?.code ?? 'FAILED')}`, 303);
  }
  return redirect(`/students/${studentId}?ok=1`, 303);
};
