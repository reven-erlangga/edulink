import type { APIRoute } from 'astro';
import { gql, AT_COOKIE } from '@/lib/gql/server';

export const POST: APIRoute = async ({ request, cookies, redirect }) => {
  const form = await request.formData();
  const accessToken = cookies.get(AT_COOKIE)?.value;
  if (!accessToken) return redirect('/auth/login', 303);
  const assignmentId = String(form.get('assignmentId') || '');
  const content = String(form.get('content') || '').trim() || null;
  const attachmentUrl = String(form.get('attachmentUrl') || '').trim() || null;
  if (!assignmentId || (!content && !attachmentUrl)) {
    return redirect(`/assignments/${assignmentId}?error=ContentRequired`, 303);
  }
  const res = await gql(
    `mutation($a: ID!, $c: String, $u: String) { submitAssignment(assignmentId: $a, content: $c, attachmentUrl: $u) { id late } }`,
    { a: assignmentId, c: content, u: attachmentUrl },
    accessToken,
  );
  if (res.errors?.length) {
    return redirect(`/assignments/${assignmentId}?error=${encodeURIComponent(res.errors[0]?.extensions?.code ?? 'SUBMIT_FAILED')}`, 303);
  }
  return redirect(`/assignments/${assignmentId}?ok=Submitted`, 303);
};
