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

export interface ChildItem {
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

export interface StudentDash {
  student?: { id: string; fullName: string; nis: string } | null;
  schedule_today: Array<{ subject: string; start: string; end: string; room: string | null }>;
  recent_grades: Array<{ title: string; score: number }>;
  unpaid_bills: Array<{ title: string; due: number; due_date: string | null }>;
}

export const DAY_LABELS: Record<string, string> = {
  '0': 'Senin', '1': 'Selasa', '2': 'Rabu', '3': 'Kamis', '4': 'Jumat', '5': 'Sabtu', '6': 'Minggu',
};

export function dayLabel(d: number | string): string {
  return DAY_LABELS[String(d)] ?? String(d);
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

export async function getMyChildren(): Promise<ChildItem[]> {
  const data = await gql<{ myChildren: ChildItem[] }>(
    CONFIG as never,
    `query { myChildren { id nis fullName } }`,
  );
  return data.myChildren ?? [];
}

export async function getStudentDashboard(): Promise<StudentDash | null> {
  try {
    const data = await gql<{ studentDashboard?: string }>(CONFIG as never, `query { studentDashboard }`);
    return JSON.parse(data.studentDashboard ?? 'null') as StudentDash | null;
  } catch {
    return null;
  }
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

/** Kode peran backend → label tampil Bahasa Indonesia. */
export function roleLabel(role: string): string {
  return ROLE_LABELS[role] ?? role;
}

export async function getClasses(): Promise<Array<{ id: string; name: string }>> {
  return cachedFetch('classes', async () => {
    const data = await gql<{ classes: Array<{ id: string; name: string }> }>(
      CONFIG as never,
      `query { classes { id name } }`,
    );
    return data.classes ?? [];
  });
}

export interface RosterItem {
  id: string;
  nis: string;
  fullName: string;
}

export async function getRoster(classId: string): Promise<RosterItem[]> {
  const data = await gql<{ enrollments: Array<{ studentId: string; studentNis: string; studentName: string }> }>(
    CONFIG as never,
    `query($c: ID!) { enrollments(classId: $c) { studentId studentNis studentName } }`,
    { c: classId },
  );
  return (data.enrollments ?? []).map((e) => ({ id: e.studentId, nis: e.studentNis, fullName: e.studentName }));
}


export type EducationRole = 'student' | 'parent';

/** Mode tampilan education: siswa vs orang tua (tidak dicampur). */
export function resolveEducationRole(me: MeInfo | null): EducationRole | null {
  const roles = new Set((me?.roles ?? []).map((r) => r.role));
  if (roles.has('student') && !roles.has('parent')) return 'student';
  if (roles.has('parent')) return 'parent';
  if (roles.has('student')) return 'student';
  return null;
}

export interface StudentAnalytics {
  student: { id: string; fullName: string; nis: string } | null;
  attendance: { hadir?: number; terlambat?: number; sakit?: number; izin?: number; alpa?: number };
  grades: Array<{ label: string; value: number }>;
  bills: { paid?: number; unpaid?: number; outstanding?: number };
}

export async function getStudentAnalytics(studentId?: string): Promise<StudentAnalytics | null> {
  try {
    const data = await gql<{ studentAnalytics?: string }>(
      CONFIG as never,
      `query($id: ID) { studentAnalytics(studentId: $id) }`,
      { id: studentId ?? null },
    );
    return JSON.parse(data.studentAnalytics ?? 'null') as StudentAnalytics | null;
  } catch {
    return null;
  }
}
