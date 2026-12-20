import type { APIRoute } from 'astro';
import { gql, AT_COOKIE } from '@/lib/gql/server';

export const POST: APIRoute = async ({ request, cookies, redirect }) => {
  const form = await request.formData();
  const fullName = String(form.get('fullName') || '').trim();
  const email = String(form.get('email') || '').trim().toLowerCase();
  const phone = String(form.get('phone') || '').trim();
  const role = String(form.get('role') || 'teacher').trim();
  const schoolId = String(form.get('schoolId') || '').trim();

  if (!fullName || !email || !schoolId) {
    return redirect('/users/invite?error=All+fields+required', 303);
  }

  const accessToken = cookies.get(AT_COOKIE)?.value;
  const res = await gql(
    `mutation($fn:String!,$em:String!,$ph:String,$r:String!,$sid:ID) {
      inviteUser(fullName:$fn, email:$em, phone:$ph, role:$r, schoolId:$sid) { id status }
    }`,
    { fn: fullName, em: email, ph: phone || null, r: role, sid: schoolId },
    accessToken ?? undefined,
  );

  if (res.errors?.length) {
    const code = res.errors[0]?.extensions?.code ?? 'INVITE_FAILED';
    return redirect(`/users/invite?error=${encodeURIComponent(code)}`, 303);
  }
  return redirect('/users?invited=1', 303);
};
