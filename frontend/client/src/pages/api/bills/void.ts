import type { APIRoute } from 'astro';
import { gql, AT_COOKIE } from '@/lib/gql/server';

export const POST: APIRoute = async ({ request, cookies, redirect }) => {
  const form = await request.formData();
  const accessToken = cookies.get(AT_COOKIE)?.value;
  if (!accessToken) return redirect('/auth/login', 303);
  const billId = String(form.get('billId') || '');
  const reason = String(form.get('reason') || '').trim();
  if (!billId || !reason) return redirect(`/finance/bills/${billId}?error=ReasonRequired`, 303);
  const res = await gql(`mutation($id: ID!, $r: String!) { voidBill(studentBillId: $id, reason: $r) }`,
    { id: billId, r: reason }, accessToken);
  if (res.errors?.length) {
    return redirect(`/finance/bills/${billId}?error=${encodeURIComponent(res.errors[0]?.extensions?.code ?? 'VOID_FAILED')}`, 303);
  }
  return redirect('/finance?generated=Bill+voided', 303);
};
