import type { APIRoute } from 'astro';
import { gql, AT_COOKIE } from '@/lib/gql/server';

export const POST: APIRoute = async ({ request, cookies, redirect }) => {
  const form = await request.formData();
  const accessToken = cookies.get(AT_COOKIE)?.value;
  if (!accessToken) return redirect('/auth/login', 303);
  const res = await gql(
    `mutation($s: String!, $e: String!, $c: String!, $n: Int!, $a: Boolean!) {
       createAcademicYearPeriod(startDate: $s, endDate: $e, curriculumCode: $c, autoYears: $n, makeActive: $a) { id name }
     }`,
    {
      s: String(form.get('startDate') || ''), e: String(form.get('endDate') || ''),
      c: String(form.get('curriculumCode') || ''),
      n: Math.max(1, Math.min(10, Number(form.get('autoYears') || 1) || 1)),
      a: form.get('makeActive') === 'on',
    }, accessToken);
  if (res.errors?.length) return redirect(`/settings/academic?error=${encodeURIComponent(res.errors[0]?.message ?? res.errors[0]?.extensions?.code ?? 'FAILED')}`, 303);
  return redirect('/settings/academic?ok=1', 303);
};
