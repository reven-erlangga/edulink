import {
  cachedFetch,
  contextCacheKey,
  contextVariables,
  getAcademicSelection,
  gql,
  readCache,
  writeCache,
  type AcademicContext,
  type AcademicContextSelection,
  type NextLesson,
  type TeacherDashboardConfig,
} from '@edulink/mobile-core';
import { CONFIG } from './config';

export type { AcademicContext, AcademicContextSelection, NextLesson, TeacherDashboardConfig } from '@edulink/mobile-core';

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
  academicYearId?: string;
  capacity?: number;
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
  semesterId?: string | null;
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

export async function getClasses(selection?: AcademicContextSelection): Promise<ClassItem[]> {
  const sel = selection ?? getAcademicSelection();
  return cachedFetch(`classes:${contextCacheKey(sel)}`, async () => {
    const filtered = Boolean(sel.schoolId || sel.academicYearId);
    const data = filtered
      ? await gql<{ classes: ClassItem[] }>(
          CONFIG as never,
          `query($s: ID, $ay: ID) { classes(schoolId: $s, academicYearId: $ay) { id name schoolId academicYearId capacity } }`,
          { s: sel.schoolId ?? null, ay: sel.academicYearId ?? null },
        )
      : await gql<{ classes: ClassItem[] }>(CONFIG as never, `query { classes { id name schoolId academicYearId capacity } }`);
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

export async function getTimetableSlots(selection?: AcademicContextSelection): Promise<SlotItem[]> {
  const sel = selection ?? getAcademicSelection();
  return cachedFetch(`timetable:${contextCacheKey(sel)}`, async () => {
    const data = await gql<{ timetableSlots: SlotItem[] }>(
      CONFIG as never,
      `query($s: ID, $ay: ID, $m: ID) {
        timetableSlots(schoolId: $s, academicYearId: $ay, semesterId: $m) {
          id classId subjectId teacherId dayOfWeek startTime endTime room semesterId
        }
      }`,
      contextVariables(sel),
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

/** Tanggal lokal perangkat (fallback offline bila konteks server belum tersedia). */
export function localDateIso(now = new Date()): string {
  const y = now.getFullYear();
  const m = String(now.getMonth() + 1).padStart(2, '0');
  const d = String(now.getDate()).padStart(2, '0');
  return `${y}-${m}-${d}`;
}

let academicTodayIso: string | null = null;

/** Simpan tanggal lokal sekolah dari konteks server (bukan zona hardcode). */
export function setAcademicToday(today: string | null): void {
  academicTodayIso = today && /^\d{4}-\d{2}-\d{2}$/.test(today) ? today : null;
}

/** Tanggal hari ini menurut konteks sekolah; fallback tanggal perangkat bila offline. */
export function academicToday(): string {
  return academicTodayIso ?? localDateIso();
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

export type AttendanceStatus = 'no_session' | 'draft' | 'done';

export interface TodayClassItem {
  class_id: string;
  class: string;
  subject_id: string | null;
  start: string;
  end: string;
  room: string | null;
  attendance_status?: AttendanceStatus;
  session_id?: string | null;
  attendance_href?: string;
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

export interface DraftSessionItem {
  id: string;
  class_id: string;
  class: string;
  date: string;
}

export interface PendingGradingItem {
  id: string;
  title: string;
  class: string;
  students: number;
  graded: number;
  remaining: number;
  percent: number;
  created_at: string | null;
}

export interface AttentionStudentItem {
  assessment_id: string;
  assessment_title: string;
  subject_id: string | null;
  subject_name: string | null;
  class_id: string;
  class_name: string;
  student_id: string;
  student_name: string;
  score: number;
  max_score: number | null;
  passing_grade: number;
}

export interface TeacherDashboardPayload {
  context: AcademicContext | null;
  today_classes: TodayClassItem[];
  draft_sessions: DraftSessionItem[];
  pending_grading: PendingGradingItem[];
  attention_students: AttentionStudentItem[];
  unread_notifications: number;
  next_lesson: NextLesson | null;
  config: TeacherDashboardConfig;
  /** Server mengembalikan null (mis. guru baru) — tampilkan empty state, bukan skeleton. */
  empty: boolean;
  /** Data berasal dari cache perangkat karena jaringan gagal/offline. */
  fromCache: boolean;
  /** Epoch ms sinkronisasi terakhir yang berhasil. */
  syncedAt: number | null;
}

/** Kode error API yang menandakan sesi perlu login ulang (bukan masalah jaringan). */
export function isAuthError(err: unknown): boolean {
  const code = (err as { code?: unknown } | null)?.code;
  return (
    code === 'TOKEN_INVALID' ||
    code === 'TOKEN_EXPIRED' ||
    code === 'UNAUTHENTICATED' ||
    code === 'INVALID_CREDENTIALS' ||
    code === 'BAD_CREDENTIALS'
  );
}

function _text(value: unknown): string | null {
  return typeof value === 'string' && value.length > 0 ? value : null;
}

function normalizeAcademicContext(raw: unknown): AcademicContext {
  const src = raw && typeof raw === 'object' ? (raw as Record<string, unknown>) : {};
  return {
    schoolId: String(src.schoolId ?? src.school_id ?? ''),
    schoolName: String(src.schoolName ?? src.school_name ?? ''),
    timezone: String(src.timezone ?? ''),
    academicYearId: _text(src.academicYearId ?? src.academic_year_id),
    academicYearName: _text(src.academicYearName ?? src.academic_year_name),
    academicYearStart: _text(src.academicYearStart ?? src.academic_year_start),
    academicYearEnd: _text(src.academicYearEnd ?? src.academic_year_end),
    academicYearIsActive: Boolean(src.academicYearIsActive ?? src.academic_year_is_active),
    semesterId: _text(src.semesterId ?? src.semester_id),
    semesterName: _text(src.semesterName ?? src.semester_name),
    semesterStart: _text(src.semesterStart ?? src.semester_start),
    semesterEnd: _text(src.semesterEnd ?? src.semester_end),
    semesterIsActive: Boolean(src.semesterIsActive ?? src.semester_is_active),
    today: String(src.today ?? ''),
    localTime: String(src.localTime ?? src.local_time ?? ''),
    nowMinutes: Number(src.nowMinutes ?? src.now_minutes ?? 0),
    weekday: Number(src.weekday ?? 0),
  };
}

function _asRecord(value: unknown): Record<string, unknown> | null {
  return value && typeof value === 'object' && !Array.isArray(value)
    ? (value as Record<string, unknown>)
    : null;
}

function _num(value: unknown, fallback = 0): number {
  const n = Number(value);
  return Number.isFinite(n) ? n : fallback;
}

function normalizeDashboardConfig(raw: unknown): TeacherDashboardConfig {
  const src = _asRecord(raw) ?? {};
  const config: TeacherDashboardConfig = {
    refresh_seconds: _num(src.refresh_seconds),
    lead_minutes: _num(src.lead_minutes),
    lookahead_days: _num(src.lookahead_days),
  };
  const passing = _num(src.passing_grade, NaN);
  if (Number.isFinite(passing)) config.passing_grade = passing;
  return config;
}

function normalizeTodayClass(raw: unknown): TodayClassItem | null {
  const src = _asRecord(raw);
  if (!src) return null;
  const classId = _text(src.class_id ?? src.classId);
  const className = _text(src.class ?? src.class_name ?? src.className);
  if (!classId || !className) return null;
  const sessionId = _text(src.session_id ?? src.sessionId);
  const rawStatus = src.attendance_status ?? src.attendanceStatus;
  const attendance_status: AttendanceStatus =
    rawStatus === 'no_session' || rawStatus === 'draft' || rawStatus === 'done'
      ? rawStatus
      : sessionId
        ? 'draft'
        : 'no_session';
  const href =
    _text(src.attendance_href ?? src.attendanceHref) ??
    `/attendance?classId=${encodeURIComponent(classId)}`;
  return {
    class_id: classId,
    class: className,
    subject_id: _text(src.subject_id ?? src.subjectId),
    start: _text(src.start) ?? '',
    end: _text(src.end) ?? '',
    room: _text(src.room),
    attendance_status,
    session_id: sessionId,
    attendance_href: href,
  };
}

function normalizeDraftSession(raw: unknown): DraftSessionItem | null {
  const src = _asRecord(raw);
  if (!src) return null;
  const id = _text(src.id);
  const classId = _text(src.class_id ?? src.classId);
  const className = _text(src.class ?? src.class_name);
  const date = _text(src.date ?? src.session_date);
  if (!id || !classId || !className || !date) return null;
  return { id, class_id: classId, class: className, date };
}

function normalizePendingGrading(raw: unknown): PendingGradingItem | null {
  const src = _asRecord(raw);
  if (!src) return null;
  const id = _text(src.id);
  const title = _text(src.title);
  const className = _text(src.class ?? src.class_name);
  if (!id || !title || !className) return null;
  const students = Math.max(0, Math.round(_num(src.students)));
  const graded = Math.max(0, Math.min(students, Math.round(_num(src.graded))));
  const remaining = Math.max(0, Math.round(_num(src.remaining, Math.max(students - graded, 0))));
  const percent = Math.max(
    0,
    Math.min(100, Math.round(_num(src.percent, students > 0 ? (graded / students) * 100 : 0))),
  );
  const createdAt = _text(src.created_at ?? src.createdAt);
  return { id, title, class: className, students, graded, remaining, percent, created_at: createdAt };
}

function normalizeAttentionStudent(raw: unknown, fallbackKkm: number): AttentionStudentItem | null {
  const src = _asRecord(raw);
  if (!src) return null;
  const assessmentId = _text(src.assessment_id ?? src.assessmentId);
  const assessmentTitle = _text(src.assessment_title ?? src.assessmentTitle);
  const studentId = _text(src.student_id ?? src.studentId);
  const studentName = _text(src.student_name ?? src.studentName);
  if (!assessmentId || !assessmentTitle || !studentId || !studentName) return null;
  const maxScoreRaw = _asRecord(src)?.max_score ?? src.maxScore;
  const maxScore = maxScoreRaw === null || maxScoreRaw === undefined ? NaN : _num(maxScoreRaw, NaN);
  return {
    assessment_id: assessmentId,
    assessment_title: assessmentTitle,
    subject_id: _text(src.subject_id ?? src.subjectId),
    subject_name: _text(src.subject_name ?? src.subjectName),
    class_id: _text(src.class_id ?? src.classId) ?? '',
    class_name: _text(src.class_name ?? src.className) ?? '',
    student_id: studentId,
    student_name: studentName,
    score: _num(src.score),
    max_score: Number.isFinite(maxScore) ? maxScore : null,
    passing_grade: _num(src.passing_grade ?? src.passingGrade, fallbackKkm),
  };
}

function normalizeNextLesson(raw: unknown): NextLesson | null {
  const src = _asRecord(raw);
  if (!src) return null;
  const href = _text(src.href);
  const slotId = _text(src.slot_id ?? src.slotId);
  const start = _text(src.start);
  const end = _text(src.end);
  if (!href || !slotId || !start || !end) return null;
  return {
    state: src.state === 'ongoing' ? 'ongoing' : 'upcoming',
    slot_id: slotId,
    class_id: String(src.class_id ?? src.classId ?? ''),
    class_name: String(src.class_name ?? src.className ?? ''),
    subject_id: _text(src.subject_id ?? src.subjectId),
    subject_name: _text(src.subject_name ?? src.subjectName),
    room: _text(src.room),
    day_of_week: _num(src.day_of_week ?? src.dayOfWeek),
    date: String(src.date ?? ''),
    day_offset: _num(src.day_offset ?? src.dayOffset),
    start,
    end,
    minutes_until: _num(src.minutes_until ?? src.minutesUntil),
    minutes_left: _num(src.minutes_left ?? src.minutesLeft),
    starting_soon: Boolean(src.starting_soon ?? src.startingSoon),
    lead_minutes: _num(src.lead_minutes ?? src.leadMinutes),
    session_id: _text(src.session_id ?? src.sessionId),
    href,
  };
}

function emptyDashboardPayload(): TeacherDashboardPayload {
  return {
    context: null,
    today_classes: [],
    draft_sessions: [],
    pending_grading: [],
    attention_students: [],
    unread_notifications: 0,
    next_lesson: null,
    config: { refresh_seconds: 0, lead_minutes: 0, lookahead_days: 0 },
    empty: true,
    fromCache: false,
    syncedAt: null,
  };
}

function normalizeTeacherDashboard(raw: Record<string, unknown>): TeacherDashboardPayload {
  const config = normalizeDashboardConfig(raw.config);
  const fallbackKkm = config.passing_grade ?? 0;
  const contextRaw = _asRecord(raw.context);
  const today = Array.isArray(raw.today_classes)
    ? raw.today_classes.map(normalizeTodayClass).filter((x): x is TodayClassItem => x !== null)
    : [];
  const drafts = Array.isArray(raw.draft_sessions)
    ? raw.draft_sessions.map(normalizeDraftSession).filter((x): x is DraftSessionItem => x !== null)
    : [];
  const pending = Array.isArray(raw.pending_grading)
    ? raw.pending_grading.map(normalizePendingGrading).filter((x): x is PendingGradingItem => x !== null)
    : [];
  const attention = Array.isArray(raw.attention_students)
    ? raw.attention_students
        .map((x) => normalizeAttentionStudent(x, fallbackKkm))
        .filter((x): x is AttentionStudentItem => x !== null)
    : [];
  const unread = Math.max(0, Math.round(_num(raw.unread_notifications ?? raw.unreadNotifications)));
  return {
    context: contextRaw ? normalizeAcademicContext(contextRaw) : null,
    today_classes: today,
    draft_sessions: drafts,
    pending_grading: pending,
    attention_students: attention,
    unread_notifications: unread,
    next_lesson: normalizeNextLesson(raw.next_lesson),
    config,
    empty: false,
    fromCache: Boolean(raw.fromCache),
    syncedAt: typeof raw.syncedAt === 'number' ? raw.syncedAt : null,
  };
}

function parseDashboardJson(raw: unknown): { ok: boolean; value: Record<string, unknown> | null } {
  if (typeof raw !== 'string') return { ok: true, value: null };
  const trimmed = raw.trim();
  if (!trimmed || trimmed === 'null') return { ok: true, value: null };
  try {
    const parsed: unknown = JSON.parse(trimmed);
    return { ok: true, value: _asRecord(parsed) };
  } catch {
    // JSON rusak tidak boleh menjatuhkan seluruh beranda; perlakukan sebagai kosong.
    return { ok: false, value: null };
  }
}

/** Konteks akademik efektif dari server (resolusi default + waktu lokal sekolah). */
export async function getAcademicContext(selection?: AcademicContextSelection): Promise<AcademicContext> {
  const sel = selection ?? {};
  const data = await gql<{ academicContext: Record<string, unknown> }>(
    CONFIG as never,
    `query($s: ID, $ay: ID, $m: ID) {
      academicContext(schoolId: $s, academicYearId: $ay, semesterId: $m) {
        schoolId schoolName timezone
        academicYearId academicYearName academicYearStart academicYearEnd academicYearIsActive
        semesterId semesterName semesterStart semesterEnd semesterIsActive
        today localTime nowMinutes weekday
      }
    }`,
    contextVariables(sel),
  );
  return normalizeAcademicContext(data.academicContext);
}

/** Payload dashboard guru: konteks, statistik, pelajaran berikutnya (time-aware), config. */
export async function getTeacherDashboard(selection?: AcademicContextSelection): Promise<TeacherDashboardPayload> {
  const sel = selection ?? getAcademicSelection();
  const cacheKey = `teacher-dashboard:${contextCacheKey(sel)}`;
  try {
    const data = await gql<{ teacherDashboard?: string | null }>(
      CONFIG as never,
      `query($s: ID, $ay: ID, $m: ID) { teacherDashboard(schoolId: $s, academicYearId: $ay, semesterId: $m) }`,
      contextVariables(sel),
    );
    const parsed = parseDashboardJson(data.teacherDashboard);
    if (!parsed.ok) return emptyDashboardPayload();
    if (!parsed.value) return emptyDashboardPayload();
    const payload = normalizeTeacherDashboard(parsed.value);
    const syncedAt = Date.now();
    payload.syncedAt = syncedAt;
    payload.fromCache = false;
    writeCache(cacheKey, payload);
    return payload;
  } catch (err) {
    if (isAuthError(err)) throw err;
    const hit = readCache<TeacherDashboardPayload>(cacheKey);
    const cachedRaw = hit ? _asRecord(hit.value) : null;
    if (hit && cachedRaw) {
      return {
        ...normalizeTeacherDashboard(cachedRaw),
        empty: Boolean(cachedRaw.empty),
        fromCache: true,
        syncedAt: hit.cachedAt,
      };
    }
    throw err;
  }
}

/** Kelas hari ini milik guru (dari teacherDashboard) untuk auto-buka presensi. */
export async function getTeacherTodayClasses(selection?: AcademicContextSelection): Promise<TodayClassItem[]> {
  try {
    const payload = await getTeacherDashboard(selection);
    return payload.today_classes;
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

let academicClockMinutes: number | null = null;

/** Simpan jam lokal sekolah dari konteks server (dipakai helper waktu tanpa hardcode zona). */
export function setAcademicClock(nowMinutes: number | null): void {
  academicClockMinutes = nowMinutes;
}

function localNowMinutes(): number {
  const now = new Date();
  return now.getHours() * 60 + now.getMinutes();
}

/** Slot jadwal yang sedang berlangsung pada jam sekolah (null bila di luar jam pelajaran). */
export function findCurrentClass(
  todayClasses: TodayClassItem[],
  nowMinutes = academicClockMinutes ?? localNowMinutes(),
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
export interface Subject { id: string; name: string; code?: string; isActive?: boolean }
export interface AcademicYear { id: string; name: string; isActive: boolean; startDate?: string | null; endDate?: string | null }
export interface Semester { id: string; name: string; isActive: boolean; academicYearId?: string; startDate?: string | null; endDate?: string | null }
export interface TeacherDirectoryItem { id: string; userId: string; fullName: string }

export async function getSchools(): Promise<School[]> {
  const data = await gql<{ schools: School[] }>(CONFIG as never, `query { schools { id name code } }`);
  return data.schools ?? [];
}

export async function getSubjects(): Promise<Subject[]> {
  const data = await gql<{ subjects: Subject[] }>(CONFIG as never, `query { subjects { id name code isActive } }`);
  return data.subjects ?? [];
}

export async function getAcademicYears(schoolId?: string | null): Promise<AcademicYear[]> {
  const data = await gql<{ academicYears: AcademicYear[] }>(
    CONFIG as never,
    `query($s: ID) { academicYears(schoolId: $s) { id name isActive startDate endDate } }`,
    { s: schoolId || null },
  );
  return data.academicYears ?? [];
}

export async function getSemesters(academicYearId: string): Promise<Semester[]> {
  const data = await gql<{ semesters: Semester[] }>(
    CONFIG as never,
    `query($id: ID!) { semesters(academicYearId: $id) { id academicYearId name isActive startDate endDate } }`,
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
  attachmentUrl?: string | null;
}

export async function getAssignments(): Promise<AssignmentItem[]> {
  const data = await gql<{ assignments: AssignmentItem[] }>(
    CONFIG as never,
    `query { assignments { id classId subjectId title description dueAt maxScore status attachmentUrl } }`,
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


// ── Master data dari mobile (kelas/mapel/jadwal/TA/semester) ──────────────
export async function createClass(input: {
  name: string; academicYearId: string; capacity?: number; homeroomTeacherId?: string | null;
}): Promise<string> {
  const data = await gql<{ createClass: { id: string } }>(
    CONFIG as never,
    `mutation($n: String!, $ay: ID!, $cap: Int!, $ht: ID) { createClass(name: $n, academicYearId: $ay, capacity: $cap, homeroomTeacherId: $ht) { id } }`,
    { n: input.name, ay: input.academicYearId, cap: input.capacity ?? 32, ht: input.homeroomTeacherId || null },
  );
  return data.createClass.id;
}

export async function updateClass(input: {
  classId: string; name?: string; capacity?: number; homeroomTeacherId?: string | null;
}): Promise<void> {
  await gql(CONFIG as never, `mutation($id: ID!, $n: String, $cap: Int, $ht: ID) { updateClass(classId: $id, name: $n, capacity: $cap, homeroomTeacherId: $ht) }`, {
    id: input.classId, n: input.name ?? null, cap: input.capacity ?? null, ht: input.homeroomTeacherId ?? null,
  });
}

export async function deleteClass(classId: string): Promise<void> {
  await gql(CONFIG as never, `mutation($id: ID!) { deleteClass(classId: $id) }`, { id: classId });
}

export async function createSubject(code: string, name: string): Promise<string> {
  const data = await gql<{ createSubject: { id: string } }>(
    CONFIG as never,
    `mutation($c: String!, $n: String!) { createSubject(code: $c, name: $n) { id } }`,
    { c: code, n: name },
  );
  return data.createSubject.id;
}

export async function updateSubject(input: { subjectId: string; name?: string; isActive?: boolean }): Promise<void> {
  await gql(CONFIG as never, `mutation($id: ID!, $n: String, $a: Boolean) { updateSubject(subjectId: $id, name: $n, isActive: $a) }`, {
    id: input.subjectId, n: input.name ?? null, a: input.isActive ?? null,
  });
}

export async function createAcademicYear(name: string, isActive: boolean): Promise<string> {
  const data = await gql<{ createAcademicYear: { id: string } }>(
    CONFIG as never,
    `mutation($n: String!, $a: Boolean!) { createAcademicYear(name: $n, isActive: $a) { id } }`,
    { n: name, a: isActive },
  );
  return data.createAcademicYear.id;
}

export async function createSemester(academicYearId: string, name: string, isActive: boolean): Promise<string> {
  const data = await gql<{ createSemester: { id: string } }>(
    CONFIG as never,
    `mutation($ay: ID!, $n: String!, $a: Boolean!) { createSemester(academicYearId: $ay, name: $n, isActive: $a) { id } }`,
    { ay: academicYearId, n: name, a: isActive },
  );
  return data.createSemester.id;
}

export async function createTimetableSlot(input: {
  classId: string; dayOfWeek: number; startTime: string; endTime: string;
  subjectId?: string | null; teacherId?: string | null; room?: string | null;
}): Promise<string> {
  const data = await gql<{ createTimetableSlot: { id: string } }>(
    CONFIG as never,
    `mutation($cid: ID!, $d: Int!, $s: String!, $e: String!, $sub: ID, $tid: ID, $r: String) {
      createTimetableSlot(classId: $cid, dayOfWeek: $d, startTime: $s, endTime: $e, subjectId: $sub, teacherId: $tid, room: $r) { id }
    }`,
    {
      cid: input.classId, d: input.dayOfWeek, s: input.startTime, e: input.endTime,
      sub: input.subjectId || null, tid: input.teacherId || null, r: input.room || null,
    },
  );
  return data.createTimetableSlot.id;
}

export async function deleteTimetableSlot(slotId: string): Promise<void> {
  await gql(CONFIG as never, `mutation($id: ID!) { deleteTimetableSlot(slotId: $id) }`, { id: slotId });
}

// ── Geofence per kelas + status consent suara (baca; tulis hanya kelas sendiri) ──
export interface ClassGeofence {
  classId: string;
  className: string;
  roomName: string | null;
  latitude: number | null;
  longitude: number | null;
  radiusM: number | null;
}

export interface GeofenceSettings {
  schoolId: string;
  schoolName: string;
  latitude: number | null;
  longitude: number | null;
  radiusM: number | null;
  classes: ClassGeofence[];
}

export async function getGeofenceSettings(schoolId: string): Promise<GeofenceSettings> {
  const data = await gql<{ attendanceGeofenceSettings: GeofenceSettings }>(
    CONFIG as never,
    `query($s: ID!) { attendanceGeofenceSettings(schoolId: $s) { schoolId schoolName latitude longitude radiusM classes { classId className roomName latitude longitude radiusM } } }`,
    { s: schoolId },
  );
  return data.attendanceGeofenceSettings;
}

export async function setClassGeofence(input: {
  classId: string; roomName?: string | null; latitude?: number | null; longitude?: number | null; radiusM?: number | null;
}): Promise<ClassGeofence> {
  const data = await gql<{ setClassGeofence: ClassGeofence }>(
    CONFIG as never,
    `mutation($cid: ID!, $room: String, $lat: Float, $lng: Float, $r: Int) {
      setClassGeofence(classId: $cid, roomName: $room, latitude: $lat, longitude: $lng, radiusM: $r) { classId className roomName latitude longitude radiusM }
    }`,
    { cid: input.classId, room: input.roomName ?? null, lat: input.latitude ?? null, lng: input.longitude ?? null, r: input.radiusM ?? null },
  );
  return data.setClassGeofence;
}

export interface VoiceConsentStatus { consented: boolean; policyVersion: string | null; acceptedAt: string | null }

export async function getVoiceConsent(schoolId: string): Promise<VoiceConsentStatus> {
  const data = await gql<{ attendanceVoiceConsent: VoiceConsentStatus }>(
    CONFIG as never,
    `query($s: ID!) { attendanceVoiceConsent(schoolId: $s) { consented policyVersion acceptedAt } }`,
    { s: schoolId },
  );
  return data.attendanceVoiceConsent;
}

// ── Kode aktivasi siswa (wali kelas menerbitkan dari mobile) ───────────────
export async function issueStudentActivationCode(studentId: string): Promise<string> {
  const data = await gql<{ issueActivationCode: { code: string; role: string } }>(
    CONFIG as never,
    `mutation($sid: ID!) { issueActivationCode(role: "student", studentId: $sid) { code role } }`,
    { sid: studentId },
  );
  return data.issueActivationCode.code;
}
