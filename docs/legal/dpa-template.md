# Data Processing Agreement (DPA) — Template

Versi 1.0 · 2026-12-22 · (untuk ditandatangani dengan sekolah pilot pertama)

## 1. Para Pihak
- **Processor**: EduLink (platform SaaS manajemen sekolah).
- **Controller**: Yayasan/Sekolah pelanggan ("Sekolah").

## 2. Objek & Maksud
Pemrosesan data pribadi siswa, orang tua/wali, dan pendidik untuk layanan
manajemen sekolah (akademik, presensi, keuangan, komunikasi) sesuai
instruksi Sekolah dan UU No. 27 Tahun 2022 (PDP).

## 3. Data yang Diproses
Identitas (nama, NIS/NISN), kontak wali, data akademik & presensi,
data keuangan SPP, serta rekaman suara presensi bila fitur diaktifkan
sekolah (dengan consent yang tercatat di `consent_records`).

## 4. Kewajiban Processor
- Isolasi tenant via Row-Level Security + database per organisasi.
- PII masking pada log; tanpa PII di analytics events.
- Sub-processor hanya sesuai daftar di `subprocessors.md`.
- Retention & purge terjadwal (`scripts/retention_purge.py`), default:
  sesi kedaluwarsa segera, notifikasi terbaca 90 hari, audit log 365 hari,
  event produk 180 hari — dapat disesuaikan per kontrak.
- Bantuan pemenuhan hak subjek data: export & delete per sekolah/orang tua
  tersedia dari panel admin dan teruji (export CSV round-trip).

## 5. Keamanan & Insiden
Notifikasi insiden ke Sekolah selambat-lambatnya 3×24 jam sejak diketahui
(lihat `incident-sop.md`), termasuk cakupan dan langkah mitigasi.

## 6. Penghapusan di Akhir Layanan
Seluruh data tenant diekspor ke Sekolah, lalu dihapus dari sistem aktif
dan backup sesuai jadwal retensi backup.

## Tanda Tangan
| Sekolah | EduLink |
|---|---|
| Nama / Jabatan / Tanggal / Tanda tangan | Nama / Jabatan / Tanggal / Tanda tangan |
