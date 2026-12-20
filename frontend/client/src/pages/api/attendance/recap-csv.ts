import type { APIRoute } from 'astro';
import { gql, AT_COOKIE } from '@/lib/gql/server';

// GET /api/attendance/recap.csv?classId=&year=&month= → CSV download (US-62)
export const GET: APIRoute = async ({ cookies, url }) => {
  const accessToken = cookies.get(AT_COOKIE)?.value;
  const classId = url.searchParams.get('class') || null;
  const year = Number(url.searchParams.get('year') || '') || null;
  const month = Number(url.searchParams.get('month') || '') || null;
  const res = await gql<{ attendanceRecap?: string[] }>(
    `query($c: ID, $y: Int, $m: Int) { attendanceRecap(classId: $c, year: $y, month: $m) }`,
    { c: classId, y: year, m: month },
    accessToken ?? undefined,
  );
  const rows = (res.data?.attendanceRecap ?? []).map((s) => {
    try { return JSON.parse(s); } catch { return null; }
  }).filter(Boolean);
  const head = 'NIS;Name;Present;Late;Sick;Permission;Absent\n';
  const body = rows.map((r: { nis: string; name: string; hadir: number; terlambat: number; sakit: number; izin: number; alpa: number }) =>
    [r.nis, `"${r.name}"`, r.hadir, r.terlambat, r.sakit, r.izin, r.alpa].join(';')).join('\n');
  return new Response(head + body, {
    headers: { 'content-type': 'text/csv; charset=utf-8', 'content-disposition': 'attachment; filename="attendance-recap.csv"' },
  });
};
