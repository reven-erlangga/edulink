import type { APIRoute } from 'astro';
import { gql, AT_COOKIE } from '@/lib/gql/server';

export const POST: APIRoute = async ({ request, cookies, redirect }) => {
  const form = await request.formData();
  const accessToken = cookies.get(AT_COOKIE)?.value;
  if (!accessToken) return redirect('/auth/login', 303);
  const schoolId = String(form.get('schoolId') || '');
  const studentId = String(form.get('studentId') || '');
  const academicYearId = String(form.get('academicYearId') || '');
  if (!schoolId || !studentId || !academicYearId) return redirect('/reports?error=MissingField', 303);
  const res = await gql(
    `mutation($sc: ID!, $st: ID!, $ay: ID!) { generateReportCard(schoolId: $sc, studentId: $st, academicYearId: $ay) { id status } }`,
    { sc: schoolId, st: studentId, ay: academicYearId },
    accessToken,
  );
  if (res.errors?.length) {
    return redirect(`/reports?error=${encodeURIComponent(res.errors[0]?.extensions?.code ?? 'GENERATE_FAILED')}`, 303);
  }
  const rc = (res.data as { generateReportCard?: { id: string; status: string } })?.generateReportCard;
  return redirect(rc ? `/reports/${rc.id}` : '/reports', 303);
};
