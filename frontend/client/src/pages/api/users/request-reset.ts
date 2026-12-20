import type { APIRoute } from 'astro';
import { gql, AT_COOKIE } from '@/lib/gql/server';

export const POST: APIRoute = async ({ request, cookies, redirect }) => {
  const form = await request.formData();
  const userId = String(form.get('userId') || '');
  const accessToken = cookies.get(AT_COOKIE)?.value;
  if (!accessToken || !userId) return redirect('/users?error=Invalid', 303);
  const res = await gql(`mutation($id:ID!) { requestPasswordReset(userId:$id) }`, { id: userId }, accessToken);
  if (res.errors?.length) {
    return redirect(`/users?error=${encodeURIComponent(res.errors[0]?.extensions?.code ?? 'FAILED')}`, 303);
  }
  const token = (res.data as { requestPasswordReset?: string })?.requestPasswordReset ?? '';
  // Token single-use 24 jam — salinkan ke admin untuk diteruskan via kanal sekolah (WA/SMS/cetak).
  return redirect(`/users?resetToken=${encodeURIComponent(token)}`, 303);
};
