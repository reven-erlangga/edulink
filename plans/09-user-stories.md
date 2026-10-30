# 09 · User Stories & Acceptance Criteria (P0)

`02-features.md` hanya berisi label fitur. Dokumen ini mengubahnya jadi kontrak kerja yang
bisa ditulis test. Format: **ID · story · acceptance criteria (Given/When/Then) · risiko**.

Aturan penulisan:
- Satu story = satu nilai bagi pengguna. Kalau butuh "dan", pecah dua story.
- AC wajib punya minimal 1 kasus negatif (permission/validasi).
- Story tanpa ID yang jelas **tidak masuk sprint**.
- AC yang butuh Keputusan produk ditandai `⚠️`.

Legend: 🔴=P0 blocker · 🟡=P0 penting · 🟢=P1

---

## 9.1 Autentikasi & Tenancy

### US-01 🔴 Login guru
**Sebagai** guru, **saya ingin** login dengan email + password, **agar** saya bisa masuk
mengajar.

AC:
1. Given email & password benar, When POST `/auth/login`, Then 200 dengan access token (15 mnt) + refresh cookie httpOnly, dan organization ter-resolve dari subdomain yayasan.
2. Given password salah 5× berturut, When login lagi, Then `429` selama 15 menit untuk kombinasi IP+email.
3. Given organization berstatus `suspended`, When login, Then `403 OrganizationSuspended` dengan pesan + kontak billing (bukan "akun tidak ditemukan" — jangan bocorkan).
4. Given user `is_active = false`, When login, Then `403 AccountDisabled`.
5. Given email ada di 2 organization berbeda, When login dari subdomain yayasan A, Then user A yang login (subdomain menentukan).
6. Given access token expired, When request, Then `401` + frontend otomatis refresh sekali, bukan loop.

### US-02 🔴 Refresh & rotasi token
1. Given refresh token valid, When POST `/auth/refresh`, Then access token baru **dan** refresh token baru; token lama langsung invalid.
2. Given refresh token yang sudah dipakai (replay), When POST refresh, Then **seluruh rantai session dicabut** + `audit_log` `session_reuse_detected`. Ini deteksi token theft.
3. Given access token masih valid, When POST refresh, Then 200 (idempoten per device).

### US-03 🔴 Logout & kick device
1. Given user login di 3 device, When revokeSession(id), Then device tsb kena `revoked_at`, token access-nya mati **saat itu juga** (cek blacklist Redis, bukan hanya expire).
2. Given "logout semua device", Then seluruh `user_sessions` user tsb dicabut.
3. Logout di browser **tidak** menghapus data login lain.

### US-04 🔴 Aktivasi akun siswa (bukan email-based)
**Sebagai** admin sekolah, **saya ingin** siswa login tanpa email, **agar** semua siswa bisa
dipakai (lihat `10-onboarding-lifecycle.md` §10.3).

1. Admin generate **kode aktivasi** (6 karakter) per siswa; kode hanya berlaku sekali.
2. Given kode valid, When siswa buka `/aktivasi` dan isi NIS + kode, Then Asked set password → akun aktif, kode hangus.
3. Given kode sudah dipakai, When dipakai lagi, Then `ValidationError`.
4. Given kode kadaluwarsa (> 7 hari), Then `ValidationError` + minta admin reset kode.
5. Login siswa setelah aktif: **NIS + password** (bukan email).
6. ⚠️siswa boleh reset password sendiri hanya lewat kode aktivasi baru dari admin — tidak ada email recovery untuk siswa. Confirm?

### US-05 🔴 Aktivasi akun orang tua
1. Given siswa punya data wali, When admin generate invite, Then wali menerima link/kode (channel ditentukan organization: WhatsApp / SMS / print).
2. Given wali punya akun di yayasan **lain**, Then tidak otomatis digabung (scoped per organization). Dalam satu yayasan, wali **otomatis** melihat semua anaknya di sekolah mana pun — kecuali `org.parent_single_account_all_schools = false`.
3. Wali tanpa akun → bisa melihat **hanya** anak yang tertaut.
4. **✓ Default: WA → SMS → print**, configurable per organization (`integrations.default_channel`).

### US-06 🔴 Ganti password sendiri
1. Butuh password lama (kecuali reset via token/aktivasi).
2. Password baru ≠ password lama, minimal 8 karakter.
3. Setelah ganti → **semua session lain dicabut** (best practice keamanan).
4. Rate limit: 5 percobaan/jam per akun.

### US-07 🔴 Reset password staff

1. Admin reset password guru → link reset berlaku `security.reset_ttl_hours` (default 24 jam), single-use.
2. Guru yang login di device lain **tidak langsung** kicked (reset password tidak merusak sesi guru yang sedang bekerja), kicked saat token berikutnya di-refresh. Configurable lewat `security.revoke_other_sessions_on_reset`. ⚠️ Confirm default-nya? Memaksa logout semua bisa merepotkan guru yang sedang input nilai.

---

## 9.2 Data Master

### US-10 🔴 CRUD siswa
1. Create: wajib `full_name`, `nis` (unik per **organization**), `gender`, `birth_date`, `class_id`. Field opsional boleh kosong.
2. NIS duplikat di organization yang sama → `ValidationError` dengan pesan jelas (bukan 500).
3. `nis` duplikat **di organization lain** → **tidak** error.
4. Foto siswa: maks 5 MB, hanya JPEG/PNG, auto-resize server ke maks 800px + thumbnail.
5. Update siswa yang **sudah punya nilai/tagihan** → boleh, dan historis **tidak** berubah (nilai referencing student_id).
6. Soft delete siswa yang punya riwayat → minta konfirmasi, tetap bisa di-restore 30 hari.
7. ⚠️ Apakah `student.delete` harus memblokir jika siswa punya tagihan unpaid? Usulan: blokir dengan pesan jelas. Confirm?

### US-11 🔴 Bulk import siswa
**Sebagai** admin sekolah, **saya ingin** import dari Excel, **agar** tidak mengetik 500 siswa.

1. Download template resmi xlsx dengan kolom & contoh.
2. Upload file (maks 10.000 baris) → **preview per baris** dengan status `ok`/`error` dan pesan spesifik per kolom.
3. Preview **tidak** menulis apa pun ke DB.
4. Tombol "Terapkan" hanya aktif bila **tidak ada** baris error.
5. Pilihan duplikat eksplisit: `lewati` (default) / `perbarui` / `gagalkan`.
6. Job async dengan progress; notifikasi email + in-app saat selesai.
7. Job gagal di tengah → **tidak ada** data yang terimport (rollback penuh).
8. Nama kolom yang tidak dikenal → tampil sebagai warning, bukan error fatal (supaya template lama sekolah tetap jalan).

### US-12 🔴 Template import boleh di-header map
AC tambahan (rekomendasi): school punya Excel sendiri dengan header berbeda → sediakan **mapping kolom** (source header → field target) sebelum preview. Ini nyata dipakai dan menurunkan support load.

### US-13 🔴 Penempatan siswa & kenaikan kelas
1. Pindahkan siswa antar kelas dalam TA yang sama →memperbarui `enrollments`, tampilkan warning kalau sudah ada nilai/absensi di kelas tujuan.
2. Kenaikan kelas: preview dulu — daftar siswa yang **lolos** / **gagal** + alasannya, baru konfirmasi.
3. Siswa yang gagal naik → muncul di daftar "perlu penempatan" dengan alasan.
4. Jalankan 2× → tidak menghasilkan duplikasi.
5. Pembatalan kenaikan kelas (sebelum semester baru dimulai) → **boleh**, dibalik penuh dengan audit log.

### US-14 🟡 Bulk edit kelas & mapel
1. Edit metadata kelas (wali kelas, kapasitas) massal.
2. Tambah mapel ke banyak kelas sekaligus (dengan pengaturan guru & JP).
3. ⚠️ Copy struktur kelas dari tahun lalu — fitur besar nilainya untuk admin sekolah (butuh ~2 hari). Masukkan P1 atau tidak? Rekomendasi: masukkan P1 karenaHAMPIR jadi syarat onboarding.

### US-15 🔴 CRUD guru
1. Guru dibuat sebagai `users(role=teacher)` + `teachers(profile)`.
2. Guru bisa punya banyak mapel (many-to-many ke `subjects`, bukan single `subject_specialty` seperti di `04-data-model.md` — lihat delta).
3. Menonaktifkan guru (`is_active=false`) → **histori nilai tetap utuh** dan tetap tampil di rapor lama.
4. Guru dinonaktifkan tidak bisa login, tapi tetap muncul di filter rapor historis.

---

## 9.3 Akademik

### US-20 🔴 Absensi harian per kelas
**Sebagai** guru, **saya ingin** isi absensi kelas saya dalam 1 layar, **agar** cepat.

1. Guru buka `/absensi` → daftar siswa kelas hari ini, semua default `hadir`.
2. Ubah status per siswa via tap (sakit/izin/alpa) + alasan wajib untuk izin/alpa.
3. Submit sekali → `attendance_sessions.status = submitted`, `submitted_at` tercatat.
4. Submit ulang dalam 24 jam → boleh (rekap konsisten, bukan append).
5. Submit kosong (tidak ada satu pun siswa yang diubah) → tetap boleh? Usulan: **boleh** dan tetap dicatat sebagai "tidak ada keterangan". Confirm? — sebelumnya di `07-business-rules.md` saya tulis tidak boleh; **pilih satu**.
6. Guru yang **tidak punya kelas hari ini** → tombol absensi disabled dengan alasan.
7. List siswa absensi otomatis **hanya siswa aktif di enrollment hari ini**.
8. Setelah 24 jam → banner "sesi terkunci, hubungi admin".

### US-21 🔴 Absensi per jam pelajaran (D2, P1)
1. Guru absen per slot jadwal; sesi punya `class_subject_id`.
2. Rekap bulanan bisa menggabungkan daily + per jam **tanpa double count** — harus jelas mana yang dipakai rapor.

### US-22 🔴 Input nilai massal
1. Guru buka assessment → spreadsheet grid (desktop) / kartu (mobile).
2. Autosave per sel (debounce 800 ms) — atau explicit Save? ⚠️ Autosave lebih cepat tapi risk of partial state; **usulan: autosave + tombol "Selesai" sebagai penutup**. Confirm?
3. Nilai di luar 0–`max_score` → field error inline, tidak_submit.
4. Skor desimal > 1 angka → bulatkan dengan warning.
5. Navigasi antar assessment **tidak** menghapus nilai yang sudah disimpan.
6. Kolom "nilai siswa lain" **tidak pernah** tampil (guru tidak boleh lihat nilai siswa yang bukan diajar? — lihat `08` §8.4).

### US-23 🔴 Perhitungan nilai akhir & rapor
1. Sesuai formula `07-business-rules.md` §7.2.2. Komponen kosong dikeluarkan dari pembagi.
2. Kelengkapan nilai < 50% → nilai akhir `null`, rapor **diblokir**, banner + notifikasi wali kelas.
3. Rapor yang dipublikasikan **tidak bisa diedit**. Koreksi harus lewat "buka rapor" (permission `report_card.publish` + alasan, audit log).
4. Rapor menampilkan: nilai per mapel, nilai akhir, ABSENSI, ranking kelas, deskriptor (template kurikulum organization), nomor & tanggal.
5. Ranking kelas ikut dihitung (bukan sekadar urutan absen).

### US-24 🟡 Remedial
1. Guru membuat komponen remedial untuk komponen yang nilainya < KKM.
2. Maksimal 1 per assessment; maksimal 2 per mapel/semester, lebih → butuh approval admin.

### US-25 🔴 Jadwal pelajaran & bentrok
1. Admin buat jadwal per kelas; UI drag-drop **dan** form manual (drag-drop saja tidak cukup untuk keyboard/screen reader).
2. Simpan slot yang bentrok → **ditolak** dengan pesan: "Bentrok dengan [nama guru] jam 07:00–08:30 di Kelas 7A".
3. Bentrok dicek untuk: kelas, guru, ruang.
4. Guru exceeding 24 JP/minggu → warning (bukan hard block, karena banyak sekolah memang begitu). Confirm?
5. Edit slot yang sudah dipakai absensi → butuh confirm eksplisit.

### US-26 🟡 Rekap absensi
1. Admin/ wali kelas: rekap per kelas per bulan, export Excel.
2. Guru hanya bisa rekap kelasnya.

---

## 9.4 Tugas & Materi (P0 di feature list, tapi fase baru — baca catatan)

> ⚠️ **Catatan**: `02-features.md` menandai E1–E4 sebagai P0, tapi `06-implementation-plan.md`
> menjadwalkannya di **Fase 6**, bukan MVP (Fase 0–4). Salah satu harus diubah. Rekomendasi:
> **turunkan ke P1** supaya MVP tetap/koherensi halaman. Confirm?

### US-28 🔴 Pilih jenjang & susun struktur kelas saat onboarding
**Sebagai** admin sekolah, **saya ingin** memilih jenjang dan otomatis dapat struktur kelas
yang benar, **agar** tidak salah set-up.

1. Wizard step 0: pilih SD / SMP / SMA / SMK (`N1`).
2. Setelah memilih → sistem membuat `grade_levels` sesuai jenjang:
   SD → 1–6; SMP → VII–IX; SMA/SMK → X–XII (`N2`).
3. Untuk SMA/SMK → Jurisdiction (IPA/IPS/RPL/TKJ/…) bisa dipilih & dibuat otomatis (`N3`).
4. Tingkat kelulusan ditandai otomatis (IX untuk SMP, XII untuk SMA/SMK) (`N4`).
5. Guru/admin **boleh** menghapus/menambah tingkat (mis. sekolah punya kelas tambahan).
6. SD: menu "Kenaikan Kelas" **tidak muncul** (tidak berlaku untuk SD).
7. Semua bisa diubah lagi kapan saja lewat Pengaturan Sekolah (`M1`).

### US-29 🔴 Halaman Pengaturan Sekolah (semua aturan dinamis)
**Sebagai** admin sekolah, **saya ingin** mengubah aturan sekolah tanpa menghubungi developer.

1. Halaman `/pengaturan` menampilkan semua key dari `configRegistry`, dikelompokkan
   (Akademik, Absensi, Jadwal, Keuangan, Data Master, Tampilan).
2. Tiap key punya label Bahasa Indonesia + penjelasan singkat.
3. Field menyesuaikan tipe (number/switch/select/text), termasuk batas min/max (`M2`).
4. Nilai yang tampil = **nilai efektif** (sudah di-resolve dari platform → plan → organization → sekolah).
5. Ada badge "diubah oleh sekolah ini" untuk yang override, dan "dari paket X" untuk bawaan.
6. Ada tombol **Reset ke bawaan paket** per key (`M6`).
7. Perubahan **langsung tervalidasi**: mis. total bobot nilai harus 100, tidak bisa disimpan kalau tidak (`M8`).
8. Ada tab **Riwayat Perubahan** — siapa mengubah apa, kapan, dari → ke (`M7`).
9. Opsi **override per kelas** (P1 `M4`): admin bisa mengubah KKM satu mapel untuk satu kelas saja.
10. Tidak ada satu pun angka bisnis yang harus lewat developer lagi.

### US-30 🔴 School switcher untuk user multi-sekolah
**Sebagai** guru yang mengajar di SMP & SMA yayasan yang sama, **saya ingin** berpindah
konteks sekolah, **agar** saya tidak salah input ke kelas yang salah.

1. Header menampilkan school switcher **hanya** kalau user punya akses >1 sekolah.
2. Switcher menampilkan nama sekolah + jenjang (bukan cuma nama — SMP & SMA bisa sama-sama ada).
3. Switch mengganti seluruh konteks: jadwal, absensi, nilai, tugas, notifikasi.
4. Switcher **tidak** mengubah permission — kalau tidak punya akses ke sekolah B, tidak muncul.
5. Default school = `is_primary` di `user_roles`; bisa diubah.
6. URL menyimpan sekolah aktif (`?school=<id>` atau path), jadi bisa di-bookmark & di-share.
7. Action dari user dengan akses tak sengaja salah sekolah → **tampilkan konfirmasi**
   kalau guru belum pernah input di sekolah ini ("Aksi ini di Sekolah B").
8. Analytics: `school_switched` event untuk mengukur guru yang aktif di >1 sekolah.

### US-31 🔴 Dashboard gabungan yayasan
**Sebagai** owner yayasan, **saya ingin** melihat semua sekolah dalam satu layar, **agar**
saya tahu mana yang bermasalah tanpa cek satu-satu.

1. KPI gabungan: total siswa, total guru, sekolah aktif, absensi hari ini (semua sekolah).
2. Tunggakan gabungan + per sekolah (dengan % tunggakan masing-masing).
3. Daftar sekolah dengan **health signal**: kelas belum dibuat, absensi 0 selama 3 hari,
   siswa overdue, PPDB belum dibuka. Warna/ikon jelas.
4. Drill-down: klik sekolah → dashboard sekolah itu.
5. Filter periode: hari ini / minggu ini / semester berjalan.
6. **WAJIB**: semua angka harus jelas sekolahnya. Jangan menampilkan total gabungan
   tanpa label asal-usulnya.
7. Query di-cache 60 detik (bukan data real-time — konsistensi > kecepatan).

### US-32 🔴 Transfer siswa antar sekolah
1. Admin sekolah A (atau org admin) membuat permintaan transfer siswa ke sekolah B.
2. Wajib alasan + tanggal efektif.
3. Status: `requested` → `approved` (org admin) → `executed`.
4. `executed`: enrollment lama `status='transferred'`, enrollment baru dibuat di sekolah B.
5. **Riwayat nilai & absensi tetap utuh** — riwayat milik siswa, bukan enrollment.
6. Tagihan yang belum lunas di sekolah A → **tidak** dipindah otomatis (keComplex financial).
   Harus ada keputusan: void di A & generate ulang di B.
7. Orang tua **diberi tahu** otomatis + bisa langsung melihat anak di sekolah baru.
8. Audit log lengkap: siapa, kapan, alasan.

### US-33 🟡 Tutup sekolah
1. `owner` bisa menutup sekolah (tutup / gabung ke sekolah lain).
2. **Wajib** konfirmasi dengan ketik nama sekolah + alasan.
3. Kalau masih ada siswa active, **tolak** — harus transfer dulu.
4. Setelah ditutup: user sekolah tsb tidak bisa login, tapi yayasan **tetap bisa** akses
   data historis (audit Dapodikdas).
5. Soft-delete. Bisa di-restore 30 hari.
6. Kuota organization tidak berubah (sekolah yang sudah pakai kuota tetap dihitung sampai
   retensi data habis) — atau lebih baik: **kurangi** kuota setelah purge.

### US-34 🟡 Guru membuat tugas
1. Guru pick mapel/kelas dari jadwal (hanya kelas yang diajar).
2. Judul wajib, deskripsi opsional, deadline opsional (default +7 hari), skor maks default 100.
3. Lampiran file maks 25 MB,dengan daftar putih MIME.
4. Publish → muncul di dashboard siswa.

### US-35 🟡 Siswa kumpulkan tugas
1. Siswa upload file &/atau teks, sebelum deadline.
2. Setelah deadline → `late = true`, tetap boleh upload (guru yang memutuskan).
3. Status tampil jelas: belum / sudah kumpul / terlambat / dinilai.
4. Setelah dinilai → read-only, tidak bisa diedit (supaya nilai yang sudah dinilai tidak diperdebatkan ulang).

---

## 9.5 Keuangan

### US-40 🔴 Buat jenis pembayaran
1. Nama (SPP), nominal default, frekuensi (bulanan/sekali/per semester).
2. Arsipkan (`is_active=false`) — bukan hapus, kalau sudah dipakai.

### US-41 🔴 Generate tagihan massal
1. Admin pilih jenis tagihan + scope (kelas/tingkat/semua) + periode.
2. Preview: jumlah siswa kena, total, contoh 5 baris. **Sebelum** commit.
3. Generate → tampilkan hasilnya (jumlah dibuat, jumlah di-skip karena duplikat, total).
4. Jalankan 2× untuk periode sama → **0 duplikat**.
5. Siswa yang masuk tengah bulan → prorate otomatis (lihat `07` §7.5.2).
6. ⚠️ Generate untuk periode yang sudah lewat (mis. lagi input buat 3 bulan lalu)? Usulan: izinkan dengan konfirmasi tambahan. Confirm?

### US-42 🔴 Catat & verifikasi pembayaran
1. Finance/petugas pilih tagihan unpaid/partial → catat pembayaran (tunai/transfer/VA).
2. Bukti transfer → upload foto + masukkan `reference_no` (nomor yang bank).
3. Status awal `pending` → **tidak** mengurangi tagihan.
4. Verifikasi → `verified`, tagihan jadi `partial` atau `paid`, kwitansi PDF otomatis.
5. Tolak → `rejected` + alasan wajib, notifikasi pemesan? (ke staff, bukan siswa langsung). Confirm?
6. Pembayaran > sisa → otomatis jadi **kredit siswa** dan tampil di UI.

### US-43 🟡 Laporan tunggakan
1. Rekap per kelas/per bulan: total tunggakan, jumlah siswa, modus tertunggak.
2. Drill-down ke daftar siswa dengan tagihan unpaid.
3. Export Excel + PDF.

### US-44 🟡 Tunggakan & kredit
1. Halaman "Kredit & Tunggakan" untuk finance.
2. Kredit dipakai otomatis ke tagihan berikutnya, sisa dikembalikan sebagai sisa kredit.
3. Riwayat_void/credit terlihat di audit log.

---

## 9.6 Komunikasi & Notifikasi

### US-50 🔴 Pengumuman
1. Admin buat pengumuman: judul, body, audiens (semua sekolah / kelas tertentu / personal / guru / siswa).
2. Preview audiens → jumlah penerima sebelum publish.
3. Publish → notifikasi in-app ke penerima + email (opsional).
4. Schedulenya: `published_at` bisa dijadwalkan (P1).
5. Expires → hilang dari daftar, tetap bisa dibuka lewat link lama.

### US-51 🟡 Notifikasi in-app
1. Event → notifikasi: nilai baru publish, absensi alpa, tagihan baru, tugas deadline, pembayaran masuk.
2. **Matriks event → penerima** wajib ada sebelum implementasi (lihat `14` §14.7).
3. Notifikasi belum dibaca = badge. Klik → ditandai read, redirect ke target.
4. Notifikasi lama (90 hari) di-archive.

### US-52 🟡 Broadcast WA/email (P1)
1. Admin pilih audiens → tulis pesan → preview jumlah penerima + estimasi biaya.
2. Kirim async via queue, progress per batch (jangan 1 request).
3. Rate limit provider ditangani; retry dengan backoff.
4. Kegagalan per penerima dicatat, tidak menghentikan yang lain.

---

## 9.7 Dashboard & Laporan

### US-60 🔴 Dashboard role-based
1. **Admin/owner**: total siswa/guru, absensi hari ini (rekap), tagihan tertunggak, tugas belum dinilai, PPDB status (kalau aktif).
2. **Guru**: kelas hari ini (dari jadwal), tugas menunggu dinilai, absensi belum diinput, siswa bermasalah (alpa tinggi/nilai rendah).
3. **Siswa**: jadwal hari ini, tugas deadline dekat, tagihan belum lunas, nilai terakhir.
4. **Orang tua**: rekap **gabungan anak**; jika >1 anak, ada selector tapi default "semua".
5. Semua angka punya **periode** yang jelas ("hari ini", "semester Ganjil 2026/2027") — bukan angka yatim.
6. Query dashboard dibatasi dataloader (N+1) dan cache 60 detik.

### US-61 🔴 Search global
> **Fitur ini belum ada di `02-features.md`.** Tapi admin 500 siswa akan membutuhkan
> "cari siswa" lebih dari yang tidak ada. Rekomendasi: **masukkan P0**.

1. Satu input search di header → cari siswa, guru, kelas,(tagihan.
2. Minimal-is-prefix atau substring, respons < 300 ms.
3. Scope search ikut permission (guru hanya cari siswa kelasnya).

### US-62 🔴 Export laporan
1. Semua laporan bisa export Excel; yang printed bisa PDF.
2. Export file besar (rapor semua kelas) → **job async** + notifikasi, bukan blocking request.
3. Export **menghormati scope** user — finance tidak bisa export nilai.

---

## 9.8 Admin App (Platform)

### US-70 🔴 Create organization + onboard
1. Super admin create organization: nama yayasan, slug (subdomain), paket, masa trial.
2. Form **wizard onboarding**: profil sekolah → branding → tahun ajaran/semester → kelas & mapel → import siswa → invite owner.
3. Setelah selesai, owner menerima email aktivasi (dari `10` §10.2).
4. Wizard A bisa **dilewati** dan dilanjutkan kapan saja (organization tidak boleh tersangkut di tengah onboarding).

### US-71 🔴 Suspend / activate organization
1. Super admin suspend dengan **alasan wajib**.
2. Segera efek: semua user organization **tidak bisa login** (dengan pesan jelas), data **semua sekolah** utuh.
3. Re-activate → semua bisa login lagi, **tidak ada** data yang hilang.
4. Jika ada invoice unpaid → suspend **menagih** invoice.

### US-72 🔴 Change plan / kuota
1. Super admin ubah paket → langsung efek (feature flags ikut).
2. Jika downgrade dan ada modul yang tidak termasuk → **grace 7 hari** + notifikasi ke owner (H-30).
3. Tidak ada data yang dihapus (lihat `07` §7.9).

### US-73 🟡 Impersonation
1. Super admin (dan support) bisa masuk sebagai `owner`.
2. Impersonated token **terkunci** (hanya organization tsb, maks 1 jam, maks 1 organization per sesi).
3. Banner besar di UI: "Anda masuk sebagai [nama], aksi Anda tercatat".
4. Semua aksi saat impersonate tercatat di `platform_audit_logs` **dan** `audit_logs` organization, dan **notifikasi email ke owner**.
5. Impersonate **tidak bisa** melakukan: delete organization/sekolah, refund pembayaran, billing platform.

### US-74 🟡 Platform stats
1. Dashboard: jumlah organization aktif/trial/suspended, jumlah sekolah, MRR, organization baru/bulan, churn.
2. Drill-down ke daftar organization dengan filter cepat (status, plan, tanggal).

### US-76 🔴 Plan Builder (Admin App)
**Sebagai** super admin, **saya ingin** membuat & mengubah paket tanpa developer.

1. CRUD paket: kode, nama, harga bulanan/tahunan (boleh kosong = custom).
2. Tentukan kuota: max siswa, storage, jumlah admin, jumlah guru.
3. Centang modul yang termasuk (attendance, grades, billing, assignments, ppdb, library, …).
4. **Override config per paket**: isi override untuk config yang perlu berbeda
   (mis. Enterprise boleh `attendance.edit_window_hours` = 72, Basic = 12).
5. Key `platform.*` **tidak bisa** di-override dari plan (`overridable_by_plan = false`).
6. Preview: "Dengan paket ini, organization X akan dapat modul apa & kuota berapa."
7. Simulasi downgrade (A15): preview dampak sebelum apply — termasuk data yang **tidak**
   akan dihapus.
8. Perubahan paket **langsung efektif** untuk organization (tidak perlu restart).
9. Semua perubahan paket tercatat di `platform_audit_logs`.

### US-75 🔴 Audit log
1. Super admin bisa baca audit log **semua organization** dengan filter (organization, school, actor, action, date).
2. Tenant bisa baca audit log sendiri (permission `audit.read`, hanya owner/admin).
3. **Jangan** pernah bisa edit/hapus audit log (immutable — hanya RLS/permission).

---

## 9.9 Quality Bar (lintas story)

| Item | Target |
|---|---|
| Unit + integration test | ≥ 70% coverage backend (Fase 7) |
| RBAC IDOR tests | 100% resolver by-id P0 (`08` §8.9) |
| E2E (Playwright) | login → kelas → absen → input nilai → tagihan **→ rapor publish** |
| Load (k6) | login, dashboard, absensi submit pada skala pilot |
| a11y | keyboard bisa absen (drag-drop punya alternatif form) |
| Loading state | tidak ada layar putih; skeleton untuk list, spinner untuk aksi |
| Error | pesan dalam Bahasa Indonesia, menyebut **field/nama** yang bermasalah |
| Offline (absensi) | lihat `12-offline-sync.md` |

---

## 9.10 Traceability

| Story | Fitur (`02`) | Fase (`06`) |
|---|---|---|
| US-01..09 | B1, B4, B5 | 1 |
| US-10..15 | C1–C7 | 2 |
| US-20..26 | D1–D4, D8 | 3 |
| **US-28 jenjang & struktur kelas** | **N1–N4** | **2** |
| **US-29 pengaturan sekolah** | **M1–M9** | **2** |
| US-34..35 | E1–E4 | 6 (tidak MVP) |
| **US-30 school switcher** | **O2, O10** | **3** |
| **US-31 dashboard gabungan yayasan** | **O3** | **3** |
| **US-32 transfer antar sekolah** | **O6** | **P1** |
| **US-33 tutup sekolah** | **O8** | **P1** |
| US-40..44 | F1–F4, F6 | 5 |
| US-50..52 | G1, G2, G4 | 6 |
| US-60..62 | K1–K5 | 3–5 |
| US-70..75 | A2, A3, A4, A6, A7, A9 | 1, 5 |
| **US-76 plan builder (admin)** | **A11, A12, A14, A15** | **5** |

## 9.11 Keputusan Pending (blocker untuk sprint plan)

| # | Pertanyaan | Usulan |
|---|---|---|
| ~~D1~~ | ~~E1–E4 P0 atau P1?~~ | **✓ P1** (selesai 2026-10) |
| D2 | Submit absensi kosong boleh/tidak? | **Configurable** — `attendance.allow_empty_submit` (default **true**: tetap dicatat sebagai "tidak ada keterangan") |
| D3 | Autosave nilai atau explicit save? | **Configurable** — `assessment.autosave_grades` (default true) + selalu ada tombol "Selesai" |
| D4 | Import dengan mapping kolom? | **Ya** (US-12), dan **wajib** untuk jenjang/tingkat dinamis |
| D5 | Copy struktur kelas dari tahun lalu? | **Ya, P1** |
| D6 | Global search masuk P0? | **Ya** |
| D7 | Kanal aktivasi wali default? | **WA → SMS → print**, configurable per organization (`integrations.default_channel`) |
| D8 | Generate tagihan untuk periode lewat? | **Configurable** — `billing.allow_backdated_bills` (default true, wajib konfirmasi tambahan) |
| D9 | Guru boleh lihat nilai antar mapel yang diajar? | **Tidak** (scope per mapel ajar), configurable lewat role permission |