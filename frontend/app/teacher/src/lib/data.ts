import { gql } from '@edulink/mobile-core';
import { CONFIG } from './config';
import { cachedFetch } from '@edulink/mobile-core';

export interface MeInfo {
  userId: string;
  fullName: string;
  email: string;
  phone: string | null;
  photoUrl: string | null;
  roles: Array<{ role: string; schoolId: string | null }>;
  permissions: string[];
}

export interface ClassItem {
  id: string;
  name: string;
  schoolId?: string;
}

export interface RosterItem {
  id: string;
  nis: string;
  fullName: string;
}

export interface SlotItem {
  id: string;
  classId: string;
  subjectId: string | null;
  teacherId: string | null;
  dayOfWeek: number | string;
  startTime: string | null;
  endTime: string | null;
  room: string | null;
}

export const DAY_LABELS: Record<string, string> = {
  '0': 'Senin', '1': 'Selasa', '2': 'Rabu', '3': 'Kamis', '4': 'Jumat', '5': 'Sabtu', '6': 'Minggu',
  '1x': 'Senin',
};

export function dayLabel(d: number | string): string {
  // Backend day_of_week: Python weekday Mon=0..Sun=6 (teacher_dashboard) —
  // nilai 1..7 (Mon=1) dari sumber lain dipetakan apa adanya bila di luar 0..6.
  const byPy = DAY_LABELS[String(d)];
  if (byPy) return byPy;
  const labels = ['Minggu', 'Senin', 'Selasa', 'Rabu', 'Kamis', 'Jumat', 'Sabtu'];
  return labels[Number(d)] ?? String(d);
}

/** Label singkat hari untuk sumbu chart: Sen, Sel, Rab, ... */
export function dayShortLabel(d: number | string): string {
  const full = dayLabel(d);
  return full === 'Minggu' ? 'Min' : full.slice(0, 3);
}

export async function getMe(): Promise<MeInfo | null> {
  try {
    const data = await gql<{ me: MeInfo | null }>(
      CONFIG as never,
      `query { me { userId fullName email phone photoUrl roles { role schoolId } permissions } }`,
    );
    return data.me;
  } catch {
    return null;
  }
}

export async function getClasses(): Promise<ClassItem[]> {
  return cachedFetch('classes', async () => {
    const data = await gql<{ classes: ClassItem[] }>(CONFIG as never, `query { classes { id name schoolId } }`);
    return data.classes ?? [];
  });
}

export async function getRoster(classId: string): Promise<RosterItem[]> {
  return cachedFetch(`roster:${classId}`, async () => {
    const data = await gql<{ enrollments: Array<{ studentId: string; studentNis: string; studentName: string }> }>(
      CONFIG as never,
      `query($c: ID!) { enrollments(classId: $c) { studentId studentNis studentName } }`,
      { c: classId },
    );
    return (data.enrollments ?? []).map((e) => ({ id: e.studentId, nis: e.studentNis, fullName: e.studentName }));
  });
}

export async function getTimetableSlots(): Promise<SlotItem[]> {
  return cachedFetch('timetable', async () => {
    const data = await gql<{ timetableSlots: SlotItem[] }>(
      CONFIG as never,
      `query { timetableSlots { id classId subjectId teacherId dayOfWeek startTime endTime room } }`,
    );
    return data.timetableSlots ?? [];
  });
}

const ROLE_LABELS: Record<string, string> = {
  owner: 'Pemilik yayasan',
  admin: 'Admin sekolah',
  it: 'Admin TI',
  teacher: 'Guru',
  homeroom_teacher: 'Wali kelas',
  student: 'Siswa',
  parent: 'Orang tua',
  guardian: 'Wali',
  treasurer: 'Bendahara',
};

/** Kode peran backend → label tampil Bahasa Indonesia (kode asli tetap di tooltip bila perlu). */
export function roleLabel(role: string): string {
  return ROLE_LABELS[role] ?? role;
}

export function jakartaToday(): string {
  return new Intl.DateTimeFormat('en-CA', { timeZone: 'Asia/Jakarta' }).format(new Date());
}


// ── Presensi otomatis: config & jadwal (plans/31 Fase 0) ──────────────────
export interface AttendanceConfig {
  autoOpenFromSchedule: boolean;
  defaultStatus: string;
  checkinEnabled: boolean;
  pushCheckinEnabled: boolean;
  voiceEnabled: boolean;
  voiceMaxAudioSeconds: number;
  voiceMaxAudioMb: number;
}

export interface TodayClassItem {
  class_id: string;
  class: string;
  subject_id: string | null;
  start: string;
  end: string;
  room: string | null;
}

const ATTENDANCE_STATUSES = new Set(['hadir', 'terlambat', 'sakit', 'izin', 'alpa']);

/** Konfigurasi presensi efektif dari config engine (opsional per sekolah). */
export async function getAttendanceConfig(schoolId?: string | null): Promise<AttendanceConfig> {
  try {
    const data = await gql<{ configSettings: Array<{ key: string; valueJson: string }> }>(
      CONFIG as never,
      `query($s: ID) { configSettings(schoolId: $s) { key valueJson } }`,
      { s: schoolId || null },
    );
    const rows = data.configSettings ?? [];
    const read = (key: string): unknown => {
      const row = rows.find((r) => r.key === key);
      if (!row) return undefined;
      try { return JSON.parse(String(row.valueJson)); } catch { return String(row.valueJson); }
    };
    const auto = read('attendance.auto_open_from_schedule');
    const statusRaw = read('attendance.default_status');
    const checkin = read('attendance.checkin_enabled');
    const pushCheckin = read('attendance.push_checkin_enabled');
    const voice = read('attendance.voice_enabled');
    const voiceSec = read('attendance.voice_max_audio_seconds');
    const voiceMb = read('attendance.voice_max_audio_mb');
    return {
      autoOpenFromSchedule: typeof auto === 'boolean' ? auto : true,
      defaultStatus: typeof statusRaw === 'string' && ATTENDANCE_STATUSES.has(statusRaw) ? statusRaw : 'hadir',
      checkinEnabled: typeof checkin === 'boolean' ? checkin : false,
      pushCheckinEnabled: typeof pushCheckin === 'boolean' ? pushCheckin : false,
      voiceEnabled: typeof voice === 'boolean' ? voice : false,
      voiceMaxAudioSeconds: typeof voiceSec === 'number' && Number.isFinite(voiceSec) && voiceSec >= 5 ? voiceSec : 30,
      voiceMaxAudioMb: typeof voiceMb === 'number' && Number.isFinite(voiceMb) && voiceMb >= 1 ? voiceMb : 5,
    };
  } catch {
    // Fallback aman: default perilaku existing (auto-buka & hadir, check-in/voice off).
    return {
      autoOpenFromSchedule: true, defaultStatus: 'hadir', checkinEnabled: false,
      pushCheckinEnabled: false, voiceEnabled: false, voiceMaxAudioSeconds: 30, voiceMaxAudioMb: 5,
    };
  }
}

/** Kelas hari ini milik guru (dari teacherDashboard) untuk auto-buka presensi. */
export async function getTeacherTodayClasses(): Promise<TodayClassItem[]> {
  try {
    const data = await gql<{ teacherDashboard?: string }>(CONFIG as never, `query { teacherDashboard }`);
    const parsed = JSON.parse(data.teacherDashboard ?? 'null') as { today_classes?: TodayClassItem[] } | null;
    return parsed?.today_classes ?? [];
  } catch {
    return [];
  }
}

export function timeToMinutes(value: string | null | undefined): number | null {
  if (!value) return null;
  const m = /^(\d{1,2}):(\d{2})/.exec(value.trim());
  if (!m) return null;
  const h = Number(m[1]);
  const min = Number(m[2]);
  if (!Number.isFinite(h) || !Number.isFinite(min) || h > 23 || min > 59) return null;
  return h * 60 + min;
}

/** Menit sejak 00:00 waktu Asia/Jakarta. */
export function jakartaNowMinutes(date = new Date()): number {
  const parts = new Intl.DateTimeFormat('en-GB', {
    timeZone: 'Asia/Jakarta', hour: '2-digit', minute: '2-digit', hourCycle: 'h23',
  }).formatToParts(date);
  const h = Number(parts.find((p) => p.type === 'hour')?.value ?? '0');
  const m = Number(parts.find((p) => p.type === 'minute')?.value ?? '0');
  return h * 60 + m;
}

/** Slot jadwal yang sedang berlangsung pada jam Jakarta sekarang (null bila di luar jam pelajaran). */
export function findCurrentClass(
  todayClasses: TodayClassItem[],
  nowMinutes = jakartaNowMinutes(),
): TodayClassItem | null {
  for (const slot of todayClasses) {
    const start = timeToMinutes(slot.start);
    const end = timeToMinutes(slot.end);
    if (start !== null && end !== null && nowMinutes >= start && nowMinutes < end) return slot;
  }
  return null;
}

// ── Repository data master (satu sumber query; halaman tidak menulis gql ulang) ──
export interface School { id: string; name: string; code: string }
export interface Subject { id: string; name: string }
export interface AcademicYear { id: string; name: string; isActive: boolean }
export interface Semester { id: string; name: string; isActive: boolean }
export interface TeacherDirectoryItem { id: string; userId: string; fullName: string }

export async function getSchools(): Promise<School[]> {
  const data = await gql<{ schools: School[] }>(CONFIG as never, `query { schools { id name code } }`);
  return data.schools ?? [];
}

export async function getSubjects(): Promise<Subject[]> {
  const data = await gql<{ subjects: Subject[] }>(CONFIG as never, `query { subjects { id name } }`);
  return data.subjects ?? [];
}

export async function getAcademicYears(): Promise<AcademicYear[]> {
  const data = await gql<{ academicYears: AcademicYear[] }>(CONFIG as never, `query { academicYears { id name isActive } }`);
  return data.academicYears ?? [];
}

export async function getSemesters(academicYearId: string): Promise<Semester[]> {
  const data = await gql<{ semesters: Semester[] }>(
    CONFIG as never,
    `query($id: ID!) { semesters(academicYearId: $id) { id name isActive } }`,
    { id: academicYearId },
  );
  return data.semesters ?? [];
}

export async function getTeacherDirectory(): Promise<TeacherDirectoryItem[]> {
  const data = await gql<{ teacherDirectory: TeacherDirectoryItem[] }>(
    CONFIG as never,
    `query { teacherDirectory { id userId fullName } }`,
  );
  return data.teacherDirectory ?? [];
}


export interface AssignmentItem {
  id: string;
  classId: string;
  subjectId: string | null;
  title: string;
  description: string | null;
  dueAt: string | null;
  maxScore: number;
  status: string;
}

export async function getAssignments(): Promise<AssignmentItem[]> {
  const data = await gql<{ assignments: AssignmentItem[] }>(
    CONFIG as never,
    `query { assignments { id classId subjectId title description dueAt maxScore status } }`,
  );
  return data.assignments ?? [];
}

/** KKM default dari config engine (bukan angka hardcode di halaman). */
export async function getDefaultPassingGrade(fallback = 70): Promise<number> {
  try {
    const data = await gql<{ configSettings: Array<{ key: string; valueJson: string }> }>(
      CONFIG as never,
      `query { configSettings { key valueJson } }`,
    );
    const row = (data.configSettings ?? []).find((c) => c.key === 'assessment.default_passing_grade');
    const parsed = row ? Number(String(row.valueJson).replace(/"/g, '')) : NaN;
    return Number.isFinite(parsed) && parsed > 0 ? parsed : fallback;
  } catch {
    return fallback;
  }
}
