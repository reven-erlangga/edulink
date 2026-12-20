import type { APIRoute } from 'astro';
import { gql, AT_COOKIE } from '@/lib/gql/server';

export const POST: APIRoute = async ({ request, cookies, redirect }) => {
  const form = await request.formData();
  const accessToken = cookies.get(AT_COOKIE)?.value;
  if (!accessToken) return redirect('/auth/login', 303);
  const submissionId = String(form.get('submissionId') || '');
  const assignmentId = String(form.get('assignmentId') || '');
  const score = Number(form.get('score') || NaN);
  const feedback = String(form.get('feedback') || '').trim() || null;
  if (!submissionId || Number.isNaN(score)) {
    return redirect(`/assignments/${assignmentId}?error=InvalidScore`, 303);
  }
  const res = await gql(
    `mutation($s: ID!, $sc: Float!, $f: String) { gradeSubmission(submissionId: $s, score: $sc, feedback: $f) { id score } }`,
    { s: submissionId, sc: score, f: feedback },
    accessToken,
  );
  if (res.errors?.length) {
    return redirect(`/assignments/${assignmentId}?error=${encodeURIComponent(res.errors[0]?.extensions?.code ?? 'GRADE_FAILED')}`, 303);
  }
  return redirect(`/assignments/${assignmentId}?ok=Graded`, 303);
};
