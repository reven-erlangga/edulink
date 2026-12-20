# Panduan Guru — Presensi Suara & Check-in Siswa

Dokumen operasional untuk sekolah pilot fitur presensi otomatis (`plans/31-presensi-otomatis.md`).

## Ringkasan fitur

| Jalur | Siapa | Cara | Fallback |
|---|---|---|---|
| QR dinamis + geofence | Siswa | Scan QR di layar guru → check-in dalam radius sekolah/kelas | Guru isi manual |
| Push notification + geofence | Siswa | Tap notifikasi → **Saya Hadir** → verifikasi lokasi | QR / guru manual |
| Input suara guru | Guru | Rekam ucapan → review usulan → **Terapkan** → **Kirim presensi** | Input manual / offline queue |

## Alur guru: isi presensi dengan suara

1. Buka **Presensi**, pilih kelas dan tanggal (kelas dari jadwal terpilih otomatis).
2. Tekan **Isi dengan suara** (tombol nonaktif saat offline atau fitur belum diaktifkan sekolah).
3. Tekan **Mulai rekam**, ucapkan pengecualian, misalnya:
   - “Budi sakit demam, Siti izin acara keluarga, Andi alpa, sisanya hadir”
   - “semua hadir kecuali Siti”
   - “Budi dan Andi sakit”
4. Rekaman berhenti otomatis di batas durasi sekolah (default 30 detik). Audio dikirim,
   diproses STT, lalu **tidak disimpan** di server.
5. **Sheet review** menampilkan transkrip dan usulan:
   - status tiap siswa dapat diubah, catatan diisi, atau usulan dihapus;
   - nama ambigu (mis. dua siswa bernama “Budi”) harus dipilih manual atau dilewati;
   - status ganda untuk siswa yang sama ditampilkan sebagai pilihan;
   - nama yang tidak dikenali tidak pernah diterapkan;
   - catatan wajib untuk `izin` dan `alpa`.
6. Tekan **Terapkan** — grid presensi terisi dengan badge **Suara**. Belum ada yang dikirim ke server.
7. Periksa grid, ubah manual bila perlu, lalu tekan **Kirim presensi** seperti biasa.
   Saat offline, perubahan masuk antrean perangkat dan tersinkron otomatis.

> Tidak ada auto-apply: semua usulan suara wajib melalui tombol **Terapkan**.

## Admin sekolah

- **Pengaturan Sekolah → Presensi Otomatis**: aktifkan `attendance.voice_enabled`, atur
  durasi maksimal, ukuran audio, ambang kemiripan nama, margin ambiguitas, leksikon status,
  rate limit, dan `attendance.voice_require_consent`.
- **Persetujuan Kebijakan Presensi Suara**: catat persetujuan sekolah (UU PDP) dengan versi
  kebijakan. Bila `voice_require_consent` aktif, endpoint suara menolak sebelum persetujuan
  dicatat.
- **Data Siswa → Nama panggilan**: isi `preferred_name` (mis. “Budi”) untuk membantu
  pengenalan nama oleh STT/parser.
- Titik lokasi & radius geofence sekolah/kelas diatur di bagian **Lokasi & Geofence Sekolah**.

## Konfigurasi terkait (config engine)

Semua ambang dibaca dari config engine (tanpa deploy):

- `attendance.checkin_enabled`, `attendance.push_checkin_enabled`
- `attendance.qr_rotation_seconds`, `attendance.qr_ttl_grace_buckets`, `attendance.checkin_window_minutes`
- `attendance.geofence_radius_m`, `attendance.geofence_max_accuracy_m`
- `attendance.voice_enabled`, `attendance.voice_max_audio_seconds`, `attendance.voice_max_audio_mb`
- `attendance.voice_match_min_score`, `attendance.voice_ambiguous_margin`, `attendance.voice_status_lexicon`
- `attendance.voice_rate_per_minute`, `attendance.voice_require_consent`

## Privasi & keamanan

- Audio diproses di memori (faster-whisper lokal, model `small` int8 CPU) dan tidak ditulis
  ke disk/log aplikasi. Tidak ada transkrip mentah atau nama siswa di log.
- Koordinat check-in tidak disimpan; hanya `geo_ok`, `distance_m`, `accuracy_m`.
- Audit: `attendance.checkin.open`, `attendance.checkin.apply`, `attendance.voice.parse`,
  `attendance.voice.apply`, `attendance.submit`.
- Metrik produk (tanpa PII) di `product_events`: `attendance.voice.parse`,
  `attendance.checkin.open`, `attendance.checkin.apply`, `attendance.submit`.

## Pilot & monitoring

1. Aktifkan flag hanya untuk 1 sekolah pilot; catat persetujuan bila consent diwajibkan.
2. Uji di Android + iPhone (PWA terpasang), sinyal lemah, dan kelas berisik.
3. Pantau metrik: jumlah usulan/ambigu/konflik, latensi STT, rasio check-in QR vs Push,
   dan keluhan guru. Tuning `voice_match_min_score` / `voice_ambiguous_margin` bila perlu.
4. Fallback manual dan offline queue harus tetap diuji setiap rilis.

Contoh query metrik (platform DB):

```sql
SELECT event, count(*) AS total
FROM product_events
WHERE event LIKE 'attendance.%'
GROUP BY event ORDER BY total DESC;
```
