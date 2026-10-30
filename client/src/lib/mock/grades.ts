/**
 * Mock data — PENILAIAN (input nilai massal).
 *
 * ⚠️ DATA PALSU untuk slicing UI. Dihapus saat backend siap (plans/06 Fase 3).
 * Aturan yang divisualkan: nilai 0–max_score, desimal maks 1 angka,
 * autosave + tombol "Selesai" (plans/09 US-22).
 */

export interface AssessmentMock {
  id: string;
  title: string;
  subject: string;
  className: string;
  teacher: string;
  /** Batas atas — validasi `0 ≤ nilai ≤ max_score`. */
  maxScore: number;
  weight?: string;
  dueDate: string;
  /** `draft` = bisa diisi; `done` = sudah ditutup. */
  state: 'draft' | 'done';
}

export interface GradeRow {
  studentId: string;
  nis: string;
  fullName: string;
  /** Nilai tersimpan (undefined = belum diisi). */
  initial?: number;
}

const NAMES = [
  'Bagas Pratama', 'Sinta Aryani', 'Rizky Kusuma', 'Dewi Anggraini', 'Dimas Santoso',
  'Putri Wijaya', 'Fajar Saputra', 'Ayu Nugroho', 'Ilham Hidayat', 'Maya Ramadhan',
  'Yoga Saputra', 'Intan Setiawan', 'Aditya Gunawan', 'Wulan Halim', 'Farhan Siregar',
  'Fitri Nasution', 'Galih Pratama', 'Nadia Kusuma', 'Hendra Santoso', 'Salsa Wijaya',
  'Irfan Saputra', 'Kirana Nugroho', 'Joko Hidayat', 'Belinda Ramadhan',
  'Kevin Saputra', 'Citra Setiawan', 'Lutfi Gunawan', 'Dian Halim',
  'aldi Siregar', 'Eka Nasution', 'Rangga Pratama', 'Ratna Kusuma',
];

export const ASSESSMENTS_MOCK: AssessmentMock[] = [
  {
    id: 'asm-uh1',
    title: 'Ulangan Harian 1 — Aljabar',
    subject: 'Matematika',
    className: 'VII-A',
    teacher: 'Hendra Kusuma, S.Pd.',
    maxScore: 100,
    weight: 'Bobot 20%',
    dueDate: '18/10/2026',
    state: 'draft',
  },
  {
    id: 'asm-tugas1',
    title: 'Tugas 1 — Himpunan',
    subject: 'Matematika',
    className: 'VII-A',
    teacher: 'Hendra Kusuma, S.Pd.',
    maxScore: 50,
    weight: 'Bobot 10%',
    dueDate: '20/10/2026',
    state: 'draft',
  },
  {
    id: 'asm-uts',
    title: 'UTS Semester Ganjil',
    subject: 'Matematika',
    className: 'VII-A',
    teacher: 'Hendra Kusuma, S.Pd.',
    maxScore: 100,
    weight: 'Bobot 30%',
    dueDate: '28/10/2026',
    state: 'draft',
  },
];

export const GRADES_MOCK: GradeRow[] = NAMES.map((fullName, i) => ({
  studentId: `sw-${String(i + 1).padStart(3, '0')}`,
  nis: `262700${String(i + 1).padStart(2, '0')}`,
  fullName,
  // Sebagian sudah terisi, sebagian kosong — untuk state campuran.
  initial: i % 4 === 3 ? undefined : 62 + ((i * 13) % 38),
}));
