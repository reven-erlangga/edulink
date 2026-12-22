import type { APIRoute } from 'astro';
import { gql, AT_COOKIE } from '@/lib/gql/server';

export const POST: APIRoute = async ({ request, cookies, redirect }) => {
  const form = await request.formData();
  const accessToken = cookies.get(AT_COOKIE)?.value;
  if (!accessToken) return redirect('/auth/login', 303);
  const res = await gql(
    `mutation($a: ID!, $s: String!, $e: String!, $c: String, $f: Boolean!) {
       updateAcademicYearPeriod(academicYearId: $a, startDate: $s, endDate: $e, curriculumCode: $c, force: $f) { id name }
     }`,
    {
      a: String(form.get('academicYearId') || ''),
      s: String(form.get('startDate') || ''), e: String(form.get('endDate') || ''),
      c: String(form.get('curriculumCode') || '') || null,
      f: form.get('force') === 'on',
    }, accessToken);
  if (res.errors?.length) return redirect(`/settings/academic?error=${encodeURIComponent(res.errors[0]?.message ?? res.errors[0]?.extensions?.code ?? 'FAILED')}`, 303);
  return redirect('/settings/academic?ok=1', 303);
};
