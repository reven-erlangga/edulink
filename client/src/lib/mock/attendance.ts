/**
 * Mock data — SESI ABSENSI HARIAN.
 *
 * ⚠️ DATA PALSU untuk slicing UI. Dihapus saat backend siap (plans/06 Fase 3).
 * Aturan yang divisualkan (bukan dihitung di sini): default semua `hadir`,
 * alasan wajib untuk izin/alpa (plans/09 US-20), sesi terkunci setelah 24 jam.
 */

import type { AttendanceStatus } from './dashboard';

export interface AttendanceRow {
  studentId: string;
  nis: string;
  fullName: string;
  /** Status awal dari sesi tersimpan (kebanyakan hadir). */
  initial: AttendanceStatus;
}

export interface AttendanceSessionMock {
  id: string;
  classId: string;
  className: string;
  homeroomTeacher: string;
  date: string;
  /** `open` = bisa submit; `locked` = lewat 24 jam; `submitted` = sudah dikirim. */
  state: 'open' | 'locked' | 'submitted';
  lockMessage?: string;
  submittedAt?: string;
  submittedBy?: string;
  rows: AttendanceRow[];
}

const PRESET: AttendanceStatus[] = [
  'hadir', 'hadir', 'hadir', 'hadir', 'hadir', 'hadir', 'hadir', 'hadir',
  'hadir', 'hadir', 'izin', 'hadir', 'hadir', 'hadir', 'hadir', 'sakit',
  'hadir', 'hadir', 'hadir', 'hadir', 'hadir', 'hadir', 'hadir', 'hadir',
  'hadir', 'hadir', 'alpa', 'hadir', 'hadir', 'hadir', 'terlambat', 'hadir',
];

const NAMES = [
  'Bagas Pratama', 'Sinta Aryani', 'Rizky Kusuma', 'Dewi Anggraini', 'Dimas Santoso',
  'Putri Wijaya', 'Fajar Saputra', 'Ayu Nugroho', 'Ilham Hidayat', 'Maya Ramadhan',
  'Yoga Saputra', 'Intan Setiawan', 'Aditya Gunawan', 'Wulan Halim', 'Farhan Siregar',
  'Fitri Nasution', 'Galih Pratama', 'Nadia Kusuma', 'Hendra Santoso', 'Salsa Wijaya',
  'Irfan Saputra', 'Kirana Nugroho', 'Joko Hidayat', 'Belinda Ramadhan',
  'Kevin Saputra', 'Citra Setiawan', 'Lutfi Gunawan', 'Dian Halim',
  'aldi Siregar', 'Eka Nasution', 'Rangga Pratama', 'Ratna Kusuma',
];

export const ATTENDANCE_SESSION_MOCK: AttendanceSessionMock = {
  id: 'ses-20261015-7a',
  classId: 'kls-7a',
  className: 'VII-A',
  homeroomTeacher: 'Ratna Sari, S.Pd.',
  date: '15/10/2026',
  state: 'open',
  rows: NAMES.map((fullName, i) => ({
    studentId: `sw-${String(i + 1).padStart(3, '0')}`,
    nis: `262700${String(i + 1).padStart(2, '0')}`,
    fullName,
    initial: PRESET[i] ?? 'hadir',
  })),
};

/** Contoh sesi yang sudah terkunci (>24 jam) — untuk state terkunci. */
export const ATTENDANCE_LOCKED_MOCK: AttendanceSessionMock = {
  ...ATTENDANCE_SESSION_MOCK,
  id: 'ses-20261013-7a',
  date: '13/10/2026',
  state: 'locked',
  lockMessage: 'Sesi 13/10/2026 sudah terkunci (lebih dari 24 jam). Hubungi admin untuk perubahan.',
};

export const ATTENDANCE_STATUS_LABEL: Record<AttendanceStatus, string> = {
  hadir: 'Hadir',
  izin: 'Izin',
  sakit: 'Sakit',
  alpa: 'Alpa',
  terlambat: 'Terlambat',
};
