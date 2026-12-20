/**
 * Mock data untuk slicing UI.
 *
 * ⚠️ INI DATA PALSU — untuk slicing visual saja. Akan dihapus begitu backend
 * (plans/06 Fase 1) siap. Tidak ada satu pun angka di sini yang boleh dianggap
 * sebagai angka bisnis (plans/07) atau batas kuota (plans/17).
 *
 * Aturan saat mengganti dengan data asli:
 * - Ambil dari GraphQL di `.astro` frontmatter, teruskan sebagai props.
 * - JANGAN menaruh nilai default bisnis di sini.
 * - JANGAN biarkan komponen melakukan fetching sendiri.
 */

export type AttendanceStatus = 'hadir' | 'izin' | 'sakit' | 'alpa' | 'terlambat';

export interface StatItem {
  label: string;
  value: number;
  delta?: number;
  breakdown?: { label: string; value: number; tone?: 'default' | 'muted' }[];
  progress?: number;
  icon: 'students' | 'teachers' | 'classes' | 'reports';
}

export interface EnrollmentSeries {
  label: string;
  active: number;
  inactive: number;
}

export interface AttendanceSlice {
  label: string;
  value: number;
  tone: 'brand' | 'success' | 'warning' | 'danger' | 'info' | 'accent';
}

export interface FeeSeries {
  label: string;
  collected: number;
  outstanding: number;
}

export interface SubjectStat {
  label: string;
  value: number;
  tone: 'brand' | 'success' | 'warning' | 'danger' | 'info' | 'accent' | 'violet';
}

export interface DashboardMock {
  greeting: {
    userName: string;
    role: string;
    period: string;
    updatedAt: string;
  };
  alert: { tone: 'success' | 'info' | 'warning' | 'danger'; message: string };
  stats: StatItem[];
  enrollment: EnrollmentSeries[];
  attendance: {
    slices: AttendanceSlice[];
    total: number;
    tabs: { value: string; label: string; count?: number }[];
  };
  fees: FeeSeries[];
  feeSummary: {
    label: string;
    value: string;
    delta?: number;
    positiveIsGood?: boolean;
    trend?: number[];
  }[];
  subjects: SubjectStat[];
  leaveRequests: {
    id: string;
    name: string;
    role: string;
    type: 'Izin' | 'Sakit' | 'Cuti';
    dateRange: string;
    submittedAt: string;
  }[];
  noticeBoard: {
    id: string;
    title: string;
    author: string;
    postedAt: string;
    ageDays: number;
    icon: 'announcements' | 'grades' | 'calendar' | 'content' | 'bell';
  }[];
  activity: {
    id: string;
    name: string;
    title: string;
    subtitle: string;
    time: string;
  }[];
  todo: {
    id: string;
    label: string;
    meta: string;
    status: 'pending' | 'in_progress' | 'done' | 'blocked';
  }[];
  quickLinks: {
    label: string;
    href: string;
    icon: 'attendance' | 'calendar' | 'grades' | 'billing' | 'announcements' | 'reports' | 'content';
    tone: 'brand' | 'success' | 'warning' | 'danger' | 'info' | 'accent' | 'violet';
  }[];
  upcomingEvents: {
    id: string;
    title: string;
    date: string;
    time?: string;
    accent: 'brand' | 'success' | 'warning' | 'danger' | 'info';
    attendeeCount: number;
  }[];
}

/**
 * Data mock dashboard admin sekolah.
 * Angka sengaja dibuat realistis untuk satu sekolah menengah (plans/01 §1.6).
 */
export const DASHBOARD_MOCK: DashboardMock = {
  greeting: {
    userName: 'Herald Wijaya',
    role: 'Admin Sekolah',
    period: 'Semester Ganjil 2026/2027',
    updatedAt: 'Diperbarui 15 Oktober 2026',
  },

  alert: {
    tone: 'success',
    message: 'Pembayaran SPP Oktober telah lunas untuk 3.487 dari 3.654 siswa.',
  },

  // plans/18 §18.3 S-1: siswa, absensi, tunggakan
  stats: [
    {
      label: 'Total Siswa',
      value: 3654,
      delta: 1.2,
      breakdown: [
        { label: 'Aktif', value: 3643 },
        { label: 'Tidak aktif', value: 11, tone: 'muted' },
      ],
      progress: 99.7,
      icon: 'students',
    },
    {
      label: 'Total Guru',
      value: 284,
      delta: 0.8,
      breakdown: [
        { label: 'Aktif', value: 254 },
        { label: 'Tidak aktif', value: 30, tone: 'muted' },
      ],
      progress: 89.4,
      icon: 'teachers',
    },
    {
      label: 'Kelas Aktif',
      value: 162,
      delta: 2.1,
      breakdown: [
        { label: 'Aktif', value: 161 },
        { label: 'Tidak aktif', value: 1, tone: 'muted' },
      ],
      progress: 99.4,
      icon: 'classes',
    },
    {
      label: 'Mata Pelajaran',
      value: 82,
      delta: -0.4,
      breakdown: [
        { label: 'Aktif', value: 81 },
        { label: 'Nonaktif', value: 1, tone: 'muted' },
      ],
      progress: 98.8,
      icon: 'reports',
    },
  ],

  enrollment: [
    { label: 'Agt', active: 3120, inactive: 410 },
    { label: 'Sep', active: 2980, inactive: 380 },
    { label: 'Okt', active: 2850, inactive: 350 },
    { label: 'Nov', active: 2900, inactive: 370 },
    { label: 'Des', active: 2400, inactive: 300 },
    { label: 'Jan', active: 3100, inactive: 400 },
    { label: 'Feb', active: 3050, inactive: 390 },
    { label: 'Mar', active: 3180, inactive: 420 },
    { label: 'Apr', active: 3120, inactive: 410 },
    { label: 'Mei', active: 3050, inactive: 400 },
    { label: 'Jun', active: 3200, inactive: 430 },
    { label: 'Jul', active: 3643, inactive: 11 },
  ],

  attendance: {
    tabs: [
      { value: 'students', label: 'Siswa' },
      { value: 'teachers', label: 'Guru' },
      { value: 'staff', label: 'Staf' },
    ],
    total: 3654,
    slices: [
      { label: 'Hadir', value: 3610, tone: 'brand' },
      { label: 'Izin', value: 28, tone: 'info' },
      { label: 'Sakit', value: 1, tone: 'warning' },
      { label: 'Alpa', value: 44, tone: 'danger' },
      { label: 'Terlambat', value: 12, tone: 'accent' },
    ],
  },

  fees: [
    { label: 'Jul', collected: 28_500_000, outstanding: 3_200_000 },
    { label: 'Agt', collected: 31_000_000, outstanding: 2_800_000 },
    { label: 'Sep', collected: 30_200_000, outstanding: 3_000_000 },
    { label: 'Okt', collected: 32_100_000, outstanding: 2_600_000 },
    { label: 'Nov', collected: 30_800_000, outstanding: 2_900_000 },
    { label: 'Des', collected: 26_400_000, outstanding: 3_400_000 },
  ],

  feeSummary: [
    {
      label: 'Total Tagihan Terkumpul',
      value: 'Rp 32.100.000',
      delta: 1.2,
      positiveIsGood: true,
      trend: [28, 30, 29, 31, 30, 32],
    },
    {
      label: 'Denda Sammel s.d. Hari Ini',
      value: 'Rp 456.400',
      delta: 1.5,
      positiveIsGood: false,
      trend: [200, 260, 310, 380, 420, 456],
    },
    {
      label: 'Siswa Belum Bayar',
      value: '545',
      delta: 1.5,
      positiveIsGood: false,
      trend: [700, 660, 620, 590, 560, 545],
    },
    {
      label: 'Total Tunggakan',
      value: 'Rp 2.600.000',
      delta: 1.5,
      positiveIsGood: false,
      trend: [3.4, 3.2, 3.1, 2.9, 2.7, 2.6],
    },
  ],

  subjects: [
    { label: 'Matematika', value: 92, tone: 'brand' },
    { label: 'Fisika', value: 78, tone: 'accent' },
    { label: 'Kimia', value: 85, tone: 'info' },
    { label: 'Biologi', value: 71, tone: 'success' },
    { label: 'Bahasa Indonesia', value: 88, tone: 'warning' },
    { label: 'Bahasa Inggris', value: 64, tone: 'danger' },
    { label: 'Informatika', value: 82, tone: 'violet' },
  ],

  leaveRequests: [
    {
      id: 'lv-1',
      name: 'James Prawira',
      role: 'Guru Fisika',
      type: 'Izin',
      dateRange: '12 – 13 Okt',
      submittedAt: '12 Okt',
    },
    {
      id: 'lv-2',
      name: 'Hendra Kusuma',
      role: 'Guru Matematika',
      type: 'Sakit',
      dateRange: '17 – 18 Okt',
      submittedAt: '12 Okt',
    },
    {
      id: 'lv-3',
      name: 'Ratna Sari',
      role: 'Guru Bahasa Indonesia',
      type: 'Cuti',
      dateRange: '20 – 24 Okt',
      submittedAt: '13 Okt',
    },
  ],

  noticeBoard: [
    {
      id: 'nb-1',
      title: 'Instruksi Semester Baru',
      author: 'Admin Sekolah',
      postedAt: '11 Okt 2026',
      ageDays: 20,
      icon: 'announcements',
    },
    {
      id: 'nb-2',
      title: 'Program Hari Lingkungan Sekolah',
      author: 'Panitia Osis',
      postedAt: '21 Sep 2026',
      ageDays: 15,
      icon: 'grades',
    },
    {
      id: 'nb-3',
      title: 'Persiapan Ujian Akhir Semester',
      author: 'Wali Kelas',
      postedAt: '13 Sep 2026',
      ageDays: 12,
      icon: 'bell',
    },
    {
      id: 'nb-4',
      title: 'Persiapan Kelas Online',
      author: 'Admin Sekolah',
      postedAt: '24 Sep 2026',
      ageDays: 2,
      icon: 'calendar',
    },
    {
      id: 'nb-5',
      title: 'Jadwal Ujian dibagikan',
      author: 'Panitia Ujian',
      postedAt: '24 Sep 2026',
      ageDays: 6,
      icon: 'content',
    },
  ],

  activity: [
    {
      id: 'ac-1',
      name: 'Sinta Aryani',
      title: 'Juara 1 Kelas "Cendekia"',
      subtitle: 'Prestasi di lomba tingkat sekolah',
      time: '2 jam lalu',
    },
    {
      id: 'ac-2',
      name: 'Bagas Nurcahyo',
      title: 'Partisipasi "Karismatik"',
      subtitle: 'Ikut lombaANTS di sekolah',
      time: '4 jam lalu',
    },
    {
      id: 'ac-3',
      name: 'Dewi Anggraini',
      title: 'Juara 1 "100M"',
      subtitle: 'Juara tingkat sekolah di hari olahraga',
      time: 'Kemarin',
    },
  ],

  todo: [
    {
      id: 'td-1',
      label: 'Ingatkan siswa untuk setor tugas',
      meta: '01:00',
      status: 'done',
    },
    {
      id: 'td-2',
      label: 'Buat agenda untuk staf baru',
      meta: '04:50',
      status: 'in_progress',
    },
    {
      id: 'td-3',
      label: 'Kirim info kelas ke siswa',
      meta: '04:55',
      status: 'pending',
    },
    {
      id: 'td-4',
      label: 'Biaya untuk Mengajar',
      meta: '04:55',
      status: 'pending',
    },
    {
      id: 'td-5',
      label: 'Ingatkan orang tua',
      meta: '05:55',
      status: 'blocked',
    },
  ],

  quickLinks: [
    {
      label: 'Absensi',
      href: '/attendance',
      icon: 'attendance',
      tone: 'brand',
    },
    {
      label: 'Kalender',
      href: '/kalender',
      icon: 'calendar',
      tone: 'success',
    },
    {
      label: 'Agenda',
      href: '/agenda',
      icon: 'content',
      tone: 'warning',
    },
    {
      label: 'Nilai',
      href: '/grades',
      icon: 'grades',
      tone: 'info',
    },
    {
      label: 'Tagihan',
      href: '/tagihan',
      icon: 'billing',
      tone: 'accent',
    },
    {
      label: 'Laporan',
      href: '/laporan',
      icon: 'reports',
      tone: 'violet',
    },
  ],

  upcomingEvents: [
    {
      id: 'ev-1',
      title: 'Rapat Orang Tua & Guru',
      date: '15 Okt 2026',
      time: '09:10 – 10:50',
      accent: 'brand',
      attendeeCount: 12,
    },
    {
      id: 'ev-2',
      title: 'Rapat Staf',
      date: '10 Okt 2026',
      time: '09:10 – 10:50',
      accent: 'info',
      attendeeCount: 24,
    },
    {
      id: 'ev-3',
      title: 'Rapat Libur Sekolah',
      date: '07 – 07 Okt 2026',
      time: '09:10 – 10:50',
      accent: 'danger',
      attendeeCount: 8,
    },
  ],
};