import type { APIRoute } from 'astro';
import { gql, AT_COOKIE } from '@/lib/gql/server';

export const POST: APIRoute = async ({ request, cookies, redirect }) => {
  const form = await request.formData();
  const raw = String(form.get('records') || '').trim();
  const accessToken = cookies.get(AT_COOKIE)?.value;
  let records: unknown = [];
  try {
    records = JSON.parse(raw);
    if (!Array.isArray(records)) throw new Error('not array');
  } catch {
    return redirect('/users/import?error=JSON_INVALID', 303);
  }
  const res = await gql(
    `mutation($records: [ImportUserInput!]!) { importUsers(records: $records) { created errors { row reason } } }`,
    { records },
    accessToken ?? undefined,
  );
  if (res.errors?.length) {
    return redirect(`/users/import?error=${encodeURIComponent(res.errors[0]?.extensions?.code ?? 'IMPORT_FAILED')}`, 303);
  }
  return redirect('/users?imported=1', 303);
};
