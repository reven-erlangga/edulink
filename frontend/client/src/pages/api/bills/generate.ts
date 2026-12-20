import type { APIRoute } from 'astro';
import { gql, AT_COOKIE } from '@/lib/gql/server';

export const POST: APIRoute = async ({ request, cookies, redirect }) => {
  const form = await request.formData();
  const accessToken = cookies.get(AT_COOKIE)?.value;
  if (!accessToken) return redirect('/auth/login', 303);
  const schoolId = String(form.get('schoolId') || '');
  const billTypeId = String(form.get('billTypeId') || '');
  const title = String(form.get('title') || '').trim();
  const dueDate = String(form.get('dueDate') || '');
  const periodMonth = String(form.get('periodMonth') || '').trim() || null;
  const idempotencyKey = String(form.get('idempotencyKey') || '').trim() || null;
  if (!schoolId || !billTypeId || !title || !dueDate) return redirect('/finance?error=MissingField', 303);
  const res = await gql(
    `mutation($s: ID!, $bt: ID!, $t: String!, $d: String!, $pm: String, $k: String) {
       generateBulkBills(schoolId: $s, billTypeId: $bt, title: $t, dueDate: $d, periodMonth: $pm, idempotencyKey: $k) {
         created skipped total duplicate } }`,
    { s: schoolId, bt: billTypeId, t: title, d: dueDate, pm: periodMonth, k: idempotencyKey },
    accessToken,
  );
  if (res.errors?.length) {
    return redirect(`/finance?error=${encodeURIComponent(res.errors[0]?.extensions?.code ?? 'GENERATE_FAILED')}`, 303);
  }
  const out = (res.data as { generateBulkBills?: { created: number; skipped: number; duplicate?: boolean } })?.generateBulkBills;
  const tag = out?.duplicate ? ' (duplicate — no new bills)' : '';
  return redirect(`/finance?generated=${out?.created ?? 0}+created,+${out?.skipped ?? 0}+skipped${tag}`, 303);
};
