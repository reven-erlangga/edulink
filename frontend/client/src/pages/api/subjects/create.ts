import type { APIRoute } from 'astro';
import { gql, AT_COOKIE } from '@/lib/gql/server';

export const POST: APIRoute = async ({ request, cookies, redirect }) => {
  const form = await request.formData();
  const code = String(form.get('code') || '').trim();
  const name = String(form.get('name') || '').trim();
  const accessToken = cookies.get(AT_COOKIE)?.value;

  if (!code || !name) return redirect('/subjects?error=MissingField', 303);

  const res = await gql(
    'mutation($c: String!, $n: String!) { createSubject(code: $c, name: $n) { id } }',
    { c: code, n: name },
    accessToken ?? undefined,
  );

  if (res.errors?.length) {
    const codeErr = res.errors[0]?.extensions?.code ?? 'SUBJECT_CREATE_FAILED';
    return redirect(`/subjects?error=${encodeURIComponent(codeErr)}`, 303);
  }
  return redirect('/subjects?created=1', 303);
};
