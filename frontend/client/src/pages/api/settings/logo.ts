import type { APIRoute } from 'astro';
import { AT_COOKIE, BACKEND_ORIGIN, gql } from '@/lib/gql/server';

/** Upload logo yayasan ke backend lalu simpan ke branding organisasi (satu panggilan dari ImageUpload). */
export const POST: APIRoute = async ({ request, cookies }) => {
  const accessToken = cookies.get(AT_COOKIE)?.value;
  if (!accessToken) return new Response(JSON.stringify({ error: 'UNAUTHENTICATED' }), { status: 401 });
  const body = await request.json().catch(() => null);
  const dataUrl = String((body as { dataUrl?: string } | null)?.dataUrl ?? '');
  if (!dataUrl.startsWith('data:image/'))
    return new Response(JSON.stringify({ error: 'INVALID_IMAGE' }), { status: 400 });

  const uploadRes = await fetch(`${BACKEND_ORIGIN}/uploads/logo`, {
    method: 'POST',
    headers: { 'content-type': 'application/json', authorization: `Bearer ${accessToken}` },
    body: JSON.stringify({ dataUrl }),
  });
  const uploaded = (await uploadRes.json().catch(() => null)) as { url?: string; detail?: string } | null;
  if (!uploadRes.ok || !uploaded?.url)
    return new Response(JSON.stringify({ error: uploaded?.detail ?? 'UPLOAD_FAILED' }), { status: uploadRes.status || 502 });

  const res = await gql(
    `mutation($u: String!) { updateOrganizationBranding(logoUrl: $u) }`,
    { u: uploaded.url },
    accessToken,
  );
  if (res.errors?.length) {
    const code = res.errors[0]?.extensions?.code ?? 'SAVE_FAILED';
    return new Response(JSON.stringify({ error: code }), { status: code === 'PERMISSION_DENIED' ? 403 : 502 });
  }
  return Response.json({ url: uploaded.url });
};
