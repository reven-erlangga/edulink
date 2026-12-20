import type { APIRoute } from 'astro';
import { gql, AT_COOKIE } from '@/lib/gql/server';

function numberOrNull(raw: FormDataEntryValue | null, kind: 'float' | 'int'): number | null | 'INVALID' {
  const s = String(raw ?? '').trim();
  if (!s) return null;
  const n = kind === 'int' ? Number.parseInt(s, 10) : Number.parseFloat(s);
  if (!Number.isFinite(n)) return 'INVALID';
  return n;
}

export const POST: APIRoute = async ({ request, cookies, redirect }) => {
  const form = await request.formData();
  const accessToken = cookies.get(AT_COOKIE)?.value;
  if (!accessToken) return redirect('/auth/login', 303);
  const intent = String(form.get('intent') || 'school');
  const schoolId = String(form.get('schoolId') || '');
  const filterSchoolId = String(form.get('filterSchoolId') || schoolId);
  const back = (q: string) =>
    `/settings/config${filterSchoolId ? `?schoolId=${encodeURIComponent(filterSchoolId)}&` : '?'}${q}`;

  const latitude = numberOrNull(form.get('latitude'), 'float');
  const longitude = numberOrNull(form.get('longitude'), 'float');
  const radiusM = numberOrNull(form.get('radiusM'), 'int');
  if (latitude === 'INVALID' || longitude === 'INVALID' || radiusM === 'INVALID') {
    return redirect(back(`error=${encodeURIComponent('Koordinat / radius tidak valid')}`), 303);
  }

  let res;
  if (intent === 'class') {
    const classId = String(form.get('classId') || '');
    const roomName = String(form.get('roomName') || '');
    res = await gql(
      `mutation($c: ID!, $room: String, $lat: Float, $lng: Float, $r: Int) {
        setClassGeofence(classId: $c, roomName: $room, latitude: $lat, longitude: $lng, radiusM: $r) {
          classId roomName latitude longitude radiusM
        }
      }`,
      { c: classId, room: roomName || null, lat: latitude, lng: longitude, r: radiusM },
      accessToken,
    );
  } else {
    res = await gql(
      `mutation($s: ID!, $lat: Float, $lng: Float, $r: Int) {
        setSchoolGeofence(schoolId: $s, latitude: $lat, longitude: $lng, radiusM: $r) {
          schoolId latitude longitude radiusM
        }
      }`,
      { s: schoolId, lat: latitude, lng: longitude, r: radiusM },
      accessToken,
    );
  }
  if (res.errors?.length) {
    const msg = res.errors[0]?.message ?? 'Gagal menyimpan lokasi';
    return redirect(back(`error=${encodeURIComponent(msg)}`), 303);
  }
  return redirect(back('ok=1'), 303);
};
