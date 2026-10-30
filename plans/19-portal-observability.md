# 19 · Portal Observability & Support Operations

> **Portal = aplikasi internal tim EduLink.** Bukan admin CRUD, tapi **pusat kendali**
> untuk mengawasi semua yayasan, menemukan masalah sebelum pelanggan sibuk melapor,
> danmarried поддержка.

Sudah jadi keputusan (`01` §1.3): user Portal hanya `superadmin` dan `support`. Tidak ada
role lain. Endpoint terpisah: `/admin/graphql`.

Kalau Portal tidak dipakai setiap pagi, SaaS-nya mati diam-diam.

---

## 19.1 Prinsip Operasional

| Prinsip | Artinya |
|---|---|
| **Health, bukan statistik** | "SMP Nusantara absensi 0 selama 4 hari" > "1.234 siswa aktif" |
| **Proaktif, bukan reaktif** | Kami yang menemukan masalah, bukan pelanggan |
| **Tiap alert punya aksi** | Alert tanpa tombol tindak lanjut = alert yang di-mute |
| **Impersonation selalu conspicu** | Support masuk ke akun pelanggan = Visible, tercatat, diberitahukan |
| **Tidak pernah destructive tanpa konfirmasi ganda** | Delete, suspend, terminate |
| **Satu layar untuk "ada yang salah?"** | Kalau harus 5 klik untuk tahu kondisi platform, itu gagal |

---

## 19.2 Triage: Apa yang Harus Terlihat di Layar Pertama

`/` — Platform Health. Empat blok, urutan dari paling kritis:

```
┌─────────────────────────────────────────────────────────────┐
│  ⚠️  2 ALERT AKTIF          Terakhir dicek: 14:32             │
├─────────────────────────────────────────────────────────────┤
│  SISTEM                                                       │
│  API      99.94%  ████████████░░   p95 380ms                  │
│  5xx      0.6%    ██░░░░░░░░░░░░                            │
│  DB       pool 62% ████████████░░                             │
│  Queue    12 job tertua: 4m                                  │
├─────────────────────────────────────────────────────────────┤
│  ORGANIZATION  (232 aktif · 8 trial · 3 past_due)             │
│  ⚠️ 1 yayasan butuh perhatian   → [Lihat]                    │
├─────────────────────────────────────────────────────────────┤
│  SEKOLAH YANG PERLU PERHATIAN              4 hari terakhir   │
│  ⚠️ SMP Nusantara Bd    absensi 0% 3 hari   [Investigasi]    │
│  ⚠️ SMA Garuda JKt      upload gagal 12x   [Investigasi]    │
│  📉 MTs Sejahtera       churn risiko: turun 40% usage        │
│  💳 Pakai Mandiri        62% kuota terpakai                  │
├─────────────────────────────────────────────────────────────┤
│  REVENUE   MRR Rp 84,2jt   ▲ 3   churn 1 org/bln             │
└─────────────────────────────────────────────────────────────┘
```

**Blok "sekolah yang perlu perhatian"** adalah inti Portal. Bukan ringkasan statistik —
itu untuk SOC/dashboard. Ini daftar **tindakan**.

### Health Signal per Sekolah

| Signal | Amber (perlu attention) | Red (eskalasi) |
|---|---|---|
| **Absensi** | 0 sesi di 2 hari terakhir | 0 sesi di 4 hari terakhir |
| **Input nilai** | Tidak ada assessment dibuka 14 hari | 30 hari |
| **Aktivitas user** | Tidak ada login 7 hari | 14 hari |
| **Error rate** | > 2% request error | > 5% |
| **Upload gagal** | > 5 kegagalan | > 20 |
| **Kuota** | > 80% terpakai | > 95% |
| **Billing** | Invoice jatuh tempo | Invoice > 7 hari |
| **Trial ending** | < 3 hari lagi | < 1 hari |
| **Data freshness** | Sync offline queue macet | Queue failed > 20 item |
| **Login failures** | > 10 gagal/user | Spike tidak normal (possible breach) |

> **Kenapa amber vs red?** Amber = cek besok pagi. Red = hari ini juga.
> Kalau semua alert merah, orang akan mati-matian. Kalau semua amber, tidak ada yang penting.

---

## 19.3 Navigasi Portal

```
/                        Platform health + triage (screenshotted di atas)

── Investigasi ─────────────────────────────────────
/organizations            Daftar semua yayasan (dengan filter status, plan, health)
/organizations/[id]       Detail yayasan: schools, users, billing, usage, audit
/organizations/[id]/schools/[id]   Drill-down ke sekolah
/triage                   Antrian masalah yang perlu ditindak
/alerts                   Riwayat alert (ack, resolve, snooze)

── Billing ────────────────────────────────────────
/billing/invoices         Semua invoice
/billing/invoices/[id]    Detail + catat pembayaran
/plans                    Plan builder (A11)

── Platform ───────────────────────────────────────
/settings                 Konfigurasi global (A12)
/feature-flags            Kill switch per organization
/audit                    Audit log global (A7)

── Support ────────────────────────────────────────
/impersonation            Riwayat impersonation (siapa, kapan, akses apa)
/support/queue            Tiket support terbuka
```

Maksimal 6 top-level item. Itu batasnya — kalau perlu lebih, ada yang salah prioritas.

---

## 19.4 Drill-down: Detail Organization

Satu layar dengan tab. Ini yang support lihat setiap hari.

### Tab Ringkasan

| Section | Isi |
|---|---|
| **Identitas** | Nama, slug, NPSN, status, owner (kontak), tanggal gabung |
| **Billing** | Paket, MRR, invoice terbuka, invoice jatuh tempo, trial berakhir |
| **Kuota** | Progress bar: siswa / guru / storage / jumlah sekolah. **Yang > 80% diberi warna** |
| **Usage 30 hari** | Sparkline: WAU (weekly active schools), sesi absensi, input nilai, generate tagihan |
| **Schools** | Tabel: nama, jenjang, siswa, TA aktif, health signal |
| **Users** | Top 10 by aktivitas. Plus account yang belum pernah login |
| **Timeline** | Peristiwa penting (ganti paket, tambah sekolah, aktivasi sekolah baru) |

### Tab Schools

Tabel dengan **health signal per baris**. Filter cepat: `⚠️ perlu perhatian` saja.

Klik → drill ke `/organizations/[id]/schools/[id]` yang punya tab sendiri:
- Ringkasan (health, TA, konfigurasi efektif)
- Data master (siswa, guru, kelas, mapel) — **read-only, untuk verifikasi support**
- Usage & analytics
- Audit log sekolah ini
- Aksi: impersonate, suspend sekolah, reset password, kirim pengumuman

### Tab Config (read-only + edit terbatas)

Menampilkan **effective config** yayasan (`17` §17.10 `allConfig`). Super admin boleh
edit langsung (dengan audit); support **tidak boleh**.

Yang sering ditanya support: "KKM sekolah ini berapa?" — jawabannya harus terlihat
di sini tanpa perlu login ke akun pelanggan.

### Tab Audit

Audit log organization: siapa melakukan apa, kapan, dari mana. Filter by actor, action,
date.-Impersonation juga tercatat.

---

## 19.5 Support Workflow

### Impersonation

Paling penting untuk response time support. Tapi punya aturan ketat (`02` A6, `08` §8.6).

| Aturan | Detail |
|---|---|
| Siapa boleh | `superadmin` & `support` |
| Wajib alasan | Setiap kali impersonate |
| Apa yang tercatat | `platform_audit_logs` + `audit_logs` organization + **email ke owner yayasan** |
| Duration | Maks **60 menit**, tidak bisa diperpanjang |
| Batasan | Tidak bisa delete organization/sekolah, refund, atau mengubah billing |
| Banner | Tampil besar di UI: "Anda masuk sebagai [nama]. Aksi Anda tercatat." |
| Riwayat | `/impersonation` — semua sesi, dengan filter actor & organization |

> **Impersonation bukan default support tool.** Kalau 30% dukungan dijawab via impersonate,
> produknya yang bermasalah, bukan alumninya. Ukur ini.

### alleviating

Alur generik:

```
1. Pelapor: hp WhatsApp / email
2. Support: cek /triage — apakah ada alert untuk organization ini?
   → ya: lanjutkan dengan konteks yang sudah ada
   → tidak: cek /organizations/[id] untuk melihat pola
3. Reproduksi: impersonate (dengan alasan)
4. Perbaiki: dilakukan sebagai user itu, atau escalate ke engineering
5. Tutup: catat di audit + follow up (apakah perlu training?)
```

### SLA

Tidak ada SLA formal di plan lama — ini keputusan bisnis. Tapi **operational target**
yang masuk akal untuk tim kecil:

| Prioritas | Contoh | Response target | Update |
|---|---|---|---|
| **P1 — Down** | Tak bisa login, data hilang | < 30 menit | Setiap 2 jam sampai selesai |
| **P2 — Rusak** | Satu modul tidak bisa dipakai | < 4 jam | Harian |
| **P3 — Gangguan** | Tidak bisa, ada workaround | < 1 hari kerja | — |
| **P4 — Pertanyaan** | "Bagaimana cara…?" | < 2 hari kerja | — |

---

## 19.6 Alerting

Portal menampilkan alert. Alert juga dikirim ke kanal eksternal (Slack/Discord, WhatsApp
untuk P1).

| Alert | Threshold | Kanal |
|---|---|---|
| API 5xx rate | > 1% selama 5 menit | Slack + PagerDuty |
| p95 latency | > 2× SLO selama 10 menit | Slack |
| DB pool | > 90% | Slack |
| Queue backlog | > 1.000 item atau job tertua > 30 menit | Slack |
| **Absensi 0% di sekolah aktif** | 4 hari berturut | **Email ke tim sales/support** |
| **Upload gagal berulang** | > 20 di satu organization | Email |
| **Trial berakhir < 3 hari** | — | Email ke sales |
| **Invoice overdue** | > 3 hari | Email ke finance |
| **Data integrity alarm** | Row yang gagal RLS check | **Slack + PagerDuty, immediate** |

> Yang **hanya di Portal** (tidak perlu ke Slack): health signal amber per sekolah.
> Itu terlalu noisy untuk channel eksternal. Alerts ini hanya di triage queue.

### Alert lifecycle

```
new → acknowledged → resolved | snoozed
```

- `acknowledged`: ada yang sudah melihat dan bertanggung jawab
- `snoozed`: sementara, dengan alasan. Untuk yang butuh perubahan produk (bukan config).
- `resolved`: sudah ada yang menyelesaikan.

Setiap transisi tercatat. Alert yang resolved tapi muncul lagi dalam 48 jam =
**produk bermasalah**, bukan support.

---

## 19.7 Platform Config

`/settings` — global config (`17` §17.3 bagian `platform.*`). Yang paling sering diubah:

| Key | Kapan diubah |
|---|---|
| `platform.trial_days` | seasonal promotion |
| `platform.invoice_due_days` | kebijaksanaan finance |
| `platform.suspend_after_days` | muscle up Collections |
| `platform.quota_warn_threshold_pct` | seasonality |
| `platform.retention_after_terminate_days` | **jangan diubah tanpa konfirmasi legal** |

Semuanya override-able di level plan (plan `settings`). Plan builder mengeditnya di
satu tempat.

---

## 19.8 Kill Switches

Untuk kondisi darurat: kalau ada bug yang merusak data,matikan modul tanpa deploy.

| Flag | Scope | Contoh |
|---|---|---|
| `kill.rapor_generation` | Global | Bug PDF bikin server overload |
| `kill.bulk_import` | Global | Import bikin DB lock |
| `kill.wa_blast` | Global | Provider WA down |
| `kill.single_feature` | Per organization | Satu yayasan kena bug spesifik |

> **Kill switch harus ada untuk fitur yang bisa merusak data atau tidak bisa di-revert.**
> Absensi dan generate tagihan adalah contoh yang perlu punya ini.

---

## 19.9 Data Portal Sendiri

Portal memakai API sendiri (`/admin/graphql`), tidak query langsung ke tabel production.
Alasan:
- Permission & audit yang sama untuk semua akses
- Bisa menambah logic agregasi tanpa bentrok dengan logic aplikasi
- Data masking (mis. NIK) tidak bocor karena tidak ada query langsung

Tabel yang hanya untuk Portal:
- `platform_users`
- `platform_audit_logs` (impersonation, akses ke data organization)
- `alert_rules`, `alert_instances` (bisa di-scope ke Portal saja, tidak perlu di app)

`product_events` (`15` §15.6) juga dibaca Portal untuk usage analytics.

---

## 19.10 Traceability

| Section | Fitur (`02`) | Requirement |
|---|---|---|
| 19.2 Platform Health | A4 | `15` §15.2 — WAU, funnel |
| 19.4 Detail Organization | A2, A3, A6, A14 | `01` §1.6 — kuota pooled |
| 19.5 Support | A6 | `08` §8.6 — impersonation permission |
| 19.6 Alerting | A4, A7 | `14` §14.6 — alerting |
| 19.7 Platform Config | A12 | `17` §17.3 — `platform.*` |
| 19.8 Kill Switches | A9 | `02` §A9 |

---

## 19.11 Keputusan Tertunda (⚠️)

| # | Item | Rekomendasi |
|---|---|---|
| PO-1 | Portal perlu 2FA wajib? | **Ya** untuk superadmin. Ini akses ke semua data pelanggan |
| PO-2 | Siapa yang bisa meng-suspend organization? | Superadmin saja. Support tidak. |
| PO-3 | Support perlu lihat PII (NIK, alamat)? | **Tidak**. Kalau perlu, superadmin yang akses, tercatat |
| PO-4 | Alert via WhatsApp ke tim? | P1 saja. WhatsApp untuk semua alert = noise |
| PO-5 | Retention audit log Portal | 5 tahun (lebih lama dari tenant 2 tahun) — platform liable |
| PO-6 | Apakah ada feature request tracking di Portal? | Tidak. Pakai issue tracker terpisah. Portal bukan project management tool |
| PO-7 | Siapa yang punya alert "absensi 0% 4 hari"? | Tim support + sales. Butuh assignment owner |
| PO-8 | Dashboard hanya mobile-friendly? | **Tidak.** Portal dipakai di desktop oleh tim internal. Mobile P2 |