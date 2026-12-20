import type { APIRoute } from 'astro';
import { gql } from '@/lib/gql/server';

export const POST: APIRoute = async ({ request, redirect }) => {
  const form = await request.formData();
  const subdomain = String(form.get('subdomain') || '').trim().toLowerCase();
  const token = String(form.get('token') || '').trim();
  const password = String(form.get('password') || '');
  if (!subdomain || !token || !password) {
    return redirect('/auth/forgot-password?error=All+fields+required', 303);
  }
  const res = await gql(
    `mutation($t:String!,$p:String!,$sd:String) { resetPassword(token:$t, newPassword:$p, subdomain:$sd) }`,
    { t: token, p: password, sd: subdomain },
  );
  if (res.errors?.length) {
    const c = res.errors[0]?.extensions?.code ?? 'FAILED';
    return redirect(`/auth/forgot-password?error=${encodeURIComponent(c)}`, 303);
  }
  return redirect('/auth/forgot-password?ok=1', 303);
};
