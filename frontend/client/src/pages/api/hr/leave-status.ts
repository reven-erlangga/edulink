/**
 * API · Persetujuan izin guru (admin/principal) — proxy GraphQL.
 * Form POST dari halaman HR: id + status (approved|rejected) → redirect balik.
 */
import type { APIRoute } from 'astro';
import { gql, AT_COOKIE } from '@/lib/gql/server';

export const POST: APIRoute = async ({ request, cookies, redirect }) => {
  const accessToken = cookies.get(AT_COOKIE)?.value;
  if (!accessToken) return redirect('/auth/login', 303);
  const form = await request.formData();
  const id = String(form.get('id') || '');
  const status = String(form.get('status') || '');
  if (!id || !['approved', 'rejected'].includes(status)) {
    return redirect('/hr/attendance?error=invalid', 303);
  }
  const res = await gql(
    'mutation($id: ID!, $st: String!) { updateTeacherLeaveStatus(id: $id, status: $st) }',
    { id, st: status },
    accessToken,
  );
  if (res.errors?.length) {
    return redirect(`/hr/attendance?error=${encodeURIComponent(res.errors?.[0]?.message ?? 'gagal')}`, 303);
  }
  return redirect('/hr/attendance?saved=1', 303);
};
