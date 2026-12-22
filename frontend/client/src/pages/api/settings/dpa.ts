import type { APIRoute } from 'astro';
import { gql, AT_COOKIE } from '@/lib/gql/server';

/** Penerimaan DPA elektronik oleh owner/admin yayasan (bukti tersimpan di backend). */
export const POST: APIRoute = async ({ request, cookies, redirect }) => {
  const form = await request.formData();
  const version = String(form.get('version') || '');
  const agreed = form.get('agree') === 'on';
  const accessToken = cookies.get(AT_COOKIE)?.value;
  if (!accessToken) return redirect('/auth/login', 303);
  if (!agreed || !version) return redirect('/settings/config?error=DPA_NOT_AGREED', 303);
  const res = await gql(`mutation($v: String!) { acceptDpa(version: $v) { accepted } }`, { v: version }, accessToken);
  if (res.errors?.length) {
    const c = res.errors[0]?.extensions?.code ?? 'FAILED';
    return redirect(`/settings/config?error=${encodeURIComponent(c)}`, 303);
  }
  return redirect('/settings/config?ok=1', 303);
};
