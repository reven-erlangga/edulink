import type { APIRoute } from 'astro';
import { gql } from '@/lib/gql/server';
import { tenantSlugForHost } from '@/lib/tenant';

export const POST: APIRoute = async ({ request, redirect }) => {
  const form = await request.formData();
  // Tenant selalu dari Host server — nilai subdomain di form tidak pernah
  // dipercaya (form tidak lagi menampilkan field tersebut).
  const subdomain = tenantSlugForHost(new URL(request.url).hostname) ?? '';
  const nis = String(form.get('nis') || '').trim();
  const code = String(form.get('code') || '').trim();
  const password = String(form.get('password') || '');
  if (!subdomain) {
    return redirect('/auth/activate-student?error=TENANT_NOT_FOUND', 303);
  }
  if (!nis || !code || !password) {
    return redirect('/auth/activate-student?error=All+fields+required', 303);
  }
  const res = await gql(
    `mutation($nis:String!,$code:String!,$pw:String!,$sd:String) {
       activateStudentAccount(nis:$nis, code:$code, password:$pw, subdomain:$sd) { ok }
     }`,
    { nis, code, pw: password, sd: subdomain },
  );
  if (res.errors?.length) {
    const codeErr = res.errors[0]?.extensions?.code ?? 'FAILED';
    return redirect(`/auth/activate-student?error=${encodeURIComponent(codeErr)}`, 303);
  }
  return redirect('/auth/activate-student?ok=1', 303);
};
