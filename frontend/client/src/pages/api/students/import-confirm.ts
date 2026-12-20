import type { APIRoute } from 'astro';
import { gql, AT_COOKIE } from '@/lib/gql/server';

export const POST: APIRoute = async ({ request, cookies, redirect }) => {
  const form = await request.formData();
  const accessToken = cookies.get(AT_COOKIE)?.value;
  if (!accessToken) return redirect('/auth/login', 303);
  const payload = String(form.get('payload') || '');
  const schoolId = String(form.get('schoolId') || '');
  const academicYearId = String(form.get('academicYearId') || '');
  const duplicateMode = String(form.get('duplicateMode') || 'skip');
  const filename = String(form.get('filename') || '').slice(0, 120) || null;
  let rows: unknown = [];
  try {
    rows = JSON.parse(payload);
    if (!Array.isArray(rows)) throw new Error('bukan array');
  } catch {
    return redirect('/students/import?error=Preview+data+corrupted', 303);
  }
  const res = await gql(
    `mutation($rows: [StudentImportRowInput!]!, $s: ID!, $a: ID!, $m: String, $f: String) {
       confirmStudentImport(rows: $rows, schoolId: $s, academicYearId: $a, duplicateMode: $m, filename: $f) {
         created updated skipped errors { row reasons }
       }
     }`,
    { rows, s: schoolId, a: academicYearId, m: duplicateMode, f: filename },
    accessToken,
  );
  if (res.errors?.length) {
    return redirect(`/students/import?error=${encodeURIComponent(res.errors[0]?.extensions?.code ?? 'FAILED')}`, 303);
  }
  const out = (res.data as { confirmStudentImport?: { created: number; updated: number; skipped: number; errors: unknown[] } })?.confirmStudentImport;
  if (out && out.errors.length > 0) {
    return redirect('/students/import?error=Some+rows+failed,+nothing+written+(full+rollback)', 303);
  }
  return redirect(`/students?imported=${out?.created ?? 0}&updated=${out?.updated ?? 0}&skipped=${out?.skipped ?? 0}`, 303);
};
