import type { APIRoute } from 'astro';
import { gql, AT_COOKIE } from '@/lib/gql/server';

export const POST: APIRoute = async ({ request, cookies, redirect }) => {
  const form = await request.formData();
  const accessToken = cookies.get(AT_COOKIE)?.value;
  if (!accessToken) return redirect('/auth/login', 303);
  const schoolId = String(form.get('schoolId') || '');
  const filterSchoolId = String(form.get('filterSchoolId') || schoolId);
  const policyVersion = String(form.get('policyVersion') || 'v1').trim();
  const back = (q: string) => `/settings/config?schoolId=${encodeURIComponent(filterSchoolId)}&${q}`;
  if (!schoolId) return redirect(back(`error=${encodeURIComponent('Sekolah wajib dipilih')}`), 303);
  const res = await gql(
    `mutation($s: ID!, $pv: String!) {
      recordSchoolConsent(schoolId: $s, policyVersion: $pv) { consented policyVersion acceptedAt }
    }`,
    { s: schoolId, pv: policyVersion || 'v1' },
    accessToken,
  );
  if (res.errors?.length) {
    const msg = res.errors[0]?.message ?? 'Gagal mencatat persetujuan';
    return redirect(back(`error=${encodeURIComponent(msg)}`), 303);
  }
  return redirect(back('ok=1'), 303);
};
