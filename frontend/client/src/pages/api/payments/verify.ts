import type { APIRoute } from 'astro';
import { gql, AT_COOKIE } from '@/lib/gql/server';

export const POST: APIRoute = async ({ request, cookies, redirect }) => {
  const form = await request.formData();
  const accessToken = cookies.get(AT_COOKIE)?.value;
  if (!accessToken) return redirect('/auth/login', 303);
  const paymentId = String(form.get('paymentId') || '');
  const billId = String(form.get('billId') || '');
  const approve = String(form.get('approve') || 'false') === 'true';
  const reason = String(form.get('reason') || '').trim() || null;
  const res = await gql(
    `mutation($p: ID!, $a: Boolean!, $r: String) { verifyPayment(paymentId: $p, approve: $a, reason: $r) { id status } }`,
    { p: paymentId, a: approve, r: reason },
    accessToken,
  );
  if (res.errors?.length) {
    return redirect(`/finance/bills/${billId}?error=${encodeURIComponent(res.errors[0]?.extensions?.code ?? 'VERIFY_FAILED')}`, 303);
  }
  const st = (res.data as { verifyPayment?: { status: string } })?.verifyPayment?.status ?? 'done';
  return redirect(`/finance/bills/${billId}?ok=Payment+${st}`, 303);
};
