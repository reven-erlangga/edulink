# EduLink — School Management SaaS

Dokumentasi perencanaan untuk membangun EduLink, sebuah SaaS School Management System
multi-tenant untuk **yayasan pendidikan** (organisasi dengan banyak sekolah).

## Stack

| Bagian | Teknologi |
|---|---|
| Client App (untuk yayasan & sekolah) | Astro (SSR) · port 4321 |
| Portal App (super admin SaaS) | Astro (SSR) · port 4322 |
| Backend API | FastAPI + GraphQL (Strawberry) |
| Database | PostgreSQL — **2 database fisik dalam 1 cluster**: `edulink_tenant` (data aplikasi sekolah/yayasan, RLS) + `edulink_platform` (data internal tim) — `03` §3.3.1 |
| Cache / Queue | Redis |

## Struktur Dokumen

### Fondasi (original)
1. **[01-product-overview.md](./01-product-overview.md)** — Visi, masalah, persona pengguna, **model tenancy 2-level (organization → school)**, dan revenue model.
2. **[02-features.md](./02-features.md)** — Daftar lengkap fitur, dikelompokkan per modul + tier paket.
3. **[03-architecture.md](./03-architecture.md)** — Arsitektur sistem, monorepo, multi-tenancy, auth, dan keamanan.
4. **[04-data-model.md](./04-data-model.md)** — Skema database inti, relasinya, + **§4.14 delta tabel baru**.
5. **[05-graphql-api.md](./05-graphql-api.md)** — Desain API GraphQL: schema, konvensi, contoh operasi.
6. **[06-implementation-plan.md](./06-implementation-plan.md)** — Roadmap implementasi bertahap (fase 0–8).

### PRD & aturan produk (tambahan — isi celah yang belum ada di dokumen 01–06)
7. **[07-business-rules.md](./07-business-rules.md)** — Aturan domain (semua **config-driven**): formula nilai, KKM, remedial, absensi, kenaikan kelas, billing (prorate/void/kredit), PPDB, deteksi bentrok jadwal, kuota.
8. **[08-rbac-matrix.md](./08-rbac-matrix.md)** — ⚠️ **Role 2 dimensi** (organization-level & school-level), matrix permission, `accessible_school_ids`, dan **22 test isolation wajib** (termasuk cross-school).
9. **[09-user-stories.md](./09-user-stories.md)** — User stories + acceptance criteria untuk semua fitur P0, quality bar, dan daftar keputusan pending.
10. **[10-onboarding-lifecycle.md](./10-onboarding-lifecycle.md)** — ⚠️ **Org-first**: 2 wizard (organization sekali, sekolah berulang), suspend 2 level, akun siswa/ortu via kode aktivasi, dunning, export 3 level.
11. **[11-privacy-compliance.md](./11-privacy-compliance.md)** — UU PDP: peran yayasan/sekolah vs EduLink, DPA, consent, retention table, hak subjek data, checklist pre-beta.
12. **[12-offline-sync.md](./12-offline-sync.md)** — Strategi offline-first untuk absensi: IndexedDB queue, idempotency, resolusi konflik, UI sync.
13. **[13-integrations.md](./13-integrations.md)** — Provider abstraction, Dapodikdas export, WhatsApp, payment gateway, webhook, graceful degradation.
14. **[14-nfr-slo.md](./14-nfr-slo.md)** — SLO, rate & upload limits, retention & purge job, backup/RPO/RTO, matriks notifikasi, alerting.
15. **[15-metrics-analytics.md](./15-metrics-analytics.md)** — North star (Weekly Active School), funnel aktivasi, definisi retention, event tracking, query SQL.
16. **[16-strategy-non-goals-risks.md](./16-strategy-non-goals-risks.md)** — Competitive analysis, positioning, **non-goals**, moats, GTM, risk register, decision log.
17. **[17-dynamic-configuration.md](./17-dynamic-configuration.md)** — ⚠️ **Wajib dibaca bersama `07` & `08`.** Config engine: semua aturan bisnis & struktur pendidikan **dinamis**. Lapis resolusi **platform → plan → organization → school → kelas → mapel**, config registry (termasuk 12 key `org.*`), plan builder, config API, resolution wizard, test.
18. **[18-information-architecture.md](./18-information-architecture.md)** — 📐 **Untuk desainer.** Sitemap, inventory layar per role (P0/P1/P2), komponen lintas layar, layar yang bisa merusak data, mobile vs desktop, route guards, status wajib per layar.
19. **[19-portal-observability.md](./19-portal-observability.md)** — 🖥️ **Spesifikasi Portal** (app internal tim): platform health, health signal per sekolah, triage, support workflow, alerting, kill switches.
20. **[20-roadmap-slicing-backend-integration.md](./20-roadmap-slicing-backend-integration.md)** — 🚀 **Roadmap Eksekusi**: Slicing UI → Backend Development → Integrasi & Validasi.
21. **[21-rbac-implementation.md](./21-rbac-implementation.md)** — 🛡️ **Implementasi RBAC bertingkat**: 3 tier aktor (Platform → Organization → School), role baru **`it`** sebagai admin terdelegasi per sekolah, invariant delegasi D1–D6, 5 fase kerja (P-R0…P-R5), test delegasi TD1–TD14, dan prinsip hasil riset industri 2025–2026.

## ⚠️ Model 2-Level: Organization → School (2026-10)

EduLink dijual ke **yayasan** yang punya **banyak sekolah**. Jadi ada dua level, dengan
dua boundary berbeda:

| Boundary | Istilah | Data boundary? | Isinya |
|---|---|---|---|
| **Account** | `organization` (yayasan) | ❌ bukan | Akun, billing, branding, education levels, user |
| **Operasional** | `school` | ✅ **ya** | Siswa enrolled, kelas, absensi, nilai, tagihan, PPDB |

```
Platform (kami) ──► Portal (super admin & support)
       │
Organization (Yayasan)   ← 1 pelanggan = 1 organization · 1 kontrak · 1 brand
├── School A              ← data boundary
├── School B              ← data boundary
└── School C
```

Istilah **"tenant" sudah tidak dipakai lagi** — diganti `organization` + `school`.
Detail: `01` §1.4 · `04` §4.2–§4.3 · `08` §8.3–§8.4 · `17` §17.2.

## Ringkasan Arsitektur

```
┌──────────────┐        ┌──────────────┐
│  Client App  │        │  Admin App   │
│ (Astro SSR)  │        │ (Astro SSR)  │
│ sekolaku.edulink.id / belajar.smp1.id │
└──────┬───────┘        └──────┬───────┘
       │  GraphQL (proxy)      │  GraphQL (proxy)
       └──────────┬────────────┘
                  ▼
        ┌───────────────────┐
        │   FastAPI API     │
        │ Strawberry GraphQL│
        └─────────┬─────────┘
                  ▼
     ┌─────────────────────────┐
     │ PostgreSQL (RLS mul.    │
     │ tenant) │ Redis (cache)  │
     └─────────────────────────┘
```

Satu GraphQL backend melayani dua frontend. Semua operasi tulis hanya lewat GraphQL API.

## Urutan Baca yang Disarankan

```
1. 01 → 02            gambaran produk & fitur
2. 01 §1.4            ⚠️ model 2-level (organization → school) — WAJIB paham
3. 16                 kenalan non-goals & risiko (biar tidak scope-creep)
4. 17                 config engine — wajib paham dulu, ini mengubah cara menulis semua service
5. 07 → 08 → 09       aturan (config-driven), permission 2-dimensi, acceptance criteria
6. 10 → 11 → 12       lifecycle, legal, dan offline (ketiganya wajib ada, bukan "nanti")
7. 03 → 04 → 05       arsitektur, data model, API
8. 06                 roadmap eksekusi
9. 18                 📐 information architecture — SEBELUM desain UI
10. 19                🖥️ spesifikasi Portal — kalau nanti bangun Portal
```

## Dokumen yang Wajib Dibaca Sebelum Coding

| Kalau kamu mau… | Baca dulu |
|---|---|
| **Mendesain layar / UI** | **`18` §18.3 (inventory per role) + §18.5 (layar kritis)** |
| **Membangun Portal** | **`19` §19.2 (health) + §19.3 (navigasi)** |
| **Nulis resolver / guard** | **`08` §8.4 (`accessible_school_ids`) + §8.8 (guard)** |
| **Membangun RBAC / delegasi admin** | **`21` §21.2 (tier wewenang) + §21.3 (D1–D6) + §21.6 (TD tests)** |
| **Nulis service / aturan bisnis** | **`17` §17.2 (resolution) + `17` §17.3 (registry)** |
| **Mutusinya kebocoran data** | **`08` §8.9 T7–T10 (cross-school) + `10` §10.10 L16–L26** |
| Menambah aturan baru | `17` §17.12 (tambah row registry, bukan konstanta) |
| Menulis resolver permission | `08` §8.5 + §8.8 |
| Nulis perhitungan nilai | `07` §7.2 |
| Nulis aturan tagihan | `07` §7.5 |
| Nulis onboarding / aktivasi akun | `10` §10.2–§10.4 |
| Nulis import Excel | `07` §7.8.2 + `09` US-11/US-12 |
| Nulis UI absensi | `12` §12.4–§12.5 |
| Rilis ke sekolah pertama | `11` §11.9 + `14` §14.8 |
| Menambah fitur baru | `16` §16.3 (cek dulu ini bukan non-goal) |
| Bikin halaman pengaturan | `17` §17.10 + `09` US-29 |
| Handle jenjang/tingkat berbeda | `17` §17.6 + `07` §7.11 |
| Bikin admin plan builder | `17` §17.4 + `09` US-76 |

## ✅ Keputusan yang Sudah Diputuskan (2026-10)

| Topik | Keputusan | Lihat |
|---|---|---|
| **Pelanggan** | **Organization (yayasan)** — 1 kontrak, banyak sekolah | `01` §1.4, `16` DEC-19 |
| **Billing** | **Per organization** — 1 invoice untuk yayasan | `01` §1.6, `16` DEC-20 |
| **Kuota** | **Pooled per organization** + soft cap opsional per sekolah | `01` §1.6, `17`, `16` DEC-21 |
| **`education_levels`** | **Milik organization** (bukan sekolah) | `04` §4.2, `17` §17.6, `16` DEC-22 |
| **Role** | **2 dimensi** — org-level & school-level (`user_roles`) | `08` §8.3–§8.4, `16` DEC-23 |
| **Guru >1 sekolah** | **Boleh** (default `org.teacher_multi_school=true`) | `17` §17.3, `16` DEC-24 |
| **1 akun ortu lintas sekolah** | **Boleh** (default `org.parent_single_account_all_schools=true`) | `17` §17.3, `16` DEC-25 |
| **Branding** | **Default milik yayasan** (`org.branding_scope=organization`) | `17` §17.3, `16` DEC-26 |
| **Transfer antar sekolah** | **Boleh** (`org.student_transfer_allowed=true`) | `04` §4.12b, `16` DEC-27 |
| **Seluruh aturan org** | **Dinamis** per yayasan | `17` §17.3, `16` DEC-28 |
| E1–E4 (tugas) | **P1** (turun dari P0) | `02` §E, `09` §9.11 D1, `16` DEC-15 |
| **Segmen sekolah** | **Semua jenjang (SD/SMP/SMA/SMK) bersamaan, tanpa segmentasi keras** | `01` §1.6, `16` §16.9 Q5, `17` §17.6 |
| **Harga paket** | **Dinamis** — field di DB (`plans`), dikelola Plan Builder | `01` §1.6, `02` A11, `17` §17.4 |
| **Trial** | **Dinamis** — `plans.trial_days` (default 14) | `10` §10.1, `17` §17.3 |
| **Retention** | **Dinamis** — `plans.retention_days_after_terminate` (default 90) | `10` §10.5, `14` §14.3 |
| **Seluruh aturan bisnis** | **Dinamis** — config engine, tidak ada angka hardcode | `17`, `07` §7.10 |
| Struktur pendidikan | **Dinamis** — jenjang/tingkat/jurusan/kurikulum dari DB | `17` §17.6, `07` §7.11 |
| Submit absensi kosong | **Configurable** (`attendance.allow_empty_submit`, default boleh) | `09` §9.11 D2 |
| Autosave nilai | **Configurable** (`assessment.autosave_grades`, default aktif) | `09` §9.11 D3 |
| Global search | **P0** | `09` US-61 |

## ⚠️ Keputusan yang Masih Menunggu Konfirmasi

| Topik | Lihat |
|---|---|
| Periode tagihan bulanan vs tahunan | `10` §10.9 O5 |
| Nilai retensi 90 hari — konfirmasi legal | `10` §10.9 O6 · `11` §11.10 P7 |
| Regio hosting (data residency) | `16` §16.9 Q7 |
| Tim & timeline (1 dev vs 2 dev) | `16` §16.9 Q2 |
| Key config mana yang boleh di-set plan | `17` §17.13 CF-4/CF-8 |