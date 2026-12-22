import type { APIRoute } from 'astro';
import { gql, AT_COOKIE } from '@/lib/gql/server';

/** Unduh export CSV siswa (round-trip: bisa di-import kembali via /students/import). */
export const GET: APIRoute = async ({ cookies, url }) => {
  const accessToken = cookies.get(AT_COOKIE)?.value;
  const schoolId = url.searchParams.get('schoolId') ?? undefined;
  if (url.searchParams.get('format') === 'zip') {
    const res = await gql<{ exportStudentsZip?: string }>(
      `query($s: ID) { exportStudentsZip(schoolId: $s) }`,
      { s: schoolId ?? null },
      accessToken ?? undefined,
    );
    const b64 = res.data?.exportStudentsZip;
    if (!b64) return new Response('Export gagal', { status: 502 });
    return new Response(Buffer.from(b64, 'base64'), {
      headers: {
        'content-type': 'application/zip',
        'content-disposition': 'attachment; filename="siswa-export.zip"',
      },
    });
  }
  const res = await gql<{ exportStudentsCsv?: string }>(
    `query($s: ID) { exportStudentsCsv(schoolId: $s) }`,
    { s: schoolId ?? null },
    accessToken ?? undefined,
  );
  const csv = res.data?.exportStudentsCsv;
  if (!csv) return new Response('Export gagal', { status: 502 });
  return new Response(csv, {
    headers: {
      'content-type': 'text/csv; charset=utf-8',
      'content-disposition': 'attachment; filename="siswa-export.csv"',
    },
  });
};
