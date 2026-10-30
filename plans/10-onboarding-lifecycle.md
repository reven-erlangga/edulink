# 10 · Onboarding, Account Lifecycle & Tenant Lifecycle

Ini menutup gap paling berbahaya di plan lama: **bagaimana siswa & orang tua mendapat akun**
(`02-features.md` B1 hanya menyebut email+password), dan **apa yang terjadi pada data yayasan
ketika paket berhenti / dibatalkan**.

> ## ⚠️ Revisi 2026-10 — org-first
>
> Alur onboarding **tidak lagi** "buat akun = buat sekolah". Sekarang:
>
> ```
> buat organization (yayasan)  →  pilih jenjang  →  buat sekolah #1  →  [buat sekolah #2, …]
> ```
>
> Karena itu ada **dua** wizard, dan ada **dua** level suspend. Detail di bawah.

---

## 10.1 Alur Tenant: Signup → Aktif → Bayar → Churn

```
  ┌────────────┐  ┌──────────┐  ┌─────────┐  ┌────────┐  ┌──────────┐  ┌───────────┐
  │  PENDING   │→ │ ONBOARDING│→ │ ACTIVE  │→ │ ACTIVE │→ │SUSPENDED │→ │ TERMINATED│
  │ (dibuat)  │  │  (setup)  │  │ (trial) │  │(paid)  │  │ (tunggak)│  │ (purge)   │
  └────────────┘  └──────────┘  └─────────┘  └────────┘  └──────────┘  └───────────┘
        │               │             │            │            │            │
   slug/domain    wizard setup    trial_end    invoice      grace 30d     retensi 90d
   + owner invite akan/try/convert  overdue
```

| Status | Login user org? | Yang boleh jalan | Batas |
|---|---|---|---|
| `pending` | ❌ (hanya owner invite) | — | invite valid 7 hari (`platform.invite_ttl_days`) |
| `onboarding` | ✅ | semua modul | wizard belum selesai |
| `active` | ✅ | semua modul | — |
| `past_due` | ✅ **read-only** | baca & export, **tidak bisa** tulis | invoice > `platform.invoice_due_days` |
| `suspended` | ❌ (pesan jelas) | hanya admin platform | tombol "aktifkan" |
| `terminated` | ❌ | hanya admin platform | retensi `plan.retention_days_after_terminate` (default 90) lalu purge |

### Status sekolah (terpisah dari organization)

| Status | Efek |
|---|---|
| `active` | Normal |
| `inactive` | Sekolah tidak aktif (mis. tutup/menggabung). Data **utuh**, tidak bisa diakses. User sekolah ini tetap login tapi diarahkan ke sekolah aktifnya |
| `suspended` | Sekolah bermasalah (mis. tunggakan internal yayasan). Data utuh, user sekolah ini **read-only** |
| `closed` | Sekolah ditutup permanen. Soft-delete, retensi mengikuti organization |

> **Penting:** suspend **organization** (nunggak ke EduLink) ≠ suspend **sekolah**
> (masalah internal yayasan). Dua masalah, dua tempat penanganan.

> **Keputusan produk penting: `past_due` = read-only, bukan blok login.**
> Guru yang sedang input nilai tidak boleh kehilangan akses mendadak — itu merusak
> data dan reputasi. Yang hilang cukup kemampuan menulis.

### Dunning (invoice tidak terbayar)

Semua angka di bawah berasal dari config `platform.*` (`17` §17.3) — **bukan konstanta**.
Super admin bisa mengubahnya tanpa deploy.

| Hari (sejak jatuh tempo) | Aksi |
|---|---|
| H+0 | Email + notifikasi ke owner: invoice jatuh tempo |
| H+3 | Reminder |
| `platform.invoice_due_days` (default H+7) | Tenant → `past_due` (read-only), notifikasi owner |
| `platform.suspend_after_days` (default H+30) | Tenant → `suspended` (login ditolak). Notifikasi owner + telepon CS |
| +30 hari lagi | Tagihan naik ke tim Collections |

Riwayat nilai, absensi, dan tagihan **tidak pernah** dihapus oleh proses dunning.

---

## 10.2 Onboarding Organization (Wizard A — sekali seumur akun)

**Sekali per organization.** Wizard ini milik owner yayasan dan dijalankan dari Portal.

| Step | Isi | Selesai bila |
|---|---|---|
| 1. Profil yayasan | nama, slug subdomain, NPSN yayasan, alamat, kontak | nama + slug terisi |
| 2. **Jenjang** | pilih satu atau lebih: SD / SMP / SMA / SMK (`N1`) | ≥1 jenjang dipilih |
| 3. Branding | warna, favicon, nama tampilan — berlaku untuk semua sekolah (scope default `organization`) | opsional |
| 4. Pengaturan yayasan | 12 key `org.*` (`17` §17.3), mostly default | opsional |
| 5. **Buat sekolah pertama** | nama, NPSN, jenjang (dari step 2), alamat | ada ≥1 sekolah |
| 6. Ringkasan | checklist + "Mulai pakai" | — |

Langkah **wajib**: 1, 2, 5.

Yang terjadi otomatis:
- `education_levels` dibuat dari `education_level_templates` untuk jenjang yang dipilih.
- `grade_levels` diturunkan untuk setiap jenjang (SMP→VII,VIII,IX · SMA→X,XI,XII).
- `majors` template untuk SMA/SMK.
- `subjects` template per kurikulum default.
- `owner` pertama otomatis dibuat dari email yang di super admin masukkan.

### 10.2b Onboarding Sekolah (Wizard B — per sekolah)

Berulang untuk tiap sekolah. Dipanggil owner yayasan.

| Step | Isi | Selesai bila |
|---|---|---|
| 1. Profil | nama, NPSN, jenjang, alamat, telepon | nama + jenjang terisi |
| 2. Branding | hanya kalau `org.branding_scope` = `school` atau `both` | opsional |
| 3. Tahun ajaran | tahun ajaran + semester aktif | ada 1 TA aktif |
| 4. Kelas | buat kelas + tingkat (dari `grade_levels` org) + jurusan + wali kelas | ada ≥1 kelas |
| 5. Kurikulum & mapel | pilih kurikulum → mapel org yang berlaku dievaluasi per tingkat | ada ≥1 mapel |
| 6. Guru | assign guru org ke kelas+mapel di sekolah ini | ada ≥1 guru |
| 7. Siswa | import Excel (dry-run → commit) | ada ≥1 siswa |
| 8. Orang tua | generate kode aktivasi / invite wali | opsional |
| 8b. **Pengaturan sekolah** | override config (KKM, bobot, batas absensi) — bawaan org | opsional |
| 9. Tagihan | jenis pembayaran (org) + generate bulan pertama | opsional |
| 10. Ringkasan | checklist + "Mulai pakai" | — |

Langkah **wajib** untuk menandai sekolah `ready`: **3, 4, 6, 7**.

> **Penting:** setelah wizard selesai, **tidak ada** yang terkunci pada default.
> Semua aturan bisa diubah kapan saja lewat halaman Pengaturan (`M1`).
> Default hanyalah titik awal — lihat `17-dynamic-configuration.md`.

### 10.2c Efek jenjang yang dipilih (step 2 Wizard A)

| Jenjang | `grade_levels` dibuat | Jurusan template | Kenaikan kelas | Rapor |
|---|---|---|---|---|
| SD | 1–6 | — | **tidak berlaku** (`has_promotion=false`) | format sederhana |
| SMP | VII–IX | — | berlaku (IX = kelulusan) | rapor + ranking |
| SMA | X–XII | IPA/IPS/Bahasa/… | berlaku (XII = kelulusan) | rapor per jurusan |
| SMK | X–XII | RPL/TKJ/DKV/… | berlaku (XII = kelulusan) | rapor per jurusan |

**Yayasan SMP + SMA** → dua set `grade_levels` terbentuk di level organization, dan
sekolah-sekolahnya mereference yang sesuai jenjang masing-masing. Tidak ada kodoan-numbering.

Detail skema: `17` §17.6 serta `07` §7.11.

Progress: `organizations.onboarding_state` (jsonb) untuk Wizard A,
`schools.onboarding_state` (jsonb) untuk Wizard B — supaya keduanya bisa dilanjutkan
dan supaya funnel bisa diukur (`15-metrics-analytics.md`).

### Undangan owner yayasan
- Saat create organization, super admin mengisi email/nama owner.
- Owner menerima **email aktivasi** (link, valid 7 hari) → set password → langsung login.
- Jika email tidak sampai: super admin bisa **kirim ulang** atau **reset password manual** (A6).
- Owner otomatis dapat role `owner` (`school_id = NULL`), organization otomatis
  dapat paket & fitur sesuai plan.
- Owner pertama adalah satu-satunya `owner`. Menambah owner berikutnya butuh
  transfer ownership (`org.role.assign`, hanya owner).

---

## 10.3 Akun Siswa & Orang Tua (tanpa email)

Ini gap yang paling menentukan apakah produk benar-benar dipakai di sekolah Indonesia.

### Siswa
| Item | Keputusan |
|---|---|
| Login ID | **NIS** (bukan email) |
| Password | Diatur saat aktivasi pertama |
| Aktivasi | **Kode aktivasi** 6 karakter, dibuat admin sekolah, single-use, berlaku 7 hari |
| Delivery kode |Dit cetak: dicetak oleh admin & dibagikan (kartu aktivasi) — **tidak butuh WA** |
| Reset password | Minta kode baru ke admin sekolah |
| Tidak ada email | ❌ email opsional; kalau diisi, hanya untuk notreceipt, bukan recovery |

Alur: `admin buat kode → Bagikan → siswa buka /aktivasi → masuk NIS + kode → set password → code hangus`.

Kode dibuat per siswa atau **massal** per kelas (pilih 30 siswa sekaligus → 30 kode) untuk
mempercepat distribute di kelas.

### Orang tua / Wali
| Item | Keputusan |
|---|---|
| Login ID | Email (kalau ada) **atau** nomor HP + kode aktivasi |
| Aktivasi | **Kode aktivasi** yang dibuat admin, dikirim via WhatsApp / SMS / print |
| Multi anak | Satu akun wali bisa tertaut ke **beberapa anak** di organization yang sama — termasuk di sekolah berbeda (`org.parent_single_account_all_schools`) |
| Multi organization | Akun **tidak** digabung lintas organization (satu orang = satu akun per yayasan) |
| Tanpa akun | Wali tanpa akun **tidak bisa** melihat apa pun — tidak ada "link publik tanpa login" (decided: data anak tidak boleh terbuka via link) |

Pentin: wali **tidak** melihat data anak lain, termasuk saudara sekelas, walau berada di
NFS yang sama (lihat `08-rbac-matrix.md` §8.4).

###XGuru & staff
Login email + password. Guru bisa punya email tanpa akun email (akun email "@sekolah.id"
dipakai sebagai identitas login saja, tidak perlu inbox aktif). Activation = email invite
atau link yang/Reference = reset manual oleh admin.

---

## 10.4 Kode Aktivasi

```
activation_codes: id, tenant_id, user_id, purpose(student|guardian|staff),
                  code_hash, expires_at, used_at, issued_by, channel
```
- Code disimpan sebagai **hash**, bukan plaintext (kode hilang = admin re-issue, bukan data bocor).
- 6 karakter dari alphabet tanpa karakter ambigu (`O0`, `I1`, `S5`) — penting karena dibaca guru orally / dari papan tulis.
- Rate limit: 5 percobaan aktivasi gagal per kode → kode hangus (anti brute-force kode pendek).
- Mass-issue per kelas: `POST /users/activation-codes { class_id, count }` → daftar kode siap cetak (PDF kartu aktivasi).

---

## 10.5 Suspend / Re-activate / Terminate

### Suspend organization (nunggak ke EduLink)
1. Super admin isi **alasan wajib**.
2. Login **semua user** di organization ditolak dengan pesan jelas.
3. **Tidak ada** data yang berubah/dihapus — di semua sekolahnya.
4. Notifikasi email ke owner + nomor HP sebagai fallback.
5. Support **tidak boleh** suspend (butuh superadmin) — `08` §8.6.

### Suspend sekolah (masalah internal yayasan)
1. **Owner yayasan** yang melakukan (bukan platform). Ini urusan internal yayasan.
2. User sekolah tersebut → **read-only**. User sekolah lain tidak terpengaruh.
3. Data utuh. Bisa di-reactivate kapan saja.
4. Tercatat di `audit_logs` dengan `school_id` terisi.

> Kenapa read-only untuk suspend sekolah? Supaya guru di sekolah lain tetap bisa bekerja,
> dan yayasan masih bisa melihat data untuk investigasi.

### Re-activate
1. User bisa login kembali.
2. **Tidak ada** data hilang, tidak perlu restore.
3. Dunning counter reset, tagihan jatuh tempo masuk ke follow-up biasa.

### Terminate (pembatalan organization)
1. Super admin konfirmasi dengan **ketik nama organization** (friction tinggi, destruktif).
2. Retention window: `plans.retention_days_after_terminate` (default **90 hari**, bisa berbeda
   per paket). Selama ini:
   - Data tersimpan utuh, tapi tidak bisa diakses user organization (hanya admin platform dengan
     `platform.organization.read_deleted`).
   - **Yayasan boleh export data kapan saja** (lihat §10.6) — ini kewajiban hukum sekaligus
     mitigasi churn.
   - Reminder H-60, H-30, H-7 ke owner (dihitung dari `retention_days_after_terminate`).
3. Setelah masa retensi habis: purge permanen (PII di-anonymize, data agregat disimpan).

### Close school (sekolah ditutup, yayasan tetap jalan)
- **Owner yayasan** bisa menutup sekolah (mis. sekolah tutup atau digabung).
- Soft-delete, `schools.status = 'closed'`. Data utuh selama organization masih aktif.
- User sekolah tsb tidak bisa login lagi. Riwayat & rapor tetap bisa diakses yayasan
  (untuk keperluan audit Dapodikdas).
- enrolment siswa yang belum lulus → harus dipindah dulu ke sekolah lain (via
  `transfers_between_schools`) atau ditandai `dropped` dengan alasan.

## 10.6 Export & Portabilitas Data (WAJIB ADA)

**Tidak ada fitur ini di plan lama — dan ini risiko hukum + commercial terbesar.**

Organization yang berhenti dari SaaS karena tidak bisa mengeluarkan datanya akan menjadi
sumber pertumbuhan yang rusak. Export adalah fitur, bukan nice-to-have.

Tiga level export, sesuai scope:

| Export | Siapa | Isi |
|---|---|---|
| **Per sekolah** | `admin`, `principal` | Data 1 sekolah saja |
| **Semua sekolah** | `owner` | Semua sekolah dalam yayasan |
| **Per anak (portabilitas)** | `student`, `parent` | Data pribadi mereka sendiri (`11` §11.6) |

```
exportData(scope) → ExportJob
  → .zip berisi (untuk scope "semua sekolah"):
    - manifest.json          (jumlah baris per entitas, timestamp, versi schema)
    - schools.csv            (daftar sekolah dalam export ini)
    - {slug-sekolah}/students.csv
    - {slug-sekolah}/teachers.csv
    - {slug-sekolah}/classes.csv
    - {slug-sekolah}/enrollments.csv
    - {slug-sekolah}/attendances/{tahun}/{bulan}.csv
    - {slug-sekolah}/grades/{kelas}/{mapel}.csv
    - {slug-sekolah}/payments.csv, {slug-sekolah}/bills.csv
    - {slug-sekolah}/report_cards/{tahun}/{semester}/.pdf   (P1)
    - files/manifest.csv     (URL bertanda tangan berlaku 7 hari)
    - organizations.csv      (data org-level: subjects, guardians, user accounts)
```

Aturan:
- Job async, notifikasi selesai. Untuk data besar, hasilnya berupa **signed URL** (S3, 7 hari).
- Export **menghormati permission** — `admin` hanya bisa 1 sekolah;
  `owner` bisa semua (`org.export.all_schools`).
- **PENTING:** export per-sekolah TIDAK boleh menyertakan data sekolah lain, walau
  organization sama. Ini wajib diuji (`08` §8.9 T7–T10).
- Format CSV: UTF-8 **dengan BOM** (supaya Excel Indonesia tidak berantakan),
  delimiter `;`, tanggal `DD/MM/YYYY`, angka desimal `,`.
- Export tersedia di status org `active`, `past_due`, `suspended`, dan selama retention
  `terminated`.
- Audit log: setiap export dicatat (`school_id` terisi kalau per-sekolah) — dan
  **notifikasi email ke owner** kalau diekspor oleh admin platform.

---

## 10.7 Quota & Downgrade

Rincian angka & grace period ada di `07-business-rules.md` §7.9. Yang penting secara produk:

Kuota berlaku **per organization**, bukan per sekolah.

| Kejadian | Dampak ke pelanggan |
|---|---|
| ≥90% kuota | Warning di dashboard + notifikasi owner & admin platform |
| ≥100% | Blokir **create siswa** di **semua** sekolah; delete & edit tetap jalan; **privilege pengguna lain tidak turun** |
| ≥100% jumlah sekolah | Blokir **create sekolah** baru |
| Soft cap per sekolah tercapai | Warning ke org admin saja — **tidak** memblokir |
| Downgrade plan | Notifikasi H-30 → modul non-included **tidak** langsung hilang (grace 7 hari) → **tidak ada** data yang dihapus |
| Downgrade plan hingga 1 sekolah | **Wizard resolusi**: pilih sekolah mana yang tetap aktif; others `inactive` (data utuh) |

Komunikasi ke sekolah harus eksplisit: EduLink **tidak pernah menghapus data** karena
tagihan yang belum dibayar atau karena downgrade.

---

## 10.8 Status Akun Pengguna (bukan organization)

| Transisi | Pemicu | Efek |
|---|---|---|
| `inactive` | admin menonaktifkan (pindah kerja, alumni) | tidak bisa login; histori & rapor lama tetap utuh |
| `locked` | 10 percobaan login gagal / deteksi token reuse | 30 menit, auto-unlock |
| `password_expired` | umur password > 180 hari (opsional) | paksa reset |
| `deleted` | soft delete, jika bukan siswa (siswa tidak punya delete default) | 30 hari restore |

Siswa yang `graduated` → akun tetap valid untuk melihat rapor, tapi modul aktif (tugas/tagihan
baru) mati. Lihat `07-business-rules.md` §7.4.3.

---

## 10.9 Keputusan yang Perlu Dikonfirmasi ke Tim Produk (⚠️)

| # | Keputusan | Usulan |
|---|---|---|
| O1 ✓ **dinamis** | ~~Panjang trial~~ → config | `plans.trial_days` + `platform.trial_days` (default 14 hari), kuota `plans.trial_max_students` (default 100) |
| O2 | Trial bisa diperpanjang? | Satu kali, 7 hari, via request di app |
| O2b | **Siapa yang bayar — yayasan atau sekolah?** | **Yayasan** (sudah diputuskan 2026-10). 1 invoice per organization |
| O2c | **Kuota di-pool di yayasan?** | **Ya** (sudah diputuskan). Plus soft cap opsional per sekolah |
| O2d | **Siswa boleh pindah antar sekolah?** | **Ya** (sudah diputuskan). `org.student_transfer_allowed` default true |
| O2e | **Guru boleh mengajar di >1 sekolah?** | **Ya** (sudah diputuskan). `org.teacher_multi_school` default true |
| O2f | **Satu akun orang tua lintas sekolah?** | **Ya, default** (sudah diputuskan). Bisa dimatikan per yayasan |
| O2g | **Branding di level yayasan atau sekolah?** | **Default yayasan** (sudah diputuskan). `org.branding_scope` |
| O3 | Mekanisme konversi trial→paid | Invoice manual + transfer (sudah direncanakan di `02` F5). Payment gateway P2 |
| O4 | Self-serve signup di Fase berapa? | v2 (Fase 8). Manual pilot lebih realistis |
| O5 | Periode tagihan | Bulanan (default) atau tahunan (potongan)? Tahunan butuh invoice per tahun |
| O6 ✓ **dinamis** | ~~Retention setelah terminate~~ → config | `plans.retention_days_after_terminate` (default 90) — **tetap wajib konfirmasi dengan tim legal**, default saja |
| O7 | Apakah CSV export bisa di-import kembali? | V1: ya, selama schema sama (import Students/Teachers/Classes). Export→import harus **round-trip test** |
| O8 | Kode aktivasi dicetak | Perlu **template kartu aktivasi** (PDF) — P0 untuk rollout |
| O9 | Kelas & mapel batch | "Copy struktur dari tahun lalu" (US-14) sangat menentukan kecepatan setup |
| O10 ✓ **dinamis** | Retention data per tabel | Sekolah bisa minta penghapusan wali (hak hapus data) — lihat `11-privacy-compliance.md` §11.6. Nilai retensi per tabel **juga** configurable |

---

## 10.10 Test Lifecycle (wajib di CI)

### Organization lifecycle

| # | Skenario | Ekspektasi |
|---|---|---|
| L1 | Organization suspended → semua user login | `403`, pesan jelas |
| L2 | Organization suspended → data **semua sekolah** tetap utuh | ✓ |
| L3 | Re-activate setelah suspend | user bisa login, data utuh |
| L4 | Suspend saat ada invoice unpaid | invoice status tetap, dunning lanjut |
| L5 | Downgrade plan | modul off setelah grace 7 hari, **0 baris terhapus** |
| L6 | Kuota 100% → create siswa di sekolah mana pun | ditolak; create assessment tetap jalan |
| L6b | Kuota sekolah 100% → `max_schools` tercapai | create sekolah ditolak |
| L7 | Terminate → export data | tetap bisa export selama masa retensi |
| L8 | Terminate → purge setelah retensi habis | PII gone, data agregat tetap |
| L9 | Export CSV → import kembali | jumlah baris & nilai identik (round-trip) |
| L10 | Kode aktivasi dipakai 2× | ditolak; kode hangus setelah 5 percobaan |
| L11 | Orang tua 2 anak di **2 sekolah berbeda** | dashboard menampilkan gabungan |
| L12 | Orang tua buka `studentId` anak orang lain | `PermissionDenied` |
| L13 | Ganti password → session lain dicabut | ✓ |
| L14 | Refresh token replay | seluruh rantai session dicabut + audit |
| L15 | Support platform export data organization | ditolak (hanya `owner`) |

### Multi-sekolah (blocker beta)

| # | Skenario | Ekspektasi |
|---|---|---|
| L16 | Organization punya 3 sekolah → `admin` dashboard | 3 sekolah terlihat |
| L17 | `admin` sekolah A → daftar sekolah | **hanya** sekolah A |
| L18 | Guru mengajar di SMP + SMA → jadwal | kelas dari 2 sekolah |
| L19 | Guru ajar di SMP + SMA → input nilai kelas SMA | **✓ boleh** |
| L20 | Export per-sekolah oleh `admin` A | **tidak** menyertakan sekolah B |
| L21 | Transfer siswa dari sekolah A ke B | enrollment lama `transferred`, baru `active`, riwayat utuh |
| L22 | `org.teacher_multi_school` → false dengan guru 2 sekolah | wizard resolusi muncul |
| L23 | Tutup sekolah (closed) | user sekolah tsb tidak bisa login, data tetap bisa diakses yayasan |
| L24 | Organization punya SMP + SMA → 2 set grade_levels | tidak bentrok kodenya |
| L25 | `owner` buka `student(id)` sekolah lain dalam org tsb | **✓ boleh** (memang owner) |
| L26 | `admin` A buka `student(id)` sekolah B | `PermissionDenied` |

L16–L20, L25, L26 adalah **blocker untuk beta** — bersama test isolation `08` §8.9 T7–T10.
