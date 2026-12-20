import type { APIRoute } from 'astro';
import { gql, AT_COOKIE } from '@/lib/gql/server';

export const POST: APIRoute = async ({ request, cookies, redirect }) => {
  const form = await request.formData();
  const accessToken = cookies.get(AT_COOKIE)?.value;
  if (!accessToken) return redirect('/auth/login', 303);
  const academicYearId = String(form.get('academicYearId') || '');
  const name = String(form.get('name') || '').trim();
  const res = await gql(`mutation($a: ID!, $n: String!) { createSemester(academicYearId: $a, name: $n) { id } }`,
    { a: academicYearId, n: name }, accessToken);
  if (res.errors?.length) return redirect(`/settings/academic?error=${encodeURIComponent(res.errors[0]?.extensions?.code ?? 'FAILED')}`, 303);
  return redirect('/settings/academic?ok=1', 303);
};
