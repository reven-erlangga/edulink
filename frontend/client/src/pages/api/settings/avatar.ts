import type { APIRoute } from 'astro';
import { AT_COOKIE, BACKEND_ORIGIN } from '@/lib/gql/server';

/** Proxy upload foto profil: token httpOnly diteruskan server-side ke backend /uploads/avatar. */
export const POST: APIRoute = async ({ request, cookies }) => {
  const accessToken = cookies.get(AT_COOKIE)?.value;
  if (!accessToken) return new Response(JSON.stringify({ error: 'UNAUTHENTICATED' }), { status: 401 });
  const body = await request.json().catch(() => null);
  const dataUrl = String((body as { dataUrl?: string } | null)?.dataUrl ?? '');
  if (!dataUrl.startsWith('data:image/'))
    return new Response(JSON.stringify({ error: 'INVALID_IMAGE' }), { status: 400 });
  const res = await fetch(`${BACKEND_ORIGIN}/uploads/avatar`, {
    method: 'POST',
    headers: { 'content-type': 'application/json', authorization: `Bearer ${accessToken}` },
    body: JSON.stringify({ dataUrl }),
  });
  const data = (await res.json().catch(() => null)) as { url?: string; detail?: string } | null;
  if (!res.ok || !data?.url)
    return new Response(JSON.stringify({ error: data?.detail ?? 'UPLOAD_FAILED' }), { status: res.status || 502 });
  return Response.json({ url: data.url });
};
