import type { APIRoute } from 'astro';
import { gql, AT_COOKIE } from '@/lib/gql/server';

function parseValue(valueType: string, raw: string): unknown {
  if (valueType === 'bool') {
    if (raw === 'true') return true;
    if (raw === 'false') return false;
    throw new Error('Nilai boolean tidak valid');
  }
  if (valueType === 'int') {
    const n = Number.parseInt(raw, 10);
    if (!Number.isFinite(n)) throw new Error('Nilai harus bilangan bulat');
    return n;
  }
  if (valueType === 'float') {
    const n = Number.parseFloat(raw);
    if (!Number.isFinite(n)) throw new Error('Nilai harus angka');
    return n;
  }
  if (valueType === 'jsonb') return JSON.parse(raw);
  return raw;
}

export const POST: APIRoute = async ({ request, cookies, redirect }) => {
  const form = await request.formData();
  const accessToken = cookies.get(AT_COOKIE)?.value;
  if (!accessToken) return redirect('/auth/login', 303);
  const key = String(form.get('key') || '');
  const scope = String(form.get('scope') || 'organization');
  const schoolId = String(form.get('schoolId') || '');
  const filterSchoolId = String(form.get('filterSchoolId') || '');
  const valueType = String(form.get('valueType') || 'string');
  const raw = String(form.get('value') ?? '');
  const back = (q: string) => `/settings/config${filterSchoolId ? `?schoolId=${encodeURIComponent(filterSchoolId)}&` : '?'}${q}`;
  let valueJson: string;
  try {
    valueJson = JSON.stringify(parseValue(valueType, raw));
  } catch (e) {
    return redirect(back(`error=${encodeURIComponent(e instanceof Error ? e.message : 'Nilai tidak valid')}`), 303);
  }
  const res = await gql(
    `mutation($k: String!, $v: String!, $st: String!, $sid: ID) {
      setConfigSetting(key: $k, valueJson: $v, scopeType: $st, schoolId: $sid) { key valueJson scope }
    }`,
    { k: key, v: valueJson, st: scope, sid: scope === 'school' ? schoolId : null },
    accessToken,
  );
  if (res.errors?.length) {
    const msg = res.errors[0]?.message ?? 'Gagal menyimpan konfigurasi';
    return redirect(back(`error=${encodeURIComponent(msg)}`), 303);
  }
  return redirect(back('ok=1'), 303);
};
