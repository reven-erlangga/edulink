/**
 * Mock data for Academic Planning, Syllabus, Learning Materials,
 * Assignments & Submissions, Subject Attendance, Discussions, and Parent Monitoring.
 */

export interface SyllabusSession {
  sessionNumber: number;
  title: string;
  targetCompetency: string; // CP / ATP
  learningPlan: string; // RPP ringkas
  datePlanned: string;
  durationMinutes: number;
  status: 'completed' | 'ongoing' | 'planned';
  materialsCount: number;
  hasAssignment: boolean;
}

export interface CourseSyllabus {
  courseId: string;
  courseName: string;
  subjectCode: string;
  gradeLevel: string;
  semester: string;
  academicYear: string;
  teacherName: string;
  totalSessions: number;
  cpDescription: string;
  atpSummary: string;
  sessions: SyllabusSession[];
}

export interface LearningMaterial {
  id: string;
  courseId: string;
  sessionNumber: number;
  title: string;
  summaryText: string;
  referenceLinks: { title: string; url: string }[];
  attachments: { fileName: string; fileSize: string; fileType: 'pdf' | 'docx' | 'slide' }[];
  publishStatus: 'draft' | 'published' | 'scheduled';
  scheduledAt?: string;
  publishedAt?: string;
  authorName: string;
}

export interface Submission {
  id: string;
  studentId: string;
  studentName: string;
  nis: string;
  submittedAt: string;
  fileName: string;
  fileSize: string;
  isLate: boolean;
  score?: number;
  feedback?: string;
  status: 'submitted' | 'late' | 'graded' | 'pending';
}

export interface AssignmentItem {
  id: string;
  courseId: string;
  courseName: string;
  sessionNumber: number;
  title: string;
  instructions: string;
  dueDate: string;
  maxScore: number;
  allowLateSubmission: boolean;
  totalStudents: number;
  submittedCount: number;
  gradedCount: number;
  submissions: Submission[];
}

export interface SubjectAttendanceStudent {
  studentId: string;
  nis: string;
  name: string;
  avatar?: string;
  status: 'H' | 'S' | 'I' | 'A' | 'T'; // Hadir, Sakit, Izin, Alpa, Terlambat
  notes?: string;
}

export interface SubjectAttendanceSession {
  id: string;
  courseName: string;
  className: string;
  subjectCode: string;
  period: string; // e.g. "Jam ke-3 & 4 (08:45 - 10:15)"
  date: string;
  teacherName: string;
  room: string;
  topicTitle: string;
  students: SubjectAttendanceStudent[];
}

export interface DiscussionMessage {
  id: string;
  authorId: string;
  authorName: string;
  role: 'teacher' | 'student';
  avatar?: string;
  createdAt: string;
  content: string;
  likes: number;
  isTeacherAnswer?: boolean;
}

export interface DiscussionThread {
  id: string;
  targetType: 'material' | 'assignment' | 'topic';
  targetTitle: string;
  courseName: string;
  questionTitle: string;
  askedBy: string;
  askedAt: string;
  messages: DiscussionMessage[];
}

export interface ParentChildSummary {
  childId: string;
  childName: string;
  nis: string;
  className: string;
  schoolName: string;
  homeroomTeacher: string;
  todayAttendance: {
    status: 'hadir' | 'sakit' | 'izin' | 'alpa';
    checkInTime: string;
    verifiedBy: string;
  };
  upcomingAssignments: {
    id: string;
    courseName: string;
    title: string;
    dueDate: string;
    status: 'pending' | 'submitted' | 'late';
  }[];
  recentGrades: {
    courseName: string;
    assignmentTitle: string;
    score: number;
    maxScore: number;
    gradedAt: string;
    teacherFeedback: string;
  }[];
  attendanceStats: {
    presentPercent: number;
    hadir: number;
    sakit: number;
    izin: number;
    alpa: number;
  };
}

export const MOCK_COURSE_SYLLABUS: CourseSyllabus = {
  courseId: 'mat-7a',
  courseName: 'Matematika Terapan & Aljabar',
  subjectCode: 'MAT-701',
  gradeLevel: 'Kelas VII (Fase D)',
  semester: 'Ganjil 2026/2027',
  academicYear: '2026/2027',
  teacherName: 'Ratna Sari, M.Pd.',
  totalSessions: 16,
  cpDescription:
    'Peserta didik dapat mengoperasikan secara efisien bilangan bulat, bilangan rasional dan desimal, memahami pecahan berulang, serta menyelesaikan masalah persamaan dan pertidaksamaan linier satu variabel.',
  atpSummary:
    'Alur Tujuan Pembelajaran: (1) Bilangan Bulat & Pecahan Rasional -> (2) Aljabar Dasar & Variabel -> (3) Persamaan Linier Satu Variabel (PLSV) -> (4) Aplikasi Kontekstual & Evaluasi Sumatif.',
  sessions: [
    {
      sessionNumber: 1,
      title: 'Orientasi Perkuliahan, Kontrak Belajar & Bilangan Bulat',
      targetCompetency: 'Memahami konsep bilangan bulat positif dan negatif pada garis bilangan real.',
      learningPlan: 'Diskusi kelompok interaktif, visualisasi garis bilangan, latihan 5 soal diagnostik.',
      datePlanned: '2026-07-21',
      durationMinutes: 90,
      status: 'completed',
      materialsCount: 2,
      hasAssignment: false,
    },
    {
      sessionNumber: 2,
      title: 'Operasi Hitung Penjumlahan & Pengurangan Bilangan Bulat',
      targetCompetency: 'Menganalisis sifat komutatif dan asosiatif operasi penjumlahan.',
      learningPlan: 'Studi kasus transaksi keuangan sederhana dan latihan mandiri terbimbing.',
      datePlanned: '2026-07-28',
      durationMinutes: 90,
      status: 'completed',
      materialsCount: 1,
      hasAssignment: true,
    },
    {
      sessionNumber: 3,
      title: 'Operasi Perkalian & Pembagian Bilangan Bulat',
      targetCompetency: 'Menerapkan aturan perkalian tanda (+/-) dan operasi campuran.',
      learningPlan: 'Eksperimen pemodelan kotak kartu bilangan dan kuis cepat 10 menit.',
      datePlanned: '2026-08-04',
      durationMinutes: 90,
      status: 'completed',
      materialsCount: 2,
      hasAssignment: true,
    },
    {
      sessionNumber: 4,
      title: 'Faktor Persekutuan Terbesar (FPB) & KPK Kontekstual',
      targetCompetency: 'Menyelesaikan permasalahan distribusi logistik dengan FPB & KPK.',
      learningPlan: 'Proyek kelompok pembagian paket donasi bansos dengan faktorisasi prima.',
      datePlanned: '2026-08-11',
      durationMinutes: 90,
      status: 'completed',
      materialsCount: 1,
      hasAssignment: false,
    },
    {
      sessionNumber: 5,
      title: 'Pengantar Pecahan Rasional & Konversi Desimal',
      targetCompetency: 'Mengubah bentuk pecahan biasa ke pecahan desimal berulang.',
      learningPlan: 'Demonstrasi pembagian bersusun dan pengamatan pola desimal.',
      datePlanned: '2026-08-18',
      durationMinutes: 90,
      status: 'completed',
      materialsCount: 3,
      hasAssignment: true,
    },
    {
      sessionNumber: 6,
      title: 'Operasi Hitung Pecahan Biasa dan Campuran',
      targetCompetency: 'Menguasai penyamaan penyebut dan perkalian silang pecahan.',
      learningPlan: 'Pemecahan masalah perbandingan resep masakan dan bahan bangunan.',
      datePlanned: '2026-08-25',
      durationMinutes: 90,
      status: 'completed',
      materialsCount: 1,
      hasAssignment: true,
    },
    {
      sessionNumber: 7,
      title: 'Pengenalan Variabel, Konstanta, dan Suku Aljabar',
      targetCompetency: 'Mengidentifikasi unsur-unsur aljabar dalam konteks nyata.',
      learningPlan: 'Permainan tebak angka misterius berbasis aljabar simbolik.',
      datePlanned: '2026-09-01',
      durationMinutes: 90,
      status: 'completed',
      materialsCount: 2,
      hasAssignment: false,
    },
    {
      sessionNumber: 8,
      title: 'Review Paruh Semester & Penilaian Tengah Semester (PTS)',
      targetCompetency: 'Evaluasi ketercapaian kompetensi Sesi 1 s.d. Sesi 7.',
      learningPlan: 'Ujian Sumatif Tengah Semester berbasis komputer (CBT) dan refleksi.',
      datePlanned: '2026-09-08',
      durationMinutes: 90,
      status: 'completed',
      materialsCount: 1,
      hasAssignment: true,
    },
    {
      sessionNumber: 9,
      title: 'Operasi Penjumlahan & Pengurangan Bentuk Aljabar',
      targetCompetency: 'Menyederhanakan suku-suku sejenis dalam bentuk aljabar linear.',
      learningPlan: 'Latihan pengelompokan balok aljabar dan peer-tutoring antar siswa.',
      datePlanned: '2026-09-15',
      durationMinutes: 90,
      status: 'ongoing',
      materialsCount: 2,
      hasAssignment: true,
    },
    {
      sessionNumber: 10,
      title: 'Perkalian Suku Tunggal dan Distribusi Aljabar',
      targetCompetency: 'Menerapkan sifat distributif a(b + c) pada bentuk polinomial sederhana.',
      learningPlan: 'Modeling luas persegi panjang dengan panjang sisi aljabar.',
      datePlanned: '2026-09-22',
      durationMinutes: 90,
      status: 'planned',
      materialsCount: 1,
      hasAssignment: false,
    },
    {
      sessionNumber: 11,
      title: 'Faktorisasi Bentuk Aljabar Dasar',
      targetCompetency: 'Memfaktorkan bentuk ax + ay dan selisih dua kuadrat.',
      learningPlan: 'Latihan soal berjenjang dan bedah cara cepat.',
      datePlanned: '2026-09-29',
      durationMinutes: 90,
      status: 'planned',
      materialsCount: 1,
      hasAssignment: true,
    },
    {
      sessionNumber: 12,
      title: 'Konsep Persamaan Linier Satu Variabel (PLSV)',
      targetCompetency: 'Menemukan nilai kebenaran kalimat terbuka dan konsep ekuivalensi.',
      learningPlan: 'Simulasi timbangan digital neraca dua lengan.',
      datePlanned: '2026-10-06',
      durationMinutes: 90,
      status: 'planned',
      materialsCount: 2,
      hasAssignment: true,
    },
    {
      sessionNumber: 13,
      title: 'Penyelesaian PLSV dengan Penambahan/Perkalian Kedua Ruas',
      targetCompetency: 'Menyelesaikan solusi PLSV bentuk pecahan dan tanda kurung.',
      learningPlan: 'Studi kasus masalah tarif taksi dan biaya sewa langganan.',
      datePlanned: '2026-10-13',
      durationMinutes: 90,
      status: 'planned',
      materialsCount: 1,
      hasAssignment: false,
    },
    {
      sessionNumber: 14,
      title: 'Pertidaksamaan Linier Satu Variabel (PtLSV)',
      targetCompetency: 'Menyajikan himpunan penyelesaian pertidaksamaan pada garis bilangan.',
      learningPlan: 'Analisis rambu batas muatan jembatan dan batas kecepatan berkendara.',
      datePlanned: '2026-10-20',
      durationMinutes: 90,
      status: 'planned',
      materialsCount: 1,
      hasAssignment: true,
    },
    {
      sessionNumber: 15,
      title: 'Proyek Integratif: Pemodelan Matematika Finansial Remaja',
      targetCompetency: 'Merancang simulasi anggaran mingguan menggunakan PLSV.',
      learningPlan: 'Presentasi kelompok mini-proyek dan pameran karya siswa.',
      datePlanned: '2026-10-27',
      durationMinutes: 90,
      status: 'planned',
      materialsCount: 2,
      hasAssignment: true,
    },
    {
      sessionNumber: 16,
      title: 'Refleksi Akhir Semester & Penilaian Akhir Semester (PAS)',
      targetCompetency: 'Pengukuran ketercapaian akhir Alur Tujuan Pembelajaran (ATP).',
      learningPlan: 'Asesmen sumatif akhir semester komprehensif dan penyusunan portofolio.',
      datePlanned: '2026-11-03',
      durationMinutes: 90,
      status: 'planned',
      materialsCount: 1,
      hasAssignment: true,
    },
  ],
};

export const MOCK_LEARNING_MATERIALS: LearningMaterial[] = [
  {
    id: 'mat-09',
    courseId: 'mat-7a',
    sessionNumber: 9,
    title: 'Modul Lengkap: Penjumlahan & Pengurangan Aljabar Suku Sejenis',
    summaryText:
      'Pada sesi ini kita membahas bagaimana mengidentifikasi suku-suku sejenis dalam ekspresi aljabar. Perhatikan bahwa hanya suku yang memiliki variabel dan pangkat yang persis sama yang dapat dijumlahkan atau dikurangkan koefisiennya.',
    referenceLinks: [
      { title: 'Simulasi Interaktif GeoGebra Aljabar', url: 'https://www.geogebra.org/m/aljabar' },
      { title: 'Video Khan Academy: Combining Like Terms', url: 'https://youtube.com/watch?v=example' },
    ],
    attachments: [
      { fileName: 'Modul-09-Operasi-Aljabar-Suku-Sejenis.pdf', fileSize: '2.4 MB', fileType: 'pdf' },
      { fileName: 'Slide-Presentasi-Sesi-9.pdf', fileSize: '4.8 MB', fileType: 'slide' },
      { fileName: 'Lembar-Kerja-Siswa-Mandiri.docx', fileSize: '412 KB', fileType: 'docx' },
    ],
    publishStatus: 'published',
    publishedAt: '2026-09-15 07:00 WIB',
    authorName: 'Ratna Sari, M.Pd.',
  },
  {
    id: 'mat-10',
    courseId: 'mat-7a',
    sessionNumber: 10,
    title: 'Bahan Ajar: Perkalian Suku Tunggal & Sifat Distributif',
    summaryText:
      'Rangkuman sifat a(b + c) = ab + ac dan permodelan geometri luas bidang. Siswa diharapkan membaca lembar pendahuluan sebelum kelas dimulai.',
    referenceLinks: [
      { title: 'Portal Rumah Belajar Kemdikbud', url: 'https://belajar.kemdikbud.go.id' },
    ],
    attachments: [
      { fileName: 'Handout-Sesi-10-Distributif.pdf', fileSize: '1.8 MB', fileType: 'pdf' },
    ],
    publishStatus: 'scheduled',
    scheduledAt: '2026-09-22 06:30 WIB',
    authorName: 'Ratna Sari, M.Pd.',
  },
  {
    id: 'mat-11',
    courseId: 'mat-7a',
    sessionNumber: 11,
    title: 'Draft Modul: Faktorisasi Aljabar & Selisih Kuadrat',
    summaryText:
      'Draf awal modul pemfaktoran aljabar bentuk selisih kuadrat a^2 - b^2 = (a-b)(a+b). Sedang dalam proses review materi pengayaan.',
    referenceLinks: [],
    attachments: [
      { fileName: 'Draft-Faktorisasi-v1.docx', fileSize: '850 KB', fileType: 'docx' },
    ],
    publishStatus: 'draft',
    authorName: 'Ratna Sari, M.Pd.',
  },
];

export const MOCK_ASSIGNMENTS: AssignmentItem[] = [
  {
    id: 'asg-01',
    courseId: 'mat-7a',
    courseName: 'Matematika Terapan (7-A)',
    sessionNumber: 9,
    title: 'Tugas Mandiri 03: Penyederhanaan Bentuk Aljabar Kompleks',
    instructions:
      'Kerjakan 8 soal latihan pada Lampiran 1 di kertas berpetak. Unggah foto atau scan PDF lembar jawaban yang jelas dan terbaca. Tuliskan nama lengkap dan NIS di sudut kanan atas.',
    dueDate: '2026-09-20 23:59',
    maxScore: 100,
    allowLateSubmission: true,
    totalStudents: 32,
    submittedCount: 29,
    gradedCount: 26,
    submissions: [
      {
        id: 'sub-01',
        studentId: 'std-001',
        studentName: 'Ahmad Fauzi',
        nis: '202607001',
        submittedAt: '2026-09-19 14:32',
        fileName: 'Jawaban_AhmadFauzi_Tugas03.pdf',
        fileSize: '1.2 MB',
        isLate: false,
        score: 95,
        feedback: 'Langkah pengerjaan sangat terstruktur dan teliti. Pertahankan!',
        status: 'graded',
      },
      {
        id: 'sub-02',
        studentId: 'std-002',
        studentName: 'Budi Santoso',
        nis: '202607002',
        submittedAt: '2026-09-20 18:15',
        fileName: 'Tugas_Aljabar_Budi.pdf',
        fileSize: '950 KB',
        isLate: false,
        score: 82,
        feedback: 'Perhatikan nomor 6 pada tanda minus di depan kurung.',
        status: 'graded',
      },
      {
        id: 'sub-03',
        studentId: 'std-003',
        studentName: 'Citra Dewi',
        nis: '202607003',
        submittedAt: '2026-09-21 07:10',
        fileName: 'Scan_Citra_Tugas3.pdf',
        fileSize: '2.1 MB',
        isLate: true,
        score: 78,
        feedback: 'Pengumpulan telat 7 jam. Jawaban nomor 4 dan 7 perlu diperbaiki.',
        status: 'graded',
      },
      {
        id: 'sub-04',
        studentId: 'std-004',
        studentName: 'Dewi Lestari',
        nis: '202607004',
        submittedAt: '2026-09-20 22:45',
        fileName: 'Tugas3_DewiLestari.pdf',
        fileSize: '1.5 MB',
        isLate: false,
        status: 'submitted',
      },
      {
        id: 'sub-05',
        studentId: 'std-005',
        studentName: 'Eko Prasetyo',
        nis: '202607005',
        submittedAt: '2026-09-21 11:20',
        fileName: 'Eko_Lembar_Jawaban.pdf',
        fileSize: '3.0 MB',
        isLate: true,
        status: 'late',
      },
    ],
  },
  {
    id: 'asg-02',
    courseId: 'mat-7a',
    courseName: 'Matematika Terapan (7-A)',
    sessionNumber: 6,
    title: 'Kuis Praktik 02: Operasi Pecahan & Penerapan Sehari-hari',
    instructions:
      'Selesaikan 5 studi kasus perhitungan belanja dan takaran bahan. Tampilkan langkah pecahan biasa hingga desimal.',
    dueDate: '2026-08-30 23:59',
    maxScore: 100,
    allowLateSubmission: false,
    totalStudents: 32,
    submittedCount: 32,
    gradedCount: 32,
    submissions: [],
  },
  {
    id: 'asg-03',
    courseId: 'mat-7a',
    courseName: 'Matematika Terapan (7-A)',
    sessionNumber: 12,
    title: 'Tugas Proyek 01: Analisis Model Neraca PLSV',
    instructions:
      'Dokumentasikan eksperimen timbangan virtual PLSV dalam format laporan ringkas maksimal 3 halaman.',
    dueDate: '2026-10-12 17:00',
    maxScore: 100,
    allowLateSubmission: true,
    totalStudents: 32,
    submittedCount: 14,
    gradedCount: 0,
    submissions: [],
  },
];

export const MOCK_SUBJECT_ATTENDANCE: SubjectAttendanceSession = {
  id: 'att-jp-09',
  courseName: 'Matematika Terapan',
  className: 'Kelas VII-A',
  subjectCode: 'MAT-701',
  period: 'Jam ke-3 & 4 (08:45 - 10:15 WIB)',
  date: '2026-09-15',
  teacherName: 'Ratna Sari, M.Pd.',
  room: 'Ruang Teori 7A (Gedung B Lt. 2)',
  topicTitle: 'Sesi 9: Penjumlahan & Pengurangan Aljabar Suku Sejenis',
  students: [
    { studentId: 'std-001', nis: '202607001', name: 'Ahmad Fauzi', status: 'H' },
    { studentId: 'std-002', nis: '202607002', name: 'Budi Santoso', status: 'H' },
    { studentId: 'std-003', nis: '202607003', name: 'Citra Dewi', status: 'T', notes: 'Masuk jam 09:00 (ban bocor)' },
    { studentId: 'std-004', nis: '202607004', name: 'Dewi Lestari', status: 'H' },
    { studentId: 'std-005', nis: '202607005', name: 'Eko Prasetyo', status: 'S', notes: 'Surat dokter terlampir di UKS' },
    { studentId: 'std-006', nis: '202607006', name: 'Farhan Rizki', status: 'H' },
    { studentId: 'std-007', nis: '202607007', name: 'Gita Pertiwi', status: 'I', notes: 'Izin lomba debat antar sekolah' },
    { studentId: 'std-008', nis: '202607008', name: 'Hafiz Maulana', status: 'H' },
    { studentId: 'std-009', nis: '202607009', name: 'Indah Kusuma', status: 'H' },
    { studentId: 'std-010', nis: '202607010', name: 'Joko Widodo Jr.', status: 'A', notes: 'Tanpa keterangan hingga sesi usai' },
    { studentId: 'std-011', nis: '202607011', name: 'Kartika Sari', status: 'H' },
    { studentId: 'std-012', nis: '202607012', name: 'Lukman Hakim', status: 'H' },
  ],
};

export const MOCK_DISCUSSIONS: DiscussionThread[] = [
  {
    id: 'disc-01',
    targetType: 'material',
    targetTitle: 'Modul Sesi 9: Aljabar Suku Sejenis',
    courseName: 'Matematika Terapan (7-A)',
    questionTitle: 'Apakah 3xy dan 5yx termasuk suku sejenis?',
    askedBy: 'Citra Dewi',
    askedAt: '15 Sep 2026, 11:20 WIB',
    messages: [
      {
        id: 'msg-01',
        authorId: 'std-003',
        authorName: 'Citra Dewi',
        role: 'student',
        createdAt: '15 Sep 2026, 11:20 WIB',
        content:
          'Ibu Guru, saya masih ragu saat mengerjakan nomor 4. Kalau sukunya 3xy dan 5yx, urutan variabelnya kan beda (xy vs yx), apakah itu tetap dianggap suku sejenis dan bisa dijumlahkan jadi 8xy?',
        likes: 4,
      },
      {
        id: 'msg-02',
        authorId: 'std-001',
        authorName: 'Ahmad Fauzi',
        role: 'student',
        createdAt: '15 Sep 2026, 11:35 WIB',
        content:
          'Setahu saya karena perkalian punya sifat komutatif (x*y = y*x), nilainya sama persis, jadi sejenis.',
        likes: 3,
      },
      {
        id: 'msg-03',
        authorId: 'tch-001',
        authorName: 'Ratna Sari, M.Pd.',
        role: 'teacher',
        createdAt: '15 Sep 2026, 11:45 WIB',
        content:
          'Tepat sekali penjelasan Ahmad! Berdasarkan sifat komutatif perkalian x · y = y · x, maka suku 3xy dan 5yx adalah suku sejenis. Jadi 3xy + 5yx = 8xy (atau 8yx). Bagus sekali pertanyaannya, Citra!',
        likes: 9,
        isTeacherAnswer: true,
      },
    ],
  },
  {
    id: 'disc-02',
    targetType: 'assignment',
    targetTitle: 'Tugas Mandiri 03: Penyederhanaan Aljabar',
    courseName: 'Matematika Terapan (7-A)',
    questionTitle: 'Bolehkah mengirim foto lembar jawaban jika scanner bermasalah?',
    askedBy: 'Budi Santoso',
    askedAt: '19 Sep 2026, 16:10 WIB',
    messages: [
      {
        id: 'msg-04',
        authorId: 'std-002',
        authorName: 'Budi Santoso',
        role: 'student',
        createdAt: '19 Sep 2026, 16:10 WIB',
        content:
          'Permisi Bu Ratna, printer/scanner di rumah sedang rusak. Apakah boleh lembar jawaban difoto lewat HP lalu dikonversi jadi PDF asalkan tulisan jelas?',
        likes: 2,
      },
      {
        id: 'msg-05',
        authorId: 'tch-001',
        authorName: 'Ratna Sari, M.Pd.',
        role: 'teacher',
        createdAt: '19 Sep 2026, 16:25 WIB',
        content:
          'Boleh Budi, gunakan aplikasi camscanner atau scan bawaan HP dengan pencahayaan terang agar tidak buram ya.',
        likes: 5,
        isTeacherAnswer: true,
      },
    ],
  },
];

export const MOCK_PARENT_CHILD: ParentChildSummary = {
  childId: 'std-001',
  childName: 'Ahmad Fauzi',
  nis: '202607001',
  className: 'Kelas VII-A',
  schoolName: 'SMP Nusantara Unggul',
  homeroomTeacher: 'Ratna Sari, M.Pd.',
  todayAttendance: {
    status: 'hadir',
    checkInTime: '06:52 WIB (Tepat Waktu)',
    verifiedBy: 'Gerbang Utama & Jam Mapel 1-4',
  },
  upcomingAssignments: [
    {
      id: 'asg-01',
      courseName: 'Matematika Terapan',
      title: 'Tugas Mandiri 03: Penyederhanaan Bentuk Aljabar Kompleks',
      dueDate: '20 Sep 2026 23:59',
      status: 'submitted',
    },
    {
      id: 'asg-03',
      courseName: 'Matematika Terapan',
      title: 'Tugas Proyek 01: Analisis Model Neraca PLSV',
      dueDate: '12 Okt 2026 17:00',
      status: 'pending',
    },
    {
      id: 'asg-eng-01',
      courseName: 'Bahasa Inggris',
      title: 'Descriptive Paragraph: My Favorite Hero',
      dueDate: '24 Sep 2026 20:00',
      status: 'pending',
    },
  ],
  recentGrades: [
    {
      courseName: 'Matematika Terapan',
      assignmentTitle: 'Tugas Mandiri 03: Aljabar Kompleks',
      score: 95,
      maxScore: 100,
      gradedAt: '21 Sep 2026',
      teacherFeedback: 'Langkah pengerjaan sangat terstruktur dan teliti. Pertahankan!',
    },
    {
      courseName: 'Matematika Terapan',
      assignmentTitle: 'Penilaian Tengah Semester (PTS)',
      score: 88,
      maxScore: 100,
      gradedAt: '10 Sep 2026',
      teacherFeedback: 'Hasil pemahaman logika aljabar dan bilangan bulat sangat baik.',
    },
    {
      courseName: 'IPA Terpadu',
      assignmentTitle: 'Laporan Praktikum Mikroskopis Sel',
      score: 92,
      maxScore: 100,
      gradedAt: '05 Sep 2026',
      teacherFeedback: 'Pengamatan preparat sangat akurat dan sketsa sel rapi.',
    },
  ],
  attendanceStats: {
    presentPercent: 96.8,
    hadir: 61,
    sakit: 1,
    izin: 1,
    alpa: 0,
  },
};
