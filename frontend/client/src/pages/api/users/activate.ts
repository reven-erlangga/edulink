import type { APIRoute } from 'astro';
import { gql } from '@/lib/gql/server';
import { tenantSlugForHost } from '@/lib/tenant';

export const POST: APIRoute = async ({ request, redirect }) => {
  const form = await request.formData();
  const token = String(form.get('token') || '').trim();
  const password = String(form.get('password') || '').trim();
  const fullName = String(form.get('fullName') || '').trim();
  const email = String(form.get('email') || '').trim().toLowerCase();
  // Tenant selalu dari Host server — bukan cookie dan tidak ada fallback demo.
  const sd = tenantSlugForHost(new URL(request.url).hostname);

  if (!sd) {
    return redirect(`/auth/activate?token=${encodeURIComponent(token)}&error=TENANT_NOT_FOUND`, 303);
  }
  if (!token || !password) {
    return redirect('/auth/activate?error=All+fields+required', 303);
  }

  const res = await gql(
    `mutation($t:String!,$p:String!,$fn:String,$em:String,$sd:String) {
      activateInvitation(token:$t, password:$p, fullName:$fn, email:$em, subdomain:$sd) { ok userId }
    }`,
    { t: token, p: password, fn: fullName || null, em: email || null, sd },
  );

  if (res.errors?.length) {
    const code = res.errors[0]?.extensions?.code ?? 'ACTIVATE_FAILED';
    return redirect(`/auth/activate?token=${encodeURIComponent(token)}&error=${encodeURIComponent(code)}`, 303);
  }
  return redirect('/auth/login?activated=1', 303);
};
