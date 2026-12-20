import type { APIRoute } from 'astro';
import { gql, AT_COOKIE } from '@/lib/gql/server';

export const POST: APIRoute = async ({ request, cookies, redirect }) => {
  const form = await request.formData();
  const name = String(form.get('name') || '').trim();
  const isActive = form.get('isActive') === 'on';
  const accessToken = cookies.get(AT_COOKIE)?.value;

  if (!name) return redirect('/classes?error=MissingField', 303);

  const res = await gql(
    'mutation($n: String!, $a: Boolean) { createAcademicYear(name: $n, isActive: $a) { id } }',
    { n: name, a: isActive },
    accessToken ?? undefined,
  );

  if (res.errors?.length) {
    const code = res.errors[0]?.extensions?.code ?? 'AY_CREATE_FAILED';
    return redirect(`/classes?error=${encodeURIComponent(code)}`, 303);
  }
  return redirect('/classes?created=1', 303);
};
