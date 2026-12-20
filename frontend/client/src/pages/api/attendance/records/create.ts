import type { APIRoute } from 'astro';
import { gql, AT_COOKIE } from '@/lib/gql/server';

export const POST: APIRoute = async ({ request, cookies, redirect }) => {
  const form = await request.formData();
  const sessionId = String(form.get('sessionId') || '').trim();
  const studentIds = form.getAll('studentId').map(String);
  const statuses = form.getAll('status').map(String);
  const notes = form.getAll('note').map(String);
  const accessToken = cookies.get(AT_COOKIE)?.value;

  if (!sessionId) return redirect('/attendance?error=MissingSession', 303);

  const items = studentIds
    .map((sid, i) => ({ studentId: sid, status: statuses[i] ?? 'hadir', note: notes[i] || null }))
    .filter((it) => it.studentId);
  const res = await gql(
    `mutation($s: ID!, $items: [AttendanceItemInput!]!) { submitAttendance(sessionId: $s, items: $items) }`,
    { s: sessionId, items },
    accessToken ?? undefined,
  );
  if (res.errors?.length) {
    const code = res.errors[0]?.extensions?.code ?? 'SUBMIT_FAILED';
    return redirect(`/attendance?sessionId=${sessionId}&error=${encodeURIComponent(code)}`, 303);
  }
  return redirect(`/attendance?sessionId=${sessionId}&saved=1`, 303);
};
