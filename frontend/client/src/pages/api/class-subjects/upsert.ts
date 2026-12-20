import type { APIRoute } from 'astro';
import { gql, AT_COOKIE } from '@/lib/gql/server';

export const POST: APIRoute = async ({ request, cookies, redirect }) => {
  const form = await request.formData();
  const accessToken = cookies.get(AT_COOKIE)?.value;
  if (!accessToken) return redirect('/auth/login', 303);
  const classId = String(form.get('classId') || '');
  const subjectId = String(form.get('subjectId') || '');
  const teacherId = String(form.get('teacherId') || '').trim() || null;
  const weeklyHours = form.get('weeklyHours') ? Number(form.get('weeklyHours')) : null;
  const pgRaw = String(form.get('passingGrade') || '').trim();
  const passingGrade = pgRaw === '' ? null : Number(pgRaw);
  // upsert: coba create dulu (konflik = update)
  let res = await gql(
    `mutation($c: ID!, $s: ID!, $t: ID, $w: Int, $p: Float) { createClassSubject(classId: $c, subjectId: $s, teacherId: $t, weeklyHours: $w, passingGrade: $p) }`,
    { c: classId, s: subjectId, t: teacherId, w: weeklyHours ?? 2, p: passingGrade }, accessToken,
  );
  if (res.errors?.length && res.errors[0]?.extensions?.code !== 'CONFLICT') {
    // createClassSubject memakai upsert ON CONFLICT DO UPDATE — error lain:
    // fallback ke updateClassSubject
    res = await gql(
      `mutation($c: ID!, $s: ID!, $t: ID, $w: Int, $p: Float) { updateClassSubject(classId: $c, subjectId: $s, teacherId: $t, weeklyHours: $w, passingGrade: $p) }`,
      { c: classId, s: subjectId, t: teacherId, w: weeklyHours, p: passingGrade }, accessToken,
    );
  }
  if (res.errors?.length) return redirect(`/classes/${classId}?error=${encodeURIComponent(res.errors[0]?.extensions?.code ?? 'FAILED')}`, 303);
  return redirect(`/classes/${classId}?ok=1`, 303);
};
