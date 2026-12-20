import type { APIRoute } from 'astro';
import { gql, AT_COOKIE } from '@/lib/gql/server';

export const POST: APIRoute = async ({ request, cookies, redirect }) => {
  const form = await request.formData();
  const accessToken = cookies.get(AT_COOKIE)?.value;
  if (!accessToken) return redirect('/auth/login', 303);
  const billId = String(form.get('billId') || '');
  const amount = Number(form.get('amount') || 0);
  const method = String(form.get('method') || 'transfer');
  const referenceNo = String(form.get('referenceNo') || '').trim() || null;
  if (!billId || !(amount > 0)) return redirect(`/finance/bills/${billId}?error=InvalidAmount`, 303);
  const res = await gql(
    `mutation($b: ID!, $a: Int!, $m: String, $r: String) { recordPayment(studentBillId: $b, amount: $a, method: $m, referenceNo: $r) { id status } }`,
    { b: billId, a: Math.round(amount), m: method, r: referenceNo },
    accessToken,
  );
  if (res.errors?.length) {
    return redirect(`/finance/bills/${billId}?error=${encodeURIComponent(res.errors[0]?.extensions?.code ?? 'RECORD_FAILED')}`, 303);
  }
  return redirect(`/finance/bills/${billId}?ok=Payment+recorded+(pending+verification)`, 303);
};
