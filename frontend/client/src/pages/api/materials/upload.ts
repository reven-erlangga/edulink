import type { APIRoute } from 'astro';
import { BACKEND_ORIGIN, AT_COOKIE } from '@/lib/gql/server';

export const POST: APIRoute = async ({ request, cookies }) => {
  const accessToken = cookies.get(AT_COOKIE)?.value;
  if (!accessToken) {
    return new Response(JSON.stringify({ detail: 'Sesi berakhir. Silakan masuk lagi.' }), {
      status: 401,
      headers: { 'content-type': 'application/json' },
    });
  }
  let form: FormData;
  try {
    form = await request.formData();
  } catch {
    return new Response(JSON.stringify({ detail: 'Form upload tidak valid.' }), {
      status: 400,
      headers: { 'content-type': 'application/json' },
    });
  }
  try {
    const res = await fetch(`${BACKEND_ORIGIN}/uploads/material`, {
      method: 'POST',
      headers: { authorization: `Bearer ${accessToken}` },
      body: form,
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
