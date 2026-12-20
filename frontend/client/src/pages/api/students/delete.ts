import type { APIRoute } from 'astro';
import { gql, AT_COOKIE } from '@/lib/gql/server';

export const POST: APIRoute = async ({ request, cookies, redirect }) => {
  const form = await request.formData();
  const accessToken = cookies.get(AT_COOKIE)?.value;
  if (!accessToken) return redirect('/auth/login', 303);
  const id = String(form.get('studentId') || '');
  const force = String(form.get('force') || '') === 'true';
  const res = await gql(`mutation($id: ID!, $f: Boolean) { deleteStudent(studentId: $id, force: $f) }`,
    { id, f: force }, accessToken);
  if (res.errors?.length) {
    const c = res.errors[0]?.extensions?.code;
    // US-10 AC7: tagihan unpaid → kembali dengan flag konfirmasi
    if (c === 'PRECONDITION_FAILED') {
      return redirect(`/students/${id}?needConfirm=1`, 303);
    }
    return redirect(`/students/${id}?error=${encodeURIComponent(c ?? 'FAILED')}`, 303);
  }
  return redirect('/students?deleted=1', 303);
};
