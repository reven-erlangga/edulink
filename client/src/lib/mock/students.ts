/**
 * Mock data — SISWA.
 *
 * ⚠️ DATA PALSU untuk slicing UI. Dihapus saat backend siap (plans/06 Fase 2).
 * Aturan: NIS unik per organization (bukan per sekolah) — plans/09 US-10.
 */

export type StudentStatus = 'aktif' | 'nonaktif' | 'lulus' | 'pindah' | 'keluar';

export interface StudentMock {
  id: string;
  nis: string;
  fullName: string;
  gender: 'L' | 'P';
  birthDate: string;
  classId: string;
  className: string;
  status: StudentStatus;
  phone?: string;
  address?: string;
  guardianName?: string;
  enrolledAt: string;
  /** Ringkasan — di backend nyata dihitung dari tabel lain, bukan disimpan. */
  attendanceRate?: number;
  averageScore?: number;
  unpaidBills?: number;
}

export interface ClassOption {
  id: string;
  name: string;
  level: string;
  studentCount: number;
}

const FIRST_NAMES_L = [
  'Bagas', 'Rizky', 'Dimas', 'Fajar', 'Ilham', 'Yoga', 'Aditya', 'Farhan',
  'Galih', 'Hendra', 'Irfan', 'Joko', 'Kevin', 'Lutfi', 'aldi', 'Rangga',
];
const FIRST_NAMES_P = [
  'Sinta', 'Dewi', 'Ratna', 'Putri', 'Ayu', 'Maya', 'Intan', 'Wulan',
  'Fitri', 'Nadia', 'Salsa', 'Kirana', 'Belinda', 'Citra', 'Dian', 'Eka',
];
const LAST_NAMES = [
  'Pratama', 'Kusuma', 'Santoso', 'Wijaya', 'Saputra', 'Nugroho', 'Hidayat',
  'Ramadhan', 'Saputra', 'Setiawan', 'Gunawan', 'Halim', 'Siregar', 'Nasution',
];

function pick<T>(arr: T[], seed: number): T {
  return arr[seed % arr.length]!;
}

/** 32 siswa kelas VII-A + beberapa kelas lain (ringkas, untuk dropdown). */
function buildStudents(): StudentMock[] {
  const out: StudentMock[] = [];
  for (let i = 0; i < 32; i++) {
    const male = i % 2 === 0;
    const first = male ? pick(FIRST_NAMES_L, i * 3 + 1) : pick(FIRST_NAMES_P, i * 5 + 2);
    const status: StudentStatus = i === 30 ? 'nonaktif' : 'aktif';
    out.push({
      id: `sw-${String(i + 1).padStart(3, '0')}`,
      nis: `262700${String(i + 1).padStart(2, '0')}`,
      fullName: `${first} ${pick(LAST_NAMES, i * 7 + 3)}`,
      gender: male ? 'L' : 'P',
      birthDate: `${String((i % 27) + 1).padStart(2, '0')}/${String((i % 12) + 1).padStart(2, '0')}/2014`,
      classId: 'kls-7a',
      className: 'VII-A',
      status,
      phone: `0812${String(34560000 + i * 137).slice(0, 8)}`,
      guardianName: `${pick(['H.', 'Hj.', 'Bpk.', 'Ibu.'], i)} ${pick(LAST_NAMES, i * 11 + 5)}`,
      enrolledAt: '15/07/2026',
      attendanceRate: status === 'aktif' ? 88 + ((i * 13) % 12) : undefined,
      averageScore: status === 'aktif' ? 72 + ((i * 17) % 26) : undefined,
      unpaidBills: status === 'aktif' && i % 6 === 0 ? 1 : 0,
    });
  }
  return out;
}

export const STUDENTS_MOCK: StudentMock[] = buildStudents();

export const CLASSES_MOCK: ClassOption[] = [
  { id: 'kls-7a', name: 'VII-A', level: 'VII', studentCount: 32 },
  { id: 'kls-7b', name: 'VII-B', level: 'VII', studentCount: 31 },
  { id: 'kls-8a', name: 'VIII-A', level: 'VIII', studentCount: 30 },
  { id: 'kls-9a', name: 'IX-A', level: 'IX', studentCount: 33 },
];

export const STUDENT_STATUS_LABEL: Record<StudentStatus, string> = {
  aktif: 'Aktif',
  nonaktif: 'Nonaktif',
  lulus: 'Lulus',
  pindah: 'Pindah',
  keluar: 'Keluar',
};

export const STUDENT_STATUS_TONE: Record<StudentStatus, 'success' | 'warning' | 'info' | 'neutral'> = {
  aktif: 'success',
  nonaktif: 'warning',
  lulus: 'info',
  pindah: 'neutral',
  keluar: 'neutral',
};
