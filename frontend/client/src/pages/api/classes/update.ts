import type { APIRoute } from 'astro';
import { gql, AT_COOKIE } from '@/lib/gql/server';

export const POST: APIRoute = async ({ request, cookies, redirect }) => {
  const form = await request.formData();
  const accessToken = cookies.get(AT_COOKIE)?.value;
  if (!accessToken) return redirect('/auth/login', 303);
  const classId = String(form.get('classId') || '');
  const name = String(form.get('name') || '').trim() || null;
  const capacity = form.get('capacity') ? Number(form.get('capacity')) : null;
  const homeroom = String(form.get('homeroomTeacherId') || '').trim() || null;
  const res = await gql(
    `mutation($id: ID!, $n: String, $c: Int, $h: ID) { updateClass(classId: $id, name: $n, capacity: $c, homeroomTeacherId: $h) }`,
    { id: classId, n: name, c: capacity, h: homeroom }, accessToken,
  );
  if (res.errors?.length) return redirect(`/classes/${classId}?error=${encodeURIComponent(res.errors[0]?.extensions?.code ?? 'FAILED')}`, 303);
  return redirect(`/classes/${classId}?ok=1`, 303);
};
