# 16 · Strategi, Non-Goals, Competitive Landscape & Risk Register

Plan lama tidak menjawab pertanyaan paling mendasar untuk produk SaaS:
**kenapa sekolah pindah ke EduLink, dan apa yang TIDAK akan kita bangun.**

---

## 16.1 Competitive Landscape

Pasar: **school management / administrasi sekolah** di Indonesia.

| Kompetitor | Fokus | Kelebihan | Kekurangan (peluang EduLink) |
|---|---|---|---|
| **Google Workspace for Education** | Email, Docs, Classroom | Gratis, sudah dipakai, integrasi Google | Bukan school OS (tidak ada absensi/Spp/rapor/Dapodik) |
| **Zenius / Kelas Pintar** | LMS, video, tryout | Branding kuat, konten, kelas berantakan | Fokus learners, lemah di sisi operasional |
| **Sikola / Sikoding** | Administrasi sekolah | Gratis (SSG), integrasi govt | UX sering kaku, kurikulum terbatas, support lambat |
| **Arsip Digital / e-Rapor (Dapodik)** | Rapor digital | Terhubung ke Dapodikdas | Kaku, tidak ada operasional |
| **Payroll / POS school apps** | Gaji / kantin | Fokus khusus | Tidak ada modul akademik |
| **Spreadsheet + Google Form** | Rival tidak resmi | Gratis, sudah dipakai | Data kacau, tidak real-time, tidak ada rekap |
| **Sekolah besar (custom)** | Custom internal | Sangat disesuaikan | Sangat mahal (puluhan miliar), lambat |

### Temuan kunci
- **Kekosongan utama**: belum ada **school OS terpadu** yang lengkap untuk operasional
  sekolah di Indonesia (data master + PPDB + keuangan + WA broadcast + Dapodik export).
- **Spreadsheet + WA grup** adalah rival terkuat — gratis dan sudah dipakai. Harus mengalahkan
  ini di **efisiensi**, bukan fitur.
- **Google Workspace** gratis — EduLink **tidak boleh** jadi "semua-dalam-satu yang mahal".
  Justru **integrasi** (bukan pengganti) + **Indonesian-first** + **offline** + **Dapodik**.
- **Keunggulan awal** yang bisa dipertahankan:
  1. **WA broadcast** terstruktur (pengganti grup WA berantakan).
  2. **Dapodik export** siap-unggah.
  3. **Offline** untuk absensi.
  4. **Indonesian-first** (bahasa, format, zona waktu lokal, kurikulum).

---

## 16.2 Positioning Statement

> **Untuk sekolah Indonesia SD/SMP/SMA/SMK yang masih mengelola operasional dengan Excel
> dan grup WhatsApp, EduLink adalah school OS terpadu yang menggabungkan data master,
> absensi, keuangan, PPDB, dan komunikasi wali dalam satu sistem — dengan
> integrasi lokal (WA, Dapodik, payment gateway Indonesia), dukungan Bahasa Indonesia,
> dan tetap bisa dipakai di koneksi tidak stabil.**

**Bukan** LMS (konten video), **bukan** payroll, **bukan** ERP enterprise.
Ini **sistem operasional** untuk sekolah.

---

## 16.3 Non-Goals (V1 / V2)

Sangat penting untuk mencegah **scope creep**:

### Tidak di V1 (dan mungkin tidak pernah)
| ❌ | Alasan |
|---|---|
| **LMS / Video course** | Zenius & Google Classroom sudah kuat. Tidak bisa bersaing di sini. |
| **Payroll / penggajian** | Butuh integrasi BPJS, pajak, dll. Kompleks. Terpisah. |
| **Kantin / katering** | Niche, integrasi stok & vendor. Terpisah. |
| **Transportasi / antar-jemput** | Niche. Terpisah. |
| **Simpan-pinjam siswa** | Teratur secara hukum. Tidak boleh. |
| **CRM / pipeline sales** | Bukan use case. |
| **Native mobile app** | Astro PWA cukup untuk use case. Native = 3× cost. |
| **Custom domain** | P2 (`06` Fase 8). Butuh TLS otomatis. |
| **Multi-region / data residency global** | Indonesia saja dulu. |
| **Gamification / leaderboard** | Risiko: bisa terasa merendahkan keseriusan sekolah. |
| **Public social / feed** | Ini bukan social network. |
| **AI grading otomatis** | Belum cukup akurat untuk nilai rapor. Jika dibuat, hanya sebagai bantuan (P2). |
| **Video conferencing** | Ada Google Meet / Zoom. Tidak reinvent. |
| **E-commerce / transaksi marketplace** | Tidak. Ini school OS. |

### P1 tapi opsional (pilih setelah beta)
| ⚪ | Alasan |
|---|---|
| Perpustakaan | P2. Banyak sekolah masih pakai cara manual. Tidak menghambat operasional harian. |
| Inventaris | P2. |
| Bank soal / CBT | P2. Kompetitor sudah ada. |
| WA blast template manager | P1 tapi butuh data. |
| Google Classroom | P2. |

---

## 16.4 Prinsip Scope untuk 1 Dev

Karena ini **1 fullstack dev**, disiplin scope itu penting:

1. **P0 saja untuk MVP.** `09` §D1 — E1–E4 (tugas) harus **diturunkan ke P1**.
2. **Jangan "sedikit banget"** — tapi jangan "sedikit terlalu banyak". P0 yang **solid** > P0 yang **lengkap tapi rapuh**.
3. **Fase 0–4 harus menghasilkan** yang bisa di-beta ke 2–3 sekolah. Tidak lebih.
4. **Setiap fitur baru** harus bisa di-ekspor ke Excel — kalau tidak bisa, jangan.
5. **"Berjalan di kondisi sekolah sungguhan"** lebih penting dari "lengkap tapi rapuh".

---

## 16.5 Moats (Apa yang Sulit Ditiru)

Tidak semua fitur adalah moat. Yang sulit ditiru:

| Moat | Mengapa | Upaya meniru |
|---|---|---|
| **Integrasi lokal** (WA broadcast, Dapodik export, Midtrans) | Butuh partner & proses lokal | Tinggi |
| **Offline sync** | Butuh rekayasa resolusi konflik | Tinggi |
| **Data & trust** | Sekolah tidak mudah pindah dari sistem operasional yang sudah berjalan | Sangat tinggi |
| **Support lokal Bahasa Indonesia** | Faktor kepercayaan tinggi | Sedang |
| **Fitur inti** (absensi, nilai, SPP) | _table stakes_, bukan moat | Rendah |

> Rekomendasi: **bangun 2-3 moat pertama (WA, Dapodik, offline)** dan **support lokal**.
> Fitur inti (absensi, nilai) **bukan** moat — tapi harus ada untuk masuk pasar.

---

## 16.6 GTM (Go To Market) — realistis untuk 1 dev, **per yayasan**

> **Revisi 2026-10.** Pelanggan = **yayasan**, bukan sekolah (`01` §1.4). Ini mengubah
> sales motion secara fundamental: satu kontrak = banyak sekolah.

V1 = **manual, high-touch, few customers**:

| Fase | Pendekatan |
|---|---|
| **Pre-launch** | 1–2 yayasan pilot (Jalur: personal network, Politeknik/yayasan yang dikenal) |
| **Beta** | Pilot 1 yayasan dengan **beberapa sekolah**, **gratis** 3 bulan. Feedback dari owner yayasan, bukan per sekolah |
| **Launch** | Case study dari yayasan yang berhasil. Tumeurplicate ke yayasan lain |
| **Growth** | Setelah PMF: self-serve (P2), marketing, SEO "sistem administrasi yayasan" |

### Kenapa "per yayasan" mengubah segalanya

| Aspek | Kalau per sekolah (lama) | Kalau per yayasan (kini) |
|---|---|---|
| Jumlah pelanggan | Puluhan–ratusan | Puluhan (10–50 cukup untuk revenue) |
| Deal size | kecil (ratusan ribu/bulan) | besar (jutaan/bulan) |
| Sales motion | self-serve, volume besar | **high-touch, sedikit akun** |
| Demo | 1 sekolah | lintas sekolah + consolidated report |
| Retention | bisa rendah, banyak churn kecil | lebih tinggi, kontrak tahunan |
| Teknis | selalu mudah dipahami | onboarding wizard B per sekolah (berulang) |

**Konsekuensi teknis yang harus diperhitungkan:**
- Onboarding wizard B (per sekolah) harus bisa dipakai **berulang** tanpa annoying.
- Portal harus punya **consolidated report** — itu yang dilihat owner yayasan saat demo.
- Consent (`11`) diambil sekali per organization, bukan per sekolah.

Kunci: **1 yayasan yang aktif di semua sekolahnya lebih berharga dari 10 yayasan yang cuma
pakai 1 sekolah.** Optimasi aktivasi harus mengukur coverage: "% sekolah di organization
yang punya kelas & absensi aktif".

---

## 16.7 Risk Register

| # | Risiko | Dampak | Probabilitas | Mitigasi |
|---|---|---|---|---|
| R1 | **Guru tidak mau pakai** (menganggap lebih repot dari buku manual) | **Tinggi** — tanpa active guru, tidak ada adopsi | **Tinggi** | Offline sync + absensi < 3 detik + UI Bahasa Indonesia sederhana. Onboarding: latih 1 guru kunci (champion) per sekolah. |
| R2 | **Sekolah tidak mau ganti sistem lama** (sudah ada Siak/akuntansi) | Sedang | Sedang | Import Excel mudah, export Dapodik, integrasi ke sistem yang ada |
| R3 | **Data bocor antar organization** | **Sangat tinggi** (kerugian reputasi + hukum) | Rendah (RLS berlapis) | RLS + `accessible_school_ids` + IDOR test (`08` §8.9) + Beta blocker (`06` Fase 7) |
| R4 | **Kebocoran data (breach)** | Sangat tinggi | Sedang | Enkripsi, PII masking, DPA, SOP insiden (`11`) |
| R5 | **WA provider down / kena rate limit** | Sedang | Tinggi | Graceful degrade (`13` §13.7), SMS fallback |
| R6 | **Tidak ada yang bayar** (product-market fit gagal) | **Sangat tinggi** (saham hilang) | Sedang | Validasi dengan pilot SEBELUM invest lanjutan. Fatal jika sampai sini — pivot. |
| R7 | **Scope creep** (fitur P0 jadi P0-P1-P0-P1) | Tinggi (lambat, tidak pernah selesai) | **Tinggi** | Non-goals list (`16.3`), P0 lock 1 hari sebelum sprint |
| R8 | **Scope P0 terlalu luas** (terlalu banyak P0) | Tinggi | **Tinggi** | E1–E4 turun P1, fokuskan MVP. `09` D1 |
| R9 | **Tidak migrate data sekolah yang sudah ada** (format tidak cocok) | Sedang | Tinggi | Import Excel fleksibel + mapping kolom (US-12) |
| R10 | **KMS / WA integration tidak jelas** (compliance, rate limit) | Sedang | Sedang | WA Business API butuh approval; gunakan third-party dulu. Confirm |
| R11 | **Performa menurun** saat banyak siswa | Sedang | Sedang | Index, DataLoader, query cost limit (`14` §14.2) |
| R12 | **Regulasi (UU PDP, Dapodikdas)** | Sedang | Sedang | DPA + consent + retention (`11`) |
| R13 | **Konflik data offline** (absensi) | Sedang | Tinggi (offline adalah default di lapangan) | Idempotency key + conflict UI (`12` §12.3) |
| R14 | **Biaya provider** (WA blast mahal, storage) | Sedang | Sedang | Rate limit, caching, batch |
| R15 | **Single dev burnout** | **Tinggi** (project gagal total) | Sedang | Disiplin scope, dokumentasi, dan progress showcase |

---

## 16.8 Decision Log (Keputusan yang Sudah Diambil)

| # | Keputusan | Alasan |
|---|---|---|
| DEC-1 | **Bahasa Indonesia first** | Standar pasar. Bukan hanya dokumentasi, tapi juga UI. |
| DEC-2 | **Offline absensi = P0** | Pain point utama + kondisi lapangan (`12`) |
| DEC-3 | **P0 dikurangi** (E1–E4 → P1) | MVP harus pass dulu (`09` D1) |
| DEC-4 | **Multi-tenant shared schema + RLS** | Paling mudah dikelola awal (`01` §1.4) |
| DEC-5 | **Bukan LMS** | Kompetitor sudah kuat. Fokus ke operasional. |
| DEC-6 | **WA broadcast = pembeda utama** | Dibanding grup WA yang berantakan |
| DEC-7 | **Export data = fitur wajib** | Kewajiban hukum + exit strategy (`10` §10.6) |
| DEC-8 | **Retensi & consent first** | Data anak diatur ketat (`11`) |
| DEC-9 | **Manual signup (bukan self-serve) untuk V1** | Realistis untuk 1 dev |
| DEC-10 | **North Star = Weekly Active School** | Mengukur adopsi nyata (`15` §15.1) |
| DEC-11 | **Import Excel + mapping kolom** | Kunci adopsi (Excel apa adanya) |
| DEC-12 | **Siswa/ortu via kode aktivasi (bukan email)** | Mayoritas siswa tidak punya email (`10` §10.3) |
| DEC-13 | **Arsitektur local-first** (server authoritative, client offline queue) | Realistis di koneksi buruk |
| DEC-14 | **Semua aturan bisnis configurable** (config engine, bukan hardcode) | Setiap sekolah punya aturan sendiri; tanpa ini tiap variasi butuh release baru (`17`) |
| DEC-15 | **E1–E4 turun P1** | MVP harus pass dulu; absensi + nilai menutup 80% pain point |
| DEC-16 | **Jenjang/tingkat/kurikulum dinamis dari DB** | Mendukung SD/SMP/SMA/SMK bersamaan; tidak ada `if grade == 12` di kode (`17` §17.6) |
| DEC-17 | **Harga & kuota paket dari DB (plan builder)** | Super admin bisa mengubah tanpa developer (`A11`) |
| DEC-18 | **Trial & retention configurable per paket** | Default 14 hari trial / 90 hari retensi, tapi bisa diubah per paket |
| DEC-19 | **Pelanggan = organization (yayasan)** | 1 kontrak, banyak sekolah. Model 2-level (`01` §1.4) |
| DEC-20 | **Billing per organization** | 1 invoice untuk yayasan, bukan per sekolah |
| DEC-21 | **Kuota pooled per organization** | Plus soft cap opsional per sekolah (`org.quota`) |
| DEC-22 | **`education_levels` milik organization** | Jenjang adalah atribut yayasan, bukan sekolah |
| DEC-23 | **Role 2 dimensi** (`user_roles`) | Seseorang bisa admin di SMP dan guru di SMA, yayasan sama |
| DEC-24 | **Guru boleh mengajar di >1 sekolah** (default) | `org.teacher_multi_school` = true |
| DEC-25 | **Satu akun ortu lintas sekolah** (default) | `org.parent_single_account_all_schools` = true |
| DEC-26 | **Branding default milik yayasan** | `org.branding_scope` = organization |
| DEC-27 | **Siswa boleh transfer antar sekolah** | `org.student_transfer_allowed` = true |
| DEC-28 | **Seluruh aturan `org.*` = dinamis** | Semua 3 keputusan di atas/configurable per yayasan (`17` §17.3) |

---

## 16.9 Keputusan yang Masih Terbuka (⚠️ perlu input)

| # | Pertanyaan | Usulan |
|---|---|---|
| **Q1** ✓ **dinamis** | ~~Berapa harga Basic/Standard/Premium?~~ | Harga **tidak di-hardcode**. Nilai ada di baris `plans.price_monthly` (DB), dikelola lewat Plan Builder (`A11`, `17` §17.4). Angka awal hanya titik awal yang bisa diubah super admin kapan saja |
| Q2 | 1 Dev realistis bisa ship MVP 6–8 minggu? | Ya, **kalau P0 dikurangi** (DEC-3). Kalau tidak, 10–12 minggu |
| Q3 | Beta gratis 3 bulan? | Ya, untuk validasi PMF. Durasinya juga field di `plans` |
| Q4 | Apakah perlu aplikasi mobile native? | Tidak untuk V1 (PWA cukup) |
| **Q5** ✓ **dinamis** | ~~Target segmen awal~~ | **Semua jenjang dijalankan bersamaan** (SD/SMP/SMA/SMK) — `17` §17.6. Tidak ada segmentasi keras: onboarding step 0 memilih jenjang dan seluruh struktur menyesuaikan otomatis |
| Q6 | MIT vs source-available? | Jangan membuka source code secara prematur |
| Q7 | Regio hosting (data residency)? | Indonesia / Singapore. Confirm |
| **Q8** ✓ **dinamis** | ~~Berapa banyak organization per jenjang?~~ | **Tidak dibatasi** — yang membatasi adalah kuota paket (`max_schools`), bukan jenjang. Jenjang hanya menentukan fitur yang relevan (mis. kenaikan kelas tidak muncul untuk SD) |
| Q9 | Perlu paket terpisah per jenjang? | **Tidak perlu di v1** — paket tetap berdasarkan kuota; struktur jenjang sudah dinamis sehingga paketnya generik |

---

> **Ringkasan actionable**:
> 1. **Positioning: sistem operasional sekolah, bukan LMS.** Bedakan diri dari Zenius.
> 2. **Moat: WA broadcast + Dapodik export + offline sync.** Bukan fitur inti.
> 3. **Daftar non-goals ini bersifat permanen.** Kalau mulai membangun LMS/payroll, produk tidak akan pernah selesai.
> 4. **Risiko #1 (guru tidak mau pakai) dan #3 (data bocor) paling fatal.** Mitigasi harus ada di kode, bukan hanya di rencana.
> 5. **Validasi PMF dengan pilot SEBELUM investasi lanjutan.** 2–3 sekolah aktif > 10 sekolah daftar.
> 6. **R8 (scope P0 terlalu luas) paling mungkin terjadi.** Kunci daftar P0, jangan tambah lagi.