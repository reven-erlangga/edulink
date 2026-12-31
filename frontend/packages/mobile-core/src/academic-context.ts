/**
 * Konteks akademik reusable (sekolah → tahun ajaran → semester) untuk app mobile.
 * Backend (`academicContext` / dashboard) tetap sumber resolusi default & validasi;
 * modul ini hanya menyimpan pilihan eksplisit pengguna + helper variabel filter
 * agar seluruh halaman memakai filter server-side yang sama.
 */
export interface AcademicContext {
  schoolId: string;
  schoolName: string;
  timezone: string;
  academicYearId: string | null;
  academicYearName: string | null;
  academicYearStart: string | null;
  academicYearEnd: string | null;
  academicYearIsActive: boolean;
  semesterId: string | null;
  semesterName: string | null;
  semesterStart: string | null;
  semesterEnd: string | null;
  semesterIsActive: boolean;
  today: string;
  localTime: string;
  nowMinutes: number;
  weekday: number;
}

export interface AcademicContextSelection {
  schoolId?: string;
  academicYearId?: string;
  semesterId?: string;
}

export interface AcademicContextView {
  schoolId: string;
  schoolName: string;
  academicYearId: string | null;
  academicYearName: string | null;
  semesterId: string | null;
  semesterName: string | null;
}

export interface NextLesson {
  state: 'ongoing' | 'upcoming';
  slot_id: string;
  class_id: string;
  class_name: string;
  subject_id: string | null;
  subject_name: string | null;
  room: string | null;
  day_of_week: number;
  date: string;
  day_offset: number;
  start: string;
  end: string;
  minutes_until: number;
  minutes_left: number;
  starting_soon: boolean;
  lead_minutes: number;
  session_id: string | null;
  href: string;
}

export interface TeacherDashboardConfig {
  refresh_seconds: number;
  lead_minutes: number;
  lookahead_days: number;
  passing_grade?: number;
}

const STORAGE_KEY = 'edulink_academic_context';

function cleanSelection(raw: unknown): AcademicContextSelection {
  if (!raw || typeof raw !== 'object') return {};
  const src = raw as Record<string, unknown>;
  const out: AcademicContextSelection = {};
  if (typeof src.schoolId === 'string' && src.schoolId) out.schoolId = src.schoolId;
  if (typeof src.academicYearId === 'string' && src.academicYearId) out.academicYearId = src.academicYearId;
  if (typeof src.semesterId === 'string' && src.semesterId) out.semesterId = src.semesterId;
  return out;
}

export function getAcademicSelection(): AcademicContextSelection {
  if (typeof window === 'undefined') return {};
  try {
    const raw = localStorage.getItem(STORAGE_KEY);
    if (!raw) return {};
    return cleanSelection(JSON.parse(raw));
  } catch {
    return {};
  }
}

export function saveAcademicSelection(selection: AcademicContextSelection): void {
  if (typeof window === 'undefined') return;
  try {
    localStorage.setItem(STORAGE_KEY, JSON.stringify(cleanSelection(selection)));
  } catch {
    /* storage diblokir — sesi tetap jalan dengan default server */
  }
}

export function clearAcademicSelection(): void {
  if (typeof window === 'undefined') return;
  try {
    localStorage.removeItem(STORAGE_KEY);
  } catch {
    /* abaikan */
  }
}

export function selectionFromContext(context: AcademicContext): AcademicContextSelection {
  const selection: AcademicContextSelection = { schoolId: context.schoolId };
  if (context.academicYearId) selection.academicYearId = context.academicYearId;
  if (context.semesterId) selection.semesterId = context.semesterId;
  return selection;
}

/** Variabel GraphQL seragam untuk semua query yang menerima filter konteks. */
export function contextVariables(selection: AcademicContextSelection): {
  s: string | null;
  ay: string | null;
  m: string | null;
} {
  return {
    s: selection.schoolId ?? null,
    ay: selection.academicYearId ?? null,
    m: selection.semesterId ?? null,
  };
}

/** Kunci cache offline yang membedakan tiap kombinasi konteks. */
export function contextCacheKey(selection: AcademicContextSelection): string {
  const s = selection.schoolId ?? '-';
  const ay = selection.academicYearId ?? '-';
  const m = selection.semesterId ?? '-';
  return s === '-' && ay === '-' && m === '-' ? 'all' : `${s}:${ay}:${m}`;
}
