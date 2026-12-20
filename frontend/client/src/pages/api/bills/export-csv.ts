import type { APIRoute } from 'astro';
import { gql, AT_COOKIE } from '@/lib/gql/server';

export const GET: APIRoute = async ({ cookies, url }) => {
  const accessToken = cookies.get(AT_COOKIE)?.value;
  const status = url.searchParams.get('status') || null;
  const res = await gql<{ studentBills?: Array<{ title: string; amount: number; discountAmount: number; creditApplied: number; paidAmount: number; dueDate: string; status: string; periodMonth: string | null }> }>(
    `query($st: String) { studentBills(status: $st) { title amount discountAmount creditApplied paidAmount dueDate status periodMonth } }`,
    { st: status }, accessToken ?? undefined,
  );
  const bills = res.data?.studentBills ?? [];
  const head = 'Title;Net Due;Paid;Due Date;Period;Status\n';
  const body = bills.map((b) =>
    [`"${b.title}"`, b.amount - b.discountAmount - b.creditApplied, b.paidAmount,
     b.dueDate?.slice(0, 10) ?? '', b.periodMonth ?? '', b.status].join(';')).join('\n');
  return new Response(head + body, {
    headers: { 'content-type': 'text/csv; charset=utf-8', 'content-disposition': 'attachment; filename="bills.csv"' },
  });
};
