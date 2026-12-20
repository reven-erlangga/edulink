import type { APIRoute } from 'astro';
import { gql, AT_COOKIE } from '@/lib/gql/server';

export const POST: APIRoute = async ({ request, cookies, redirect }) => {
  const form = await request.formData();
  const accessToken = cookies.get(AT_COOKIE)?.value;
  if (!accessToken) return redirect('/auth/login', 303);
  const id = String(form.get('reportCardId') || '');
  const res = await gql(`mutation($id: ID!) { publishReportCard(reportCardId: $id) { id status } }`,
    { id }, accessToken);
  if (res.errors?.length) {
    return redirect(`/reports/${id}?error=${encodeURIComponent(res.errors[0]?.extensions?.code ?? 'PUBLISH_FAILED')}`, 303);
  }
  return redirect(`/reports/${id}?published=1`, 303);
};
