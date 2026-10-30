# 20 · Implementation Roadmap: Slicing → Backend → Integration

Dokumen ini memetakan seluruh backlog fitur yang belum diimplementasikan di EduLink, disusun berdasarkan alur eksekusi berurutan: **Slicing UI Frontend** $\rightarrow$ **Backend Service & DB** $\rightarrow$ **Integration & E2E Verification**.

> **Prinsip Eksekusi:**
> 1. **Slicing First**: Buat antarmuka dan Svelte 5 islands terlebih dahulu dengan interaksi & validasi state (loading, error, empty, offline).
> 2. **Backend**: Bangun skema PostgreSQL (RLS), service layer, GraphQL resolvers, dan worker task.
> 3. **Integration**: Hubungkan UI ke API melalui GraphQL codegen, tangani session/cookies, offline queue, dan uji IDOR/data-isolation.

---

## 1. Fase Slicing UI (Frontend Pages & Svelte Islands)

Fokus pada pembuatan halaman di `client/` & `portal/` menggunakan Astro 7 SSR, `@edulink/ui`, dan Svelte 5 runes (`$state`, `$derived`, `$props`).

| ID | Layar / Fitur | Lokasi / Route | Deskripsi & State UI | Prioritas |
|---|---|---|---|---|
| **S1** | **Autentikasi & Aktivasi Siswa/Wali** | `client/src/pages/auth/login.astro`<br>`client/src/pages/auth/activation.astro`<br>`client/src/pages/auth/activation/guardian.astro` | Form input NIS/NIK + kode aktivasi unik, checkbox consent wali (UU PDP), form reset password, state cetak kartu aktivasi PDF. | **P0** |
| **S2** | **School Switcher & Header Context** | `packages/ui/src/organisms/Topbar.svelte` | Dropdown ganti sekolah aktif untuk user multi-sekolah (guru 2 sekolah, ortu multi-anak). Mendukung tampilan badge sekolah aktif. | **P0** |
| **S3** | **Data Master: Siswa & Wizard Import** | `client/src/pages/students/index.astro`<br>`client/src/pages/students/[id].astro`<br>`client/src/pages/students/import.astro` | Tabel siswa (pagination, filter kelas, status), profil/biodata siswa & relasi orang tua, modal/wizard drag-and-drop Excel + mapping kolom & error baris. | **P0** |
| **S4** | **Data Master: Guru, Kelas, Mapel & TA** | `client/src/pages/teachers/index.astro`<br>`client/src/pages/classes/index.astro`<br>`client/src/pages/classes/[id].astro`<br>`client/src/pages/subjects/index.astro` | Form guru & NIP, rombel kelas (kapasitas, penempatan wali kelas), mata pelajaran kurikulum (K13 & Merdeka), master Tahun Ajaran & Semester. | **P0** |
| **S5** | **Jadwal Pelajaran & Deteksi Bentrok** | `client/src/pages/schedule/index.astro` | Grid jadwal interaktif per jam pelajaran (JP), indikator peringatan bentrok guru/ruang/kelas secara visual. | **P0** |
| **S6** | **Absensi Harian + Status Sync Offline** | `client/src/pages/attendance/index.astro`<br>`client/src/pages/attendance/history.astro` | Grid absensi cepat per kelas (H/I/S/A), pill badge status sinkronisasi offline/online di navbar, riwayat presensi per siswa. | **P0** |
| **S7** | **Penilaian, Bobot & Rapor Siswa** | `client/src/pages/grades/index.astro`<br>`client/src/pages/grades/[assessmentId].astro`<br>`client/src/pages/reports/index.astro` | Input nilai massal, kalkulasi predikat/KKM dinamis, peringatan remedial, preview format rapor siswa sebelum unduh. | **P0** |
| **S8** | **Keuangan: Tagihan & Kasir TU** | `client/src/pages/bills/index.astro`<br>`client/src/pages/bills/generate.astro`<br>`client/src/pages/payments/index.astro`<br>`client/src/pages/payments/verify.astro` | Wizard generate tagihan massal per rombel/tingkat, layar kasir kas/transfer TU, cetak bukti kwitansi pembayaran. | **P0** |
| **S9** | **Pengaturan Sekolah Dinamis (M1–M9)** | `client/src/pages/settings/index.astro`<br>`client/src/pages/settings/users.astro` | Form dinamis berbasis `configRegistry` (KKM, batas izin absensi, bobot nilai) tanpa perlu deploy ulang kode; kelola user & role per unit. | **P0** |
| **S10**| **Portal Admin: Observability & Triage** | `portal/src/pages/index.astro`<br>`portal/src/pages/triage.astro`<br>`portal/src/pages/alerts.astro` | Health dashboard sistem (API, DB, Queue), daftar sekolah amber/red alert (absensi macet, kuota penuh, error tinggi), riwayat triage. | **P0** |
| **S11**| **Portal Admin: Organizations & Plan Builder** | `portal/src/pages/organizations/index.astro`<br>`portal/src/pages/organizations/[id].astro`<br>`portal/src/pages/plans/index.astro` | Daftar yayasan & drilldown sekolah, tombol suspend berdasar alasan, Plan Builder CRUD paket langganan (harga, kuota, limit modul). | **P0** |
| **S12**| **Tugas Siswa & Bahan Ajar (LMS Ringan)** | `client/src/pages/assignments/index.astro`<br>`client/src/pages/assignments/[id].astro` | Form buat tugas guru (deadline, berkas), submit tugas siswa (unggah dokumen), penilaian & masukan guru. | **P1** |
| **S13**| **PPDB Online (Penerimaan Siswa Baru)** | `client/src/pages/admissions/index.astro`<br>`client/src/pages/admissions/[id].astro` | Formulir pendaftaran publik, verifikasi dokumen calon siswa, status seleksi & konversi ke siswa aktif. | **P1** |

---

## 2. Fase Backend Development (FastAPI, GraphQL, PostgreSQL RLS)

Fokus pada pembuatan skema database, migrasi Alembic, resolver GraphQL (Strawberry), service layer terisolasi, dan worker asynchronous.

| ID | Modul / Service | Lokasi Kode | Deskripsi Teknis | Prioritas |
|---|---|---|---|---|
| **B1** | **Backend Skeleton & RLS Multi-Tenancy** | `backend/app/db/`<br>`backend/app/core/` | Inisialisasi FastAPI, setup PostgreSQL + Alembic: skema 2-level (`organizations` & `schools`), Row Level Security (`app.current_organization` & `app.accessible_schools`). | **P0** |
| **B2** | **Dynamic Config Resolution Engine** | `backend/app/services/config.py`<br>`backend/app/models/config.py` | Migrasi `config_registry` (~90 konfigurasi default), engine resolusi: platform $\rightarrow$ plan $\rightarrow$ org $\rightarrow$ school $\rightarrow$ class $\rightarrow$ subject tanpa hardcode magic number. | **P0** |
| **B3** | **Auth JWT 2-Dimensi & Aktivasi Akun** | `backend/app/services/auth.py`<br>`backend/app/graphql/resolvers/auth.py` | Access token (15m) + refresh token rotation + token reuse protection, generator kode aktivasi siswa/wali, pencatatan `consent_records`. | **P0** |
| **B4** | **Data Master API & Background Worker** | `backend/app/graphql/resolvers/master.py`<br>`backend/app/workers/import_worker.py` | CRUD Siswa, Guru, Kelas, Mapel; worker Arq untuk import Excel (dry-run, mapping kolom, error per baris). | **P0** |
| **B5** | **Engine Akademik, Absensi & Nilai** | `backend/app/graphql/resolvers/academic.py`<br>`backend/app/services/grade_calc.py` | Validasi batas edit & lock absensi (`07` §7.3), deteksi bentrok jadwal JP (guru/ruang/kelas), kalkulasi nilai akhir otomatis berbobot dinamis. | **P0** |
| **B6** | **Engine Billing & Keuangan Sekolah** | `backend/app/graphql/resolvers/finance.py`<br>`backend/app/services/billing.py` | Generate tagihan massal, billing rules (prorate, void, kredit siswa), verifikasi pencatatan kasir TU. | **P0** |
| **B7** | **Multi-School Service (Yayasan)** | `backend/app/graphql/resolvers/organization.py` | Resolver dashboard gabungan yayasan, mutasi/transfer siswa antar-sekolah internal yayasan, pembagian kuota per unit. | **P0** |
| **B8** | **Platform Observability & Plan Builder API** | `backend/app/graphql/admin/`<br>`backend/app/services/metrics.py` | Endpoint `/admin/graphql`: agregasi health crawler, CRUD paket & kuota langganan, simulasi downgrade tier plan. | **P0** |
| **B9** | **Worker Ekspor & Notifikasi** | `backend/app/workers/export_worker.py`<br>`backend/app/services/notifications.py` | Generator PDF rapor & kwitansi bayar via worker, dispatcher notifikasi in-app & WhatsApp blast. | **P1** |

---

## 3. Fase Integrasi & Validasi (Integration, Offline & Verification)

Fokus pada penggabungan antarmuka frontend dengan backend API, penanganan offline caching, session management, dan pengujian end-to-end.

| ID | Skenario Integrasi | Komponen yang Dihubungkan | Target Validasi & Kriteria "Done" | Prioritas |
|---|---|---|---|---|
| **I1** | **GraphQL Codegen & Subdomain Middleware** | `client/codegen.ts`<br>`client/src/middleware.ts` | Resolusi subdomain request $\rightarrow$ tenant context, type-safe API client untuk SSR & Svelte islands. | **P0** |
| **I2** | **Wiring Auth, Session & Role Guards** | UI Login/Aktivasi $\leftrightarrow$ Auth Service $\leftrightarrow$ Redis | Sesi tersimpan aman (HttpOnly cookie), union hak akses 2-dimensi aktif, redirect otomatis jika sesi kedaluwarsa. | **P0** |
| **I3** | **Offline Sync Absensi (PWA)** | `AttendanceGrid.svelte` $\leftrightarrow$ IndexedDB $\leftrightarrow$ GraphQL Mutation | Data absensi tersimpan di IndexedDB saat offline, sinkronisasi otomatis dengan idempotency key saat online, penanganan konflik UI. | **P0** |
| **I4** | **Wiring School Switcher & Dashboard** | `Topbar.svelte` $\leftrightarrow$ Session Store $\leftrightarrow$ GraphQL Resolvers | Penggantian unit sekolah di header langsung menyaring data dashboard, kelas, dan siswa tanpa reload penuh. | **P0** |
| **I5** | **Integrasi Import Excel Siswa** | Import Modal $\leftrightarrow$ Worker Arq $\leftrightarrow$ MinIO Storage | Unggah berkas Excel $\rightarrow$ preview mapping kolom $\rightarrow$ polling progres bar $\rightarrow$ tampilkan daftar baris yang gagal. | **P0** |
| **I6** | **Integrasi Config Dinamis (M1–M9)** | Halaman Settings $\leftrightarrow$ Config Resolution Engine | Perubahan pengaturan (misal bobot nilai / jam toleransi absensi) seketika diterapkan pada form terkait tanpa redeploy. | **P0** |
| **I7** | **Wiring Observability Portal Admin** | Portal Triage UI $\leftrightarrow$ Platform Monitoring Service | Indikator amber/red alert sekolah tampil realtime di dashboard superadmin dengan link tindakan langsung. | **P0** |
| **I8** | **Audit Keamanan IDOR & Data Isolation** | Test Suite Playwright & Pytest | Memastikan 100% lulus 22 skenario isolasi (`08` §8.9): tidak ada kebocoran antar-yayasan maupun antar-sekolah internal yayasan. | **P0** |
| **I9** | **Integrasi Notifikasi WhatsApp & Export Rapor** | In-app Notification $\leftrightarrow$ Worker PDF & WA Provider | Notifikasi presensi/tagihan terkirim ke WhatsApp wali murid; generator rapor menghasilkan PDF terunduh aman via signed URL. | **P1** |
