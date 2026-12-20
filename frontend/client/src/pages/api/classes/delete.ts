import type { APIRoute } from 'astro';
import { gql, AT_COOKIE } from '@/lib/gql/server';

export const POST: APIRoute = async ({ request, cookies, redirect }) => {
  const form = await request.formData();
  const accessToken = cookies.get(AT_COOKIE)?.value;
  if (!accessToken) return redirect('/auth/login', 303);
  const classId = String(form.get('classId') || '');
  const res = await gql(`mutation($id: ID!) { deleteClass(classId: $id) }`, { id: classId }, accessToken);
  if (res.errors?.length) return redirect(`/classes?error=${encodeURIComponent(res.errors[0]?.extensions?.code ?? 'FAILED')}`, 303);
  return redirect('/classes?deleted=1', 303);
};
