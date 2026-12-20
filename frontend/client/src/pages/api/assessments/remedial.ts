import type { APIRoute } from 'astro';
import { gql, AT_COOKIE } from '@/lib/gql/server';

export const POST: APIRoute = async ({ request, cookies, redirect }) => {
  const form = await request.formData();
  const assessmentId = String(form.get('assessmentId') || '').trim();
  const title = String(form.get('title') || '').trim() || null;
  const accessToken = cookies.get(AT_COOKIE)?.value;
  if (!assessmentId) return redirect('/grades?error=MissingAssessment', 303);
  const res = await gql(
    `mutation($a: ID!, $t: String) { createRemedial(assessmentId: $a, title: $t) { id } }`,
    { a: assessmentId, t: title },
    accessToken ?? undefined,
  );
  if (res.errors?.length) {
    return redirect(`/grades?assessmentId=${assessmentId}&error=${encodeURIComponent(res.errors[0]?.extensions?.code ?? 'REMEDIAL_FAILED')}`, 303);
  }
  const rid = (res.data as { createRemedial?: { id: string } })?.createRemedial?.id;
  return redirect(`/grades?assessmentId=${rid}`, 303);
};
