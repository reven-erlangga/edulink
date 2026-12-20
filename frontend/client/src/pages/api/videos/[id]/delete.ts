import type { APIRoute } from 'astro';
import { gql, AT_COOKIE } from '@/lib/gql/server';

export const POST: APIRoute = async ({ params, cookies }) => {
  const accessToken = cookies.get(AT_COOKIE)?.value;
  if (!accessToken) {
    return new Response(JSON.stringify({ detail: 'Sesi berakhir.' }), {
      status: 401,
      headers: { 'content-type': 'application/json' },
    });
  }
  const id = String(params.id || '');
  const res = await gql(
    `mutation($id: ID!) { deleteLearningVideo(id: $id) }`,
    { id },
    accessToken,
  );
  if (res.errors?.length) {
    return new Response(JSON.stringify({ detail: res.errors[0]?.message ?? 'Gagal menghapus video' }), {
      status: 400,
      headers: { 'content-type': 'application/json' },
    });
  }
  return new Response(JSON.stringify({ ok: true }), {
    status: 200,
    headers: { 'content-type': 'application/json' },
  });
};
