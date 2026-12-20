/** API presensi suara guru (plans/31 §8) — STT lokal + parser roster, review-first. */
import { ApiError, gql } from './api';
export { ApiError };
import { getAccessToken, refreshTokens } from './auth';
import { getApiConfig } from './config';

export type VoiceStatus = 'hadir' | 'terlambat' | 'sakit' | 'izin' | 'alpa';

export interface VoiceCandidate {
  studentId: string;
  studentName: string;
  score: number;
}

export interface VoiceProposal {
  studentId: string;
  studentName: string;
  status: VoiceStatus | string;
  note: string | null;
  confidence: number;
  sourceText: string;
}

export interface VoiceAmbiguous {
  mention: string;
  sourceText: string;
  status: VoiceStatus | string | null;
  note: string | null;
  candidates: VoiceCandidate[];
  exceptionOnly?: boolean;
}

export interface VoiceConflictOption {
  status: VoiceStatus | string;
  note: string | null;
  sourceText: string;
}

export interface VoiceConflict {
  studentId: string;
  studentName: string;
  options: VoiceConflictOption[];
}

export interface VoiceParseResult {
  transcript: string;
  language: string;
  durationMs: number;
  provider: string;
  proposals: VoiceProposal[];
  ambiguous: VoiceAmbiguous[];
  conflicts: VoiceConflict[];
  unrecognized: string[];
  ignored: string[];
}

export interface VoiceApplyItem {
  studentId: string;
  studentName: string;
  status: VoiceStatus;
  note: string;
  sourceText: string;
}

function voiceEndpoint(): string {
  const apiUrl = getApiConfig().apiUrl;
  return apiUrl.replace(/\/graphql\/?$/, '') + '/attendance/voice';
}

function errorForStatus(status: number, detail: string): ApiError {
  const code =
    status === 400 ? 'BAD_AUDIO' :
    status === 401 ? 'UNAUTHENTICATED' :
    status === 403 ? 'PERMISSION_DENIED' :
    status === 413 ? 'AUDIO_TOO_LARGE' :
    status === 422 ? 'AUDIO_TOO_LONG' :
    status === 429 ? 'RATE_LIMITED' :
    status === 503 ? 'STT_UNAVAILABLE' :
    status === 504 ? 'STT_TIMEOUT' : 'HTTP_ERROR';
  return new ApiError(detail || `HTTP ${status}`, code);
}

async function postVoice(form: FormData, token: string | null): Promise<Response> {
  const headers: Record<string, string> = {};
  if (token) headers.authorization = `Bearer ${token}`;
  return fetch(voiceEndpoint(), { method: 'POST', headers, body: form });
}

export async function transcribeAttendanceVoice(input: {
  classId: string;
  date: string;
  sessionId?: string | null;
  audio: Blob;
  filename?: string;
}): Promise<VoiceParseResult> {
  const config = getApiConfig();
  const form = new FormData();
  form.append('classId', input.classId);
  form.append('date', input.date);
  if (input.sessionId) form.append('sessionId', input.sessionId);
  const filename = input.filename || (input.audio.type.includes('mp4') ? 'voice.m4a' : 'voice.webm');
  form.append('audio', input.audio, filename);

  let res: Response;
  try {
    let token = await getAccessToken(config);
    res = await postVoice(form, token);
    if (res.status === 401) {
      const refreshed = await refreshTokens(config);
      token = refreshed.accessToken;
      res = await postVoice(form, token);
    }
  } catch (e) {
    if (e instanceof ApiError) throw e;
    throw new ApiError('Tidak dapat terhubung ke server', 'NETWORK');
  }

  if (!res.ok) {
    let detail = '';
    try {
      const body = (await res.json()) as { detail?: string };
      detail = body?.detail ?? '';
    } catch {
      /* ignore */
    }
    throw errorForStatus(res.status, detail);
  }
  return (await res.json()) as VoiceParseResult;
}

/** Simpan preferensi nama panggilan siswa (admin) — dipakai parser suara. */
export async function updateStudentPreferredName(studentId: string, preferredName: string | null): Promise<boolean> {
  const data = await gql<{ updateStudent: boolean }>(
    getApiConfig(),
    `mutation($id: ID!, $p: String) { updateStudent(studentId: $id, preferredName: $p) }`,
    { id: studentId, p: preferredName },
  );
  return Boolean(data.updateStudent);
}
