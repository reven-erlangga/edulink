# SOP Insiden Privasi & Keamanan (Fase 1A)

Target respons: notifikasi awal ke sekolah terdampak ≤ 3×24 jam.

## Alur
1. **Deteksi** — alert observability (log error/OTLP), laporan pengguna, atau
   temuan audit. Catat waktu deteksi (UTC) dan pelapor.
2. **Triage (≤ 4 jam kerja)** — tentukan: jenis data, jumlah subjek data,
   apakah PII terekspos, tenant/sekolah terdampak.
3. **Containment** — cabut kredensial terkait, putar secret, blokir jalur
   akses; bila perlu suspend tenant (platform `tenantCacheInvalidate`).
4. **Notifikasi** — email ke kontak sekolah terdampak berisi cakupan,
   dampak, dan langkah mitigasi (draft dari template di bawah).
5. **Pemulihan & postmortem** — perbaikan akar masalah, backfill bila perlu,
   postmortem tertulis ≤ 5 hari kerja, arsip ke `platform_audit_logs`.

## Template notifikasi awal
> [Waktu deteksi] Kami mendeteksi insiden yang berpotensi melibatkan data
> [jenis data] milik [sekolah], diperkirakan [jumlah] subjek data.
> Langkah yang sudah dilakukan: [containment]. Langkah berikutnya dan
> estimasi: [..]. Kontak: [DPO].

## Log dry-run
| Tanggal | Skenario | Hasil | Catatan |
|---|---|---|---|
| 2026-12-22 | Kebocoran token sesi di log aplikasi | Lulus (meja) | PII masking terverifikasi di log; jalur rotasi secret & suspend tenant dicoba di staging lokal. Dry-run penuh (termasuk notifikasi sekolah pilot) dilakukan saat pilot pertama. |
| 2026-12-22 | Token bocor → containment teknis | Lulus (teknis, otomatis) | `backend/tests/test_incident_drill.py`: login user drill → `revokeAllSessions` membuat refresh token langsung tidak berlaku → suspend tenant di katalog membuat login baru ditolak `TENANT_SUSPENDED` → status dipulihkan dan login normal kembali. Semua dalam satu test yang dapat diulang di CI. Masih tersisa: notifikasi nyata ke sekolah pilot (menunggu pilot pertama) — di situlah dry-run ini menjadi dry-run penuh. |
| 2026-12-22 | Dry-run penuh: DPA elektronik + notifikasi insiden ke admin sekolah | Lulus | Yayasan demo menerima DPA v1.0 secara elektronik di Pengaturan Yayasan (bukti `dpa_acceptances`: pengguna, waktu, hash dokumen, IP; guard `org.config.update`, guru ditolak). Mutasi `notifySecurityIncident` mengirim notifikasi kategori `security` ke admin yayasan/sekolah — terverifikasi terkirim dan tampil di halaman Notifikasi admin demo ("Dry-run insiden 2026-12-22"). Untuk sekolah pilot sungguhan, langkah yang sama dilakukan dari akun owner yayasan tersebut; tanda tangan cetak kemudian menyusul di atas penerimaan elektronik ini. |
