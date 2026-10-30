# 11 · Privacy, Legal & Compliance

> ⚠️ **Dokumen ini adalah kerangka teknis, bukan nasihat hukum.** Semua poin di bawah
> wajib diverifikasi oleh konsultan hukum Indonesia sebelum produk ini|Issue. Yang paling
> penting: **konsultasi ini bukan opsional** — produk ini memproses data anak
> (*data pribadi anak*) dan memproses data secara lintas negara (*cross-border*) lewat
> WhatsApp Business API dan payment gateway. Keduanya punya aturan yang berbeda.

Plan lama **tidak punya satu pun** dokumen legal/compliance. Ini gap yang paling berisiko.

---

## 11.1 Peran Legal dalam Model EduLink

| Peran | pihak | Kewajiban |
|---|---|---|
| **Pengendali Data Pribadi** (*Data Subject Controller*) | **Sekolah / yayasan** | Menentukan tujuan & cara pemrosesan, memberikan persetujuan ke wali, bertanggung jawab ke orang tua |
| **Pengolah Data Pribadi** (*Data Processor*) | **EduLink** | Memproses hanya atas instruksi sekolah, menjaga kerahasiaan, delete atas instruksi |
| **Sub-processor** | WhatsApp (Meta), Midtrans/Xendit, provider email, cloud storage | Diproses juga oleh pihak ketiga — harus **disampaikan** ke sekolah dan EduLink |

Konsekuensi arsitektur yang harus ada di kode:

1. Setiap **organization** punya konfigurasi pemrosesan sendiri (nama pengendali, kontak DPO,
   kebijakan retensi). Kalau tiap sekolah punya DPO sendiri, itu override per sekolah.
2. **EduLink tidak pernah memakai data siswa** untuk hal lain (tidak untuk training model,
   tidak untuk analytics lintas organization, tidak untuk iklan).
   - Metrik produk boleh dihitung **hanya secara agregat & anonim** (`15-metrics-analytics.md`).
3. Semua operasi **mengikuti** instruksi organization (export, delete) — produk sudah mendukungnya (`10-onboarding-lifecycle.md` §10.6).

---

## 11.2 UU PDP No. 27/2022 — Poin yang Mempengaruhi Produk

| Aspek UU PDP | Impact ke EduLink |
|---|---|
| **Persetujuan** (*consent*) | Wajib untuk memproses data anak — persetujuan dari **orang tua/wali** (bukan dari siswa) |
| **Data pribadi anak** | Ada ketentuan khusus: penggunaan data untuk keperluan **iklan/komersial** dilarang. Jangan pakai data siswa untuk marketing dengan persetujuan terpisah dari persetujuan operasional |
| **Purpose limitation** | Data yang dikumpulkan harus dipakai sesuai tujuan. Beispiel: NIK **tidak boleh** dipakai untuk export ke gateway pembayaran |
| **Hak subjek data** | Akses, koreksi, hapus, **portabilitas**, menolak pemrosesan tertentu — harus bisa dijawab |
| **Data localization** | Data **penyimpanan** wajib di Indonesia; **transfer ke luar negeri** punya syarat tambahan (pelaku data, tujuan, jaminan, persetujuan) |
| **Data pengolah** | Wajib menandatangani **Perjanjian Pengolahan Data (DPA)** dengan pengendali + daftar sub-processor |
| **Keamanan** | Wajibkendali keamanan yang sesuai + **penanganan insiden** memberitahu pengendali |
| **Notifikasi insiden** | 3 × 24 jam ke **korban** dan **lembaga** sejak diketahui |
| **Data Breach** | Wajib memberitahu pengendali dalam 72 jam, lalu detaillog & remediasi |
| **Penegakan** | Sanksi administratif & pidana (pidanaydata tanpa hak)** |

### Yang paling berisiko di model ini

1. **WA Blast ke nomor wali** = transfer ke luar negeri (Meta, server di luar Indonesia).
   → Perlu: persetujuan terpisah untuk komunikasi via WA, dan daftar sub-processorMeta di privacy policy.
2. **Payment gateway** = transfer data ke luar negeri.
   → Jangan kirim data yang tidak perlu. Kirim **nominal + nama**, bukan NIK/alamat lengkap.
3. **Data anak** dipakai untuk analitik perilaku (mis. "siswa dengan absensi X kemungkinan drop-out") → ini **profiling**, perlu dasar hukum yang jelas dan diberitahukan ke wali.

---

## 11.3 Dokumen Legal yang Harus Ada (Checklist)

| # | Dokumen | Siapa yang menyiapkan | Kapan |
|---|---|---|---|
| L-1 | **Kebijakan Privasi** (publik, Indonesian) | Legal + EduLink | Sebelum beta |
| L-2 | **Syarat & Ketentuan** (ToS) | Legal | Sebelum beta |
| L-3 | **DPA (Perjanjian Pengolahan Data)** — template | Legal | **Sebelum** sekolah pertama |
| L-4 | **Dokumen Persetujuan Wali** (*parental consent form*) | Legal + EduLink | **Sebelum** data siswa masuk |
| L-5 | **Daftar Sub-processor** (dipublikasikan, bisa berubah) | EduLink | Sebelum beta |
| L-6 | **SOP DPO / Insiden** (internal) | Tim | Sebelum beta |
| L-7 | **Papan Pengumuman Pelanggaran** (*breach notice template*) | Legal | Sebelum beta |
| L-8 | **Instruksi Penghapusan Data** (prosedur, template, SLA) | Tim | Sebelum beta |
| L-9 | **Kebijakan Cookie & Web Tracking** | Legal | Sebelum beta |
| L-10 | **Dokumen Penilaian Dampak Pelindungan Data Pribadi (DIPPP)** untuk crafting | Legal | Jika cocok |

> **Disclaimer**: dokumen di atas adalah kerangka. Jangan tulis sendiri tanpa_
> review pengacara.

---

## 11.4 Persetujuan (Consent) — Alur Produk

Consent **bukan** sekadar checkbox. Harus ada versi, waktu, dan bukti.

```
consent_records:
  id, tenant_id, subject_user_id, guardian_user_id (nullable),
  consent_type (processing|photo_publication|wa_communication|marketing),
  document_version, granted_at, revoked_at,
  evidence (file_url ke form persetujuan yang ditandatangani),
  collected_by (admin/guru/system), ip, user_agent
```

### Kapan persetujuan diambil

| Momen | Persetujuan yang diambil |
|---|---|
| **Calon siswa mendaftar (PPDB)** | Pemrosesan data untuk keperluan operasional sekolah |
| **Calon siswa jadi siswa** | Persetujuan wali: proses data, **serta** publikasi foto (opsional, terpisah) |
| **Aktivasi akun wali** | Persetujuan komunikasi via **WhatsApp** (tergantung kanal yang dipakai) |
| **Blast WA/email** | Persetujuan komunikasi kanal tersebut (bisa opt-out kapan saja) |
| **Website sekolah publik** | Cookie banner untuk visitor; persetujuan cookie analitik |
| **Passing ke pihak ketiga** (gateway, WA) | Tercakup di persetujuan pemrosesan + Syarat & Ketentuan publik |

### Prinsip consent

- **Granular**: checkbox **terpisah** untuk "pemrosesan data" vs "publikasi foto" vs "komunikasi WA".
  Satu checkbox besar untuk semuanya **tidak sah** (violative).
- **Specific & informed**: wali bisa menarik consent kapan saja.
- **Proof**:Setiap persetujuan disimpan `document_version` + bukti file → **wajib** untuk audit.
- **Minors**: consent selalu dari **orang tua/wali**, tidak bisa dari siswa SMP/SMA.
- **Revocable**: wali menarik consent foto → foto siswa di-tag `photo_consent_revoked` dan
  **tidak boleh** lagi muncul di halaman publik / rapor shareable.

### UI persetujuan

Form persetujuan harus **1 halaman, Bahasa Indonesia, kalimat pendek**, memuat:
1. Data apa yang dikumpulkan & tujuan.
2. Siapa yang bisa melihat (guru, admin, wali — **bukan** siswa lain).
3. Masa retensi.
4. Hak wali (lihat, koreksi, hapus, export).
5. Kontak DPO sekolah + EduLink.

Ditandatangani wali (e-sign/cetak) atau checkbox dengan **nama & tanggal**.

---

## 11.5 Retensi Data (Retention Policy)

Data **tidak** boleh disimpan selamanya. Tabel ini adalah default — organization boleh **memilih**
retensi lebih pendek (bukan lebih panjang, kecuali ada kewajiban hukum).

| Data | Retensi | Dasar | Setelah retensi |
|---|---|---|---|
| **Data siswa & guru (profil)** | SAMPAI KELULUSAN/KELUAR + 5 tahun | Rekam pendidikan | Anonymize (nama → `Anonim-{hash}`), hapus foto & kontak |
| **Nilai & rapor** | **Selamanya** (arsip) | Rekam pendidikan, Dapodikdas |  dihapus, anonymize setelah 10 tahun |
| **Absensi** | 5 tahun | Rekam pendidikan | Anonymize |
| **Tagihan & pembayaran** | **10 tahun** | Kewajiban pembukuan | Anonymize (rekonsiliasi tetap bisa dilakukan) |
| **Foto siswa** | Sampai consent dicabut / sekolah ganti kebijakan | Consent | File dihapus, DB flag |
| **Akun & session** | Session: 30 hari. Akun tidak aktif: 3 tahun | Keamanan | Delete & anonymize |
| **Audit log** | 2 tahun (platform: 5 tahun) | Ketaatan | Delete |
| **Notifikasi** | 90 hari | Operasional | Delete |
| **Consent record** | **Selamanya** | Pembuktian kepatuhanan | ** dihapus** |
| **Log akses** | 1 tahun | Keamanan | Delete |
| **Data PPDB (ditolak)** | 1 tahun | Operasional | Delete (jika tidak jadi siswa) |
| **Data dari import/landing** | Sesuai retensi utama | — | — |

> **Consent record tidak pernah dihapus** — ini bukti kepatuhanan, dan kalau dihapus kita
> kehilangan kemampuan membuktikan persetujuan yang pernah diberikan.

Anonymization = irreversibel (hashing dengan salt per-school yang **dibuang** setelah dipurge).

---

## 11.6 Hak Subjek Data (Data Subject Rights)

| Hak | Cara memenuhi | SLA | Endpoint |
|---|---|---|---|
| **Hak akses** | Lihat data pribadi yang disimpan | 14 hari | `exportMyData` |
| **Hak koreksi** | Ubah data yang salah | 14 hari | Via UI + form |
| **Hak hapus** | Hapus data (kecuali yang wajib disimpan: nilai, tagihan) | 14 hari | `deleteMyData` |
| **Hak portabilitas** | Data dalam format terstruktur & bermakna | 14 hari | §10.6 export |
| **Hak menolak** | Menolak pemrosesan tertentu (mis. WA blast, foto) | segera | Consent center |
| **Hak koreksi data anak** | Orang tua bisa mengajukan koreksi atas data anak | 14 hari | Via wali atau form |
| **Hak atas logika transparan** | Penjelasan tentang keputusan otomatis/profiling | — | Privacy policy |

### Prosedur penghapusan (dalam sistem)

1. Wali kirim permintaan (in-app atau email ke DPO).
2. Admin/DPO verifikasi & mencatat di `data_requests`.
3. Sistem menjalankan:
   - Anonymize data profile (nama, kontak, foto).
   - **Pertahankan**: nilai, rapor, absensi, tagihan, pembayaran (di-anonymize, bukan dihapus).
   - Hapus: kode aktivasi, session, notifikasi, file yang tidak wajib, akun.
4. Audit log tetap ada (tanpa PII).
5. Konfirmasi ke wali.

> **Tidak bisa** menghapus data karena terikat kewajiban bila ada kewajiban hukum (mis. tagihan
> yang belum lunas). Kalau ada penolakan sebagian, **harus dijelaskan** ke pemohon.

---

## 11.7 Kontrol Teknis (harus ada di kode)

| Kontrol | Implementasi |
|---|---|
| **Enkripsi saat transit** | TLS 1.3, HSTS, HTTP/2 |
| **Enkripsi saat diam** | Database & backup terenkripsi (AWS KMS / GCP CMEK) |
| **PII encryption-at-field** | NIK: kolom terpisah, **hanya** bisa dibaca dengan role khusus & setiap akses diaudit |
| **PII masking di log** | No. HP, email, NIK, alamat → `+6281****5678`, `a***@x.com`. ** ada** PII mentah di log |
| **Least privilege** | `08-rbac-matrix.md` + RLS + DB role terpisah per operasi |
| **Audit trail** | Semua akses PII tercatat, immutable, minimal 2 tahun |
| **Signed URL** | File unduhan selalu via signed URL (maks 7 hari).  ada URL publik |
| **Anti-enumeration** | Login: pesan **sama** untuk "user tidak ada" & "password salah" |
| **Input sanitization** | Pydantic/Strawberry, no raw SQL dari user |
| **Rate limit** | Per IP/user/organization (Redis) |
| **Secret rotation** | Semua credential di vault, rotasi berkala |
| **Right-to-delete cascade** | Soft delete + purge job terjadwal (§11.5) |
| **DPIA / DIPPP** | untuk fitur profiling/analitik |

---

## 11.8 Kepemilikan Data & Export yang Praktis

 Pertanyaan yang harus dijawab (harus dijawab di ToS):

| Pertanyaan | Jawaban |
|---|---|
| Siapa pemilik data siswa? | **Sekolah.** EduLink memproses atas instruksi. |
| Boleh EduLink pakai data untuk produk lain? | ❌ Tidak. Hanya agregat anonim untuk statistik internal. |
| Boleh sekolah pindah ke SaaS lain? | ✅ **Ya** — export penuh tersedia kapan saja (§10.6). |
| Boleh EduLink hapus data kalau sekolah berhenti bayar? | ⚠️ Tidak langsung. Dunning hanya read-only → suspended → retensi 90 hari → baru purge (§10.5). |
| Boleh platform support melihat data siswa? | ⚠️ Hanya lewat **impersonation** (audit + notifikasi owner) atau **read-only support view** (P2, dengan audit penuh). Default: **tidak**. |
| Boleh data dipakai untuk melatih model AI? | ❌ Tidak, tanpa persetujuan terpisah & opt-in eksplisit dari wali. |
| Apakah ada data yang dibagikan ke pihak ketiga? | ❌ Tidak, kecuali yang tercantum di daftar sub-processor (`11` §11.3 L-5). |

---

## 11.9 Checklist Pre-Beta (Legal)

- [ ] Privacy policy & ToS publikasied (id-ID)
- [ ] DPA template signed dengan ≥1 sekolah sebelum data masuk
- [ ] Form persetujuan wali (parental consent) approved + versioned
- [ ] Daftar sub-processor publikasied
- [ ] kebijakan retensi diimplementasikan di kode (bukan hanya didokumentasikan)
- [ ] Mekanisme export & delete data **diuji** (L7, L8 di `10-onboarding-lifecycle.md`)
- [ ] PII masking di log **diuji**
- [ ] SOP insiden (3×24 jam) latihan minimal 1× (dry-run breach)
- [ ] Staff sudah signed confidentiality & tahu aturan data anak
- [ ] Aspek khusus data anak dipatuhi (tanpa commercial use)
- [ ] Cross-border flow (WA, gateway) didokumentasikan di privacy policy

---

## 11.10 Risiko & ⚠️ Keputusan Tertunda

| # | Item | Rekomendasi |
|---|---|---|
| P1 | Apakah EduLink masuk kategori pengendali data pribadi berskala besar, sehingga kewajiban PDP-nya lebih berat? | Ya. Konsultasi ke KOMINFO sebelum beta |
| P2 | Apakah WA Blast boleh jadi kanal default? | **** — hanya opt-in, dengan cara Alternative SMS/print |
| P3 | Data residency: hosting harus di Indonesia? | **Ya** untuk utama: pilih region Jakarta/Singapore yang mirroring |
| P4 | Retensi rapor "selamanya" | Konfirmasi dengan kebijakan sekolah & Dapodikdas. Jangan sampai jadi alibi untuk menyimpan semua |
| P5 | Consent form — cukup digital (e-sign)? | Perlu konfirmasi legal |
| P6 | Optics: publikasi HARUS ada untukudentitas sekolah publikasi | Usulan: foto default **blur/hidden** sampai consent diberikan |
| P7 | Setelah terminate, purge 90 hari | Sudah di §10.5; konfirmasi tim legal |
| P8 | Sub-processor berubah (ganti WA provider) | Wajib notice ke sekolah 30 hari sebelumnya |

---

> **Ringkasan actionable:**
> 1. **Sewa konsultan hukum untuk data-protection compliance** — budgetkan sebelum beta.
> 2. **Dokumen legal (ToS, Privacy Policy, DPA, Consent)** — blocker untuk beta, bukan "nice to have".
> 3. **Retention + export + delete harus diimplementasikan di kode** — bukan hanya di dokumen.
> 4. **Jangan** pakai data siswa untuk hal di luar instruksi sekolah.
> 5. **DPIA/DIPPP** sebelum fitur analitik/profilingm.