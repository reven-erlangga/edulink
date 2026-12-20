import type { APIRoute } from 'astro';
import { gql, SD_COOKIE } from '@/lib/gql/server';

export const POST: APIRoute = async ({ request, cookies, redirect }) => {
  const form = await request.formData();
  const token = String(form.get('token') || '').trim();
  const password = String(form.get('password') || '').trim();
  const fullName = String(form.get('fullName') || '').trim();
  const email = String(form.get('email') || '').trim().toLowerCase();
  const sd = cookies.get(SD_COOKIE)?.value ?? 'demo';

  if (!token || !password) {
    return redirect('/auth/activate?error=All+fields+required', 303);
  }

  const res = await gql(
    `mutation($t:String!,$p:String!,$fn:String,$em:String) {
      activateInvitation(token:$t, password:$p, fullName:$fn, email:$em, subdomain:"${sd}") { ok userId }
    }`,
    { t: token, p: password, fn: fullName || null, em: email || null },
  );

  if (res.errors?.length) {
    const code = res.errors[0]?.extensions?.code ?? 'ACTIVATE_FAILED';
    return redirect(`/auth/activate?token=${encodeURIComponent(token)}&error=${encodeURIComponent(code)}`, 303);
  }
  return redirect('/auth/login?activated=1', 303);
};
