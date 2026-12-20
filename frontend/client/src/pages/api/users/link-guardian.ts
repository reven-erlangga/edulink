import type { APIRoute } from 'astro';
import { gql, AT_COOKIE } from '@/lib/gql/server';

export const POST: APIRoute = async ({ request, cookies, redirect }) => {
  const form = await request.formData();
  const studentId = String(form.get('studentId') || '').trim();
  const guardianId = String(form.get('guardianId') || '').trim();
  const isPrimary = String(form.get('isPrimary') || 'false') === 'true';
  const accessToken = cookies.get(AT_COOKIE)?.value;

  if (!studentId || !guardianId) {
    return redirect(`/users/${guardianId}?error=MissingId`, 303);
  }

  const res = await gql(
    'mutation($s: ID!, $g: ID!, $p: Boolean) { linkGuardian(studentId: $s, guardianId: $g, isPrimary: $p) }',
    { s: studentId, g: guardianId, p: isPrimary },
    accessToken ?? undefined,
  );

  if (res.errors?.length) {
    const code = res.errors[0]?.extensions?.code ?? 'LINK_FAILED';
    return redirect(`/users/${guardianId}?error=${encodeURIComponent(code)}`, 303);
  }
  return redirect(`/users/${guardianId}?linked=1`, 303);
};
