import type { APIRoute } from 'astro';
import { BACKEND_ORIGIN } from '@/lib/gql/server';

/** Aktivasi admin sekolah dari undangan portal → platform GraphQL (token sekali pakai). */
export const POST: APIRoute = async ({ request, redirect }) => {
  const form = await request.formData();
  const token = String(form.get('token') || '');
  const schoolName = String(form.get('schoolName') || '');
  const password = String(form.get('password') || '');
  const confirm = String(form.get('confirm') || '');
  const logoDataUrl = String(form.get('logoDataUrl') || '') || null;
  if (!token) return redirect('/auth/activate-school?error=TOKEN_MISSING');
  if (form.get('agreeDpa') !== 'on') return redirect(`/auth/activate-school?token=${encodeURIComponent(token)}&error=DPA_NOT_AGREED`);
  if (password !== confirm) return redirect(`/auth/activate-school?token=${encodeURIComponent(token)}&error=PASSWORD_MISMATCH`);

  const res = await fetch(`${BACKEND_ORIGIN}/admin/graphql`, {
    method: 'POST',
    headers: { 'content-type': 'application/json' },
    body: JSON.stringify({
      query: `mutation($t: String!, $p: String!, $n: String, $l: String, $d: Boolean) {
        activateSchoolInvitation(token: $t, newPassword: $p, schoolName: $n, logoDataUrl: $l, acceptDpa: $d) { subdomain }
      }`,
      variables: { t: token, p: password, n: schoolName || null, l: logoDataUrl, d: true },
    }),
  });
  const data = (await res.json().catch(() => null)) as {
    errors?: Array<{ extensions?: { code?: string } }>;
  } | null;
  if (!res.ok || data?.errors?.length) {
    const code = data?.errors?.[0]?.extensions?.code ?? 'ACTIVATION_FAILED';
    return redirect(`/auth/activate-school?token=${encodeURIComponent(token)}&error=${encodeURIComponent(code)}`);
  }
  return redirect('/auth/login?activated=1', 303);
};
