import type { APIRoute } from 'astro';
import { gql, AT_COOKIE } from '@/lib/gql/server';

export const POST: APIRoute = async ({ request, cookies, redirect }) => {
  const form = await request.formData();
  const name = String(form.get('name') || '').trim();
  const academicYearId = String(form.get('academicYearId') || '').trim();
  const capacity = Number(form.get('capacity') || 32);
  const accessToken = cookies.get(AT_COOKIE)?.value;

  if (!name || !academicYearId) return redirect('/classes?error=MissingField', 303);

  const res = await gql(
    'mutation($n: String!, $ay: ID!, $cap: Int) { createClass(name: $n, academicYearId: $ay, capacity: $cap) { id } }',
    { n: name, ay: academicYearId, cap: capacity },
    accessToken ?? undefined,
  );

  if (res.errors?.length) {
    const code = res.errors[0]?.extensions?.code ?? 'CLASS_CREATE_FAILED';
    return redirect(`/classes?error=${encodeURIComponent(code)}`, 303);
  }
  return redirect('/classes?created=1', 303);
};
