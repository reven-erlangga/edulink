import type { APIRoute } from 'astro';
import { gql, AT_COOKIE } from '@/lib/gql/server';

export const POST: APIRoute = async ({ request, cookies, redirect }) => {
  const form = await request.formData();
  const accessToken = cookies.get(AT_COOKIE)?.value;
  if (!accessToken) return redirect('/auth/login', 303);
  const fullName = String(form.get('fullName') || '').trim();
  const phone = String(form.get('phone') || '').trim() || null;
  const relationship = String(form.get('relationship') || '').trim() || null;
  const occupation = String(form.get('occupation') || '').trim() || null;
  const studentId = String(form.get('studentId') || '').trim() || null;
  if (!fullName) return redirect('/parents/new?error=NameRequired', 303);
  const res = await gql<{ createGuardian?: string }>(
    `mutation($args: CreateGuardianArgs!) { createGuardian(args: $args) }`,
    { args: { fullName, phone, relationship, occupation } },
    accessToken,
  );
  if (res.errors?.length) {
    return redirect(`/parents/new?error=${encodeURIComponent(res.errors[0]?.extensions?.code ?? 'CREATE_FAILED')}`, 303);
  }
  const gid = res.data?.createGuardian;
  if (gid && studentId) {
    await gql(`mutation($s: ID!, $g: ID!) { linkGuardian(studentId: $s, guardianId: $g, isPrimary: true) }`,
      { s: studentId, g: gid }, accessToken);
  }
  return redirect('/parents', 303);
};
