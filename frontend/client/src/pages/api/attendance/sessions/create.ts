import type { APIRoute } from 'astro';
import { gql, AT_COOKIE } from '@/lib/gql/server';

export const POST: APIRoute = async ({ request, cookies, redirect }) => {
  const form = await request.formData();
  const classId = String(form.get('classId') || '').trim();
  const sessionDate = String(form.get('sessionDate') || '').trim();
  const subjectId = String(form.get('subjectId') || '').trim() || null;
  const accessToken = cookies.get(AT_COOKIE)?.value;

  if (!classId || !sessionDate) return redirect('/attendance?error=MissingField', 303);

  const res = await gql(
    'mutation($c: ID!, $d: String!, $s: ID) { createAttendanceSession(classId: $c, sessionDate: $d, subjectId: $s) { id } }',
    { c: classId, d: sessionDate, s: subjectId },
    accessToken ?? undefined,
  );

  if (res.errors?.length) {
    const code = res.errors[0]?.extensions?.code ?? 'SESSION_CREATE_FAILED';
    return redirect(`/attendance?error=${encodeURIComponent(code)}`, 303);
  }
  const sid = res.data?.createAttendanceSession?.id;
  return redirect(`/attendance?sessionId=${sid}`, 303);
};
