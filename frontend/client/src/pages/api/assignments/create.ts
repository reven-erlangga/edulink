import type { APIRoute } from 'astro';
import { gql, AT_COOKIE } from '@/lib/gql/server';

export const POST: APIRoute = async ({ request, cookies, redirect }) => {
  const form = await request.formData();
  const accessToken = cookies.get(AT_COOKIE)?.value;
  if (!accessToken) return redirect('/auth/login', 303);
  const schoolId = String(form.get('schoolId') || '').trim() || null;
  const classId = String(form.get('classId') || '');
  const subjectId = String(form.get('subjectId') || '').trim() || null;
  const title = String(form.get('title') || '').trim();
  const description = String(form.get('description') || '').trim() || null;
  const dueAt = String(form.get('dueAt') || '').trim() || null;
  const maxScore = Number(form.get('maxScore') || 100);
  if (!classId || !title) return redirect('/assignments?error=MissingField', 303);
  const res = await gql(
    `mutation($sc: ID!, $c: ID!, $t: String!, $d: String, $s: ID, $due: String, $ms: Float) {
       createAssignment(schoolId: $sc, classId: $c, title: $t, description: $d, subjectId: $s, dueAt: $due, maxScore: $ms) { id } }`,
    { sc: schoolId, c: classId, t: title, d: description, s: subjectId, due: dueAt, ms: maxScore },
    accessToken,
  );
  if (res.errors?.length) {
    return redirect(`/assignments?error=${encodeURIComponent(res.errors[0]?.extensions?.code ?? 'CREATE_FAILED')}`, 303);
  }
  return redirect('/assignments', 303);
};
