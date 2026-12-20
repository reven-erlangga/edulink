import type { APIRoute } from 'astro';
import { gql, AT_COOKIE } from '@/lib/gql/server';

// Unduh template CSV resmi impor siswa (US-11)
export const GET: APIRoute = async ({ cookies }) => {
  const accessToken = cookies.get(AT_COOKIE)?.value;
  const res = await gql<{ studentImportTemplate?: string }>(
    `query { studentImportTemplate }`, undefined, accessToken ?? undefined,
  );
  const csv = res.data?.studentImportTemplate ?? 'NIS;Nama Lengkap\n';
  return new Response(csv, {
    headers: {
      'content-type': 'text/csv; charset=utf-8',
      'content-disposition': 'attachment; filename="template-siswa.csv"',
    },
  });
};
