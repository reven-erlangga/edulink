import type { APIRoute } from 'astro';
import { gql, AT_COOKIE } from '@/lib/gql/server';

export const POST: APIRoute = async ({ request, cookies, redirect }) => {
  const form = await request.formData();
  const assessmentId = String(form.get('assessmentId') || '').trim();
  const studentIds = form.getAll('studentId').map(String);
  const scores = form.getAll('score').map(String);
  const comments = form.getAll('comment').map(String);
  const accessToken = cookies.get(AT_COOKIE)?.value;

  if (!assessmentId) return redirect('/grades?error=MissingAssessment', 303);

  const entries = studentIds
    .map((sid, i) => {
      const raw = (scores[i] ?? '').trim();
      if (!sid || raw === '') return null;
      const score = Number(raw);
      if (Number.isNaN(score)) return null;
      return { studentId: sid, score, comment: comments[i]?.trim() || null };
    })
    .filter((e) => e !== null);
  if (entries.length === 0) return redirect(`/grades?assessmentId=${assessmentId}&error=NoScores`, 303);
  const res = await gql(
    `mutation($a: ID!, $e: [GradeEntryInput!]!) { recordGrades(assessmentId: $a, entries: $e) }`,
    { a: assessmentId, e: entries },
    accessToken ?? undefined,
  );
  if (res.errors?.length) {
    const code = res.errors[0]?.extensions?.code ?? 'SAVE_FAILED';
    return redirect(`/grades?assessmentId=${assessmentId}&error=${encodeURIComponent(code)}`, 303);
  }
  const n = (res.data as { recordGrades?: number })?.recordGrades ?? 0;
  return redirect(`/grades?assessmentId=${assessmentId}&saved=${n}`, 303);
};
