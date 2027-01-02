import type { APIRoute } from 'astro';
import { gql } from '@/lib/gql/server';
import { tenantSlugForHost } from '@/lib/tenant';

export const POST: APIRoute = async ({ request, redirect }) => {
  const form = await request.formData();
  // Tenant selalu dari Host server — nilai subdomain di form tidak pernah
  // dipercaya (form tidak lagi menampilkan field tersebut).
  const subdomain = tenantSlugForHost(new URL(request.url).hostname) ?? '';
  const code = String(form.get('code') || '').trim();
  const email = String(form.get('email') || '').trim().toLowerCase();
  const password = String(form.get('password') || '');
  const fullName = String(form.get('fullName') || '').trim();
  const consent = String(form.get('consent') || '');
  if (!subdomain) {
    return redirect('/auth/activate-guardian?error=TENANT_NOT_FOUND', 303);
  }
  if (!code || !email || !password || !consent) {
    return redirect('/auth/activate-guardian?error=All+fields+and+consent+required', 303);
  }
  const res = await gql(
    `mutation($c:String!,$e:String!,$p:String!,$sd:String,$fn:String,$ct:String,$pv:String) {
       activateCode(code:$c, email:$e, password:$p, subdomain:$sd, fullName:$fn, consentType:$ct, policyVersion:$pv) { ok }
     }`,
    { c: code, e: email, p: password, sd: subdomain, fn: fullName || null, ct: 'parental_consent', pv: 'v1' },
  );
  if (res.errors?.length) {
    const codeErr = res.errors[0]?.message ?? res.errors[0]?.extensions?.code ?? 'FAILED';
    return redirect(`/auth/activate-guardian?error=${encodeURIComponent(codeErr)}`, 303);
  }
  return redirect('/auth/activate-guardian?ok=1', 303);
};
