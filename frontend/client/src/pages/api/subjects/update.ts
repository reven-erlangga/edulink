import type { APIRoute } from 'astro';
import { gql, AT_COOKIE } from '@/lib/gql/server';

export const POST: APIRoute = async ({ request, cookies, redirect }) => {
  const form = await request.formData();
  const accessToken = cookies.get(AT_COOKIE)?.value;
  if (!accessToken) return redirect('/auth/login', 303);
  const subjectId = String(form.get('subjectId') || '');
  const name = String(form.get('name') || '').trim() || null;
  const isActive = form.get('isActive');
  const res = await gql(`mutation($id: ID!, $n: String, $a: Boolean) { updateSubject(subjectId: $id, name: $n, isActive: $a) }`,
    { id: subjectId, n: name, a: isActive === null ? null : isActive === 'on' || isActive === 'true' }, accessToken);
  if (res.errors?.length) return redirect(`/subjects?error=${encodeURIComponent(res.errors[0]?.extensions?.code ?? 'FAILED')}`, 303);
  return redirect('/subjects?ok=1', 303);
};
