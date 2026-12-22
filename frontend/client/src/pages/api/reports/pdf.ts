import type { APIRoute } from 'astro';
import { gql, AT_COOKIE } from '@/lib/gql/server';

/** Generate (job render) PDF rapor lalu redirect ke URL berkasnya. */
export const POST: APIRoute = async ({ request, cookies, redirect }) => {
  const form = await request.formData();
  const reportCardId = String(form.get('reportCardId') || '');
  const accessToken = cookies.get(AT_COOKIE)?.value;
  if (!accessToken) return redirect('/auth/login', 303);
  if (!reportCardId) return redirect('/reports', 303);
  const res = await gql(
    `mutation($r: ID!) { generateReportCardPdf(reportCardId: $r) }`,
    { r: reportCardId },
    accessToken,
  );
  const url = res.data?.generateReportCardPdf as string | undefined;
  if (!url) return redirect(`/reports/${reportCardId}?error=PDF_FAILED`, 303);
  return redirect(url, 302);
};
