import type { APIRoute } from 'astro';
import { gql, AT_COOKIE } from '@/lib/gql/server';

export const POST: APIRoute = async ({ request, cookies, redirect }) => {
  const form = await request.formData();
  const accessToken = cookies.get(AT_COOKIE)?.value;
  if (!accessToken) return redirect('/auth/login', 303);
  const intent = String(form.get('intent') || 'save');
  let res;
  if (intent === 'test') {
    res = await gql(`mutation { testPaymentGatewayConnection { ok message } }`, undefined, accessToken);
    const r = (res.data as { testPaymentGatewayConnection?: { ok: boolean; message?: string | null } } | undefined)?.testPaymentGatewayConnection;
    if (r?.ok) return redirect('/settings/integrations?ok=test', 303);
    return redirect(`/settings/integrations?error=${encodeURIComponent(r?.message ?? res.errors?.[0]?.message ?? 'Koneksi gagal')}`, 303);
  }
  const environment = String(form.get('environment') || 'sandbox');
  const clientKey = String(form.get('clientKey') || '').trim();
  const serverKey = String(form.get('serverKey') || '').trim();
  const merchantId = String(form.get('merchantId') || '').trim();
  const isActive = form.get('isActive') === '1';
  res = await gql(
    `mutation($env: String!, $ck: String!, $sk: String, $mid: String, $active: Boolean!) {
      savePaymentGatewaySettings(environment: $env, clientKey: $ck, serverKey: $sk, merchantId: $mid, isActive: $active) { provider environment isActive verifiedAt hasServerKey }
    }`,
    { env: environment, ck: clientKey, sk: serverKey || null, mid: merchantId || null, active: isActive },
    accessToken,
  );
  if (res.errors?.length) {
    const msg = res.errors[0]?.message ?? 'Gagal menyimpan';
    return redirect(`/settings/integrations?error=${encodeURIComponent(msg)}`, 303);
  }
  return redirect('/settings/integrations?ok=1', 303);
};
