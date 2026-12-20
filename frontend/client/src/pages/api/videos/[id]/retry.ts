import type { APIRoute } from 'astro';
import { BACKEND_ORIGIN, AT_COOKIE } from '@/lib/gql/server';

export const POST: APIRoute = async ({ params, cookies }) => {
  const accessToken = cookies.get(AT_COOKIE)?.value;
  if (!accessToken) {
    return new Response(JSON.stringify({ detail: 'Sesi berakhir.' }), {
      status: 401,
      headers: { 'content-type': 'application/json' },
    });
  }
  const id = String(params.id || '');
  try {
    const res = await fetch(`${BACKEND_ORIGIN}/videos/${encodeURIComponent(id)}/retry`, {
      method: 'POST',
      headers: { authorization: `Bearer ${accessToken}` },
    });
    const text = await res.text();
    return new Response(text, {
      status: res.status,
      headers: { 'content-type': 'application/json', 'cache-control': 'no-store' },
    });
  } catch {
    return new Response(JSON.stringify({ detail: 'Backend tidak dapat dihubungi.' }), {
      status: 502,
      headers: { 'content-type': 'application/json' },
    });
  }
};
