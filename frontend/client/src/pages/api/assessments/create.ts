import type { APIRoute } from 'astro';
import { gql, AT_COOKIE } from '@/lib/gql/server';

export const POST: APIRoute = async ({ request, cookies, redirect }) => {
  const form = await request.formData();
  const classId = String(form.get('classId') || '').trim();
  const title = String(form.get('title') || '').trim();
  const subjectId = String(form.get('subjectId') || '').trim() || null;
  const category = String(form.get('category') || 'daily').trim();
  const maxScore = Number(form.get('maxScore') || 100);
  const accessToken = cookies.get(AT_COOKIE)?.value;

  if (!classId || !title) return redirect('/grades?error=MissingField', 303);

  const res = await gql(
    `mutation($c: ID!, $t: String!, $s: ID, $cat: String, $ms: Float) {
       createAssessment(classId: $c, title: $t, subjectId: $s, category: $cat, maxScore: $ms) { id }
     }`,
    { c: classId, t: title, s: subjectId, cat: category, ms: maxScore },
    accessToken ?? undefined,
  );

  if (res.errors?.length) {
    const code = res.errors[0]?.extensions?.code ?? 'ASSESSMENT_CREATE_FAILED';
    return redirect(`/grades?error=${encodeURIComponent(code)}`, 303);
  }
  const aid = (res.data as { createAssessment?: { id: string } })?.createAssessment?.id;
  return redirect(`/grades?assessmentId=${aid}`, 303);
};
