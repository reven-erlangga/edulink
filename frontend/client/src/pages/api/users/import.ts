import type { APIRoute } from 'astro';
import { gql, AT_COOKIE } from '@/lib/gql/server';

function parseCSV(text: string): string[][] {
  const rows: string[][] = [];
  let cur = '';
  let row: string[] = [];
  let inQ = false;
  for (let i = 0; i < text.length; i++) {
    const c = text[i]!;
    if (inQ) {
      if (c === '"') {
        if (text[i + 1] === '"') { cur += '"'; i++; } else inQ = false;
      } else cur += c;
    } else {
      if (c === '"') inQ = true;
      else if (c === ',') { row.push(cur); cur = ''; }
      else if (c === '\n') { row.push(cur); rows.push(row); row = []; cur = ''; }
      else if (c === '\r') { /* skip */ }
      else cur += c;
    }
  }
  if (cur !== '' || row.length) { row.push(cur); rows.push(row); }
  return rows.filter((r) => r.some((v) => v.trim() !== ''));
}

export const POST: APIRoute = async ({ request, cookies, redirect }) => {
  const form = await request.formData();
  const file = form.get('file');
  const accessToken = cookies.get(AT_COOKIE)?.value;
  if (!accessToken) return redirect('/auth/login', 303);
  if (!(file instanceof File)) return redirect('/users/import?error=CSV+file+required', 303);
  const text = await file.text();
  const rows = parseCSV(text);
  if (rows.length < 2) return redirect('/users/import?error=CSV+is+empty', 303);
  if (rows.length > 10001) return redirect('/users/import?error=Max+10000+rows', 303);

  const header = rows[0]!.map((h) => h.trim().toLowerCase());
  const colName = String(form.get('colName') || 'nama').trim().toLowerCase();
  const colEmail = String(form.get('colEmail') || 'email').trim().toLowerCase();
  const colPhone = String(form.get('colPhone') || 'telepon').trim().toLowerCase();
  const colRole = String(form.get('colRole') || 'peran').trim().toLowerCase();
  const defaultSchoolId = String(form.get('schoolId') || '').trim() || null;

  const idx = (name: string) => {
    let i = header.indexOf(name);
    if (i >= 0) return i;
    const alias: Record<string, string[]> = {
      nama: ['nama', 'fullname', 'full_name', 'name'],
      email: ['email', 'e-mail', 'surel'],
      telepon: ['telepon', 'phone', 'hp', 'no_hp', 'telp'],
      peran: ['peran', 'role'],
    };
    for (const a of alias[name] ?? [name]) {
      i = header.indexOf(a);
      if (i >= 0) return i;
    }
    return -1;
  };
  const iName = idx(colName), iEmail = idx(colEmail), iPhone = idx(colPhone), iRole = idx(colRole);
  if (iName < 0 || iEmail < 0) {
    return redirect('/users/import?error=Header+tidak+dikenal:+petakan+kolom+nama+dan+email (US-12)', 303);
  }
  const records = rows.slice(1).map((r) => ({
    fullName: (r[iName] ?? '').trim(),
    email: (r[iEmail] ?? '').trim(),
    phone: iPhone >= 0 ? (r[iPhone] ?? '').trim() || null : null,
    role: iRole >= 0 ? (r[iRole] ?? '').trim().toLowerCase() || 'teacher' : 'teacher',
    schoolId: defaultSchoolId,
  }));

  const res = await gql(
    `mutation($records: [ImportUserInput!]!) { importUsers(records: $records) { created errors { row reason } } }`,
    { records },
    accessToken,
  );
  if (res.errors?.length) {
    return redirect(`/users/import?error=${encodeURIComponent(res.errors[0]?.extensions?.code ?? 'IMPORT_FAILED')}`, 303);
  }
  const out = (res.data as { importUsers?: { created: number; errors: Array<{ row: number; reason: string }> } })?.importUsers;
  if (out && out.errors.length > 0) {
    const first = out.errors.slice(0, 3).map((e) => `B${e.row}:${e.reason}`).join('; ');
    return redirect(`/users/import?error=${encodeURIComponent(`Partial+failure (${out.errors.length}): ${first}`)}`, 303);
  }
  return redirect(`/users?imported=${out?.created ?? 0}`, 303);
};
