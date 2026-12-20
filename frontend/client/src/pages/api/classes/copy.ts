import type { APIRoute } from 'astro';
import { gql, AT_COOKIE } from '@/lib/gql/server';

export const POST: APIRoute = async ({ request, cookies, redirect }) => {
  const form = await request.formData();
  const accessToken = cookies.get(AT_COOKIE)?.value;
  if (!accessToken) return redirect('/auth/login', 303);
  const schoolId = String(form.get('schoolId') || '');
  const fromId = String(form.get('fromAcademicYearId') || '');
  const toId = String(form.get('toAcademicYearId') || '');
  const res = await gql(
    `mutation($s: ID!, $f: ID!, $t: ID!) { copyClassStructure(schoolId: $s, fromAcademicYearId: $f, toAcademicYearId: $t) }`,
    { s: schoolId, f: fromId, t: toId }, accessToken,
  );
  if (res.errors?.length) return redirect(`/classes?error=${encodeURIComponent(res.errors[0]?.extensions?.code ?? 'FAILED')}`, 303);
  const n = (res.data as { copyClassStructure?: number })?.copyClassStructure ?? 0;
  return redirect(`/classes?copied=${n}`, 303);
};
