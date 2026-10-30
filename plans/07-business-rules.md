# 07 · Business Rules & Domain Logic

Dokumen ini mengisi celah terbesar di `02-features.md`: **fiturnya ada, aturannya belum**.
Setiap aturan di sini adalah wajib diimplementasikan di `backend/app/services/` dan diuji di
`backend/tests/test_rules/`.

> ## ⚠️ ATURAN SEMUA DINAMIS (keputusan 2026-10)
>
> **Tidak ada angka atau aturan di dokumen ini yang hardcode di kode.**
> Semua nilai yang disebut di bawah adalah **nilai default** yang datang dari
> **config engine** (`17-dynamic-configuration.md`), bukan konstanta Python.
>
> Cara baca tabel ini: kolom "Default" = nilai yang dipakai kalau config tidak diisi.
> Config key ada di registry `17` §17.3. Semua service wajib pakai:
>
> ```python
> # ❌ DILARANG
> if score >= 70: ...
>
> # ✅ WAJIB
> kkm = await resolve(ctx, "assessment.default_passing_grade")
> if score >= kkm: ...
> ```
>
> Kalau ada aturan di dokumen ini yang **tidak bisa** dibuat config, tulis alasannya
> eksplisit di kolom "Config Key" — jangan diam-diam hardcode.

---

## 7.1 Konvensi Umum

| Konvensi | Aturan | Config Key |
|---|---|---|
| Skala nilai | 0–100, desimal maksimal **1 angka** di belakang koma | `education.grading_scale` |
| Skala nilai rapor | **1 desimal** (bulat half-up), sesuai Kurikulum Merdeka | `education.grading_scale` |
| Pembulatan | `round half up`, dilakukan **satu kali** di akhir perhitungan, bukan per komponen | `billing.rounding_mode` |
| Mata uang | Rupiah bulat (`integer`), tanpa pecahan sen | `ui.currency_symbol` |
| Periode bulanan | `YYYY-MM` (contoh `2026-10`) | — (format internal) |
| Periode semester | `YYYY-Ganjil` / `YYYY-Genap` | — (format internal) |
| Tanggal | Tanggal sekolah dimulai **07:00** waktu lokal sekolah | `schedule.first_hour`, `ui.timezone` |
| Soft delete | Tidak pernah menghapus nilai, absensi, tagihan, atau pembayaran yang sudah tercatat | `07` §7.8.3 |
| Angka uang | Disimpan sebagai integer rupiah penuh (bukan sen) | — (tipe data) |

---

## 7.2 Penilaian

### 7.2.1 Konfigurasi bobot

Bobot tidak hardcode di kode. Disimpan di tabel `grade_weight_configs`
(lihat delta di `04-data-model.md` §4.14).

- Resolusi: **organization → subject → class_subject** (paling spesifik menang).
- Default saat onboarding organization: `tugas 30%, UH 20%, PTS 25%, PAS 25%` — key `assessment.weight_default`.
- Total bobot per `class_subject` harus **= 100**. Simpan tidak valid dari awal (organization baru boleh punya config tidak lengkap selama belum ada nilai).
- Perubahan bobot **tidak boleh** mengubah nilai yang sudah dihitung rapor semester
  yang sudah dipublikasikan. Rapor published bersifat **immutable snapshot** (`report_cards.payload`).

### 7.2.2 Formula nilai akhir

```
komponen_bernilai = komponen yang punya grade TERISI (score IS NOT NULL)
total_bobot       = Σ bobot_komponen_bernilai        ← bobot komponen kosong DIKECUALIKAN
nilai_akhir       = Σ (score_k × bobot_k) / total_bobot
nilai_rapor       = round(nilai_akhir, decimals)     ← half-up, jumlah desimal dari
                                                     education.grading_scale.decimals
```

Aturan tambahan:

1. **Komponen tanpa nilai dikeluarkan dari pembagi.** Guru yang belum input UH 3 belum
   menurunkan nilai siswa.
2. **Minimal kelengkapan nilai.** Bila jumlah komponen bernilai kurang dari
   `assessment.min_completion_pct` (default 50%) dari total komponen yang seharusnya ada
   → `nilai_akhir = null`, rapor **diblokir**, dan notifikasi ke wali kelas + admin
   sekolah. Ini mencegah rapor dengan angka yang tidak bermakna.
3. **Validasi.** `0 ≤ score ≤ max_score`; rentang skor dari `education.grading_scale`
   (default 0–100), boleh diubah per organization/sekolah dan per assessment.
4. **Nilai > max_score** ditolak (`ValidationError`), bukan di-clamp diam-diam.

### 7.2.3 Remedial

- Satu assessment boleh punya **maksimal 1** komponen remedial (`assessment.max_remedial_per_assessment`).
- Nilai remedial **menggantikan** score komponen asal (bukan `max()`), supaya tidak dipakai
  untuk manipulasi.
- **Maksimal 2 komponen remedial per mata pelajaran per semester** (`assessment.max_remedial_per_subject`). Lewat itu → blokir,
  wajib approval admin sekolah (`grader.override`, tercatat di audit log).
- Remedial hanya boleh dibuat jika nilai akhir (belum dipublikasikan) `< KKM`.

### 7.2.4 KKM

- Disimpan di `class_subject` sebagai `passing_grade` (1–100).
- Default saat buat `class_subject`: nilai dari `assessment.default_passing_grade` (default 70).

**Catatan:** KKM **tidak otomatis** menentukan boleh/tidak kenaikan kelas — lihat §7.4.1.

---

## 7.3 Absensi

### 7.3.1 Status

| Status | Menghitung hadir? | Efek lain |
|---|---|---|
| `hadir` | ya | — |
| `terlambat` | **ya** (dengan flag) | kolom `late_minutes`, memicu notifikasi ke wali |
| `sakit` | tidak | boleh disertai surat (lampiran) |
| `izin` | tidak | perlu alasan, boleh disertai surat |
| `alpa` | tidak | **punya konsekuensi** (§7.3.3) |

Alasan wajib diisi untuk `izin` dan `alpa` (dropdown + teks bebas). `sakit` opsional.

### 7.3.2 Batas izin

- Default: **6 hari izin per siswa per semester** — key `attendance.max_excused_days`.
- Setelah melewati batas → status otomatis `alpa`, **kecuali** ada persetujuan wali kelas
  (`attendance.override`, tercatat di audit log).
- Batas berlaku **gabungan** izin + sakit. Ketidakhadiran pada hari libur sekolah / hari libur nasional tidak dihitung.
- Ambang `max_excused_days` bisa **diatur berbeda per organization** atau per sekolah (mis. sekolah ketat 3 hari, sekolah lenient 12 hari).

### 7.3.3 Konsekuensi alpa

Alpa **tidak** mengubah nilai secara otomatis. Tapi:

- Jumlah alpa per bulan ditampilkan di dashboard wali kelas & orang tua.
- Total alpa per semester masuk ke **syarat kenaikan kelas** (§7.4).
- Ambang konsekuensi (mis. `> 10` hari alpa) → notifikasi ke admin sekolah untuk
  panggilan orang tua. Ambang default: `10` hari/semester — key `attendance.reminder_threshold`.

### 7.3.4 Waktu & locking

- Guru boleh menyunting sesi absensi **sampai 24 jam** setelah submit
  (`attendance.edit_window_hours`, default 24 — bisa diatur per organization atau sekolah).
- Setelah lewat → sesi **terkunci**; hanya admin sekolah yang bisa buka
  (`attendance.override`, wajib alasan, audit log).
- Sesi yang sudah `submitted` **dapat diubah**, bukan di-append — konsistensi rekap.
- Submit kosong / tidak ada satu pun siswa → `ValidationError`, tidak boleh "submit kosong".

---

## 7.4 Kenaikan kelas, Kelulusan, Keluar

### 7.4.1 Syarat kenaikan kelas (semua harus lolos)

1. **Nilai:** tiap mata pelajaran wajib yang punya nilai ≥ KKM. Mata pelajaran tanpa
   nilai (`null` §7.2.2.2) **menggagalkan** — artinya rapor harus sudah lengkap.
2. **Absensi:** total alpa ≤ `promotion.max_absent_per_semester` (default `6`).
3. **Tunggakan (opsional):** jika organization mengaktifkan `promotion.hold_if_unpaid`, maka
   siswa dengan tagihan `unpaid`/`partial` **ditahan** — status `pending_promotion`.
   Default: **tidak diaktifkan**, hanya menghasilkan **flag + daftar watchlist**.
   Menahan kenaikan kelas siswa karena SPP adalah keputusan sensitif, jadi
   default-nya harus selalu berupa peringatan, bukan penahanan otomatis.

### 7.4.2 Proses kenaikan

- Dipicu admin sekolah setelah rapor semester selesai, **per kelas** (bukan massal
  tanpa review). Confirmation dialog wajib (aksinya tidak reversible).
- Pencarian kelas tujuan:
  1. `grade_level` tujuan = `grade_level` asal + 1 **dan** jurusan sama.
  2. Kalau kapasitas penuh → kelas tujuan lain dengan jurusan sama.
  3. Kalau tidak ada → **overflow**: buat enrollment dengan `class_id` kosong
     (`needs_placement`) dan masukkan ke daftar "perlu penempatan". **Jangan** diam-diam
     menempatkan siswa ke kelas yang tidak sesuai jenjang/jurusannya.
- Yang tidak naik → `enrollments.status = 'dropped'` **dan** reasons dicatat di
  `promotion_holds`. Data nilai & absensi **tetap tersimpan**.
- Idempoten: menjalankan dua kali untuk kelas yang sama tidak boleh menduplikasi.

### 7.4.3 Kelulusan

- SMA/SMK kelas 12, SMP kelas 9 → saat naik tahun ajaran, `enrollments.status = 'graduated'`
  + `students.status = 'alumni'`.
- **Akun siswa tetap aktif** (bisa lihat rapor & riwayat) tapi kehilangan akses fitur aktif
  (tugas, tagihan baru).
- Data alumni **tidak** dihapus (syarat Dapodikdas & arsip).

### 7.4.4 Siswa keluar / pindah

- Alur: admin menandai `students.status = 'inactive'`, wajib alasan (pindah, dropout, dsb).
- Soft delete **tidak** menjadi pilihan default (arsip nilai bersifat wajib). `deleted_at`
  hanya dipakai untuk data yang salah input.
- Tagihan outstanding tetap ada & tetap tunggakan (kita tagih yang sudah jadi).

---

## 7.5 Keuangan

### 7.5.1 Generate tagihan

- `generateBills` bersifat **idempoten** pada key unik
  `(tenant_id, student_id, bill_type_id, period)` — menjalankan dua kali tidak
  menghasilkan duplikat.
- Scope: per `class`, per `grade_level`, atau seluruh sekolah.
- `period` wajib untuk billing bulanan; `frequency = once` mengabaikan period.

### 7.5.2 Prorate (siswa baru pindah masuk tengah periode)

```
prorate_factor = hari_efektif / hari_dalam_bulan
amount         = round(base_amount × prorate_factor)
minimum        = 1 hari (amount ≥ 1)
```

- Berlaku hanya untuk `bill_type.frequency = monthly`, dan hanya bila `billing.prorate_new_students = true`.
- Sumber `enrolled_at` = tanggal masuk siswa aktif.
- Kalau bulan penuh → prorate 1.0 (tidak ada pembulatan).

### 7.5.3 Diskon & Potongan

- Diskon disimpan **snapshot** di baris tagihan (`discount_amount`, `discount_label`).
  **Aturan diskon tidak pernah diterapkan ulang** pada tagihan lama; nilai historis harus stabil.
- Diskon bertingkat (Beasiswa KIP) **tidak** ada di v1 → lihat `16-strategy...md` (non-goals).
- Nominal diskon > base → `ValidationError`.

### 7.5.4 Pembayaran & pelunasan sebagian

```
sisa_tagihan   = amount - discount_amount - total_payments(status=verified)
status_tagihan = 
  void                    bila voided
  paid                   bila sisa <= 0
  partial                bila 0 < total_verified < amount
  unpaid                 bila total_verified == 0
```

- Pembayaran `pending` (bukti transfer masuk, belum diverifikasi) **tidak** mengurangi
  `sisa_tagihan`. Sisa hanya berubah setelah status `verified`.
- **Overpayment** (pembayaran > sisa) → otomatis jadi **kredit siswa**
  (`student_credits`), dipakai otomatis untuk tagihan berikutnya.
  Jangan sampai hilang.
- `payments.reference_no` unik **global** (bukan per sekolah) untuk mencegah
  transfer ganda didaftarkan dua kali. Ini lebih ketat dari `04-data-model.md` §4.8 —
  lihat delta.

### 7.5.5 Koreksi & void

- **Tidak boleh** mengedit tagihan yang sudah punya pembayaran `verified`.
- Jika perlu koreksi → `void` tagihan, lalu generate ulang (field `voided_at`, `void_reason`).
- Void **tidak menghapus** pembayaran — pembayaran jadi `orphaned`, wajib di-*refund*
  atau dipindah ke kredit siswa. Tidak boleh hilang dari rekap.
- Void butuh permission `billing.void` (P0 untuk admin/finance) + alasan wajib.

### 7.5.6 Keterlambatan

- `due_date` + grace period (default 10 hari). Lewat → masuk **rekap tunggakan** (`K4`).
- Denda keterlambatan **tidak ada** di v1 (non-goal, lihat `16-strategy...md`).
- Pengingat tunggakan otomatis: H-3, H+1, H+7 (ke wali; ke orang tua H+7) — configurable.

### 7.5.7 Fiskal

- Invoice platform (`invoices`) **tidak** punya pajak di v1 (P2). Kartu billing sekolah
  di Indonesia umumnya non-PKP — putuskan di Fase 5, jangan diasumsikan diam-diam.

---

## 7.6 Jadwal pelajaran

### 7.6.1 Deteksi bentrok

`upsertTimetableSlot` wajib menolak (bukan warning) jika ada slot bentrok pada
**slot/guru/kelas/ruang yang sama**, dengan `day_of_week` + rentang waktu overlap:

| # | Konflik | Deteksi |
|---|---|---|
| 1 | Kelas punya 2 mapel di jam sama | `class_id` + overlap waktu |
| 2 | Guru mengajar 2 kelas di jam sama | `teacher_id` + overlap waktu |
| 3 | Ruang dipakai 2 kelas di jam sama | `room` + overlap waktu |
| 4 | Guru melebihi batas JP | `schedule.max_teacher_hours_per_week` (default 24 JP) |
| 5 | Siswa melebihi batas JP | `schedule.max_student_hours_per_week` (default 40 JP) |

Bentrok dikembalikan sebagai `ConflictError` yang **menyebutkan id slot yang bentrok**,
bukan pesan generik.

### 7.6.2 Batas struktural

- `day_of_week`: 1 (Senin) – 6 (Sabtu). Minggu = 0, **dilarang**. Bisa diubah lewat `schedule.school_days`.
- Jam pelajaran: 07:00–14:00, dapat dikustom per organization (`schedule.first_hour` / `schedule.last_hour`).
- Jam istirahat di luar rentang slot (tidak bisa dijadwalkan).
- Satu `class_subject` boleh punya banyak slot (mis. 3 JP/minggu = 3 slot berbeda hari).

### 7.6.3 Proteksi Slot Terpakai

- Slot yang sudah dipakai untuk **absensi per jam** → edit jadwal pada slot itu butuh
  permission `timetable.override` (rekap absensi akan tidak sinkron).

---

## 7.7 PPDB

| Aturan | Nilai |
|---|---|
| Kuota | Σ `capacity` kelas tujuan pada tahun ajaran yang dibuka |
| Format nomor pendaftaran | `PPDB-{tahun}-{urut 4 digit}`, unik per organization |
| Dokumen maks | 5 berkas/pendaftar, PDF/JPG, ≤ 5 MB per berkas |
| Status | `submitted → verified → tested → (accepted / rejected / waitlisted) → enrolled` |
| Verifikasi | Hanya `submitted → verified` yang boleh diubah; tidak boleh melompat status |
| Koreksi berkas | Boleh selama status masih `submitted` |
| Dedup NISN | NISN sama **di organization berbeda** → tidak diblokir (satu anak boleh daftar di 2 sekolah). NISN sama **di organization yang sama** → warning di UI, hard block |
| Pendaftaran ganda | 1 NIS → 1 pendaftaran per `admission` |
| Konversi | Sekali saja. Setelah `enrolled`, form publik **ditutup** untuk pendaftar tersebut |
| Tutup pendaftaran | `status = closed` → form publik menolak pendaftar baru, pendaftar lama tetap bisa diverifikasi |
| Privasi | Pendaftar tidak melihat nilai tes seleksi — hanya status final |
| Pembayaran PPDB | **P2**. Kalau organization mengaktifkan `pay_admission_fee`, pendaftaran baru berstatus `verified` setelah pembayaran terkonfirmasi |

Konversi (H4) melakukan, dalam satu transaksi:
1. Buat `students` (dari data pendaftar) + `users` (akun siswa, perlu kode aktivasi).
2. Buat `guardians` + `student_guardians` dari kontak orang tua.
3. Buat `enrollments` di kelas tujuan.
4. Buat tagihan pertama bila dikonfigurasi.
5. Set `converted_student_id`, arsipkan dokumen pendaftar.

---

## 7.8 Data Master & Import

### 7.8.1 Aturan unik

| Data | Unik pada |
|---|---|
| `users.email` | `(organization_id, email)` — email boleh sama antar organization |
| `students.nis` | `(tenant_id, nis)` |
| `students.nisn` | `(tenant_id, nisn)` bila diisi (nullable, jadi bisa NULL dobel) |
| `classes.name` | `(tenant_id, academic_year_id, name)` |
| `subjects.code` | `(tenant_id, code)` |

NIS **wajib** dan tidak boleh kosong (dipakai sebagai identitas login siswa). Auto-generate
`{kodeSekolah}/{tahun}/{urut}` hanya bila flag `students.auto_nis` aktif di organization.

### 7.8.2 Import Excel

1. **Template resmi** (xlsx) diunduh dari app → **`dryRun = true` wajib pertama**.
2. Batas **10.000 baris** per file (lihat `14-nfr-slo.md`).
3. Per baris: validasi lengkap → hasil per baris
   `{ row, status: ok|error, errors[], before, after }`.
4. Semua `error` memblokir commit. Success ≥ 99% **tidak** berarti auto-commit — wajib
   review + tombol konfirmasi eksplisit.
5. Perilaku duplikat **wajib eksplisit** di UI: `skip` (default), `update`, `fail`.
   Tidak boleh diam-diam overwrite.
6. Job bersifat **asynchronous** (Arq) dengan progress yang bisa dipoll
   (`imports_exports`), dan notifikasi selesai ke pemicu.
7. Jobs yang gagal di tengah → **rollback semua** (atomic), bukan import separuh.

### 7.8.3 Soft delete

- Berlaku untuk: `students`, `teachers`, `users`, `subjects`, `classes`, `assignments`, `materials`.
- **Tidak** berlaku untuk: `grades`, `attendance_records`, `payments`, `student_bills`, `enrollments`.
  Rekap harus konsisten historis.
- Jendela pemulihan: **30 hari**, lalu di-purge permanen oleh job terjadwal.
- Soft-deleted record tidak muncul di picker/lookup, tapi tetap muncul di laporan historis
  dengan label "(dinonaktifkan)".

---

## 7.9 Kuota Paket (Enforcement)

| Ambang | Aksi |
|---|---|
| < 90% kuota | Tidak ada aksi |
| ≥ 90% | Warning di UI + notifikasi ke owner & admin platform |
| ≥ 100% | **Blokir** pembuatan siswa baru. Semua operasi lain tetap jalan |
| Downgrade paket | Notifikasi 30 hari sebelum → modul yang tidak termasuk dimatikan setelah **grace 7 hari**. Data **tidak** dihapus |

Data **tidak pernah** dihapus otomatis karena downgrade paket atau exceeded kuota.

Melewati kuota **tidak** menurunkan privilege: sekolah yang sudah 120% tetap bisa login dan
mengajar, hanya tidak bisa menambah siswa.

---

## 7.10 Konfigurasi (Semua Default Ada di Registry `17`)

Semua aturan di dokumen ini **wajib** configurable. Sumber config berurutan
(platform → plan → organization → school → kelas → mapel → pengguna) dijelaskan di
`17-dynamic-configuration.md` §17.2.

**Daftar key lengkap** (dengan tipe, rentang valid, dan siapa boleh override) ada di
`17-dynamic-configuration.md` **§17.3 Config Registry**. Tabel di bawah hanya peta
ringkas — bagian ini **tidak** adalah daftar definitif.

| Key | Default | Dipakai di |
|---|---|---|
| `assessment.default_passing_grade` | 70 | §7.2.4 |
| `assessment.weight_default` | `{tugas:30,uh:20,pts:25,pas:25}` | §7.2.1 |
| `assessment.min_completion_pct` | 50 | §7.2.2 |
| `assessment.max_remedial_per_assessment` | 1 | §7.2.3 |
| `assessment.max_remedial_per_subject` | 2 | §7.2.3 |
| `education.grading_scale` | `{min:0,max:100,decimals:1}` | §7.1, §7.2.2 |
| `attendance.max_excused_days` | 6 | §7.3.2 |
| `attendance.max_unexcused_days` | 6 | §7.4.1 |
| `attendance.edit_window_hours` | 24 | §7.3.4 |
| `attendance.reminder_threshold` | 10 | §7.3.3 |
| `promotion.require_passing_grade` | true | §7.4.1 |
| `promotion.max_absent_per_semester` | 6 | §7.4.1 |
| `promotion.hold_if_unpaid` | false | §7.4.1 |
| `promotion.auto_promote` | false | §7.4.2 |
| `promotion.allow_overflow` | true | §7.4.2 |
| `billing.prorate_new_students` | true | §7.5.2 |
| `billing.prorate_min_days` | 1 | §7.5.2 |
| `billing.grace_days` | 10 | §7.5.6 |
| `billing.allow_partial_payment` | true | §7.5.4 |
| `billing.allow_overpayment_credit` | true | §7.5.4 |
| `schedule.first_hour` | `"07:00"` | §7.6.2 |
| `schedule.last_hour` | `"14:00"` | §7.6.2 |
| `schedule.school_days` | `[1,2,3,4,5]` | §7.6.2 |
| `schedule.max_teacher_hours_per_week` | 24 | §7.6.1 |
| `schedule.max_student_hours_per_week` | 40 | §7.6.1 |
| `students.auto_nis` | false | §7.8.1 |
| `students.max_import_rows` | 10000 | §7.8.2 |

> Konvensi resolution & fallback:
> - Config tidak ada → pakai default di bawah.
> - Config ada tapi invalid (mis. diubah manual di DB) → warning/error di log + pakai default
>   (**jangan** crash production).
> - Config interdependent (mis. `weight_default` total harus 100) → validasi lintas-key saat
>   write, tolak kalau tidak valid.

---

## 7.11 Struktur Pendidikan Dinamis (Jenjang, Tingkat, Kurikulum)

Tidak ada `if grade == 12` di kode. Jenjang, tingkat, jurusan, dan kurikulum **dari database**.

| Konsep | Sumber | Contoh |
|---|---|---|
| Jenjang | `education_levels` (global, seeded) | SD, SMP, SMA, SMK |
| Tingkat kelas | `grade_levels` (per organization, customizable) | SMP: VII, VIII, IX · SMA: X, XI, XII |
| Jurusan | `majors` (per organization, untuk SMA/SMK) | SMA: IPA, IPS, Bahasa · SMK: RPL, TKJ, DKV |
| Kurikulum | `curricula` (global, seeded) | Merdeka, K13, K13 revisi |
| Skala nilai | `education.grading_scale` | `{min:0,max:100,decimals:1}` |
| Tingkat kelulusan | `grade_levels.is_graduating` | SMA: XII · SMP: IX · SD: tidak ada |

Dampak ke aturan:

1. **§7.4.2 Kenaikan kelas** — tingkat tujuan ditentukan dari `sort_order` berikutnya di
   `grade_levels`, bukan `grade_level + 1` aritmetika.
2. **§7.4.3 Kelulusan** — hanya berlaku untuk `grade_levels.is_graduating = true`.
   SD tidak punya kenaikan kelas → aturan ini otomatis tidak berlaku.
3. **§7.6 Jadwal** — batas JP per tingkat bisa berbeda (mis. kelas 1 SD lebih ringan
   dari kelas 12 SMA) lewat config override per kelas.
4. **§7.2 Penilaian** — KKM, bobot, dan komponen rapor bisa mengikuti kurikulum yang dipilih.
5. **Rapor** — format & komponen mengikuti `curricula`, bukan hardcode "Kurikulum Merdeka".

Lihat `17-dynamic-configuration.md` §17.6 untuk skema tabel lengkapnya.

---

## 7.12 Traceability ke `02-features.md`

| Fitur | Aturan |
|---|---|
| A3 set limit | §7.9 |
| **A11 plan builder** | `17` §17.4–§17.5 |
| **A12 config global** | `17` §17.3 |
| **M1–M9 pengaturan sekolah** | `17` §17.3, §17.10 |
| **M11 jenjang & tingkat dinamis** | §7.11 |
| **M12 kurikulum template** | §7.11 |
| A2 suspend organization | `10-onboarding-lifecycle.md` §10.5 |
| C1 CRUD siswa | §7.8.1, §7.8.3 |
| C6 kenaikan kelas | §7.4.1, §7.4.2 |
| C7 import/export | §7.8.2 |
| D1 absensi harian | §7.3.1–§7.3.4 |
| D3 jadwal + bentrok | §7.6.1–§7.6.3 |
| D4 penilaian | §7.2.1–§7.2.4 |
| D5 rapor | §7.2.2 (immutable snapshot) |
| F1 jenis pembayaran | §7.5.1 |
| F2 generate tagihan | §7.5.1, §7.5.2 |
| F3 verifikasi bayar | §7.5.4 |
| H1–H4 PPDB | §7.7 |
| K4 laporan tunggakan | §7.5.6 |
| **N1–N9 struktur pendidikan** | §7.11 |