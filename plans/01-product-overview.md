# 01 · Product Overview

## 1.1 Visi

EduLink adalah **SaaS platform manajemen sekolah** yang dibangun satu kali, lalu dijual/langgankan kepada banyak **yayasan** (tenant). Setiap yayasan mendapat "aplikasi mereka sendiri" (branding, domain, data terisolasi) untuk seluruh sekolah-sekolahnya, sementara tim platform mengawasi semuanya lewat portal tersendiri.

> Analojinya: client app = "apartemen yang disewa sekolah", admin app = "kantor manajemen gedung".

## 1.2 Masalah yang Diselesaikan

Sekolah (terutama tingkat SD/SMP/SMA/SMK di Indonesia) umumnya mengelola:

- Absensi siswa dengan buku/catat manual
- Nilai di Excel tersebar per guru
- PPDB (penerimaan peserta didik baru) lewat Google Form + corrd
- Komunikasi orang tua lewat grup WA yang berantakan
- Pembayaran SPP/iftitan dengan buku kas
- Jadwal pelajaran yang bentrok dan sulit ubah

EduLink merapikan semua itu jadi satu sistem dengan data yang konsisten.

## 1.3 Persona Pengguna

> **Revisi 2026-10.** Persona yayasan (multi-sekolah) dipisah dari persona sekolah
> (single-sekolah). Ini perubahan penting: role di level organization punya otoritas
> lintas sekolah, role di level sekolah hanya satu sekolah.

| Persona | APP | Scope | Deskripsi |
|---|---|---|---|
| **Super Admin** | Portal | Platform | Tim internal EduLink. Onboarding organization, paket, monitoring semua yayasan, suspend, impersonation. |
| **Support** | Portal | Platform | Bantu organization via impersonation (teraudit). Tidak bisa billing/delete. |
| **Yayasan Owner** | Client | **Organization** | Pemilik yayasan. Lihat semua sekolahnya, kelola branding & konfigurasi lintas sekolah, approve hal lintas sekolah. |
| **Yayasan Admin** | Client | **Organization** | Kelola data master lintas sekolah (guru, orang tua), operasi massal antar sekolah, oversee semua sekolah. |
| **Yayasan Finance** | Client | **Organization** | Keuangan lintas sekolah: rekonsiliasi, transfer budget antar sekolah, konsolidasi. Akademik read-only. |
| **Kepala Sekolah** | Client | **School** | Kepala satu sekolah. Akademik & operasional sekolah itu. Tidak boleh lihat sekolah lain. |
| **Admin Sekolah** | Client | **School** | Kelola data master siswa, kelas, mapel, PPDB, pengumuman, pembayaran — **satu sekolah saja**. |
| **Guru** | Client | **School** (bisa >1) | Input absensi, nilai, jadwal mengajar, rapor. Bisa mengajar di beberapa sekolah dalam satu yayasan. |
| **Siswa** | Client | **School** | Melihat jadwal, nilai, tugas, tagihan, kartu ujian. Satu akun, enroll di satu sekolah. |
| **Orang Tua / Wali** | Client | **Organization** (bisa >1 sekolah) | Monitor absensi & nilai anak(-nya) di semua sekolah dalam yayasan, tagihan, komunikasi dengan guru. |
| **Tata Usaha / Keuangan** | Client | **School** | Verifikasi pembayaran, kelola tagihan, absensi pegawai — satu sekolah. |
| **Pustakawan** | Client | **School** | Kelola perpustakaan (modul lanjutan). |

**Catatan ortu multi-sekolah:** secara default satu akun orang tua mencakup anak(-nya)
di **semua sekolah dalam yayasan**. Kalau ada sekolah yang punya syarat stricter, itu
bisa dikonfigurasi per organization (`org.parent_single_account_max_schools`).

## 1.4 Model Tenancy (2-level: Organization → School)

> **Revisi 2026-10.** Pendekatan satu akun = satu sekolah tidak cukup. EduLink dijual ke **yayasan**
> yang punya **banyak sekolah**. Jadi ada dua level, dengan dua concerns yang berbeda.

### Dua Boundary

| Boundary | Istilah | Boundary data | Isinya |
|---|---|---|---|
| **Account** | `organization` (Yayasan) | ❌ bukan data boundary | Akun, billing, langganan, branding, education levels, user, konfigurasi lintas sekolah |
| **Operasional** | `school` | ✅ **data boundary** | Siswa enrolled, kelas, absensi, nilai, tagihan, jadwal, PPDB |

```
Platform (kami)
└── Portal  → cross-yayasan, super admin & support

Organization (Yayasan)          ← SATU TENANT = satu organization
├── School A   ← data boundary
├── School B   ← data boundary
└── School C   ← data boundary
```

### Kenapa 2 level

- **Bisnis:** yayasan yang beli. Satu kontrak, satu invoice, satu brand.
- **Operasional:** absensi kelas 7A SMP tidak boleh tercampur dengan kelas 10A SMA.
- **Regulasi:** Dapodikdas & UU PDP melacak **sekolah**, bukan yayasan.
- **UX:** orang tua bisa punya anak di SMP **dan** SMA yayasan yang sama — itu
  justru nilai jual utama yayasan.

### Isolasi Data

**Shared database, shared schema, scoped per `school_id`.**

Tabel dengan `school_id` (WAJIB terisolasi):
`classes`, `class_subjects`, `timetable_slots`, `enrollments`, `attendance_sessions`,
`attendance_records`, `assessments`, `grades`, `student_bills`, `payments`,
`admission_applications`, `books`, `book_loans`, `announcements`, `notifications`.

Tabel dengan `organization_id` (data user & konfigurasi, bukan boundary):
`users`, `students`, `guardians`, `students_guardians`, `teachers`, `education_levels`,
`organizations`, `schools`, `subscriptions`, `config_overrides`.

> **Kenapa siswa/ortu di org-level tapi enrollment di school-level?**
> Supaya transfer antar sekolah (pindah SMP → SMA dalam yayasan) **tidak menghapus
> riwayat**. Identitas anak & orang tua = satu di yayasan; enrollment = per sekolah.

### Lapis Pengaman (3 lapis, tidak berubah strukturnya)

1. **Application layer** — GraphQL context selalu resolve `organization_id` dari JWT
   dan daftar `accessible_schools` dari role user. Tidak pernah dari argumen user.
2. **Database layer (RLS)** — session variable `SET LOCAL app.accessible_schools = '{...}'`
   per-transaction. Policy RLS memakai `school_id = ANY(current_setting(...))`.
3. **Test isolation** — `08` §8.9 punya test wajib cross-org dan cross-school.

### Isolation yang Relevan

| Skenario | Yang boleh |
|---|---|
| User organization-level (Owner/Admin Yayasan) | Lihat semua sekolah dalam yayasan |
| User school-level (Admin Sekolah A) | **Hanya** sekolah A. Coba akses B → `PermissionDenied` |
| Guru ngajar di A + B | Lihat A + B (sesuai ajar), bukan C |
| Orang tua anak di A + B | Lihat semua sekolah anak, **hanya** untuk data anak itu |
| Super Admin (Portal) | Semua organisasi. TPLATFORM: RLS bypass via role DB khusus |

### Subdomain

- Subdomain = **slug yayasan**: `yayasan-abc.edulink.id` — bukan per sekolah.
- Razons: satu brand untuk semua sekolah yayasan, dan onboarding lebih jelas.
- Alias per sekolah (opsional, P2): `<sekolah>.edulink.id` → redirect ke subdomain yayasan.

### Future

**Schema-per-organization** atau **database-per-organization** untuk paket Enterprise
yang butuh jaminan data eksklusif (Fase 8). Layering 2 level tetap sama — hanya
granularitasnya yang berubah.

## 1.5 Prinsip Produk

1. **School-first** — semua query data wajib scoped per `school_id`. Query lintas
   sekolah hanya untuk user dengan role organization-level, dan itu dievaluasi di
   server (RLS + permission), tidak pernah di frontend.
2. **Audit-everything** — aksi penting (ubah nilai, hapus siswa, ubah role) terekam audit log.
3. **Offline-friendly** — absensi guru harus tetap jalan walau internet lemah (lihat `12-offline-sync.md`).
4. **Bahasa Indonesia first** — UI memakai id-ID, i18n disiapkan sejak awal.
5. **Config-driven, bukan hardcode** — semua aturan bisnis & struktur pendidikan dapat
   diubah dari UI. Tidak ada angka bisnis di kode (`17-dynamic-configuration.md`).

## 1.6 Revenue Model & Segmentation

> ⚠️ **Revisi 2026-10 — semuanya dinamis.** Tabel di bawah adalah **nilai awal** (seed),
> bukan nilai yang di-hardcode. Paket, harga, kuota, dan durasi trial adalah **baris database**
> yang dikelola super admin lewat Plan Builder (`A11`, `02`). Lihat `17-dynamic-configuration.md`
> §17.4–§17.5 dan `04-data-model.md` §4.2.

### Segmentation: ORGANIZATION sebagai pelanggan

**Pelanggan = yayasan, bukan sekolah.** Ini konsekuensi model 2-level (§1.4).

| Sifat organization | Contoh | Kebutuhan utama |
|---|---|---|
| **Sekolah tunggal** | SD kecil, SMP 200 siswa (yayasan = 1 sekolah) | Absensi + nilai + SPP dasar |
| **Yayasan kecil** | 2–3 sekolah, total < 2.000 siswa | + lintas-sekolah, PPDB online, WA blast |
| **Yayasan menengah** | 5–10 sekolah, total < 10.000 siswa | + konsolidasi keuangan, laporan gabungan |
| **Jaringan besar** | 10+ sekolah, total > 10.000 siswa | + domain custom, privilege tinggi, SLA, onboarding dedicated |

Kriteria penentuan paket: **jumlah sekolah**, **total siswa lintas sekolah**, **jumlah guru**,
dan **kebutuhan integrasi** — semuanya field di `plans`, bukan aturan di kode.

### Kuota: pooled per organization

Kuota berlaku **per organization** (bukan per sekolah), dengan pengecualian:

| Kuota | Level | Sifat |
|---|---|---|
| Total siswa | organization | Hard cap.organization di 100% → blokir create siswa di **semua** sekolahnya |
| Total guru | organization | Hard cap |
| Storage | organization | Hard cap |
| Kuota per sekolah | school | **Soft cap** — yayasan admin bisa batasi agar 1 sekolah tidak menghabiskan kuota |

`plans.max_schools` juga membatasi jumlah sekolah yang boleh dibuat per organization.

### Paket (nilai awal, dapat diubah)

| Paket | Kriteria masuk | Cakupan modul | Kuota awal |
|---|---|---|---|
| Basic | 1 sekolah, ≤ 500 siswa | Absensi, nilai, rapor, jadwal, keuangan, pengumuman | 500 siswa · 1 sekolah · 10 GB |
| Standard | ≤ 5 sekolah, ≤ 2.500 siswa | + PPDB, tugas & materi, WA blast, laporan lintas sekolah | 2.500 siswa · 5 sekolah · 50 GB |
| Premium | ≤ 15 sekolah, ≤ 10.000 siswa | + domain custom, perpustakaan, HR, template rapor khusus, konsolidasi | 10.000 siswa · 15 sekolah · 200 GB |
| Enterprise | Custom | + seluruh modul, privilege tinggi, SLA, onboarding dedicated | Tak terbatas (custom) |

Nilai trial & retensi (juga configurable):
- `trial_days`: 14 (dapat berbeda per paket)
- `retention_days_after_terminate`: 90 (dapat berbeda per paket)

### Configurability

Setiap aturan bisnis (KKM, bobot nilai, batas izin, grace payment, dsb.) dapat diubah
oleh admin **organization** atau admin **sekolah** lewat halaman Pengaturan (`M1`) —
lihat `17-dynamic-configuration.md`. Ini yang membedakan EduLink dari SaaS sekolah yang kaku.

### Pembayaran

Billing ditangani platform (transfer manual / payment gateway + verifikasi di Portal).
**Satu invoice per organization**, bukan per sekolah — kecuali organisasi tersebut punya
**opsional split billing per sekolah** (`org.billing_split_by_school`, default false).

Periode tagihan bulanan atau tahunan — field di `plans` (`billing.period`).
