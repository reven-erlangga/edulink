import type { APIRoute } from 'astro';
import { gql, AT_COOKIE } from '@/lib/gql/server';

export const GET: APIRoute = async ({ params, cookies }) => {
  const accessToken = cookies.get(AT_COOKIE)?.value;
  if (!accessToken) {
    return new Response(JSON.stringify({ detail: 'Sesi berakhir.' }), {
      status: 401,
      headers: { 'content-type': 'application/json' },
    });
  }
  const id = String(params.id || '');
  const res = await gql<any>(
    `query($id: ID!) {
       learningVideo(id: $id) {
         id classId subjectId title description status errorMessage
         durationSeconds sizeBytes segmentSeconds segmentsCount processingMs
         thumbnailUrl hlsUrl masterPlaylistUrl mp4Url embedUrl watchUrl embedCode
         renditions { name width height bandwidth playlistUrl }
         createdAt updatedAt
       }
     }`,
    { id },
    accessToken,
  );
  if (res.errors?.length) {
    return new Response(JSON.stringify({ detail: res.errors[0]?.message ?? 'Gagal memuat status' }), {
      status: 404,
      headers: { 'content-type': 'application/json' },
    });
  }
  const v = res.data?.learningVideo;
  if (!v) {
    return new Response(JSON.stringify({ detail: 'Video tidak ditemukan' }), {
      status: 404,
      headers: { 'content-type': 'application/json' },
    });
  }
  return new Response(
    JSON.stringify({
      ...v,
      renditions: v.renditions ?? [],
    }),
    { status: 200, headers: { 'content-type': 'application/json', 'cache-control': 'no-store' } },
  );
};
