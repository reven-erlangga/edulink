import type { APIRoute } from 'astro';
import { gql, AT_COOKIE } from '@/lib/gql/server';

export const POST: APIRoute = async ({ request, cookies }) => {
  const accessToken = cookies.get(AT_COOKIE)?.value;
  if (!accessToken) {
    return new Response(JSON.stringify({ detail: 'Sesi berakhir.' }), {
      status: 401,
      headers: { 'content-type': 'application/json' },
    });
  }
  let body: any;
  try {
    body = await request.json();
  } catch {
    return new Response(JSON.stringify({ detail: 'Body JSON tidak valid.' }), {
      status: 400,
      headers: { 'content-type': 'application/json' },
    });
  }
  const attachments = Array.isArray(body?.attachments)
    ? body.attachments.map((a: any) => ({
        key: String(a.key || ''),
        name: String(a.name || 'lampiran'),
        mime: String(a.mime || 'application/octet-stream'),
        size: Number(a.size || 0),
      }))
    : [];
  const res = await gql<any>(
    `mutation($c: ID!, $t: String!, $d: String, $u: String, $s: ID, $v: ID, $atts: [MaterialAttachmentInput!]) {
       createMaterial(classId: $c, title: $t, description: $d, url: $u, subjectId: $s,
         videoId: $v, attachments: $atts) {
         id title description url videoId createdAt
         attachments { id key name mime sizeBytes url }
       }
     }`,
    {
      c: String(body?.classId || ''),
      t: String(body?.title || ''),
      d: body?.description ? String(body.description) : null,
      u: body?.url ? String(body.url) : null,
      s: body?.subjectId ? String(body.subjectId) : null,
      v: body?.videoId ? String(body.videoId) : null,
      atts: attachments,
    },
    accessToken,
  );
  if (res.errors?.length) {
    return new Response(
      JSON.stringify({ detail: res.errors[0]?.message ?? 'Gagal menyimpan materi' }),
      { status: 400, headers: { 'content-type': 'application/json' } },
    );
  }
  return new Response(JSON.stringify(res.data?.createMaterial), {
    status: 200,
    headers: { 'content-type': 'application/json' },
  });
};
