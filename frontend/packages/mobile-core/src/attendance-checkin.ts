/** API check-in presensi siswa (QR dinamis + geofence) — shared guru/education. */
import { gql } from './api';
import { getAccessToken } from './auth';
import { getApiConfig } from './config';

export interface AttendanceSessionInfo {
  id: string;
  classId: string;
  subjectId: string | null;
  sessionDate: string;
  status: string;
  checkinEnabled: boolean;
  checkinMode: string;
  checkinDeadline: string | null;
  checkinCount: number;
  geoLat: number | null;
  geoLng: number | null;
  geoRadiusM: number | null;
}

export interface AttendanceQrToken {
  token: string;
  expiresAt: string;
  rotationSeconds: number;
  checkinDeadline: string;
}

export interface AttendanceLiveStudent {
  studentId: string;
  studentName: string;
  nis: string;
  status: string | null;
  note: string | null;
  source: string | null;
  checkedInAt: string | null;
  checkinMethod: string | null;
}

export interface AttendanceLive {
  session: AttendanceSessionInfo;
  students: AttendanceLiveStudent[];
  checkinCount: number;
}

export interface AttendanceCheckinResult {
  status: 'hadir' | 'terlambat' | string;
  message: string;
  studentId: string;
  studentName: string;
  checkedInAt: string;
  distanceM: number | null;
  alreadyCheckedIn: boolean;
}

const SESSION_FIELDS =
  'id classId subjectId sessionDate status checkinEnabled checkinMode checkinDeadline checkinCount geoLat geoLng geoRadiusM';

export type AttendanceCheckinMode = 'qr' | 'push' | 'both';

export async function startAttendanceCheckin(
  sessionId: string,
  mode: AttendanceCheckinMode = 'qr',
): Promise<AttendanceSessionInfo> {
  const data = await gql<{ startAttendanceCheckin: AttendanceSessionInfo }>(
    getApiConfig(),
    `mutation($s: ID!, $m: String!) { startAttendanceCheckin(sessionId: $s, mode: $m) { ${SESSION_FIELDS} } }`,
    { s: sessionId, m: mode },
  );
  return data.startAttendanceCheckin;
}

export async function getAttendanceQrToken(sessionId: string): Promise<AttendanceQrToken> {
  const data = await gql<{ attendanceSessionQrToken: AttendanceQrToken }>(
    getApiConfig(),
    `query($s: ID!) { attendanceSessionQrToken(sessionId: $s) { token expiresAt rotationSeconds checkinDeadline } }`,
    { s: sessionId },
  );
  return data.attendanceSessionQrToken;
}

export async function getAttendanceLive(sessionId: string): Promise<AttendanceLive> {
  const data = await gql<{ attendanceLive: AttendanceLive }>(
    getApiConfig(),
    `query($s: ID!) {
      attendanceLive(sessionId: $s) {
        checkinCount
        session { id classId subjectId sessionDate status checkinEnabled checkinMode checkinDeadline checkinCount geoLat geoLng geoRadiusM }
        students { studentId studentName nis status note source checkedInAt checkinMethod }
      }
    }`,
    { s: sessionId },
  );
  return data.attendanceLive;
}

export interface AttendanceCheckinInfo {
  sessionId: string;
  className: string;
  studentName: string;
  sessionDate: string;
  checkinMode: string;
  checkinActive: boolean;
  checkinDeadline: string | null;
  alreadyCheckedIn: boolean;
  myStatus: string | null;
  myCheckedInAt: string | null;
}

export async function getAttendanceCheckinInfo(sessionId: string): Promise<AttendanceCheckinInfo> {
  const data = await gql<{ attendanceCheckinInfo: AttendanceCheckinInfo }>(
    getApiConfig(),
    `query($s: ID!) {
      attendanceCheckinInfo(sessionId: $s) {
        sessionId className studentName sessionDate checkinMode checkinActive
        checkinDeadline alreadyCheckedIn myStatus myCheckedInAt
      }
    }`,
    { s: sessionId },
  );
  return data.attendanceCheckinInfo;
}

export async function checkInAttendance(input: {
  sessionId: string;
  method?: 'qr' | 'push';
  token?: string | null;
  latitude?: number | null;
  longitude?: number | null;
  accuracyM?: number | null;
}): Promise<AttendanceCheckinResult> {
  const data = await gql<{ checkInAttendance: AttendanceCheckinResult }>(
    getApiConfig(),
    `mutation($s: ID!, $m: String!, $t: String, $lat: Float, $lng: Float, $acc: Float) {
      checkInAttendance(sessionId: $s, method: $m, token: $t, latitude: $lat, longitude: $lng, accuracyM: $acc) {
        status message studentId studentName checkedInAt distanceM alreadyCheckedIn
      }
    }`,
    {
      s: input.sessionId,
      m: input.method ?? 'qr',
      t: input.token ?? null,
      lat: input.latitude ?? null,
      lng: input.longitude ?? null,
      acc: input.accuracyM ?? null,
    },
  );
  return data.checkInAttendance;
}

/** Parse payload QR `v1|sessionId|bucket|hmac` → { sessionId, bucket } atau null. */
export function parseCheckinQrToken(token: string | null | undefined): { sessionId: string; bucket: number } | null {
  const parts = String(token ?? '').trim().split('|');
  if (parts.length !== 4 || parts[0] !== 'v1') return null;
  if (!/^-?\d{1,12}$/.test(parts[2] ?? '')) return null;
  if (!parts[1] || !parts[3]) return null;
  return { sessionId: parts[1], bucket: Number(parts[2]) };
}

export interface AttendanceUploadResult {
  url: string;
  key: string;
  name: string;
  mime: string;
  size: number;
}

function readFileAsDataUrl(file: File): Promise<string> {
  return new Promise((resolve, reject) => {
    const reader = new FileReader();
    reader.onerror = () => reject(new Error('Gagal membaca berkas'));
    reader.onload = () => resolve(String(reader.result ?? ''));
    reader.readAsDataURL(file);
  });
}

/** Upload an attendance evidence photo (e.g. late letter) to /uploads/attendance. */
export async function uploadAttendancePhoto(file: File): Promise<AttendanceUploadResult> {
  const allowed = new Set(['image/png', 'image/jpeg', 'image/jpg', 'image/webp']);
  if (!allowed.has(file.type)) {
    throw new Error('Format gambar harus PNG/JPEG/WebP');
  }
  if (file.size > 5 * 1024 * 1024) {
    throw new Error('Ukuran gambar maksimal 5 MB');
  }
  const config = getApiConfig();
  const token = await getAccessToken(config as never);
  if (!token) throw new Error('Sesi berakhir. Silakan masuk lagi.');
  const dataUrl = await readFileAsDataUrl(file);
  const base = config.apiUrl.replace(/\/graphql$/, '');
  const res = await fetch(`${base}/uploads/attendance`, {
    method: 'POST',
    headers: { 'content-type': 'application/json', authorization: `Bearer ${token}` },
    body: JSON.stringify({ dataUrl, name: file.name }),
  });
  if (!res.ok) {
    let message = 'Gagal mengunggah foto.';
    try {
      const err = (await res.json()) as { detail?: string };
      if (err?.detail) message = err.detail;
    } catch {
      /* use the default message */
    }
    throw new Error(message);
  }
  return (await res.json()) as AttendanceUploadResult;
}
