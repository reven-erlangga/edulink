# 02 · Feature List (Lengkap)

Legend status in implementation plan: P0 = must-have MVP, P1 = penting (Bonus?), P2 = advanced / future.

## A. Tenant & Platform (Admin App)

| # | Fitur | Prio |
|---|---|---|
| A1 | Login super admin (2FA opsional) | P0 |
| A2 | CRUD organization (yayasan) + sekolah di dalamnya: create, suspend, activate, delete | P0 |
| A3 | Set paket langganan & limit per organization (kuota siswa, storage, modul, jumlah sekolah) | P0 |
| A4 | **Monitoring dashboard: health per organization & sekolah, siswa aktif, error rate, feature usage** | P0 |
| A5 | Konfigurasi organization: domain/subdomain, branding (logo, warna, favicon) | P1 |
| A6 | Manajemen user admin per organization (reset password, disable) | P0 |
| A7 | Audit log global (semua organization) dengan filter | P1 |
| A8 | Billing & invoice manual / Stripe | P1 |
| A9 | Fitur flags per organization (turn on/off modul) | P1 |
| A10 | Broadcast pengumuman ke semua organization | P2 |
| **A11** | **Plan builder: CRUD paket (harga, kuota, modul, config override)** | **P0** |
| **A12** | **Konfigurasi global platform (trial days, grace period, threshold)** | **P0** |
| **A13** | **Role permission template per plan** | **P1** |
| **A14** | **Preview effective config organization & sekolah (apakah sesuai paket)** | **P1** |
| **A15** | **Simulasi downgrade (preview dampak sebelum apply)** | **P1** |

## B. Autentikasi & Hak Akses (khusus client)

| # | Fitur | Prio |
|---|---|---|
| B1 | Login email+password (JWT access+refresh token) | P0 |
| B2 | Role-based access control **2-dimensi**: owner/admin/treasurer (yayasan) + admin/principal/it/teacher/student/parent/finance/librarian/staff (sekolah) | P0 |
| B3 | Custom permission per role per organization (fine-grained) | P1 |
| B4 | Reset password via email, session management (lihat/kick device) | P0 |
| B5 | 2FA (TOTP) untuk owner/admin yayasan & sekolah | P2 |

## C. Data Master (client)

| # | Fitur | Prio |
|---|---|---|
| C1 | CRUD Siswa (NIS, NISN, biodata, orang tua, foto) | P0 |
| C2 | CRUD Guru & staf (NIP, mata pelajaran, status) | P0 |
| C3 | CRUD Kelas (tingkat, jurusan, wali kelas, kapasitas) | P0 |
| C4 | CRUD Mata pelajaran & Kurikulum (K13/Merdeka) | P0 |
| C5 | Tahun ajaran & semester (aktif/riwayat) | P0 |
| C6 | CRUD penempatan siswa ke kelas + kenaikan kelas (naik kelas massal) | P0 |
| C7 | Import/export siswa (Excel/CSV), template unduhan | P0 |
| C8 | Kartu pelajar / QR identitas | P2 |

## D. Akademik

| # | Fitur | Prio |
|---|---|---|
| D1 | Absensi harian per kelas (izdah, sakit, izin, alpa) + rekap | P0 |
| D2 | Absensi mapel (per jam pelajaran) | P1 |
| D3 | Jadwal pelajaran: definisi + drag-drop UI min. detect bentrok | P0 |
| D4 | Penilaian: jenis nilai (uh, PTS, PAS, tugas), bobot, input massal | P0 |
| D5 | Rapor: generate (dari nilai + deskriptor), cetak PDF | P1 |
| D6 | E-Rapor Kurikulum Merdeka (capaian pembelajaran) | P2 |
| D7 | Bank soal & ujian online (CBT) | P2 |
| D8 | Kartu ujian & jadwal ujian | P1 |

## E. Tugas & Materi (P1 — turun dari P0, lihat `09` §9.11 D1)

> **Keputusan 2026-10:** E1–E4 diturunkan dari P0 ke **P1**. Alasannya: E1–E4 adalah fitur
> besar (upload, grading, feedback), sementara absensi + nilai sudah menutup 80% dari
> pain point utama. Mempertahankan E1–E4 sebagai P0 akan membuat MVP terlalu melebar dan
> berisiko tidak selesai. Modul ini tetap dikerjakan di Fase 6.

| # | Fitur | Prio |
|---|---|---|
| E1 | Guru buat tugas (deadline, lampiran file) | P1 |
| E2 | Siswa kumpul tugas online + status (dikumpul, telat, dinilai) | P1 |
| E3 | Materi/bahan ajar (upload berkas, tautan) | P1 |
| E4 | Penilaian tugas (grade + feedback) | P1 |
| E5 | Diskusi/komentar per tugas | P2 |

## F. Keuangan

| # | Fitur | Prio |
|---|---|---|
| F1 | Jenis pembayaran (SPP, isift, seragam, kegiatan) | P0 |
| F2 | Generate tagihan massal per kelas/tingkat/bulan | P0 |
| F3 | Pencatatan pembayaran + verifikasi tata usaha | P0 |
| F4 | Kwitansi (PDF) + riwayat | P1 |
| F5 | Integrasi payment gateway (Midtrans/Xendit) | P2 |
| F6 | Laporan keuangan (per periode, per kelas) | P1 |
| F7 | Beasiswa/potongan biaya | P2 |

## G. Komunikasi

| # | Fitur | Prio |
|---|---|---|
| G1 | Pengumuman (per kelas / sekolah / personal) | P0 |
| G2 | Notifikasi in-app (websocket/browser push) | P1 |
| G3 | Chat 1-on-1 guru↔ortu | P2 |
| G4 | Email / WhatsApp blast (via provider) | P1 |
| G5 | Form survey / polling | P2 |

## H. PPDB (Penerimaan Peserta Didik Baru)

| # | Fitur | Prio |
|---|---|---|
| H1 | Formulir pendaftaran online (publik, tanpa login) | P1 |
| H2 | Verifikasi berkas & status pendaftaran | P1 |
| H3 | Seleksi: nilai tes, wawancara, status lulus | P1 |
| H4 | Konversi calon → siswa aktif | P1 |
| H5 | Pembayaran biaya PPDB | P2 |

## I. Perpustakaan & Sarana (P2)

| # | Fitur | Prio |
|---|---|---|
| I1 | Katalog buku, peminjaman & pengembalian | P2 |
| I2 | Denda keterlambatan | P2 |
| I3 | Inventaris sarana/prasarana | P2 |

## J. Kehadiran Pegawai & HR (P1)

| # | Fitur | Prio |
|---|---|---|
| J1 | Presensi pegawai & guru | P1 |
| J2 | Todo cuti/izin pegawai | P2 |
| J3 | Penggajian sederhana | P2 |

## K. Laporan & Dashboard

| # | Fitur | Prio |
|---|---|---|
| K1 | Dashboard role-based (owner/adm, guru, siswa, ortu) | P0 |
| K2 | Rekap absensi per kelas/bulan, grafik | P0 |
| K3 | Analisis nilai (naik/turun, rank, grafik) | P1 |
| K4 | Laporan keuangan & tunggakan | P1 |
| K5 | Export Excel/PDF semua laporan | P1 |
| K6 | Audit log organization (per sekolah, tersaring di UI) | P1 |

## L. Platform UX (client)

| # | Fitur | Prio |
|---|---|---|
| L1 | Multi-tenant lookup by subdomain yayasan + custom domain | P0 |
| L2 | Whitelabel (logo, warna, nama) per organization (dapat di-override per sekolah) | P1 |
| L3 | Dark mode, responsive mobile-first | P0 |
| L4 | PWA (installable, offline shell + antrean absensi) | P0 |
| L5 | i18n (id-ID default, en fallback) | P1 |

---

## M. Konfigurasi Dinamis (Config Engine)

> Modul baru yang lahir dari keputusan "semua aturan harus dinamis" (`17-dynamic-configuration.md`).
> Tanpa modul ini, setiap variasi aturan sekolah butuh release baru.

| # | Fitur | Prio |
|---|---|---|
| **M1** | **Halaman Pengaturan (Yayasan & Sekolah) — semua aturan bisnis bisa diubah tanpa developer** | **P0** |
| **M2** | **Config registry: daftar semua key + tipe + rentang valid + metadata** | **P0** |
| **M3** | **Hierarki config: platform → plan → organization → school → kelas → mapel → pengguna** | **P0** |
| **M4** | **Override per kelas & per mapel (KKM khusus kelas XII IPA, dsb)** | **P1** |
| **M5** | **"Lihat Semua Pengaturan Efektif" — resolusi akhir semua key** | **P0** |
| **M6** | **Reset config ke default / ke nilai plan** | **P0** |
| **M7** | **Riwayat perubahan config (audit: sebelum → sesudah, siapa, kapan)** | **P0** |
| **M8** | **Validasi lintas-key (mis. total bobot nilai harus 100)** | **P0** |
| **M9** | **Peringatan config yang berdampak pada data historis** | **P1** |
| **M10** | **Template rapor: sekolah bisa upload kop & atur format (bukan hardcode)** | **P1** |
| **M11** | **Jenjang & tingkat kelas dinamis di level yayasan (SD/SMP/SMA/SMK + custom)** | **P0** |
| **M12** | **Daftar kurikulum (Merdeka, K13, revisi) sebagai template, bukan enum** | **P0** |
| **M13** | **Sekolah pilih kurikulum saat onboarding, bisa ganti (untuk tahun baru)** | **P1** |
| **M14** | **Konfigurasi tampilan: zona waktu, format tanggal, simbol mata uang, locale** | **P1** |
| **M15** | **Bulk update config (beberapa key sekaligus, atomik)** | **P1** |
| **M16** | **Export/import konfigurasi yayasan (file JSON, untuk migrasi antar yayasan)** | **P2** |
| **M17** | **Preset pengaturan siap pakai (mis. "Preset SMP Merdeka", "Preset SMK RPL")** | **P2** |

---

## N. Struktur Pendidikan & Kurikulum (Dinamis)

| # | Fitur | Prio |
|---|---|---|
| **N1** | Pilih jenjang saat onboarding organization (satu atau lebih) | **P0** |
| **N2** | Tingkat kelas dinamis **per yayasan** (SD 1–6, SMP 7–9, SMA/SMK 10–12) | **P0** |
| **N3** | Jurusan **per yayasan** untuk SMA/SMK (IPA, IPS, RPL, TKJ, ...) | **P1** |
| **N4** | Tingkat kelulusan ditandai (graduating) — menentukan rapor & alumni | **P0** |
| **N5** | Kustom tingkat kelas untuk sekolah non-standar | **P2** |
| **N6** | Kurikulum sebagai template (pilih saat setup, bisa upgrade) | **P1** |
| **N7** | Mata pelajaran template per kurikulum & tingkat | **P1** |
| **N8** | Bobot penilaian default per kurikulum | **P1** |
| **N9** | Komponen rapor per kurikulum (deskriptor, catatan) | **P1** |

---

## O. Multi-Sekolah (Yayasan)

> Modul baru dari keputusan model 2-level (`01` §1.4). Tanpa ini, yayasan dengan 10 sekolah harus
> setup manual 10 kali — dan itu penyebab utama waktu onboarding meledak.

| # | Fitur | Prio |
|---|---|---|
| **O1** | **Buat sekolah baru dalam yayasan (Wizard B berulang)** | **P0** |
| **O2** | **School switcher untuk user multi-sekolah (guru/ortu)** | **P0** |
| **O3** | **Dashboard gabungan yayasan: total siswa, absensi, keuangan lintas sekolah** | **P0** |
| **O4** | **Kelola user_roles: assign role per sekolah** | **P0** |
| **O5** | **Soft cap kuota per sekolah** | **P1** |
| **O6** | **Transfer siswa antar sekolah dalam yayasan** | **P1** |
| **O7** | **Transfer ownership yayasan** | **P0** |
| **O8** | **Tutup sekolah (soft-delete, data tetap bisa diakses yayasan)** | **P1** |
| **O9** | **Suspend sekolah (read-only) tanpa suspend organization** | **P1** |
| **O10** | **Guru mengajar di >1 sekolah — jadwal & nilai gabungan** | **P0** |
| **O11** | **Orang tua dengan anak di >1 sekolah — dashboard gabungan** | **P0** |
| **O12** | **Konfigurasi 12 key `org.*` (multi-sekolah, branding, transfer, dll)** | **P0** |
| **O13** | **Import Excel massal lintas sekolah (sekolah sebagai kolom)** | **P1** |
| **O14** | **Ekspor data per-sekolah vs seluruh yayasan** | **P0** |
| **O15** | **Report regulator (Dapodikdas) lintas sekolah sekali jalan** | **P1** |

---

## Ringkasan Metric

- **P0**: ~55 item → target MVP (Fase 0–4)
- **P1**: ~40 item → Fase 5–7
- **P2**: ~25 item → Fase 8+ (v2.x)

> Angka di atas memperhitungkan: E1–E4 turun ke P1; modul M (config engine, 17 item),
> N (struktur pendidikan, 9 item), dan **O (multi-sekolah, 15 item)** masuk sebagai P0/P1 baru.

## Peta Modul → Config Engine (`17`)

| Modul | Bagian yang Depends on Config |
|---|---|
| **M** | Seluruhnya — ini inti dynamic config |
| **N** | Struktur pendidikan & kurikulum (dinamis) |
| **O** | Multi-sekolah: wizard B, school switcher, transfer, role per sekolah |
| **D** Akademik | KKM, bobot nilai, batas absensi — semua via config (`17` §17.3) |
| **F** Keuangan | Grace days, prorate, metode bayar — semua via config |
| **C** Data master | Format NIS, batas import, kurikulum |
| **L** Platform UX | Branding, format tanggal, locale, timezone |
| **A** Platform | Plan builder, config global (`A11`, `A12`) |
