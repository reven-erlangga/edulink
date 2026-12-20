import type { APIRoute } from 'astro';
import { gql, AT_COOKIE } from '@/lib/gql/server';

export const POST: APIRoute = async ({ request, cookies, redirect }) => {
  const form = await request.formData();
  const classId = String(form.get('classId') || '').trim();
  const subjectId = String(form.get('subjectId') || '').trim();
  const teacherId = String(form.get('teacherId') || '').trim();
  const dayOfWeek = Number(form.get('dayOfWeek'));
  const startTime = String(form.get('startTime') || '').trim();
  const endTime = String(form.get('endTime') || '').trim();
  const room = String(form.get('room') || '').trim();
  const accessToken = cookies.get(AT_COOKIE)?.value;

  if (!classId || !startTime || !endTime || Number.isNaN(dayOfWeek)) {
    return redirect('/schedule?error=MissingField', 303);
  }

  const res = await gql(
    'mutation($c: ID!, $d: Int!, $s: String!, $e: String!, $sub: ID, $t: ID, $r: String) { createTimetableSlot(classId: $c, dayOfWeek: $d, startTime: $s, endTime: $e, subjectId: $sub, teacherId: $t, room: $r) { id } }',
    { c: classId, d: dayOfWeek, s: startTime, e: endTime, sub: subjectId || null, t: teacherId || null, r: room || null },
    accessToken ?? undefined,
  );

  if (res.errors?.length) {
    const code = res.errors[0]?.extensions?.code ?? 'SLOT_CREATE_FAILED';
    return redirect(`/schedule?error=${encodeURIComponent(code)}`, 303);
  }
  return redirect('/schedule?created=1', 303);
};
