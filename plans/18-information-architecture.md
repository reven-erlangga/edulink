# 18 · Information Architecture & Screen Inventory

> **Untuk desainer.** Ini daftar layar yang harus ada, per role, dengan prioritas.
> Kalau ada layar yang tidak ada di sini, itu **scope baru** — ajukan dulu, jangan
> langsung desain (lihat `16` §16.3 non-goals).

Aturan reading:
- **P0** = harus ada di MVP. P1 = setelah MVP. P2 = nanti.
- Route = URL path. `[x]` = dynamic segment.
- Kolom "Island" menandai interaksi: `—` = pure Astro markup (nol JS), `Svelte` = island Svelte.

---

## 18.1 Prinsip Navigasi

### Shell yang sama untuk semua role
Satu `TenantShell`. Yang berubah hanya **isi menu** dan **school switcher**. Tidak ada
shell terpisah per role — itu memMaintenance 6 layout berbeda.

### Aturan menu

| Aturan | Alasan |
|---|---|
| Maksimal **7 item top-level** | Menu yang panjang = tidak dipakai. Sisanya masuk "Lainnya" |
| Label Bahasa Indonesia, **kata yang dipakai orang** — bukan nama entitas DB | "Data Master" bukan; "Siswa & Kelas" ya |
| Grouping berdasarkan **workflow**, bukan berdasarkan tabel | Orang tidak berpikir "table `classes`" |
| Item yang tidak relevan role **tidak muncul** | Lebih baik menu pendek daripada menu disabled |
| Halaman kosong **tidak pernah** 404 | Kalau tidak ada role-nya, arahkan ke dashboard |

### Sidebar

Desktop: sidebar fixed 240px, collapsible ke icon rail 64px.
Mobile: **bottom navigation 5 item** (device teachers = 360px, sidebar tidak muat).
Sisanya lewat "Menu" sheet.

```
┌────────────────────────────────────────────────────┐
│ [Logo Yayasan]  [SMP Nusantara ▾]      [🔔] [👤]   │  ← header (school switcher)
├──────────┬─────────────────────────────────────────┤
│ Dasbor   │                                         │
│ Absensi  │              <main>                      │
│ Nilai    │                                         │
│          │                                         │
│ ──────── │                                         │
│ Lainnya  │                                         │
└──────────┴─────────────────────────────────────────┘
```

---

## 18.2 Sitemap — Client App

```
/auth/login
/auth/activation          NIS + kode aktivasi (siswa)
/auth/activation/guardian  kode aktivasi wali
/auth/forgot-password

/                        Dashboard (isi berbeda per role)

── Akademik ────────────────────────────────────────
/attendance              Absensi (guru, sekolah) · Rekap (admin)
/attendance/history      Riwayat absensi
/schedule                Jadwal pelajaran
/grades                  Nilai (guru) · Daftar nilai (admin)
/grades/[assessmentId]   Input nilai
/reports                 Rapor
/reports/[studentId]     Detail rapor
/promotion               Kenaikan kelas (sekolah)

── Tugas ──────────────────────────────────────────── [P1]
/assignments             Daftar tugas
/assignments/[id]        Detail tugas

── Data Master ──────────────────────────────────────
/students                Siswa
/students/[id]           Detail siswa
/students/import         Import Excel
/teachers                Guru & staf
/classes                 Kelas
/classes/[id]            Detail kelas
/subjects                Mata pelajaran

── Keuangan ─────────────────────────────────────────
/bills                   Tagihan
/bills/generate          Generate tagihan massal
/payments                Pembayaran
/payments/verify         Verifikasi (finance)
/reports/financial       Laporan keuangan
/reports/arrears         Tunggakan

── Komunikasi ───────────────────────────────────────
/announcements           Pengumuman
/notifications           Notifikasi (inbox)

── PPDB [P1] ────────────────────────────────────────
/admissions             Daftar pendaftar
/admissions/[id]         Detail pendaftar
/admissions/[id]/verify  Verifikasi

── Laporan ──────────────────────────────────────────
/reports/consolidated    Laporan gabungan yayasan [org-level]

── Pengaturan ───────────────────────────────────────
/settings                Pengaturan (2 tab: Yayasan | Sekolah)
/settings/users          Manajemen user & role
/settings/schools        Sekolah-sekolah yayasan [org-level]
/settings/plans          Paket & kuota (read-only) [org-level]
```

---

## 18.3 Screen Inventory per Role

### 18.3.1 Organization-level

#### `owner`

| # | Route | Layar | Prio | Island |
|---|---|---|---|---|
| O-1 | `/` | Dashboard yayasan: KPI gabungan, health per sekolah | **P0** | Svelte (tab & filter) |
| O-2 | `/reports/consolidated` | Laporan gabungan: siswa, keuangan, akademik lintas sekolah | **P0** | Svelte |
| O-3 | `/settings/schools` | Daftar sekolah + status (P0) | **P0** | — |
| O-4 | `/settings/schools/new` | Wizard B: buat sekolah | **P0** | Svelte (stepper) |
| O-5 | `/settings/schools/[id]` | Detail & konfigurasi sekolah | **P0** | Svelte (form) |
| O-6 | `/settings/users` | Manajemen user & role lintas sekolah | **P0** | Svelte |
| O-7 | `/settings` | Tab Pengaturan Yayasan (12 key `org.*`) | **P0** | Svelte (auto-form) |
| O-8 | `/settings/billing` | Paket, kuota terpakai, invoice | P1 | Svelte |
| O-9 | `/settings/plans` | Perbandingan paket (read-only, untukupy) | P1 | — |
| O-10 | `/announcements` | Pengumuman lintas sekolah | P1 | Svelte |
| O-11 | `/reports/arrears` | Tunggakan gabungan yayasan | P1 | Svelte |
| O-12 | `/students` | **Semua siswa** yayasan (view-only lintas sekolah) | P1 | Svelte |
| O-13 | `/auth/sessions` | Session & perangkat saya | P1 | — |

> O-2 adalah **layar yang paling dilihat owner yayasan**. Kalau ada 1 layar yang harus
> dikerjakan impeccable, ini yang itu. Tapi P1 — MVP boleh pakai dashboard saja.

#### `admin` (yayasan)

Sama dengan owner, **kecuali**:
- Tidak bisa mengubah `org.branding_scope` (butuh owner).
- Tidak bisa mengubah paket/billing.
- Tidak bisa transfer ownership.
- `/settings/schools/[id]` — tidak bisa meng-`close` sekolah.

#### `treasurer`

| # | Route | Layar | Prio | Island |
|---|---|---|---|---|
| F-1 | `/` | Dashboard keuangan yayasan: tunggakan gabungan, revenue | **P0** | Svelte |
| F-2 | `/reports/financial` | Laporan keuangan gabungan | **P0** | Svelte |
| F-3 | `/reports/arrears` | Tunggakan + drill-down per sekolah | **P0** | Svelte |
| F-4 | `/bills` | Tagihan lintas sekolah (read + edit) | **P0** | Svelte |
| F-5 | `/payments/verify` | Verifikasi pembayaran | **P0** | Svelte |
| F-6 | `/reports/consolidated` | Laporan gabungan (read-only) | **P0** | Svelte |

**Tidak ada**: absensi, nilai, rapor, tugas, PPDB, data master.

---

### 18.3.2 School-level

#### `admin` (school) / `principal`

| # | Route | Layar | Prio | Island |
|---|---|---|---|---|
| S-1 | `/` | Dashboard sekolah: siswa, absensi hari ini, tunggakan | **P0** | Svelte |
| S-2 | `/attendance` | Absensi kelas (backup admin) | **P0** | Svelte |
| S-3 | `/attendance/history` | Rekap absensi per bulan | **P0** | Svelte |
| S-4 | `/students` | Daftar siswa + tambah/edit | **P0** | Svelte (table, filter, pagination) |
| S-5 | `/students/[id]` | Detail siswa: profil, riwayat, nilai, tagihan | **P0** | Svelte (tab) |
| S-6 | `/students/import` | Import Excel (3 langkah: upload → mapping → preview → commit) | **P0** | Svelte (stepper) |
| S-7 | `/teachers` | Daftar guru & staf | **P0** | Svelte |
| S-8 | `/classes` | Daftar kelas | **P0** | Svelte |
| S-9 | `/classes/[id]` | Detail kelas: siswa, mapel, jadwal, wali | **P0** | Svelte (tab) |
| S-10 | `/subjects` | Mata pelajaran | **P0** | Svelte |
| S-11 | `/schedule` | Jadwal (view + edit) | **P0** | Svelte (drag-drop + form) |
| S-12 | `/grades` | Daftar assessment + status input | **P0** | Svelte |
| S-13 | `/reports` | Daftar rapor per kelas/semester | **P0** | Svelte |
| S-14 | `/reports/generate` | Generate & publish rapor | **P0** | Svelte |
| S-15 | `/bills` | Tagihan | **P0** | Svelte |
| S-16 | `/bills/generate` | Generate tagihan massal | **P0** | Svelte (preview!) |
| S-17 | `/payments` | Pembayaran | **P0** | Svelte |
| S-18 | `/announcements` | Pengumuman sekolah | **P0** | Svelte |
| S-19 | `/promotion` | Kenaikan kelas | **P0** | Svelte (preview!) |
| S-20 | `/settings` | Tab Pengaturan Sekolah (KKM, bobot, batas) | **P0** | Svelte (auto-form) |
| S-21 | `/settings/users` | User sekolah & role | **P0** | Svelte |
| S-22 | `/notifications` | Notifikasi | **P0** | — |
| S-23 | `/admissions` | PPDB | P1 | Svelte |
| S-24 | `/settings/roles` | Edit permission role | P1 | Svelte |
| S-25 | `/assignments` | Tugas | P1 | Svelte |
| S-26 | `/library` | Perpustakaan | P2 | Svelte |
| S-27 | `/staff/attendance` | Presensi pegawai | P2 | Svelte |

> **S-16 & S-19 wajib punya preview sebelum commit.** Ini dua layar yang paling
> merusak kepercayaan kalau salah — dan keduanya tidak reversible (`09` §9.3).

#### `teacher`

| # | Route | Layar | Prio | Island |
|---|---|---|---|---|
| T-1 | `/` | Dashboard guru: kelas hari ini, tugas menunggu dinilai | **P0** | Svelte |
| T-2 | `/attendance` | **Absensi cepat** — layar paling penting di produk | **P0** | Svelte (full-screen, tap) |
| T-3 | `/attendance/history` | Riwayat absensi kelas saya | **P0** | Svelte |
| T-4 | `/grades` | Daftar assessment saya | **P0** | Svelte |
| T-5 | `/grades/[assessmentId]` | **Input nilai** (spreadsheet desktop / kartu mobile) | **P0** | Svelte |
| T-6 | `/schedule` | Jadwal saya | **P0** | — |
| T-7 | `/students` | Siswa di kelas saya (read-only) | **P0** | Svelte |
| T-8 | `/students/[id]` | Detail siswa (read-only) | P1 | Svelte |
| T-9 | `/assignments` | Tugas saya | P1 | Svelte |
| T-10 | `/announcements` | Pengumuman | **P0** | — |
| T-11 | `/notifications` | Notifikasi | **P0** | — |

> **T-2 adalah layar paling kritis di seluruh produk.** Guru membukanya setiap pagi,
> sambil berdiri, di HP, sinyal jelek. Prioritaskan: bisa absen dalam <10 detik,
> satu tangan, tanpa scroll.
> Design constraint: tap target ≥48px, tidak ada dropdown, 3 status sebagai tombol besar.

#### `finance` (tata usaha)

| # | Route | Layar | Prio |
|---|---|---|---|
| X-1 | `/` | Dashboard keuangan sekolah | **P0** |
| X-2 | `/bills` | Tagihan | **P0** |
| X-3 | `/bills/generate` | Generate tagihan | **P0** |
| X-4 | `/payments` | Catat pembayaran | **P0** |
| X-5 | `/payments/verify` | Verifikasi pembayaran | **P0** |
| X-6 | `/reports/financial` | Laporan keuangan | **P0** |
| X-7 | `/reports/arrears` | Tunggakan | **P0** |
| X-8 | `/students` | Siswa (read-only, untuk konfirmasi tagihan) | **P0** |

#### `staff`, `librarian`

Read-only dari modul yang relevan. Menu sangat pendek (3–4 item).
`librarian` P0 tidak relevan di v1 (perpustakaan P2) — librarians jadi `staff` dulu.

---

### 18.3.3 Student & Parent

#### `student`

| # | Route | Layar | Prio | Island |
|---|---|---|---|---|
| U-1 | `/` | Dashboard siswa: jadwal hari ini, tugas dekat deadline, tagihan | **P0** | Svelte |
| U-2 | `/schedule` | Jadwal saya | **P0** | — |
| U-3 | `/grades` | Nilai saya (per semester) | **P0** | Svelte |
| U-4 | `/reports` | Rapor saya | **P0** | Svelte |
| U-5 | `/bills` | Tagihan saya | **P0** | Svelte |
| U-6 | `/assignments` | Tugas | P1 | Svelte |
| U-7 | `/announcements` | Pengumuman | **P0** | — |
| U-8 | `/notifications` | Notifikasi | **P0** | — |

#### `parent`

| # | Route | Layar | Prio | Island |
|---|---|---|---|---|
| P-1 | `/` | Dashboard: **rekap gabungan anak** (bisa >1 sekolah) | **P0** | Svelte |
| P-2 | `/children/[studentId]` | Detail anak: absensi, nilai, tagihan | **P0** | Svelte (tab) |
| P-3 | `/children/[studentId]/attendance` | Riwayat absensi anak | **P0** | Svelte |
| P-4 | `/children/[studentId]/grades` | Nilai anak per semester | **P0** | Svelte |
| P-5 | `/children/[studentId]/reports` | Rapor anak | **P0** | Svelte |
| P-6 | `/bills` | Tagihan anak | **P0** | Svelte |
| P-7 | `/announcements` | Pengumuman | **P0** | — |
| P-8 | `/notifications` | Notifikasi | **P0** | — |

> **P-1 adalah layar paling emosional di produk.** Orang tua membuka app ini untuk
> tahu "anak saya baik-baik saja?". Jawaban itu harus terlihat dalam 1 detik, sebelum
> scroll. Desain: foto anak, nama, status hari ini, dan 3 angka (hadir, nilai, tagihan).

---

## 18.4 Layar Lintas (Component Library)

Komponen yang dipakai banyak layar. Kalau ini jelek, semuanya jelek.

| Komponen | Dipakai di | Catatan khusus |
|---|---|---|
| `AppShell` | semua | Header + sidebar + bottom nav |
| `SchoolSwitcher` | semua role multi-sekolah | **Hanya tampil** kalau `accessible_schools.length > 1` |
| `DataTable` | S-4, S-7, S-8, F-4, X-2, O-12 | Sort, filter, pagination, bulk action, export |
| `EmptyState` | semua list | **Wajib** — tidak boleh layar kosong tanpa penjelasan |
| `ErrorState` | semua |WAJIB + tombol retry |
| `LoadingSkeleton` | semua async | Bentuk harus mirip konten asli (jangan spinner full-page) |
| `ConfirmDialog` | S-16, S-19, delete | Untuk aksi **irreversible** — copy harus jelas konsekuensinya |
| `StepWizard` | S-4 (import), S-6, O-4 | Wizard B (buat sekolah) |
| `StatCard` | semua dashboard | Angka besar + label + konteks periode |
| `PeriodPicker` | semua laporan | Semester/TA/bulan. **Tanpa ini angka jadi yatim** |
| `StatusBadge` | semua | Absensi, tagihan, PPDB, enrollment |
| `FileUpload` | S-6, tugas, foto | Drag + progress + preview |
| `SearchField` | semua list | Debounce 300ms, min 2 karakter |
| `Toast` | semua aksi | Sukses 3 detik. Error **tidak boleh** auto-hilang |
| `OfflineBanner` | T-2, semua | Saat offline + antrean (`12` §12.5) |

---

## 18.5 Halaman yang Harus_failed Serius

Layar yang kalau salah = kehilangan data atau kepercayaan. Prioritas rekayasa & desain:

| # | Layar | Yang bisa rusak | Mitigasi desain |
|---|---|---|---|
| 1 | **T-2 Absensi guru** | Salah input → rapor salah → orang tua marah | Tampilan konfirmasi sebelum submit; tombol besar; undo 5 detik |
| 2 | **S-16 Generate tagihan** | Generate 2× → tagihan dobel | Preview + konfirmasi + idempotency key (`07` §7.5.1) |
| 3 | **S-19 Kenaikan kelas** | Salah place → siswa salah kelas | Preview dengan alasan gagal/lolos + **tidak reversible** badge |
| 4 | **S-6 Import siswa** | Salah mapping → 500 siswa berantakan | 3 langkah, preview per baris, **tidak ada** auto-commit |
| 5 | **S-5 Detail siswa** | Salah lihat data anak lain | Scope di API (`08`), bukan cuma hide di UI |
| 6 | **P-1 Dashboard ortu** | Salah tampil data anak se-*sekolah* | Label sekolah selalu terlihat kalau anak >1 sekolah |
| 7 | **S-14 Publish rapor** | Publish rapor yang belum lengkap | Blocker `assessment.min_completion_pct` + konfirmasi |
| 8 | **X-5 Verifikasi pembayaran** | Verifikasi yang salah → uang hilang | Konfirmasi ganda + reference number wajib + audit log |

---

## 18.6 Mobile vs Desktop

| Layar | Mobile (360px) | Desktop (≥1024px) |
|---|---|---|
| T-2 Absensi | **Tap besar, satu tangan, tanpa scroll** | Grid 3 kolom |
| T-5 Input nilai | Kartu per siswa, swipe | Spreadsheet |
| S-4 DataTable | **Card list**, bukan tabel | Tabel + bulk action |
| O-1 Dashboard | Scroll vertikal, KPI berurutan | Grid 4 kolom + tabel |
| S-16 Generate | Step vertikal | Step horizontal |
| Form settings | 1 kolom | 2 kolom |

> **Jangan pakai `<table>` di mobile.** Guru & siswa mungkin 90% dari user dan
> maioria di HP murah.

---

## 18.7 Route Guards

| Route pattern | Guard | Redirect kalau tidak punya akses |
|---|---|---|
| `/auth/*` | Public | `/` |
| `/` | Authenticated | `/auth/login` |
| `/settings/schools*` | `org.*` permission | `/` + toast |
| `/settings` (tab Yayasan) | `org.config.update` | Tab Sekolah |
| `/reports/consolidated` | `org.cross_school_consolidated_reports` | `/` |
| `/assignments` | Module flag `assignments` | `/` + "Modul belum aktif di paket Anda" |
| `/library` | Module flag `library` | `/` |
| `/admissions` | Module flag `ppdb` + permission | `/` |
| `/attendance` | `attendance.submit` ATAU `attendance.read` | `/` |
| `/students` | `student.read` | `/` |
| Halaman tanpa school_id di path | Ada school switcher | Default ke `is_primary` |

> Route guard bukan mekanisme keamanan. Otorisasi tetap di API (`08` §8.8).
> Guard hanya untuk UX — jangan pernah mengandalkan ini untuk menyembunyikan data.

---

## 18.8 Status Layar (Wajib untuk Semua)

Setiap layar yang fetch data harus punya keempat state ini:

| State | Kapan | Wajib |
|---|---|---|
| **Loading** | Fetch in-flight | Skeleton matching layout |
| **Empty — belum ada data** | 0 record | Penjelasan + CTA ("Tambah siswa") |
| **Empty — sudah disaring** | 0 record hasil filter | "Tidak ada hasil untuk filter X" + reset filter |
| **Error** | Fetch gagal | Pesan spesifik + tombol retry |
| **Sukses** | Ada data | — |

Plus khusus:
- **Loading mutation**: disable tombol + spinner, **jangan** izinkan double-submit
- **Konfirmasi destruktif**: delete, void tagihan, publish rapor → dialog dengan konsekuensi tertulis

> Dua state empty itu berbeda dan sering dikeluhkan user kalau digabung. Filter yang
> tidak match ≠ belum ada data. Jangan menggabungkan.

---

## 18.9 Traceability

| Layar group | Fitur (`02`) | Rules (`07`) | Story (`09`) |
|---|---|---|---|
| T-2 Absensi | D1 | §7.3 | US-20 |
| T-5 Nilai | D4 | §7.2 | US-22, US-23 |
| S-16 Tagihan | F1–F3 | §7.5 | US-41, US-42 |
| S-19 Kenaikan | C6 | §7.4 | US-13 |
| S-6 Import | C7 | §7.8.2 | US-11, US-12 |
| S-20/S-7 Settings | M1–M9 | §7.10 | US-29, US-76 |
| O-1/O-2 Dashboard yayasan | O3 | — | US-31 |
| P-1/P-2 Dashboard ortu | G1 | §7.3 | — |
| S-10 School switcher | O2, O10 | — | US-30 |

---

## 18.10 Keputusan Tertunda (⚠️)

| # | Item | Rekomendasi |
|---|---|---|
| IA-1 | Route berbahasa Indonesia atau Inggris? | **Indonesia** (`/absensi`, `/nilai`, `/tagihan`). Konsisten dengan UI Bahasa Indonesia |
| IA-2 | URL school di path (`/smp-abadi/absensi`) atau query (`?school=`) | **Query param** + school switcher. Path membuat URL terlalu panjang dan sulit dibaca |
| IA-3 | Dark mode | P1. Tapi token sudah siap (`src/ui/tokens.css`) |
| IA-4 | Modul yang belum P0 perlu halaman "locked" atau disembunyikan? | **Tampilkan dengan lock + penjelasan** "Fitur ini belum aktif di paket Anda" — lebih baik daripada bingung |
| IA-5 | Halaman pengaturan: 1 halaman dengan tab, atau halaman terpisah per modul? | **1 halaman + tab per group** (`17` §17.10 auto-form). Lebih mudah dinavigasi |
| IA-6 | URL locale (`/id/...`) sekarang atau nanti? | **Nanti** — cukup `ui.locale` di config dulu |
| IA-7 | Public page PPDB (tanpa login) | `/ppdb/[schoolSlug]` — **P1**, jangan sampai layout utama jadi bocor |