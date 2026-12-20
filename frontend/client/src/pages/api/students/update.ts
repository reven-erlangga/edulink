import type { APIRoute } from 'astro';
import { gql, AT_COOKIE } from '@/lib/gql/server';

export const POST: APIRoute = async ({ request, cookies, redirect }) => {
  const form = await request.formData();
  const accessToken = cookies.get(AT_COOKIE)?.value;
  if (!accessToken) return redirect('/auth/login', 303);
  const id = String(form.get('studentId') || '');
  const fullName = String(form.get('fullName') || '').trim() || null;
  const gender = String(form.get('gender') || '').trim() || null;
  const birthDate = String(form.get('birthDate') || '').trim() || null;
  const nisn = String(form.get('nisn') || '').trim() || null;
  const preferredName = String(form.get('preferredName') ?? '').trim() || '';
  const res = await gql(`mutation($id: ID!, $fn: String, $g: String, $bd: String, $nisn: String, $pn: String) { updateStudent(studentId: $id, fullName: $fn, gender: $g, birthDate: $bd, nisn: $nisn, preferredName: $pn) }`,
    { id, fn: fullName, g: gender, bd: birthDate, nisn, pn: preferredName }, accessToken);
  if (res.errors?.length) {
    return redirect(`/students/${id}?error=${encodeURIComponent(res.errors[0]?.extensions?.code ?? 'FAILED')}`, 303);
  }
  return redirect(`/students/${id}?ok=1`, 303);
};
